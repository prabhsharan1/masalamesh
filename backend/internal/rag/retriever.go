package rag

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"sync"

	"github.com/prabhsharan1/masalamesh/backend/internal/cache"
	"github.com/prabhsharan1/masalamesh/backend/internal/corpus"
)

const (
	// RawCosineFloor gates 0-token off-topic refusal. NEVER compare RRF score to 0.35
	// (with k=60, max RRF is 0.0328 which would refuse 100% of queries).
	RawCosineFloor = 0.35
	RRFConstantK   = 60.0
	DefaultTopK    = 4
)

// ErrOffTopicRefusal indicates a query failed the raw-cosine floor AND had zero BM25 matches.
var ErrOffTopicRefusal = errors.New("ErrOffTopicRefusal")

// ScoredChunk pairs a chunk with its retrieval score.
type ScoredChunk struct {
	Chunk  corpus.Chunk
	BM25   float64
	Cosine float64
	RRF    float64
}

// Result contains ranked snippets and telemetry from Hybrid RAG retrieval.
type Result struct {
	Chunks    []corpus.Chunk
	MaxCosine float64
	BM25Hits  int
	Degraded  bool
}

// ChunkStore supplies BM25 keyword search and full chunk lists for exact cosine scan.
type ChunkStore interface {
	SearchBM25(ctx context.Context, query string, limit int) ([]ScoredChunk, error)
	ListAllChunks(ctx context.Context) ([]corpus.Chunk, error)
}

// MemoryChunkStore is an in-process BM25 + exact cosine store built from menu-corpus.json.
// Also acts as graceful fallback if Postgres/Neon is cold or unreachable.
type MemoryChunkStore struct {
	mu      sync.RWMutex
	chunks  []corpus.Chunk
	df      map[string]int
	avgLen  float64
	docLens []int
	tfMaps  []map[string]int
}

// NewMemoryChunkStore builds and pre-embeds all restaurant corpus chunks.
func NewMemoryChunkStore(ctx context.Context, c *corpus.Corpus, embedder Embedder) *MemoryChunkStore {
	chunks := c.Chunks()
	df := make(map[string]int)
	docLens := make([]int, len(chunks))
	tfMaps := make([]map[string]int, len(chunks))
	totalLen := 0

	for i := range chunks {
		tokens := tokenize(chunks[i].Title + " " + chunks[i].Content)
		docLens[i] = len(tokens)
		totalLen += len(tokens)
		tf := make(map[string]int, len(tokens))
		seen := make(map[string]struct{}, len(tokens))
		for _, tok := range tokens {
			tf[tok]++
			if _, ok := seen[tok]; !ok {
				seen[tok] = struct{}{}
				df[tok]++
			}
		}
		tfMaps[i] = tf
		if embedder != nil {
			if vec, err := embedder.Embed(ctx, chunks[i].Title+" "+chunks[i].Content); err == nil {
				chunks[i].Embedding = vec
			}
		}
	}

	avgLen := 1.0
	if len(chunks) > 0 && totalLen > 0 {
		avgLen = float64(totalLen) / float64(len(chunks))
	}

	return &MemoryChunkStore{
		chunks:  chunks,
		df:      df,
		avgLen:  avgLen,
		docLens: docLens,
		tfMaps:  tfMaps,
	}
}

func (m *MemoryChunkStore) ListAllChunks(_ context.Context) ([]corpus.Chunk, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]corpus.Chunk, len(m.chunks))
	copy(out, m.chunks)
	return out, nil
}

func (m *MemoryChunkStore) SearchBM25(_ context.Context, query string, limit int) ([]ScoredChunk, error) {
	qTokens := tokenize(query)
	if len(qTokens) == 0 {
		return nil, nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	nDocs := float64(len(m.chunks))
	const k1 = 1.5
	const b = 0.75

	scored := make([]ScoredChunk, 0)
	for i, ch := range m.chunks {
		score := 0.0
		dl := float64(m.docLens[i])
		tfMap := m.tfMaps[i]
		for _, qt := range qTokens {
			tf := float64(tfMap[qt])
			if tf == 0 {
				continue
			}
			docFreq := float64(m.df[qt])
			idf := math.Log(1.0 + (nDocs-docFreq+0.5)/(docFreq+0.5))
			denom := tf + k1*(1.0-b+b*(dl/m.avgLen))
			score += idf * (tf * (k1 + 1.0)) / denom
		}
		if score > 0 {
			scored = append(scored, ScoredChunk{Chunk: ch, BM25: score})
		}
	}

	sort.Slice(scored, func(i, j int) bool {
		return scored[i].BM25 > scored[j].BM25
	})
	if limit > 0 && len(scored) > limit {
		scored = scored[:limit]
	}
	return scored, nil
}

// Retriever executes Hybrid BM25 + raw-cosine retrieval, gates off-topic queries
// strictly on (max_cosine < 0.35 && len(bm25Hits) == 0), and ranks passing chunks
// with Reciprocal Rank Fusion (k=60).
type Retriever struct {
	primary  ChunkStore
	fallback ChunkStore
	embedder Embedder
	topK     int
}

// NewRetriever constructs a Retriever.
func NewRetriever(primary, fallback ChunkStore, embedder Embedder, topK int) *Retriever {
	if topK < 1 {
		topK = DefaultTopK
	}
	return &Retriever{
		primary:  primary,
		fallback: fallback,
		embedder: embedder,
		topK:     topK,
	}
}

// Retrieve executes the off-topic guardrail and RRF fusion.
func (r *Retriever) Retrieve(ctx context.Context, query string, precomputedVec []float32) (Result, error) {
	store := r.primary
	degraded := false

	bm25Hits, err := store.SearchBM25(ctx, query, 12)
	if err != nil && r.fallback != nil && r.fallback != store {
		degraded = true
		store = r.fallback
		bm25Hits, err = store.SearchBM25(ctx, query, 12)
	}
	if err != nil {
		return Result{}, fmt.Errorf("rag bm25: %w", err)
	}

	vec := precomputedVec
	if len(vec) == 0 && r.embedder != nil {
		var embErr error
		vec, embErr = r.embedder.Embed(ctx, query)
		if embErr != nil {
			// Graceful degradation: proceed with BM25-only when embedding API times out.
			degraded = true
		}
	}

	allChunks, err := store.ListAllChunks(ctx)
	if err != nil && r.fallback != nil && r.fallback != store {
		degraded = true
		allChunks, err = r.fallback.ListAllChunks(ctx)
	}
	if err != nil {
		return Result{}, fmt.Errorf("rag list chunks: %w", err)
	}

	vecHits := make([]ScoredChunk, 0)
	maxCosine := 0.0
	if len(vec) > 0 {
		for _, ch := range allChunks {
			if len(ch.Embedding) != len(vec) {
				continue
			}
			cos := cache.CosineSimilarity(vec, ch.Embedding)
			if cos > maxCosine {
				maxCosine = cos
			}
			if cos >= RawCosineFloor {
				vecHits = append(vecHits, ScoredChunk{Chunk: ch, Cosine: cos})
			}
		}
		sort.Slice(vecHits, func(i, j int) bool {
			return vecHits[i].Cosine > vecHits[j].Cosine
		})
	}

	// P0 INVARIANT: Gate 0-token off-topic refusal on raw cosine (<0.35) AND zero BM25 matches.
	// NEVER gate on RRF score.
	if maxCosine < RawCosineFloor && len(bm25Hits) == 0 {
		return Result{
			MaxCosine: maxCosine,
			BM25Hits:  0,
			Degraded:  degraded,
		}, ErrOffTopicRefusal
	}

	// Fuse passing chunks using Reciprocal Rank Fusion (k=60) strictly for ordering.
	fused := make(map[string]*ScoredChunk)
	for rank, h := range bm25Hits {
		sc, ok := fused[h.Chunk.ID]
		if !ok {
			cp := h
			sc = &cp
			fused[h.Chunk.ID] = sc
		}
		sc.BM25 = h.BM25
		sc.RRF += 1.0 / (RRFConstantK + float64(rank+1))
	}
	for rank, h := range vecHits {
		sc, ok := fused[h.Chunk.ID]
		if !ok {
			cp := h
			sc = &cp
			fused[h.Chunk.ID] = sc
		}
		sc.Cosine = h.Cosine
		sc.RRF += 1.0 / (RRFConstantK + float64(rank+1))
	}

	ranked := make([]ScoredChunk, 0, len(fused))
	for _, sc := range fused {
		ranked = append(ranked, *sc)
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].RRF != ranked[j].RRF {
			return ranked[i].RRF > ranked[j].RRF
		}
		return ranked[i].Chunk.ID < ranked[j].Chunk.ID
	})

	limit := r.topK
	if len(ranked) < limit {
		limit = len(ranked)
	}
	out := make([]corpus.Chunk, limit)
	for i := 0; i < limit; i++ {
		out[i] = ranked[i].Chunk
	}

	return Result{
		Chunks:    out,
		MaxCosine: maxCosine,
		BM25Hits:  len(bm25Hits),
		Degraded:  degraded,
	}, nil
}

// CompactContext formats retrieved chunks into a compact JSON snippet (<400 tokens target).
func CompactContext(chunks []corpus.Chunk) string {
	type snippet struct {
		ID      string `json:"id"`
		Title   string `json:"title"`
		Content string `json:"content"`
	}
	snips := make([]snippet, 0, len(chunks))
	for _, ch := range chunks {
		content := ch.Content
		if len(content) > 280 {
			content = content[:277] + "..."
		}
		snips = append(snips, snippet{ID: ch.ID, Title: ch.Title, Content: content})
	}
	raw, err := json.Marshal(snips)
	if err != nil {
		return "[]"
	}
	return string(raw)
}
