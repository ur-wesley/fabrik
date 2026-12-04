package gitdiff

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGetFilePairAndDiffRespectSizeCaps(t *testing.T) {
	s := NewService()
	repo := initTestGitRepo(t)

	// Write a > maxFilePairBytes modification to tracked app.go.
	oversized := "package main\n// " + strings.Repeat("Z", maxFilePairBytes+64*1024) + "\n"
	if err := os.WriteFile(filepath.Join(repo, "app.go"), []byte(oversized), 0o644); err != nil {
		t.Fatal(err)
	}

	pair, err := s.GetFilePair(repo, "app.go", "working")
	if err != nil {
		t.Fatalf("GetFilePair failed: %v", err)
	}
	if !pair.TooLarge {
		t.Fatalf("expected TooLarge=true for >maxFilePairBytes working file")
	}

	// Write a > maxDiffBytes modification and verify GetDiff truncates cleanly via runGitLimited.
	hugeDiffFile := strings.Repeat("line of diff content for truncation check\n", (maxDiffBytes/40)+2000)
	if err := os.WriteFile(filepath.Join(repo, "app.go"), []byte(hugeDiffFile), 0o644); err != nil {
		t.Fatal(err)
	}
	snap, err := s.GetDiff(repo, "working", false)
	if err != nil {
		t.Fatalf("GetDiff failed: %v", err)
	}
	if !snap.Truncated || len(snap.RawDiff) > maxDiffBytes {
		t.Fatalf("expected Truncated=true and len <= %d, got truncated=%v len=%d", maxDiffBytes, snap.Truncated, len(snap.RawDiff))
	}
}
