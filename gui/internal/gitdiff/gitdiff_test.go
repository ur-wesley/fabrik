package gitdiff

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func initTestGitRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	run("init")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test")
	if err := os.WriteFile(
		filepath.Join(repo, "app.go"), []byte("package main\n\nfunc greet() string {\n\treturn \"hi\"\n}\n"), 0o644,
	); err != nil {
		t.Fatal(err)
	}
	run("add", "app.go")
	run("commit", "-m", "initial")
	return repo
}

func TestGetDiffScopesFilePairAndActions(t *testing.T) {
	s := NewService()
	repo := initTestGitRepo(t)

	if err := os.WriteFile(
		filepath.Join(repo, "app.go"), []byte("package main\n\nfunc greet() string {\n\treturn \"hello\"\n}\n"), 0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "notes.md"), []byte("# Notes\nline 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	snap, opErr := s.GetDiff(repo, "working", false)
	if opErr != nil {
		t.Fatalf("GetDiff working: %v", opErr)
	}
	if len(snap.Files) != 2 {
		t.Fatalf("expected 2 files in working diff, got %d (%+v)", len(snap.Files), snap.Files)
	}
	if snap.TotalAdds == 0 || snap.TotalDels == 0 {
		t.Fatalf("expected non-zero adds/dels, got +%d -%d", snap.TotalAdds, snap.TotalDels)
	}
	if !strings.Contains(snap.RawDiff, "diff --git a/notes.md b/notes.md") {
		t.Fatalf("expected untracked notes.md in RawDiff")
	}

	pair, opErr := s.GetFilePair(repo, "app.go", "working")
	if opErr != nil {
		t.Fatalf("GetFilePair: %v", opErr)
	}
	if !strings.Contains(pair.OldContent, "\"hi\"") || !strings.Contains(pair.NewContent, "\"hello\"") {
		t.Fatalf("unexpected file pair contents: %+v", pair)
	}

	if _, err := s.GetFilePair(repo, "../outside.txt", "working"); err == nil {
		t.Fatal("expected path traversal to fail")
	}

	if err := s.StageFile(repo, "app.go"); err != nil {
		t.Fatalf("StageFile: %v", err)
	}
	staged, opErr := s.GetDiff(repo, "staged", false)
	if opErr != nil {
		t.Fatalf("GetDiff staged: %v", opErr)
	}
	if len(staged.Files) != 1 || staged.Files[0].Path != "app.go" {
		t.Fatalf("expected only app.go staged, got %+v", staged.Files)
	}

	if err := s.UnstageFile(repo, "app.go"); err != nil {
		t.Fatalf("UnstageFile: %v", err)
	}
	stagedAfter, opErr := s.GetDiff(repo, "staged", false)
	if opErr != nil {
		t.Fatalf("GetDiff stagedAfter: %v", opErr)
	}
	if len(stagedAfter.Files) != 0 {
		t.Fatalf("expected 0 staged files, got %+v", stagedAfter.Files)
	}

	if err := s.DiscardFile(repo, "notes.md"); err != nil {
		t.Fatalf("DiscardFile untracked: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, "notes.md")); !os.IsNotExist(err) {
		t.Fatalf("expected notes.md removed after discard")
	}
	if err := s.DiscardFile(repo, "app.go"); err != nil {
		t.Fatalf("DiscardFile tracked: %v", err)
	}
	clean, opErr := s.GetDiff(repo, "working", false)
	if opErr != nil {
		t.Fatalf("GetDiff clean: %v", opErr)
	}
	if len(clean.Files) != 0 {
		t.Fatalf("expected clean working tree, got %+v", clean.Files)
	}
}

func TestGetDiffContextCanceled(t *testing.T) {
	s := NewService()
	repo := initTestGitRepo(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.GetDiffContext(ctx, repo, "working", false); err == nil {
		t.Fatal("expected canceled context error from GetDiffContext")
	}
}

func discardRead(t *testing.T, repo, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repo, name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

func TestDiscardEntry(t *testing.T) {
	s := NewService()

	t.Run("unstaged mod", func(t *testing.T) {
		repo := initTestGitRepo(t)
		orig := discardRead(t, repo, "app.go")
		if err := os.WriteFile(filepath.Join(repo, "app.go"), []byte("modified\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := s.DiscardEntry(repo, "app.go", ""); err != nil {
			t.Fatalf("DiscardEntry: %v", err)
		}
		if got := discardRead(t, repo, "app.go"); got != orig {
			t.Fatalf("expected HEAD content restored, got %q", got)
		}
	})

	t.Run("untracked", func(t *testing.T) {
		repo := initTestGitRepo(t)
		if err := os.WriteFile(filepath.Join(repo, "new.txt"), []byte("new\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := s.DiscardEntry(repo, "new.txt", ""); err != nil {
			t.Fatalf("DiscardEntry: %v", err)
		}
		if _, err := os.Stat(filepath.Join(repo, "new.txt")); !os.IsNotExist(err) {
			t.Fatalf("expected new.txt removed, stat err = %v", err)
		}
	})

	t.Run("staged mod", func(t *testing.T) {
		repo := initTestGitRepo(t)
		orig := discardRead(t, repo, "app.go")
		if err := os.WriteFile(filepath.Join(repo, "app.go"), []byte("staged change\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runTestGit(t, repo, "add", "app.go")
		if err := s.DiscardEntry(repo, "app.go", ""); err != nil {
			t.Fatalf("DiscardEntry: %v", err)
		}
		if got := discardRead(t, repo, "app.go"); got != orig {
			t.Fatalf("expected HEAD content restored, got %q", got)
		}
		if out := strings.TrimSpace(runTestGit(t, repo, "diff", "--cached", "--name-only")); out != "" {
			t.Fatalf("expected empty index, got %q", out)
		}
	})

	t.Run("staged add", func(t *testing.T) {
		repo := initTestGitRepo(t)
		if err := os.WriteFile(filepath.Join(repo, "added.txt"), []byte("added\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runTestGit(t, repo, "add", "added.txt")
		if err := s.DiscardEntry(repo, "added.txt", ""); err != nil {
			t.Fatalf("DiscardEntry: %v", err)
		}
		if _, err := os.Stat(filepath.Join(repo, "added.txt")); !os.IsNotExist(err) {
			t.Fatalf("expected added.txt removed, stat err = %v", err)
		}
		if out := strings.TrimSpace(runTestGit(t, repo, "diff", "--cached", "--name-only")); out != "" {
			t.Fatalf("expected empty index, got %q", out)
		}
	})

	t.Run("staged delete", func(t *testing.T) {
		repo := initTestGitRepo(t)
		orig := discardRead(t, repo, "app.go")
		runTestGit(t, repo, "rm", "app.go")
		if err := s.DiscardEntry(repo, "app.go", ""); err != nil {
			t.Fatalf("DiscardEntry: %v", err)
		}
		if got := discardRead(t, repo, "app.go"); got != orig {
			t.Fatalf("expected deleted file restored, got %q", got)
		}
	})

	t.Run("staged rename with origPath", func(t *testing.T) {
		repo := initTestGitRepo(t)
		orig := discardRead(t, repo, "app.go")
		runTestGit(t, repo, "mv", "app.go", "renamed.go")
		if err := s.DiscardEntry(repo, "renamed.go", "app.go"); err != nil {
			t.Fatalf("DiscardEntry: %v", err)
		}
		if _, err := os.Stat(filepath.Join(repo, "renamed.go")); !os.IsNotExist(err) {
			t.Fatalf("expected renamed.go removed, stat err = %v", err)
		}
		if got := discardRead(t, repo, "app.go"); got != orig {
			t.Fatalf("expected app.go restored, got %q", got)
		}
	})

	t.Run("path traversal rejected", func(t *testing.T) {
		repo := initTestGitRepo(t)
		if err := s.DiscardEntry(repo, "../outside.txt", ""); err == nil {
			t.Fatal("expected path traversal error")
		}
		if err := s.DiscardEntry(repo, "app.go", "../outside.txt"); err == nil {
			t.Fatal("expected origPath traversal error")
		}
	})
}

func TestDiscardAll(t *testing.T) {
	s := NewService()

	setupDirty := func(t *testing.T) (repo, orig string) {
		t.Helper()
		repo = initTestGitRepo(t)
		orig = discardRead(t, repo, "app.go")
		if err := os.WriteFile(filepath.Join(repo, "app.go"), []byte("dirty\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runTestGit(t, repo, "add", "app.go")
		if err := os.WriteFile(filepath.Join(repo, "extra.txt"), []byte("extra\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return repo, orig
	}

	t.Run("tracked only keeps untracked", func(t *testing.T) {
		repo, orig := setupDirty(t)
		if err := s.DiscardAll(repo, false); err != nil {
			t.Fatalf("DiscardAll: %v", err)
		}
		if got := discardRead(t, repo, "app.go"); got != orig {
			t.Fatalf("expected HEAD content, got %q", got)
		}
		if _, err := os.Stat(filepath.Join(repo, "extra.txt")); err != nil {
			t.Fatalf("expected extra.txt kept, stat err = %v", err)
		}
	})

	t.Run("include untracked removes new files", func(t *testing.T) {
		repo, orig := setupDirty(t)
		if err := s.DiscardAll(repo, true); err != nil {
			t.Fatalf("DiscardAll: %v", err)
		}
		if got := discardRead(t, repo, "app.go"); got != orig {
			t.Fatalf("expected HEAD content, got %q", got)
		}
		if _, err := os.Stat(filepath.Join(repo, "extra.txt")); !os.IsNotExist(err) {
			t.Fatalf("expected extra.txt removed, stat err = %v", err)
		}
	})

	t.Run("ignored files preserved", func(t *testing.T) {
		repo := initTestGitRepo(t)
		if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("ignored.log\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runTestGit(t, repo, "add", ".gitignore")
		runTestGit(t, repo, "commit", "-m", "ignore")
		orig := discardRead(t, repo, "app.go")
		if err := os.WriteFile(filepath.Join(repo, "app.go"), []byte("dirty\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runTestGit(t, repo, "add", "app.go")
		if err := os.WriteFile(filepath.Join(repo, "extra.txt"), []byte("extra\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, "ignored.log"), []byte("keep\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := s.DiscardAll(repo, true); err != nil {
			t.Fatalf("DiscardAll: %v", err)
		}
		if got := discardRead(t, repo, "app.go"); got != orig {
			t.Fatalf("expected HEAD content, got %q", got)
		}
		if _, err := os.Stat(filepath.Join(repo, "ignored.log")); err != nil {
			t.Fatalf("expected ignored.log preserved, stat err = %v", err)
		}
		if _, err := os.Stat(filepath.Join(repo, "extra.txt")); !os.IsNotExist(err) {
			t.Fatalf("expected extra.txt removed, stat err = %v", err)
		}
	})

	t.Run("unborn repo", func(t *testing.T) {
		repo := initEmptyTestRepo(t)
		if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runTestGit(t, repo, "add", "a.txt")
		if err := os.WriteFile(filepath.Join(repo, "u.txt"), []byte("u\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		// Without untracked: index is cleared but working files stay.
		if err := s.DiscardAll(repo, false); err != nil {
			t.Fatalf("DiscardAll unborn: %v", err)
		}
		if out := strings.TrimSpace(runTestGit(t, repo, "diff", "--cached", "--name-only")); out != "" {
			t.Fatalf("expected empty index, got %q", out)
		}
		if _, err := os.Stat(filepath.Join(repo, "a.txt")); err != nil {
			t.Fatalf("expected a.txt kept without includeUntracked, stat err = %v", err)
		}

		// With untracked: staged files are removed and the tree is cleaned.
		if err := s.DiscardAll(repo, true); err != nil {
			t.Fatalf("DiscardAll unborn untracked: %v", err)
		}
		if _, err := os.Stat(filepath.Join(repo, "a.txt")); !os.IsNotExist(err) {
			t.Fatalf("expected a.txt removed, stat err = %v", err)
		}
		if _, err := os.Stat(filepath.Join(repo, "u.txt")); !os.IsNotExist(err) {
			t.Fatalf("expected u.txt removed, stat err = %v", err)
		}
	})
}
