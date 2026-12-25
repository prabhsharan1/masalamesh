package rag

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prabhsharan1/masalamesh/backend/internal/corpus"
)

type failingEmbedder struct{}

func (failingEmbedder) Embed(_ context.Context, _ string) ([]float32, error) {
	return nil, ErrEmbeddingTimeout
}

func TestRetriever_RawCosineGuardrailAndRRF(t *testing.T) {
	c, err := corpus.Load("")
	if err != nil {
		t.Fatalf("load corpus: %v", err)
	}
	ctx := context.Background()
	emb := HashEmbedder{}
	memStore := NewMemoryChunkStore(ctx, c, emb)
	ret := NewRetriever(memStore, memStore, emb, 4)

	// In-domain queries MUST pass (proves we are NOT comparing RRF max 0.0328 against 0.35!).
	inDomain := []string{
		"What are your Sunday opening hours?",
		"Is the Paneer Tikka safe for a nut-allergic Jain guest?",
		"Which curries are gluten-free and dairy-free?",
		"Do you serve halal chicken?",
	}
	for _, q := range inDomain {
		res, err := ret.Retrieve(ctx, q, nil)
		if err != nil {
			t.Fatalf("expected in-domain query %q to pass, got err=%v", q, err)
		}
		if len(res.Chunks) == 0 {
			t.Fatalf("expected chunks for %q", q)
		}
	}

	// Off-topic queries MUST be refused with 0 LLM tokens.
	offTopic := []string{
		"Write Python quicksort algorithm",
		"Who won the 1998 World Cup?",
		"Explain quantum entanglement equations",
	}
	for _, q := range offTopic {
		if _, err := ret.Retrieve(ctx, q, nil); !errors.Is(err, ErrOffTopicRefusal) {
			t.Errorf("expected ErrOffTopicRefusal for %q, got %v", q, err)
		}
	}
}

func TestRetriever_EmbeddingTimeoutDegradesToBM25(t *testing.T) {
	c, err := corpus.Load("")
	if err != nil {
		t.Fatalf("load corpus: %v", err)
	}
	ctx := context.Background()
	memStore := NewMemoryChunkStore(ctx, c, HashEmbedder{})
	ret := NewRetriever(memStore, memStore, failingEmbedder{}, 4)

	res, err := ret.Retrieve(ctx, "Paneer Tikka Jain", nil)
	if err != nil {
		t.Fatalf("expected BM25 fallback to succeed on embedding timeout, got err=%v", err)
	}
	if !res.Degraded || res.BM25Hits == 0 || len(res.Chunks) == 0 {
		t.Fatalf("expected degraded=true with BM25 hits, got %+v", res)
	}
}

func TestOpenAICompatEmbedder_384DimNormalized(t *testing.T) {
	goodVec := make([]float32, EmbeddingDim)
	goodVec[0] = 3.0
	goodVec[1] = 4.0
	badVec := make([]float32, 8)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Input string `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		vec := goodVec
		if body.Input == "wrong-dim" {
			vec = badVec
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{"embedding": vec}},
		})
	}))
	defer srv.Close()

	emb := NewOpenAICompatEmbedder(srv.URL+"/v1/embeddings", "", "BAAI/bge-small-en-v1.5")
	got, err := emb.Embed(context.Background(), "paneer tikka")
	if err != nil {
		t.Fatalf("Embed() err = %v", err)
	}
	if len(got) != EmbeddingDim {
		t.Fatalf("expected %d dims, got %d", EmbeddingDim, len(got))
	}
	if math.Abs(float64(got[0]-0.6)) > 1e-4 || math.Abs(float64(got[1]-0.8)) > 1e-4 {
		t.Fatalf("expected L2-normalized [0.6, 0.8, ...], got [%f, %f, ...]", got[0], got[1])
	}
	if _, err := emb.Embed(context.Background(), "wrong-dim"); !errors.Is(err, ErrEmbeddingTimeout) {
		t.Fatalf("expected ErrEmbeddingTimeout on wrong dimension, got %v", err)
	}
}
