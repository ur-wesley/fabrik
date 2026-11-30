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
