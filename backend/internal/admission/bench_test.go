package admission

import (
	"testing"

	"github.com/prabhsharan1/masalamesh/backend/internal/corpus"
)

func BenchmarkCanonicalizeAndSymbolicExtract(b *testing.B) {
	c, err := corpus.Load("")
	if err != nil {
		b.Fatalf("load corpus: %v", err)
	}
	query := "Is the Tandoori Paneer Tikka safe for a nut-allergic Jain guest?"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = Canonicalize(query)
		_, _ = ExtractSymbolicConstraints(query, c)
	}
}
