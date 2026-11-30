package repopath

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSplitFileRef(t *testing.T) {
	path, line, col := SplitFileRef("src/lib/foo.ts:42:10")
	if path != "src/lib/foo.ts" || line != 42 || col != 10 {
		t.Fatalf("got path=%q line=%d col=%d", path, line, col)
	}
	path, line, col = SplitFileRef("@README.md:5")
	if path != "README.md" || line != 5 || col != 0 {
		t.Fatalf("got path=%q line=%d col=%d", path, line, col)
	}
}

func TestResolveBlocksTraversal(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(repo, "../outside.txt"); err == nil {
		t.Fatal("expected traversal block")
	}
	inside := filepath.Join(repo, "src", "main.go")
	if err := os.MkdirAll(filepath.Dir(inside), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inside, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	abs, err := Resolve(repo, "src/main.go")
	if err != nil {
		t.Fatal(err)
	}
	if abs != inside {
		t.Fatalf("want %s got %s", inside, abs)
	}
}

func TestResolveDotResolvesToRepoRoot(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	abs, err := Resolve(repo, ".")
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs(repo)
	if err != nil {
		t.Fatal(err)
	}
	if abs != want {
		t.Fatalf("want %s got %s", want, abs)
	}
}

func TestResolveUniqueBasenameAndSuffix(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	nested := filepath.Join(repo, "gui", "frontend", "src", "features", "chats")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(nested, "chat-thread-list.tsx")
	if err := os.WriteFile(target, []byte("export {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	abs, rel, err := ResolveWithRel(repo, "chat-thread-list.tsx")
	if err != nil {
		t.Fatal(err)
	}
	wantRel := "gui/frontend/src/features/chats/chat-thread-list.tsx"
	if abs != target || rel != wantRel {
		t.Fatalf("basename: want (%s, %q), got (%s, %q)", target, wantRel, abs, rel)
	}

	abs, rel, err = ResolveWithRel(repo, "features/chats/chat-thread-list.tsx")
	if err != nil {
		t.Fatal(err)
	}
	if abs != target || rel != wantRel {
		t.Fatalf("suffix: want (%s, %q), got (%s, %q)", target, wantRel, abs, rel)
	}
}

func TestResolveAmbiguousBasename(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	for _, sub := range []string{"a", "b"} {
		dir := filepath.Join(repo, "src", sub)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "index.tsx"), []byte(sub), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	abs, _, err := ResolveWithRel(repo, "index.tsx")
	if err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(abs); statErr == nil {
		t.Fatal("expected ambiguous basename not to resolve to an existing file at repo root join")
	}
}

func TestResolveBlocksSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(root, "secret.txt")
	if err := os.WriteFile(outside, []byte("top-secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(repo, "leak.txt")
	if err := os.Symlink(outside, linkPath); err != nil {
		t.Skipf("symlinks unavailable in this environment: %v", err)
	}
	if _, err := Resolve(repo, "leak.txt"); err == nil {
		t.Fatal("expected symlink escaping repository to be rejected")
	}
}

func TestExpandHomeAndNormalizeCrossPlatform(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no user home directory")
	}

	if got := ExpandHome("  \"~/projects/fabrik\"  "); got != filepath.Join(home, "projects", "fabrik") {
		t.Fatalf("ExpandHome quoted tilde: want %q got %q", filepath.Join(home, "projects", "fabrik"), got)
	}
	if got := ExpandHome("~"); got != home {
		t.Fatalf("ExpandHome bare tilde: want %q got %q", home, got)
	}

	root := t.TempDir()
	sub := filepath.Join(root, "arbeit", "fabrik")
	if mkErr := os.MkdirAll(sub, 0o755); mkErr != nil {
		t.Fatal(mkErr)
	}
	withForward := filepath.ToSlash(sub) + "/"
	cleaned := CleanAbs(withForward)
	if cleaned != CleanAbs(sub) {
		t.Fatalf("CleanAbs slash mismatch: want %q got %q", CleanAbs(sub), cleaned)
	}
	if NormalizeKey(withForward) != NormalizeKey(sub) {
		t.Fatalf("NormalizeKey mismatch: %q vs %q", NormalizeKey(withForward), NormalizeKey(sub))
	}
}
