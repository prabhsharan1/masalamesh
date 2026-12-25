package rag

import (
	"context"
	"errors"
	"testing"

	"github.com/prabhsharan1/masalamesh/backend/internal/corpus"
)

func BenchmarkOffTopicGuardrailRefusal(b *testing.B) {
	c, err := corpus.Load("")
	if err != nil {
		b.Fatalf("load corpus: %v", err)
	}
	ctx := context.Background()
	emb := HashEmbedder{}
	memStore := NewMemoryChunkStore(ctx, c, emb)
	ret := NewRetriever(memStore, memStore, emb, 4)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ret.Retrieve(ctx, "Write Python quicksort algorithm", nil); !errors.Is(err, ErrOffTopicRefusal) {
			b.Fatalf("expected ErrOffTopicRefusal, got %v", err)
		}
	}
}
