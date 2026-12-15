//go:build !headless

package desktop

import (
	"os"
	"path/filepath"
	"strings"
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

// TestRepoFileReadersWithSymlinkedRepoRoot: macOS temp dirs (/var/folders ->
// /private/var/folders) and Windows junctions make the repo path itself a
// symlink. Contained absolute symlinks inside such a repo must still resolve
// relative to the canonical root, while escaping links stay rejected.
func TestRepoFileReadersWithSymlinkedRepoRoot(t *testing.T) {
	realRepo := t.TempDir()
	realFile := filepath.Join(realRepo, "real.txt")
	if err := os.WriteFile(realFile, []byte("inside-symlinked-root\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	inner := filepath.Join(realRepo, "inner.txt")
	if err := os.Symlink(realFile, inner); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("TOP SECRET\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	escape := filepath.Join(realRepo, "escape.txt")
	if err := os.Symlink(outside, escape); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	linkRepo := filepath.Join(t.TempDir(), "repo-link")
	if err := os.Symlink(realRepo, linkRepo); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}

	got, err := ReadRepoFile(linkRepo, "inner.txt")
	if err != nil {
		t.Fatalf("ReadRepoFile through symlinked root: %v", err)
	}
	if string(got.Content) != "inside-symlinked-root\n" {
		t.Fatalf("content = %q, want inside-symlinked-root", got.Content)
	}
	plain, err := PreviewRepoFile(linkRepo, "real.txt", 0)
	if err != nil {
		t.Fatalf("PreviewRepoFile through symlinked root: %v", err)
	}
	if !strings.Contains(plain.Snippet, "inside-symlinked-root") {
		t.Fatalf("preview snippet = %q", plain.Snippet)
	}
	if _, err := ReadRepoFile(linkRepo, "escape.txt"); err == nil {
		t.Fatal("ReadRepoFile through symlinked root followed escaping symlink")
	}
	if refs := ExistingRepoFiles(linkRepo, []string{"inner.txt", "escape.txt"}); len(refs) != 1 || refs[0] != "inner.txt" {
		t.Fatalf("ExistingRepoFiles through symlinked root = %v, want [inner.txt]", refs)
	}
}

// TestArtifactDanglingEscapingSymlink: a dangling symlink escaping the
// artifact directory must return the escape error, not look like a missing
// file (which would be an existence oracle).
func TestArtifactDanglingEscapingSymlink(t *testing.T) {
	dir := t.TempDir()
	missingOutside := filepath.Join(t.TempDir(), "does-not-exist.md")
	dangling := filepath.Join(dir, "dangling.md")
	if err := os.Symlink(missingOutside, dangling); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if got, err := ReadAllowedArtifactFile(dangling, "dangling.md"); err == nil {
		t.Fatalf("ReadAllowedArtifactFile accepted dangling escaping symlink: %+v", got)
	}
	if got, err := ReadAllowedArtifactBinaryFile(dangling, "dangling.md"); err == nil {
		t.Fatalf("ReadAllowedArtifactBinaryFile accepted dangling escaping symlink: %+v", got)
	}
}
