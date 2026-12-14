package repopath

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// benchmarkRepoFiles builds `count` mixed-case rel paths so the legacy scan pays
// one strings.ToLower allocation per path per ref, exactly the cost FindUnique
// now avoids.
func benchmarkRepoFiles(count int) []string {
	paths := make([]string, 0, count)
	for i := range count {
		paths = append(paths, fmt.Sprintf("Pkg%03d/Sub%02d/File%05d.go", i%97, i%13, i))
	}
	return paths
}

// benchmarkIndex seeds a FileIndex with a prepared entry (skipping the walk).
func benchmarkIndex(b *testing.B, paths []string) (*FileIndex, string) {
	b.Helper()
	repo, err := filepath.Abs(filepath.Join("bench", "repo"))
	if err != nil {
		b.Fatalf("abs: %v", err)
	}
	idx := NewFileIndex(time.Hour)
	idx.entries[repo] = newIndexEntry(time.Now(), paths)
	return idx, repo
}

// legacyFindUnique is the previous O(paths) scan kept as the benchmark baseline.
func legacyFindUnique(paths []string, query string) (string, bool) {
	qLower := strings.ToLower(query)
	var matches []string
	for _, p := range paths {
		pLower := strings.ToLower(p)
		if pLower == qLower {
			matches = append(matches, p)
			continue
		}
		if strings.HasSuffix(pLower, "/"+qLower) {
			matches = append(matches, p)
			continue
		}
		if !strings.Contains(query, "/") && strings.ToLower(filepath.Base(p)) == qLower {
			matches = append(matches, p)
		}
	}
	if len(matches) != 1 {
		return "", false
	}
	return matches[0], true
}

func BenchmarkFindUnique(b *testing.B) {
	const files = 50000
	paths := benchmarkRepoFiles(files)
	idx, repo := benchmarkIndex(b, paths)
	queries := []string{"file42424.go", "sub05/file42424.go", "Pkg035/Sub05/File42424.go"}

	b.Run("indexed", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			query := queries[i%len(queries)]
			if _, ok := idx.FindUnique(repo, query); !ok {
				b.Fatalf("FindUnique(%q) did not resolve", query)
			}
		}
	})
	b.Run("legacyScanBaseline", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			query := queries[i%len(queries)]
			if _, ok := legacyFindUnique(paths, query); !ok {
				b.Fatalf("legacyFindUnique(%q) did not resolve", query)
			}
		}
	})
}

// TestFindUniqueSpeedup guards the O(1) lookup win measured by BenchmarkFindUnique.
func TestFindUniqueSpeedup(t *testing.T) {
	if testing.Short() {
		t.Skip("timing comparison skipped in -short mode")
	}
	paths := benchmarkRepoFiles(50000)
	idx := NewFileIndex(time.Hour)
	repo, err := filepath.Abs(filepath.Join("bench", "repo"))
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	idx.entries[repo] = newIndexEntry(time.Now(), paths)
	const query = "file42424.go"

	const legacyRuns = 200
	legacyStart := time.Now()
	for range legacyRuns {
		if _, ok := legacyFindUnique(paths, query); !ok {
			t.Fatal("legacyFindUnique did not resolve")
		}
	}
	legacyPerOp := time.Since(legacyStart) / legacyRuns

	const indexedRuns = 20000
	indexedStart := time.Now()
	for range indexedRuns {
		if _, ok := idx.FindUnique(repo, query); !ok {
			t.Fatal("FindUnique did not resolve")
		}
	}
	indexedPerOp := time.Since(indexedStart) / indexedRuns

	if indexedPerOp <= 0 {
		t.Fatalf("indexed lookup too fast to time: %s", indexedPerOp)
	}
	ratio := float64(legacyPerOp) / float64(indexedPerOp)
	if ratio < 50 {
		t.Fatalf("FindUnique speedup = %.1fx (legacy %s, indexed %s), want >= 50x",
			ratio, legacyPerOp, indexedPerOp)
	}
}
