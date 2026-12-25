package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prabhsharan1/masalamesh/backend/internal/corpus"
	"github.com/prabhsharan1/masalamesh/backend/internal/model"
)

type stubProvider struct {
	name string
	fn   func(ctx context.Context, sys, user string) (CompletionResult, error)
}

func (s stubProvider) Name() string { return s.name }
func (s stubProvider) Complete(ctx context.Context, sys, user string) (CompletionResult, error) {
	return s.fn(ctx, sys, user)
}

func TestCircuitBreaker_FullLifecycleAndConcurrency(t *testing.T) {
	now := time.Unix(1700000000, 0)
	var mu sync.Mutex
	cb := NewCircuitBreaker(func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	})

	if cb.State() != StateClosed {
		t.Fatalf("expected initial CLOSED, got %s", cb.State())
	}
	// 5 consecutive failures -> OPEN.
	for i := 0; i < 5; i++ {
		cb.RecordFailure()
	}
	if cb.State() != StateOpen || cb.Allow() {
		t.Fatalf("expected OPEN blocking Allow, got state=%s", cb.State())
	}

	// Advance past cooldown -> HALF_OPEN.
	mu.Lock()
	now = now.Add(DefaultOpenCooldown + time.Second)
	mu.Unlock()
	if !cb.Allow() || cb.State() != StateHalfOpen {
		t.Fatalf("expected HALF_OPEN after cooldown, got %s", cb.State())
	}

	// Probe failure -> back to OPEN.
	cb.RecordFailure()
	if cb.State() != StateOpen {
		t.Fatalf("expected probe failure to reopen, got %s", cb.State())
	}

	// Advance again + 2 successes -> CLOSED.
	mu.Lock()
	now = now.Add(DefaultOpenCooldown + time.Second)
	mu.Unlock()
	if !cb.Allow() {
		t.Fatal("expected HALF_OPEN probe allowed")
	}
	cb.RecordSuccess()
	cb.RecordSuccess()
	if cb.State() != StateClosed {
		t.Fatalf("expected CLOSED after 2 probe successes, got %s", cb.State())
	}

	// Hammer concurrently under -race.
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				cb.Allow()
				if (id+j)%2 == 0 {
					cb.RecordSuccess()
				} else {
					cb.RecordFailure()
				}
				_ = cb.State()
			}
		}(i)
	}
	wg.Wait()
}

func TestRouter_FailoverAndMenuCardFallback(t *testing.T) {
	chunks := []corpus.Chunk{{ID: "dish:paneer_tikka", Title: "Paneer Tikka", Content: "Vegetarian, nut-free, Jain-available."}}

	// Case 1: Groq 429 -> Gemini Flash failover succeeds.
	groq := stubProvider{name: "groq", fn: func(context.Context, string, string) (CompletionResult, error) {
		return CompletionResult{}, ErrLLMUpstream429
	}}
	gemini := stubProvider{name: "gemini", fn: func(context.Context, string, string) (CompletionResult, error) {
		return CompletionResult{
			RawText:  `{"answer":"<b>Paneer Tikka</b> is nut-free and Jain-available.","citations":["dish:paneer_tikka","dish:hallucinated"],"promotable":true}`,
			Provider: "gemini",
		}, nil
	}}
	r := NewRouter(groq, gemini)
	resp := r.Generate(context.Background(), "Is paneer tikka nut-free?", chunks)
	if resp.CacheTier != model.TierLLMLive || !resp.Degraded || resp.Provider != "gemini-fallback" {
		t.Fatalf("unexpected failover response: %+v", resp)
	}
	if strings.Contains(resp.Answer, "<b>") {
		t.Fatalf("expected HTML tags stripped by ValidateLLMOutput, got %q", resp.Answer)
	}
	if len(resp.Citations) != 1 || resp.Citations[0] != "dish:paneer_tikka" {
		t.Fatalf("expected hallucinated citation stripped, got %v", resp.Citations)
	}

	// Case 2: Both providers fail -> deterministic menu card fallback.
	geminiDown := stubProvider{name: "gemini", fn: func(context.Context, string, string) (CompletionResult, error) {
		return CompletionResult{}, ErrLLMTimeout
	}}
	r2 := NewRouter(groq, geminiDown)
	resp2 := r2.Generate(context.Background(), "Is paneer tikka nut-free?", chunks)
	if resp2.CacheTier != model.TierCircuitFallback || resp2.Promotable || !resp2.Degraded {
		t.Fatalf("expected CIRCUIT_FALLBACK non-promotable, got %+v", resp2)
	}
}

func TestValidateLLMOutput_ZeroValidCitationsDisablesPromotion(t *testing.T) {
	allowed := map[string]struct{}{"dish:paneer_tikka": {}}
	out, err := ValidateLLMOutput(`{"answer":"Verified answer","citations":["dish:fake"],"promotable":true}`, allowed)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if out.Promotable {
		t.Fatal("expected promotable=false when zero valid citations remain")
	}
}

func TestOpenAICompatProvider_CustomURLWithoutKey(t *testing.T) {
	var sawAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"answer\":\"Sunday 12-9:30\",\"citations\":[\"policy:hours\"],\"promotable\":true}"}}],"usage":{"prompt_tokens":50,"completion_tokens":20}}`))
	}))
	defer srv.Close()

	p := NewOpenAICompatProvider(srv.URL+"/v1/chat/completions", "", "Qwen/Qwen2.5-7B-Instruct")
	res, err := p.Complete(context.Background(), "sys", "user")
	if err != nil {
		t.Fatalf("expected custom URL without api key to succeed, got %v", err)
	}
	if sawAuth != "" {
		t.Fatalf("expected no Authorization header when key is empty, got %q", sawAuth)
	}
	if res.Provider != "openai-compat" || res.TokensPrompt != 50 {
		t.Fatalf("unexpected result: %+v", res)
	}
}
