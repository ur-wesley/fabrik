package gitdiff

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func statusGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func statusWrite(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func findStatusFile(files []RepoStatusFile, path string) *RepoStatusFile {
	for i := range files {
		if files[i].Path == path {
			return &files[i]
		}
	}
	return nil
}

func TestRepoStatusCleanRepo(t *testing.T) {
	repo := initTestGitRepo(t)
	st, err := NewService().RepoStatus(repo)
	if err != nil {
		t.Fatalf("RepoStatus: %v", err)
	}
	if !st.IsGit || !st.Clean {
		t.Fatalf("expected clean git repo, got %+v", st)
	}
	if st.Branch == "" || st.Detached {
		t.Fatalf("expected named branch, got %q detached=%v", st.Branch, st.Detached)
	}
	if st.HeadSHA != statusGit(t, repo, "rev-parse", "HEAD") {
		t.Fatalf("HeadSHA mismatch: %q", st.HeadSHA)
	}
	if st.Staged == nil || st.Unstaged == nil || st.Untracked == nil || st.Conflicted == nil {
		t.Fatalf("slices must be non-nil: %+v", st)
	}
	if len(st.Staged)+len(st.Unstaged)+len(st.Untracked)+len(st.Conflicted) != 0 {
		t.Fatalf("expected empty lists, got %+v", st)
	}
}

func TestRepoStatusModifiedStagedUntracked(t *testing.T) {
	repo := initTestGitRepo(t)
	statusWrite(t, repo, "app.go", "package main\n// staged\n")
	statusGit(t, repo, "add", "app.go")
	statusWrite(t, repo, "app.go", "package main\n// staged and more\n")
	statusWrite(t, repo, "new.txt", "hello\n")

	st, err := NewService().RepoStatus(repo)
	if err != nil {
		t.Fatalf("RepoStatus: %v", err)
	}
	if st.Clean {
		t.Fatal("expected dirty repo")
	}
	staged := findStatusFile(st.Staged, "app.go")
	if staged == nil || !staged.Staged || staged.IndexStatus != "M" {
		t.Fatalf("expected app.go staged M, got %+v", st.Staged)
	}
	unstaged := findStatusFile(st.Unstaged, "app.go")
	if unstaged == nil || !unstaged.Unstaged || unstaged.WorktreeStatus != "M" {
		t.Fatalf("expected app.go unstaged M, got %+v", st.Unstaged)
	}
	untracked := findStatusFile(st.Untracked, "new.txt")
	if untracked == nil || !untracked.Untracked {
		t.Fatalf("expected new.txt untracked, got %+v", st.Untracked)
	}
	if len(st.Conflicted) != 0 {
		t.Fatalf("expected no conflicts, got %+v", st.Conflicted)
	}
}

func TestRepoStatusRename(t *testing.T) {
	repo := initTestGitRepo(t)
	statusGit(t, repo, "mv", "app.go", "renamed.go")

	st, err := NewService().RepoStatus(repo)
	if err != nil {
		t.Fatalf("RepoStatus: %v", err)
	}
	if len(st.Staged) != 1 {
		t.Fatalf("expected one staged rename, got %+v", st.Staged)
	}
	f := st.Staged[0]
	if f.Path != "renamed.go" || f.OrigPath != "app.go" || f.IndexStatus != "R" || !f.Staged {
		t.Fatalf("unexpected rename entry: %+v", f)
	}
	if len(st.Unstaged) != 0 || len(st.Untracked) != 0 {
		t.Fatalf("rename should not leak into other lists: %+v", st)
	}
}

func TestRepoStatusDetachedHead(t *testing.T) {
	repo := initTestGitRepo(t)
	sha := statusGit(t, repo, "rev-parse", "HEAD")
	statusGit(t, repo, "checkout", "--detach")

	st, err := NewService().RepoStatus(repo)
	if err != nil {
		t.Fatalf("RepoStatus: %v", err)
	}
	if !st.Detached || st.Branch != "" {
		t.Fatalf("expected detached HEAD, got branch=%q detached=%v", st.Branch, st.Detached)
	}
	if st.HeadSHA != sha {
		t.Fatalf("HeadSHA = %q, want %q", st.HeadSHA, sha)
	}
}

func TestRepoStatusNoUpstream(t *testing.T) {
	repo := initTestGitRepo(t)
	st, err := NewService().RepoStatus(repo)
	if err != nil {
		t.Fatalf("RepoStatus: %v", err)
	}
	if st.Upstream != "" || st.Ahead != 0 || st.Behind != 0 {
		t.Fatalf("expected no upstream tracking, got %q +%d -%d", st.Upstream, st.Ahead, st.Behind)
	}
}

func TestRepoStatusAheadOfUpstream(t *testing.T) {
	repo := initTestGitRepo(t)
	remote := t.TempDir()
	statusGit(t, remote, "init", "--bare")
	statusGit(t, repo, "remote", "add", "origin", remote)
	statusGit(t, repo, "push", "-u", "origin", "HEAD")

	statusWrite(t, repo, "second.txt", "two\n")
	statusGit(t, repo, "add", "second.txt")
	statusGit(t, repo, "commit", "-m", "second")

	st, err := NewService().RepoStatus(repo)
	if err != nil {
		t.Fatalf("RepoStatus: %v", err)
	}
	if !strings.HasPrefix(st.Upstream, "origin/") {
		t.Fatalf("expected origin upstream, got %q", st.Upstream)
	}
	if st.Ahead != 1 || st.Behind != 0 {
		t.Fatalf("expected +1 -0, got +%d -%d", st.Ahead, st.Behind)
	}
}

func TestRepoStatusInitialRepoHasNoSHA(t *testing.T) {
	repo := t.TempDir()
	statusGit(t, repo, "init")
	st, err := NewService().RepoStatus(repo)
	if err != nil {
		t.Fatalf("RepoStatus: %v", err)
	}
	if st.HeadSHA != "" {
		t.Fatalf("expected empty HeadSHA for unborn branch, got %q", st.HeadSHA)
	}
}

func TestRepoStatusNonGitDirErrors(t *testing.T) {
	if _, err := NewService().RepoStatus(t.TempDir()); err == nil {
		t.Fatal("expected error for non-git directory")
	}
}
