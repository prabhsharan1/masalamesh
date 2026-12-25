package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode"
)

const EmbeddingDim = 384

// ErrEmbeddingTimeout indicates the upstream embedding API timed out or failed.
var ErrEmbeddingTimeout = errors.New("ErrEmbeddingTimeout")

// Embedder converts text into a 384-dim L2-normalized embedding vector.
type Embedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
}

// GeminiEmbedder calls Google Gemini's embedding endpoint over HTTP with
// outputDimensionality=384 (0 MB local ONNX RAM footprint on Render 512 MB).
type GeminiEmbedder struct {
	apiKey string
	model  string
	client *http.Client
}

// NewGeminiEmbedder constructs a Gemini HTTP embedder with a strict 1.5s timeout.
func NewGeminiEmbedder(apiKey, model string) *GeminiEmbedder {
	if model == "" {
		model = "text-embedding-004"
	}
	return &GeminiEmbedder{
		apiKey: apiKey,
		model:  model,
		client: &http.Client{Timeout: 1500 * time.Millisecond},
	}
}

func (g *GeminiEmbedder) Embed(ctx context.Context, text string) ([]float32, error) {
	if g.apiKey == "" {
		return nil, fmt.Errorf("%w: gemini api key missing", ErrEmbeddingTimeout)
	}
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:embedContent", g.model)
	body := map[string]any{
		"model": "models/" + g.model,
		"content": map[string]any{
			"parts": []map[string]string{{"text": text}},
		},
		"outputDimensionality": EmbeddingDim,
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", g.apiKey)

	resp, err := g.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEmbeddingTimeout, err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: read body: %v", ErrEmbeddingTimeout, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%w: status %d", ErrEmbeddingTimeout, resp.StatusCode)
	}
	var parsed struct {
		Embedding struct {
			Values []float32 `json:"values"`
		} `json:"embedding"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, fmt.Errorf("%w: decode: %v", ErrEmbeddingTimeout, err)
	}
	if len(parsed.Embedding.Values) != EmbeddingDim {
		return nil, fmt.Errorf("%w: expected %d dims, got %d", ErrEmbeddingTimeout, EmbeddingDim, len(parsed.Embedding.Values))
	}
	return normalizeVec(parsed.Embedding.Values), nil
}

// OpenAICompatEmbedder calls any OpenAI-compatible /v1/embeddings endpoint
// (e.g. a Google Colab Pro GPU server running BAAI/bge-small-en-v1.5 at 384 dims).
type OpenAICompatEmbedder struct {
	baseURL string
	apiKey  string
	model   string
	client  *http.Client
}

// NewOpenAICompatEmbedder constructs an OpenAI-compatible HTTP embedder with a 1.5s timeout.
func NewOpenAICompatEmbedder(baseURL, apiKey, model string) *OpenAICompatEmbedder {
	if model == "" {
		model = "BAAI/bge-small-en-v1.5"
	}
	return &OpenAICompatEmbedder{
		baseURL: strings.TrimSpace(baseURL),
		apiKey:  strings.TrimSpace(apiKey),
		model:   model,
		client:  &http.Client{Timeout: 1500 * time.Millisecond},
	}
}

func (o *OpenAICompatEmbedder) Embed(ctx context.Context, text string) ([]float32, error) {
	if o.baseURL == "" {
		return nil, fmt.Errorf("%w: embed base url missing", ErrEmbeddingTimeout)
	}
	raw, err := json.Marshal(map[string]any{
		"model": o.model,
		"input": text,
	})
	if err != nil {
		return nil, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, o.baseURL, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if o.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+o.apiKey)
	}

	resp, err := o.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEmbeddingTimeout, err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: read body: %v", ErrEmbeddingTimeout, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%w: status %d", ErrEmbeddingTimeout, resp.StatusCode)
	}
	var parsed struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil || len(parsed.Data) == 0 {
		return nil, fmt.Errorf("%w: decode openai-compat embedding", ErrEmbeddingTimeout)
	}
	if len(parsed.Data[0].Embedding) != EmbeddingDim {
		return nil, fmt.Errorf("%w: expected %d dims, got %d", ErrEmbeddingTimeout, EmbeddingDim, len(parsed.Data[0].Embedding))
	}
	return normalizeVec(parsed.Data[0].Embedding), nil
}

// HashEmbedder produces deterministic 384-dim L2-normalized feature-hashed
// embeddings (unigrams + character 3-grams) for offline tests and local dev.
type HashEmbedder struct{}

func (h HashEmbedder) Embed(_ context.Context, text string) ([]float32, error) {
	vec := make([]float32, EmbeddingDim)
	tokens := tokenize(text)
	if len(tokens) == 0 {
		return vec, nil
	}
	for _, tok := range tokens {
		addFeature(vec, "w:"+tok, 2.0)
		// Singularize simple trailing plural 's' for better matching.
		if len(tok) > 3 && strings.HasSuffix(tok, "s") {
			addFeature(vec, "w:"+strings.TrimSuffix(tok, "s"), 1.0)
		}
		if len(tok) >= 4 {
			for i := 0; i <= len(tok)-3; i++ {
				addFeature(vec, "c:"+tok[i:i+3], 0.35)
			}
		}
	}
	for i := 0; i+1 < len(tokens); i++ {
		addFeature(vec, "b:"+tokens[i]+"_"+tokens[i+1], 1.2)
	}
	return normalizeVec(vec), nil
}

func addFeature(vec []float32, feat string, weight float64) {
	h := fnv.New64a()
	_, _ = h.Write([]byte(feat))
	sum := h.Sum64()
	idx := int(sum % EmbeddingDim)
	sign := float32(1.0)
	if (sum>>63)&1 == 1 {
		sign = -1.0
	}
	vec[idx] += sign * float32(weight)
}

func normalizeVec(v []float32) []float32 {
	out := make([]float32, len(v))
	var sumSq float64
	for _, x := range v {
		sumSq += float64(x) * float64(x)
	}
	if sumSq == 0 {
		return out
	}
	inv := float32(1.0 / math.Sqrt(sumSq))
	for i, x := range v {
		out[i] = x * inv
	}
	return out
}

func tokenize(s string) []string {
	lower := strings.ToLower(s)
	var b strings.Builder
	b.Grow(len(lower))
	for _, r := range lower {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	raw := strings.Fields(b.String())
	stop := map[string]struct{}{
		"a": {}, "an": {}, "the": {}, "is": {}, "are": {}, "was": {}, "were": {},
		"do": {}, "does": {}, "did": {}, "for": {}, "of": {}, "to": {}, "in": {},
		"on": {}, "at": {}, "and": {}, "or": {}, "your": {}, "you": {}, "me": {},
		"can": {}, "what": {}, "which": {}, "with": {}, "it": {}, "be": {}, "my": {},
		"this": {}, "that": {}, "have": {}, "has": {},
	}
	out := make([]string, 0, len(raw))
	for _, t := range raw {
		if _, skip := stop[t]; skip || len(t) <= 1 {
			continue
		}
		out = append(out, t)
	}
	return out
}
