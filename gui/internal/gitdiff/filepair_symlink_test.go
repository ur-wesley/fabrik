package gitdiff

import (
	"os"
	"path/filepath"
	"testing"
)

// TestReadFileLimitedRejectsEscapingSymlink: working-tree file reads open through
// os.OpenRoot so a symlink inside the repository cannot leak an outside file.
func TestReadFileLimitedRejectsEscapingSymlink(t *testing.T) {
	repo := t.TempDir()
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secret, []byte("TOP SECRET\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(repo, "escape.txt")
	if err := os.Symlink(secret, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if data, _, err := readFileLimited(repo, "escape.txt", maxFilePairBytes); err == nil {
		t.Fatalf("readFileLimited followed escaping symlink: %q", data)
	}
	inside := filepath.Join(repo, "inside.txt")
	if err := os.WriteFile(inside, []byte("inside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	data, tooLarge, err := readFileLimited(repo, "inside.txt", maxFilePairBytes)
	if err != nil || tooLarge || string(data) != "inside\n" {
		t.Fatalf("readFileLimited inside = %q tooLarge=%v err=%v", data, tooLarge, err)
	}
}
