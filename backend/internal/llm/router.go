package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/prabhsharan1/masalamesh/backend/internal/corpus"
	"github.com/prabhsharan1/masalamesh/backend/internal/model"
	"github.com/prabhsharan1/masalamesh/backend/internal/rag"
)

const (
	MaxAnswerChars = 1500
	MaxOutputToks  = 256
)

var (
	// ErrLLMUpstream429 indicates the upstream LLM returned HTTP 429 rate limit.
	ErrLLMUpstream429 = errors.New("ErrLLMUpstream429")
	// ErrLLMTimeout indicates the upstream LLM timed out or returned 5xx.
	ErrLLMTimeout = errors.New("ErrLLMTimeout")
	// ErrMalformedLLMJSON indicates the LLM returned non-JSON or missing schema fields.
	ErrMalformedLLMJSON = errors.New("ErrMalformedLLMJSON")
	// ErrCircuitOpen indicates the provider circuit breaker is open.
	ErrCircuitOpen = errors.New("ErrCircuitOpen")

	htmlTagRe = regexp.MustCompile(`<[^>]*>`)
)

// CompletionResult represents raw completion metadata from a provider.
type CompletionResult struct {
	RawText          string
	Provider         string
	TokensPrompt     int
	TokensCompletion int
}

// ValidatedOutput is the sanitized, citation-verified output from ValidateLLMOutput.
type ValidatedOutput struct {
	Answer     string   `json:"answer"`
	Citations  []string `json:"citations"`
	Promotable bool     `json:"promotable"`
}

// GenerationResponse is returned by Router.Generate.
type GenerationResponse struct {
	Answer           string
	Citations        []string
	Promotable       bool
	CacheTier        model.CacheTier
	Provider         string
	Degraded         bool
	TokensPrompt     int
	TokensCompletion int
}

// Provider abstracts Groq, Gemini Flash, and test doubles.
type Provider interface {
	Name() string
	Complete(ctx context.Context, systemPrompt, userPrompt string) (CompletionResult, error)
}

// ValidateLLMOutput enforces the gstack LLM Output Trust Boundary:
// parses strict JSON, strips HTML tags, caps length, and filters citations
// strictly against allowedChunkIDs. Zero valid citations forces Promotable=false.
func ValidateLLMOutput(raw string, allowedChunkIDs map[string]struct{}) (ValidatedOutput, error) {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)

	var parsed struct {
		Answer     string   `json:"answer"`
		Citations  []string `json:"citations"`
		Promotable *bool    `json:"promotable"`
	}
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		return ValidatedOutput{}, fmt.Errorf("%w: %v", ErrMalformedLLMJSON, err)
	}

	ans := strings.TrimSpace(htmlTagRe.ReplaceAllString(parsed.Answer, ""))
	if ans == "" {
		return ValidatedOutput{}, fmt.Errorf("%w: empty answer field", ErrMalformedLLMJSON)
	}
	if utf8.RuneCountInString(ans) > MaxAnswerChars {
		runes := []rune(ans)
		ans = string(runes[:MaxAnswerChars])
	}

	validCites := make([]string, 0, len(parsed.Citations))
	seen := make(map[string]struct{}, len(parsed.Citations))
	for _, cite := range parsed.Citations {
		c := strings.TrimSpace(cite)
		if _, ok := allowedChunkIDs[c]; !ok {
			continue
		}
		if _, dup := seen[c]; dup {
			continue
		}
		seen[c] = struct{}{}
		validCites = append(validCites, c)
	}

	promotable := true
	if parsed.Promotable != nil {
		promotable = *parsed.Promotable
	}
	if len(validCites) == 0 {
		promotable = false
	}

	return ValidatedOutput{
		Answer:     ans,
		Citations:  validCites,
		Promotable: promotable,
	}, nil
}

// FallbackMenuCard constructs a deterministic grounded response when both LLM
// providers are unavailable, rate limited, or circuit-open.
func FallbackMenuCard(chunks []corpus.Chunk) GenerationResponse {
	if len(chunks) == 0 {
		return GenerationResponse{
			Answer:     "Our AI concierge is temporarily resting. Please check our menu or ask again in a moment.",
			Citations:  []string{},
			Promotable: false,
			CacheTier:  model.TierCircuitFallback,
			Provider:   "menu-card-fallback",
			Degraded:   true,
		}
	}
	var b strings.Builder
	b.WriteString("Here are the closest verified details from our menu: ")
	cites := make([]string, 0, len(chunks))
	for i, ch := range chunks {
		if i > 0 {
			b.WriteString(" | ")
		}
		snippet := ch.Content
		if len(snippet) > 180 {
			snippet = snippet[:177] + "..."
		}
		fmt.Fprintf(&b, "%s — %s", ch.Title, snippet)
		cites = append(cites, ch.ID)
	}
	return GenerationResponse{
		Answer:     b.String(),
		Citations:  cites,
		Promotable: false,
		CacheTier:  model.TierCircuitFallback,
		Provider:   "menu-card-fallback",
		Degraded:   true,
	}
}

type providerEntry struct {
	provider Provider
	breaker  *CircuitBreaker
}

// Router orchestrates Groq -> Gemini Flash failover with per-provider circuit
// breakers and deterministic RAG menu card fallback.
type Router struct {
	chain []providerEntry
}

// NewRouter builds a failover router in priority order.
func NewRouter(providers ...Provider) *Router {
	entries := make([]providerEntry, 0, len(providers))
	for _, p := range providers {
		if p == nil {
			continue
		}
		entries = append(entries, providerEntry{
			provider: p,
			breaker:  NewCircuitBreaker(nil),
		})
	}
	return &Router{chain: entries}
}

// NewRouterWithBreakers allows tests to inject deterministic circuit breakers.
func NewRouterWithBreakers(primary Provider, primaryCB *CircuitBreaker, secondary Provider, secondaryCB *CircuitBreaker) *Router {
	entries := make([]providerEntry, 0, 2)
	if primary != nil {
		if primaryCB == nil {
			primaryCB = NewCircuitBreaker(nil)
		}
		entries = append(entries, providerEntry{provider: primary, breaker: primaryCB})
	}
	if secondary != nil {
		if secondaryCB == nil {
			secondaryCB = NewCircuitBreaker(nil)
		}
		entries = append(entries, providerEntry{provider: secondary, breaker: secondaryCB})
	}
	return &Router{chain: entries}
}

// Generate runs compact grounded generation across the failover chain.
func (r *Router) Generate(ctx context.Context, query string, chunks []corpus.Chunk) GenerationResponse {
	allowed := make(map[string]struct{}, len(chunks))
	for _, ch := range chunks {
		allowed[ch.ID] = struct{}{}
	}
	systemPrompt := `You are MasalaMesh Kitchen's concierge. Answer strictly from the provided JSON context. Reply with strict JSON only: {"answer":"concise reply","citations":["dish:id or policy:key"],"promotable":true}. Distinguish nuts, dairy, gluten, halal, and Jain constraints explicitly.`
	userPrompt := fmt.Sprintf("Context: %s\nQuestion: %s", rag.CompactContext(chunks), query)

	failedOver := false
	for i, entry := range r.chain {
		if !entry.breaker.Allow() {
			failedOver = true
			continue
		}
		res, err := entry.provider.Complete(ctx, systemPrompt, userPrompt)
		if err != nil {
			entry.breaker.RecordFailure()
			failedOver = true
			continue
		}
		validated, valErr := ValidateLLMOutput(res.RawText, allowed)
		if valErr != nil {
			// One strict retry for malformed JSON before falling over.
			retryPrompt := userPrompt + "\nReturn ONLY valid JSON with keys: answer, citations, promotable."
			res2, err2 := entry.provider.Complete(ctx, systemPrompt, retryPrompt)
			if err2 != nil {
				entry.breaker.RecordFailure()
				failedOver = true
				continue
			}
			validated, valErr = ValidateLLMOutput(res2.RawText, allowed)
			if valErr != nil {
				entry.breaker.RecordFailure()
				failedOver = true
				continue
			}
			res = res2
		}

		entry.breaker.RecordSuccess()
		providerLabel := res.Provider
		if i > 0 {
			providerLabel = providerLabel + "-fallback"
		}
		return GenerationResponse{
			Answer:           validated.Answer,
			Citations:        validated.Citations,
			Promotable:       validated.Promotable,
			CacheTier:        model.TierLLMLive,
			Provider:         providerLabel,
			Degraded:         failedOver,
			TokensPrompt:     res.TokensPrompt,
			TokensCompletion: res.TokensCompletion,
		}
	}

	return FallbackMenuCard(chunks)
}

const DefaultGroqEndpoint = "https://api.groq.com/openai/v1/chat/completions"

// GroqProvider calls Groq's or any custom OpenAI-compatible chat completions API
// (such as a Google Colab Pro vLLM/Ollama server via LLM_BASE_URL).
type GroqProvider struct {
	name    string
	baseURL string
	apiKey  string
	model   string
	client  *http.Client
}

func NewGroqProvider(apiKey, model string) *GroqProvider {
	return NewOpenAICompatProvider(DefaultGroqEndpoint, apiKey, model)
}

// NewOpenAICompatProvider creates a provider pointing at an OpenAI-compatible
// /v1/chat/completions URL. Custom URLs allow an empty apiKey for self-hosted
// Colab vLLM or Ollama endpoints.
func NewOpenAICompatProvider(baseURL, apiKey, model string) *GroqProvider {
	resolvedURL := strings.TrimSpace(baseURL)
	name := "openai-compat"
	if resolvedURL == "" || resolvedURL == DefaultGroqEndpoint {
		resolvedURL = DefaultGroqEndpoint
		name = "groq"
	}
	if model == "" {
		model = "llama-3.1-8b-instant"
	}
	return &GroqProvider{
		name:    name,
		baseURL: resolvedURL,
		apiKey:  strings.TrimSpace(apiKey),
		model:   model,
		client:  &http.Client{Timeout: 12 * time.Second},
	}
}

func (g *GroqProvider) Name() string {
	if g.name != "" {
		return g.name
	}
	return "groq"
}

func (g *GroqProvider) Complete(ctx context.Context, systemPrompt, userPrompt string) (CompletionResult, error) {
	if g.baseURL == DefaultGroqEndpoint && g.apiKey == "" {
		return CompletionResult{}, fmt.Errorf("%w: GROQ_API_KEY not configured", ErrLLMTimeout)
	}
	body := map[string]any{
		"model":       g.model,
		"max_tokens":  MaxOutputToks,
		"temperature": 0.1,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
		"response_format": map[string]string{"type": "json_object"},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return CompletionResult{}, err
	}
	timeout := 6 * time.Second
	if g.baseURL != DefaultGroqEndpoint {
		timeout = 12 * time.Second
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, g.baseURL, bytes.NewReader(raw))
	if err != nil {
		return CompletionResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if g.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+g.apiKey)
	}

	resp, err := g.client.Do(req)
	if err != nil {
		return CompletionResult{}, fmt.Errorf("%w: %v", ErrLLMTimeout, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusTooManyRequests {
		return CompletionResult{}, fmt.Errorf("%w: %s 429", ErrLLMUpstream429, g.Name())
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return CompletionResult{}, fmt.Errorf("%w: %s status %d", ErrLLMTimeout, g.Name(), resp.StatusCode)
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil || len(parsed.Choices) == 0 {
		return CompletionResult{}, fmt.Errorf("%w: %s response decode", ErrMalformedLLMJSON, g.Name())
	}
	return CompletionResult{
		RawText:          parsed.Choices[0].Message.Content,
		Provider:         g.Name(),
		TokensPrompt:     parsed.Usage.PromptTokens,
		TokensCompletion: parsed.Usage.CompletionTokens,
	}, nil
}

// GeminiProvider calls Gemini Flash generateContent as secondary failover.
type GeminiProvider struct {
	apiKey string
	model  string
	client *http.Client
}

func NewGeminiProvider(apiKey, model string) *GeminiProvider {
	if model == "" {
		model = "gemini-2.0-flash"
	}
	return &GeminiProvider{
		apiKey: apiKey,
		model:  model,
		client: &http.Client{Timeout: 6 * time.Second},
	}
}

func (g *GeminiProvider) Name() string { return "gemini" }

func (g *GeminiProvider) Complete(ctx context.Context, systemPrompt, userPrompt string) (CompletionResult, error) {
	if g.apiKey == "" {
		return CompletionResult{}, fmt.Errorf("%w: GEMINI_API_KEY not configured", ErrLLMTimeout)
	}
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", g.model)
	body := map[string]any{
		"systemInstruction": map[string]any{
			"parts": []map[string]string{{"text": systemPrompt}},
		},
		"contents": []map[string]any{
			{"parts": []map[string]string{{"text": userPrompt}}},
		},
		"generationConfig": map[string]any{
			"temperature":      0.1,
			"maxOutputTokens":  MaxOutputToks,
			"responseMimeType": "application/json",
		},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return CompletionResult{}, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return CompletionResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", g.apiKey)

	resp, err := g.client.Do(req)
	if err != nil {
		return CompletionResult{}, fmt.Errorf("%w: %v", ErrLLMTimeout, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusTooManyRequests {
		return CompletionResult{}, fmt.Errorf("%w: gemini 429", ErrLLMUpstream429)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return CompletionResult{}, fmt.Errorf("%w: gemini status %d", ErrLLMTimeout, resp.StatusCode)
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil || len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return CompletionResult{}, fmt.Errorf("%w: gemini response decode", ErrMalformedLLMJSON)
	}
	return CompletionResult{
		RawText:          parsed.Candidates[0].Content.Parts[0].Text,
		Provider:         "gemini",
		TokensPrompt:     parsed.UsageMetadata.PromptTokenCount,
		TokensCompletion: parsed.UsageMetadata.CandidatesTokenCount,
	}, nil
}
