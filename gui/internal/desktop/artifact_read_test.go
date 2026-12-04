//go:build !headless

package desktop

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeArtifactFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	full := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return full
}

func TestReadAllowedArtifactFileMarkdown(t *testing.T) {
	dir := t.TempDir()
	abs := writeArtifactFile(t, dir, "plan.md", "# Demo Plan\n\nbody text\n")

	got, err := ReadAllowedArtifactFile(abs, "plans/demo.md")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Exists || got.IsDir || got.Binary {
		t.Fatalf("unexpected flags: %+v", got)
	}
	if got.Content != "# Demo Plan\n\nbody text\n" {
		t.Fatalf("unexpected content %q", got.Content)
	}
	if got.Path != "plans/demo.md" {
		t.Fatalf("display path must pass through, got %q", got.Path)
	}
	if got.PreviewKind != "markdown" {
		t.Fatalf("want markdown preview, got %q", got.PreviewKind)
	}
	if got.LineCount != 3 {
		t.Fatalf("want 3 lines, got %d", got.LineCount)
	}
}

func TestReadAllowedArtifactFileMissing(t *testing.T) {
	got, err := ReadAllowedArtifactFile(filepath.Join(t.TempDir(), "missing.md"), "missing.md")
	if err != nil {
		t.Fatal(err)
	}
	if got.Exists {
		t.Fatal("missing artifact must report Exists=false")
	}
}

func TestReadAllowedArtifactFileRejectsDir(t *testing.T) {
	dir := t.TempDir()
	if _, err := ReadAllowedArtifactFile(dir, "dir"); err == nil {
		t.Fatal("directory artifact must be rejected")
	}
}

func TestReadAllowedArtifactFileRejectsRelative(t *testing.T) {
	if _, err := ReadAllowedArtifactFile("relative/path.md", "relative/path.md"); err == nil {
		t.Fatal("relative artifact path must be rejected")
	}
}

func TestReadAllowedArtifactSymlinks(t *testing.T) {
	dir := t.TempDir()
	target := writeArtifactFile(t, dir, "real.md", "# Real\n")

	// A symlink inside the artifact directory to another file in the same
	// directory stays readable.
	inner := filepath.Join(dir, "link.md")
	if err := os.Symlink(target, inner); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	got, err := ReadAllowedArtifactFile(inner, "link.md")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Exists || !strings.Contains(got.Content, "Real") {
		t.Fatalf("in-dir symlink must resolve: %+v", got)
	}

	// A symlink escaping the artifact directory is rejected.
	outside := filepath.Join(t.TempDir(), "secret.md")
	if err := os.WriteFile(outside, []byte("# Secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	escape := filepath.Join(dir, "escape.md")
	if err := os.Symlink(outside, escape); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := ReadAllowedArtifactFile(escape, "escape.md"); err == nil {
		t.Fatal("escaping symlink must be rejected")
	}
}

func TestReadAllowedArtifactBinaryFileImage(t *testing.T) {
	dir := t.TempDir()
	// Minimal PNG header bytes; content is arbitrary for the read path.
	raw := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x01, 0x02}
	abs := filepath.Join(dir, "shot.png")
	if err := os.WriteFile(abs, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := ReadAllowedArtifactBinaryFile(abs, "shots/shot.png")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Exists || got.IsDir || got.TooLarge {
		t.Fatalf("unexpected flags: %+v", got)
	}
	decoded, err := base64.StdEncoding.DecodeString(got.DataBase64)
	if err != nil {
		t.Fatal(err)
	}
	if string(decoded) != string(raw) {
		t.Fatal("binary round-trip mismatch")
	}

	missing, err := ReadAllowedArtifactBinaryFile(filepath.Join(dir, "nope.png"), "nope.png")
	if err != nil {
		t.Fatal(err)
	}
	if missing.Exists {
		t.Fatal("missing binary must report Exists=false")
	}
}
