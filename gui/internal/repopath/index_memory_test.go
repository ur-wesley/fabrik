package repopath

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFileIndexBoundsCachedRepos(t *testing.T) {
	idx := NewFileIndex(time.Minute)
	base := t.TempDir()
	for i := 0; i < maxCachedRepos+5; i++ {
		repo := filepath.Join(base, fmt.Sprintf("repo-%02d", i))
		if err := os.MkdirAll(repo, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, "a.go"), []byte("package a\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := idx.Files(repo); err != nil {
			t.Fatalf("Files(%s): %v", repo, err)
		}
	}

	idx.mu.Lock()
	got := len(idx.entries)
	idx.mu.Unlock()
	if got > maxCachedRepos {
		t.Fatalf("cached repos = %d, want <= %d", got, maxCachedRepos)
	}
}
