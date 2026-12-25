package cache

import (
	"fmt"
	"math"
	"testing"

	"github.com/prabhsharan1/masalamesh/backend/internal/model"
)

func normalizedBenchVec(dim, seed int) []float32 {
	v := make([]float32, dim)
	var sumSq float64
	for i := 0; i < dim; i++ {
		val := float32(math.Sin(float64(seed*31 + i)))
		v[i] = val
		sumSq += float64(val) * float64(val)
	}
	inv := float32(1.0 / math.Sqrt(sumSq))
	for i := range v {
		v[i] *= inv
	}
	return v
}

func BenchmarkL1ExactHit(b *testing.B) {
	l1 := NewL1Cache(1, 1000, 500)
	l1.Put(model.FAQEntry{
		ClusterID:     "cl_bench",
		CanonicalHash: "hash_bench",
		Answer:        "Sunday 12:00 PM - 9:30 PM",
		CorpusVersion: 1,
		Promoted:      true,
	})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := l1.LookupExact("hash_bench"); !ok {
			b.Fatal("expected exact hit")
		}
	}
}

func BenchmarkL1SemanticScan500Vectors(b *testing.B) {
	l1 := NewL1Cache(1, 1000, 500)
	var target []float32
	for i := 0; i < 500; i++ {
		vec := normalizedBenchVec(384, i+1)
		if i == 250 {
			target = vec
		}
		l1.Put(model.FAQEntry{
			ClusterID:      fmt.Sprintf("cl_%d", i),
			CanonicalHash:  fmt.Sprintf("hash_%d", i),
			Answer:         "Verified dish answer.",
			DietaryFacets:  []string{"diet:jain"},
			DishIDs:        []string{"paneer_tikka"},
			SourceChunkIDs: []string{"dish:paneer_tikka"},
			CorpusVersion:  1,
			Embedding:      vec,
			Promoted:       true,
		})
	}
	facets := []string{"diet:jain"}
	dishes := []string{"paneer_tikka"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, ok, _ := l1.LookupSemantic(target, facets, dishes); !ok {
			b.Fatal("expected semantic hit")
		}
	}
}
