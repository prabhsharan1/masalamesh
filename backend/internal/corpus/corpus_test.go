package corpus

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// The embedded copy must be byte-identical to the frontend source of truth,
// otherwise Mode A (Go gateway) and Mode B (browser) would answer from different menus.
func TestEmbeddedCorpusMatchesFrontend(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "frontend", "public", "data", "menu-corpus.json"))
	if err != nil {
		t.Skipf("frontend corpus not present (isolated build): %v", err)
	}
	if !bytes.Equal(src, embeddedCorpus) {
		t.Fatal("backend/internal/corpus/data/menu-corpus.json drifted from frontend/public/data/menu-corpus.json; run `make sync-corpus`")
	}
}

func TestLoadFallsBackToEmbeddedWhenNoRepoCopy(t *testing.T) {
	// Run from an empty dir so none of the repo-relative candidates resolve.
	orig, _ := os.Getwd()
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(orig) }()

	c, err := Load("")
	if err != nil {
		t.Fatalf("expected embedded fallback, got %v", err)
	}
	if len(c.Dishes) < 15 || len(c.SimulatorByID) != 4 {
		t.Fatalf("embedded corpus incomplete: dishes=%d sims=%d", len(c.Dishes), len(c.SimulatorByID))
	}
}

func TestLoadExplicitPathFailureIsFatal(t *testing.T) {
	if _, err := Load("/definitely/not/a/real/path.json"); err == nil {
		t.Fatal("a wrong CORPUS_PATH must error, not silently fall back")
	}
}
