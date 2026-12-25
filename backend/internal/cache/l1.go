package cache

import (
	"container/list"
	"math"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/prabhsharan1/masalamesh/backend/internal/admission"
	"github.com/prabhsharan1/masalamesh/backend/internal/model"
)

const (
	// SemanticCosineThreshold enforces strict similarity before symbolic checks.
	SemanticCosineThreshold = 0.96
	DefaultL1MaxEntries     = 1000
	DefaultL1MaxVectors     = 500
)

type lruItem struct {
	key   string
	entry model.FAQEntry
}

// L1Cache is an in-process bounded LRU cache + bounded 384-dim vector table
// (~768 KB for 500 FAQs). Every entry carries corpus_version to eliminate
// write-after-invalidate race conditions.
type L1Cache struct {
	mu            sync.RWMutex
	maxEntries    int
	maxVectors    int
	corpusVersion atomic.Int64

	order   *list.List
	entries map[string]*list.Element
	vectors map[string]model.FAQEntry
}

// NewL1Cache initializes a bounded L1 cache pinned to initialVersion.
func NewL1Cache(initialVersion int64, maxEntries, maxVectors int) *L1Cache {
	if initialVersion < 1 {
		initialVersion = 1
	}
	if maxEntries < 1 {
		maxEntries = DefaultL1MaxEntries
	}
	if maxVectors < 1 {
		maxVectors = DefaultL1MaxVectors
	}
	c := &L1Cache{
		maxEntries: maxEntries,
		maxVectors: maxVectors,
		order:      list.New(),
		entries:    make(map[string]*list.Element),
		vectors:    make(map[string]model.FAQEntry),
	}
	c.corpusVersion.Store(initialVersion)
	return c
}

// CorpusVersion returns the active cache corpus version.
func (c *L1Cache) CorpusVersion() int64 {
	return c.corpusVersion.Load()
}

// SetCorpusVersion atomically advances the active corpus version and purges stale entries.
func (c *L1Cache) SetCorpusVersion(ver int64) {
	if ver < 1 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if ver < c.corpusVersion.Load() {
		return
	}
	c.corpusVersion.Store(ver)
	for el := c.order.Front(); el != nil; {
		next := el.Next()
		item := el.Value.(*lruItem)
		if item.entry.CorpusVersion != ver {
			c.order.Remove(el)
			delete(c.entries, item.key)
		}
		el = next
	}
	for k, v := range c.vectors {
		if v.CorpusVersion != ver {
			delete(c.vectors, k)
		}
	}
}

// LookupExact performs an O(1) version-checked LRU lookup.
func (c *L1Cache) LookupExact(canonicalHash string) (*model.FAQEntry, bool) {
	curVer := c.corpusVersion.Load()
	c.mu.Lock()
	defer c.mu.Unlock()

	el, ok := c.entries[canonicalHash]
	if !ok {
		return nil, false
	}
	item := el.Value.(*lruItem)
	if item.entry.CorpusVersion != curVer {
		c.order.Remove(el)
		delete(c.entries, canonicalHash)
		return nil, false
	}
	c.order.MoveToFront(el)
	cp := cloneEntry(item.entry)
	return &cp, true
}

// LookupSemantic performs an in-memory cosine scan over hydrated promoted FAQs.
// A cache hit requires BOTH cosine >= 0.96 AND exact symbolic equality on
// dietary_facets AND dish_ids. If cosine >= 0.96 matched a candidate whose
// symbolic sets differed, blockedByGuard is true so callers can record metrics.
func (c *L1Cache) LookupSemantic(vec []float32, facets, dishIDs []string) (entry *model.FAQEntry, bestScore float64, hit bool, blockedByGuard bool) {
	if len(vec) == 0 {
		return nil, 0, false, false
	}
	curVer := c.corpusVersion.Load()
	c.mu.RLock()
	defer c.mu.RUnlock()

	var bestEntry model.FAQEntry
	hasCandidate := false
	bestMatchedScore := -1.0

	for _, candidate := range c.vectors {
		if candidate.CorpusVersion != curVer || len(candidate.Embedding) != len(vec) {
			continue
		}
		score := CosineSimilarity(vec, candidate.Embedding)
		if score > bestScore {
			bestScore = score
		}
		if score >= SemanticCosineThreshold {
			if admission.EqualStringSets(candidate.DietaryFacets, facets) && admission.EqualStringSets(candidate.DishIDs, dishIDs) {
				if !hasCandidate || score > bestMatchedScore {
					bestEntry = candidate
					bestMatchedScore = score
					hasCandidate = true
				}
			} else {
				blockedByGuard = true
			}
		}
	}

	if hasCandidate {
		cp := cloneEntry(bestEntry)
		return &cp, bestMatchedScore, true, blockedByGuard
	}
	return nil, bestScore, false, blockedByGuard
}

// Put inserts or refreshes an entry if its CorpusVersion matches the current version.
// Stale writes (entry.CorpusVersion < current) are dropped to prevent write-after-invalidate races.
func (c *L1Cache) Put(entry model.FAQEntry) bool {
	if entry.CanonicalHash == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry.CorpusVersion != c.corpusVersion.Load() {
		return false
	}
	normalized := cloneEntry(entry)
	sort.Strings(normalized.DietaryFacets)
	sort.Strings(normalized.DishIDs)

	if el, ok := c.entries[normalized.CanonicalHash]; ok {
		el.Value.(*lruItem).entry = normalized
		c.order.MoveToFront(el)
	} else {
		el := c.order.PushFront(&lruItem{key: normalized.CanonicalHash, entry: normalized})
		c.entries[normalized.CanonicalHash] = el
		for c.order.Len() > c.maxEntries {
			back := c.order.Back()
			if back == nil {
				break
			}
			c.order.Remove(back)
			delete(c.entries, back.Value.(*lruItem).key)
		}
	}

	if normalized.Promoted && len(normalized.Embedding) > 0 && normalized.ClusterID != "" {
		if _, exists := c.vectors[normalized.ClusterID]; !exists && len(c.vectors) >= c.maxVectors {
			// Evict one entry deterministically by dropping the first key found.
			for k := range c.vectors {
				delete(c.vectors, k)
				break
			}
		}
		c.vectors[normalized.ClusterID] = normalized
	}
	return true
}

// ReplaceAllPromoted atomically replaces the vector table and warms L1 exact entries
// during startup hydration and 60-second background reconciliation.
func (c *L1Cache) ReplaceAllPromoted(ver int64, entries []model.FAQEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	prev := c.corpusVersion.Load()
	if ver < prev {
		return
	}
	if ver > prev {
		for el := c.order.Front(); el != nil; {
			next := el.Next()
			item := el.Value.(*lruItem)
			if item.entry.CorpusVersion != ver {
				c.order.Remove(el)
				delete(c.entries, item.key)
			}
			el = next
		}
	}
	c.corpusVersion.Store(ver)
	newVectors := make(map[string]model.FAQEntry, len(entries))
	for _, raw := range entries {
		if raw.CorpusVersion != ver {
			continue
		}
		e := cloneEntry(raw)
		sort.Strings(e.DietaryFacets)
		sort.Strings(e.DishIDs)
		e.Promoted = true

		if el, ok := c.entries[e.CanonicalHash]; ok {
			el.Value.(*lruItem).entry = e
			c.order.MoveToFront(el)
		} else if c.order.Len() < c.maxEntries {
			el := c.order.PushFront(&lruItem{key: e.CanonicalHash, entry: e})
			c.entries[e.CanonicalHash] = el
		}
		if len(e.Embedding) > 0 && e.ClusterID != "" && len(newVectors) < c.maxVectors {
			newVectors[e.ClusterID] = e
		}
	}
	c.vectors = newVectors
}

// VectorCount returns the number of hydrated promoted FAQ vectors in RAM.
func (c *L1Cache) VectorCount() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.vectors)
}

// EntryCount returns the number of exact LRU entries in RAM.
func (c *L1Cache) EntryCount() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.entries)
}

// CosineSimilarity computes cosine similarity between two equal-length float32 vectors.
func CosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, normA, normB float64
	for i := range a {
		fa := float64(a[i])
		fb := float64(b[i])
		dot += fa * fb
		normA += fa * fa
		normB += fb * fb
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}

func cloneEntry(in model.FAQEntry) model.FAQEntry {
	out := in
	if in.DietaryFacets != nil {
		out.DietaryFacets = append([]string(nil), in.DietaryFacets...)
	}
	if in.DishIDs != nil {
		out.DishIDs = append([]string(nil), in.DishIDs...)
	}
	if in.SourceChunkIDs != nil {
		out.SourceChunkIDs = append([]string(nil), in.SourceChunkIDs...)
	}
	if in.Embedding != nil {
		out.Embedding = append([]float32(nil), in.Embedding...)
	}
	return out
}
