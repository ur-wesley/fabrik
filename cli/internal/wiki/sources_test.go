package wiki

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func snapTestSHA(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func snapTestWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSaveSnapshotsWritesContentAddressedBlobs(t *testing.T) {
	repo := t.TempDir()
	outDir := filepath.Join(t.TempDir(), "wiki")
	same := []byte("package a\n\nfunc A() {}\n")
	other := []byte("package b\n")
	snapTestWrite(t, filepath.Join(repo, "a.go"), same)
	snapTestWrite(t, filepath.Join(repo, "dir", "copy.go"), same)
	snapTestWrite(t, filepath.Join(repo, "b.go"), other)

	hashes := map[string]string{
		"a.go":        snapTestSHA(same),
		"dir/copy.go": snapTestSHA(same),
		"b.go":        snapTestSHA(other),
	}
	if err := SaveSnapshots(outDir, repo, hashes); err != nil {
		t.Fatalf("SaveSnapshots: %v", err)
	}

	entries, err := os.ReadDir(filepath.Join(outDir, ".sources"))
	if err != nil {
		t.Fatal(err)
	}
	blobs := 0
	for _, e := range entries {
		if e.Name() != ".gitignore" {
			blobs++
		}
	}
	if blobs != 2 {
		t.Fatalf("want 2 blobs for 2 distinct contents, got %d", blobs)
	}

	got, err := os.ReadFile(filepath.Join(outDir, ".sources", snapTestSHA(same)))
	if err != nil {
		t.Fatalf("blob missing: %v", err)
	}
	if string(got) != string(same) {
		t.Fatalf("blob bytes differ from source file")
	}

	gi, err := os.ReadFile(filepath.Join(outDir, ".sources", ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if string(gi) != "*\n" {
		t.Fatalf(".gitignore = %q, want %q", string(gi), "*\n")
	}
}

func TestSaveSnapshotsSkipsExisting(t *testing.T) {
	repo := t.TempDir()
	outDir := t.TempDir()
	content := []byte("hello\n")
	snapTestWrite(t, filepath.Join(repo, "x.txt"), content)
	sha := snapTestSHA(content)
	hashes := map[string]string{"x.txt": sha}

	if err := SaveSnapshots(outDir, repo, hashes); err != nil {
		t.Fatal(err)
	}
	blob := filepath.Join(outDir, ".sources", sha)
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(blob, old, old); err != nil {
		t.Fatal(err)
	}

	if err := SaveSnapshots(outDir, repo, hashes); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(blob)
	if err != nil {
		t.Fatal(err)
	}
	if !st.ModTime().Equal(old) {
		t.Fatalf("existing blob was rewritten: mtime %v, want %v", st.ModTime(), old)
	}
}

func TestSaveSnapshotsRejectsEscapingPaths(t *testing.T) {
	repo := t.TempDir()
	outDir := t.TempDir()
	secret := []byte("outside repo\n")
	outside := filepath.Join(filepath.Dir(repo), "escape-"+filepath.Base(repo)+".txt")
	if err := os.WriteFile(outside, secret, 0o644); err != nil {
		t.Fatal(err)
	}
	defer removeQuiet(outside)

	hashes := map[string]string{"../" + filepath.Base(outside): snapTestSHA(secret)}
	if err := SaveSnapshots(outDir, repo, hashes); err != nil {
		t.Fatalf("escaping path should be skipped without error, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, ".sources", snapTestSHA(secret))); err == nil {
		t.Fatal("snapshot was written for an escaping path")
	}
}

func TestSnapshotPathReportsExistence(t *testing.T) {
	outDir := t.TempDir()
	sha := snapTestSHA([]byte("x"))
	if p, ok := SnapshotPath(outDir, sha); ok {
		t.Fatalf("expected missing, got %q", p)
	}
	snapTestWrite(t, filepath.Join(outDir, ".sources", sha), []byte("x"))
	p, ok := SnapshotPath(outDir, sha)
	if !ok {
		t.Fatal("expected present")
	}
	if p != filepath.Join(outDir, ".sources", sha) {
		t.Fatalf("path = %q", p)
	}
}

func TestGCSnapshotsKeepsReferenced(t *testing.T) {
	outDir := t.TempDir()
	dir := filepath.Join(outDir, ".sources")
	a := snapTestSHA([]byte("a"))
	b := snapTestSHA([]byte("b"))
	snapTestWrite(t, filepath.Join(dir, a), []byte("a"))
	snapTestWrite(t, filepath.Join(dir, b), []byte("b"))
	snapTestWrite(t, filepath.Join(dir, ".gitignore"), []byte("*\n"))

	removed, err := GCSnapshots(outDir, map[string]bool{a: true})
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	if _, err := os.Stat(filepath.Join(dir, a)); err != nil {
		t.Fatalf("referenced blob removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, b)); err == nil {
		t.Fatal("unreferenced blob kept")
	}
	if _, err := os.Stat(filepath.Join(dir, ".gitignore")); err != nil {
		t.Fatalf(".gitignore removed: %v", err)
	}
}
