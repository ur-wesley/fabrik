//go:build !headless

package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRepoFileReadersRejectEscapingSymlinks: every repo file reader opens
// through os.OpenRoot, so a symlink inside the repository that points outside
// is rejected at open time instead of leaking the outside target.
func TestRepoFileReadersRejectEscapingSymlinks(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secret, []byte("TOP SECRET\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	escape := filepath.Join(root, "escape.txt")
	if err := os.Symlink(secret, escape); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if got, err := ReadRepoFile(root, "escape.txt"); err == nil {
		t.Fatalf("ReadRepoFile followed escaping symlink: %+v", got)
	}
	if got, err := ReadRepoBinaryFile(root, "escape.txt"); err == nil {
		t.Fatalf("ReadRepoBinaryFile followed escaping symlink: %+v", got)
	}
	if got, err := PreviewRepoFile(root, "escape.txt", 0); err == nil {
		t.Fatalf("PreviewRepoFile followed escaping symlink: %+v", got)
	}
	if refs := ExistingRepoFiles(root, []string{"escape.txt"}); len(refs) != 0 {
		t.Fatalf("ExistingRepoFiles included escaping symlink: %v", refs)
	}

	// A symlinked directory escaping the repository must not leak files either.
	outsideDir := filepath.Join(outside, "dir")
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outsideDir, "leak.txt"), []byte("LEAK\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(root, "linked")
	if err := os.Symlink(outsideDir, linkDir); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := ReadRepoFile(root, "linked/leak.txt"); err == nil {
		t.Fatal("ReadRepoFile followed escaping directory symlink")
	}
	if _, err := PreviewRepoFile(root, "linked/leak.txt", 0); err == nil {
		t.Fatal("PreviewRepoFile followed escaping directory symlink")
	}

	// An in-repo absolute symlink whose target stays inside the repository remains readable.
	realFile := filepath.Join(root, "real.txt")
	if err := os.WriteFile(realFile, []byte("inside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	inner := filepath.Join(root, "inner.txt")
	if err := os.Symlink(realFile, inner); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	got, err := ReadRepoFile(root, "inner.txt")
	if err != nil {
		t.Fatalf("ReadRepoFile in-repo symlink: %v", err)
	}
	if string(got.Content) != "inside\n" {
		t.Fatalf("in-repo symlink content = %q, want %q", got.Content, "inside\n")
	}
}

func TestArtifactBinaryReaderRejectsEscapingSymlink(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.png")
	if err := os.WriteFile(outside, []byte{0x89, 0x50, 0x4e, 0x47}, 0o644); err != nil {
		t.Fatal(err)
	}
	escape := filepath.Join(dir, "escape.png")
	if err := os.Symlink(outside, escape); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := ReadAllowedArtifactFile(escape, "escape.png"); err == nil {
		t.Fatal("ReadAllowedArtifactFile followed escaping symlink")
	}
	if _, err := ReadAllowedArtifactBinaryFile(escape, "escape.png"); err == nil {
		t.Fatal("ReadAllowedArtifactBinaryFile followed escaping symlink")
	}
}
