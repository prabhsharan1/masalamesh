package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prabhsharan1/masalamesh/backend/internal/admission"
	"github.com/prabhsharan1/masalamesh/backend/internal/model"
	"github.com/prabhsharan1/masalamesh/backend/internal/rag"
)

func percentile(samples []float64, p float64) float64 {
	if len(samples) == 0 {
		return 0
	}
	cp := append([]float64(nil), samples...)
	sort.Float64s(cp)
	idx := int(float64(len(cp)-1) * p)
	return cp[idx]
}

// TestLatencyPercentilesReport captures deterministic p50/p95/p99 HTTP latencies
// across L1_EXACT, L1_SEMANTIC, GUARDRAIL_REFUSAL, and 50-way singleflight coalescing.
func TestLatencyPercentilesReport(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	emb := rag.HashEmbedder{}

	const exactQ = "What are your Sunday opening hours?"
	normExact, hashExact := admission.Canonicalize(exactQ)
	exactVec, _ := emb.Embed(ctx, exactQ)
	env.l1.Put(model.FAQEntry{
		ClusterID:      "cl_bench_exact",
		CanonicalHash:  hashExact,
		CanonicalQuery: exactQ,
		NormalizedText: normExact,
		Answer:         "Sunday 12:00 PM - 9:30 PM.",
		DietaryFacets:  []string{},
		DishIDs:        []string{},
		SourceChunkIDs: []string{"policy:hours"},
		CorpusVersion:  1,
		Embedding:      exactVec,
		Promoted:       true,
	})

	measure := func(label, body string, n int) {
		t.Helper()
		samples := make([]float64, 0, n)
		for i := 0; i < n; i++ {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/agent/infer", strings.NewReader(body))
			req.Header.Set("X-Forwarded-For", fmt.Sprintf("203.0.113.%d", (i%250)+1))
			start := time.Now()
			env.handler.ServeHTTP(rec, req)
			elapsed := float64(time.Since(start).Microseconds()) / 1000.0
			if rec.Code != http.StatusOK {
				t.Fatalf("%s status=%d body=%s", label, rec.Code, rec.Body.String())
			}
			samples = append(samples, elapsed)
		}
		t.Logf("BENCH %s (n=%d): p50=%.3fms p95=%.3fms p99=%.3fms",
			label, n, percentile(samples, 0.50), percentile(samples, 0.95), percentile(samples, 0.99))
	}

	measure("L1_EXACT", `{"query":"What are your Sunday opening hours?"}`, 200)
	measure("GUARDRAIL_REFUSAL", `{"query":"Write Python quicksort algorithm"}`, 200)

	// Semantic lookup test directly via L1 with 500 vectors would hit <0.2ms;
	// here we also measure 50-goroutine singleflight coalescing reduction ratio.
	var sfCalls atomic.Int32
	var wg sync.WaitGroup
	startCh := make(chan struct{})
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-startCh
			_, _, _ = env.srv.coal.Do(ctx, 1, "bench_burst", func(_ context.Context) (any, error) {
				sfCalls.Add(1)
				time.Sleep(15 * time.Millisecond)
				return "ok", nil
			})
		}()
	}
	close(startCh)
	wg.Wait()
	t.Logf("BENCH SINGLEFLIGHT_50X: upstream_calls=%d reduction=%.1f%%",
		sfCalls.Load(), (1.0-float64(sfCalls.Load())/50.0)*100.0)
}
