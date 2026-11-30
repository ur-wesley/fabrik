package gitdiff

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runTestGit(t *testing.T, repo string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, string(out))
	}
	return string(out)
}

func commitFile(t *testing.T, repo, name, content, msg string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, repo, "add", name)
	runTestGit(t, repo, "commit", "-m", msg)
}

func initEmptyTestRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	runTestGit(t, repo, "init")
	runTestGit(t, repo, "config", "user.email", "test@example.com")
	runTestGit(t, repo, "config", "user.name", "Test")
	runTestGit(t, repo, "config", "commit.gpgsign", "false")
	return repo
}

func TestLogPaging(t *testing.T) {
	s := NewService()
	repo := initEmptyTestRepo(t)
	for i := 1; i <= 5; i++ {
		commitFile(t, repo, "f.txt", strings.Repeat("x", i), "c"+string(rune('0'+i)))
	}

	first, err := s.Log(repo, "", 0, 2)
	if err != nil {
		t.Fatalf("Log page 1: %v", err)
	}
	if len(first.Commits) != 2 || !first.HasMore {
		t.Fatalf("page 1: want 2 commits and HasMore, got %d / %v", len(first.Commits), first.HasMore)
	}
	if first.Commits[0].Subject != "c5" || first.Commits[1].Subject != "c4" {
		t.Fatalf("page 1 order wrong: %q %q", first.Commits[0].Subject, first.Commits[1].Subject)
	}

	second, err := s.Log(repo, "HEAD", 2, 2)
	if err != nil {
		t.Fatalf("Log page 2: %v", err)
	}
	if len(second.Commits) != 2 || !second.HasMore {
		t.Fatalf("page 2: want 2 commits and HasMore, got %d / %v", len(second.Commits), second.HasMore)
	}
	if second.Commits[0].Subject != "c3" || second.Commits[1].Subject != "c2" {
		t.Fatalf("page 2 order wrong: %q %q", second.Commits[0].Subject, second.Commits[1].Subject)
	}

	last, err := s.Log(repo, "HEAD", 4, 2)
	if err != nil {
		t.Fatalf("Log page 3: %v", err)
	}
	if len(last.Commits) != 1 || last.HasMore || last.Commits[0].Subject != "c1" {
		t.Fatalf("page 3: want single c1 without HasMore, got %+v", last)
	}
	if len(last.Commits[0].Parents) != 0 {
		t.Fatalf("root commit should have no parents, got %v", last.Commits[0].Parents)
	}
	if len(first.Commits[0].Refs) == 0 || !strings.HasPrefix(first.Commits[0].Refs[0], "HEAD") {
		t.Fatalf("expected HEAD ref decoration on newest commit, got %v", first.Commits[0].Refs)
	}

	all, err := s.Log(repo, "", 0, 0)
	if err != nil {
		t.Fatalf("Log default limit: %v", err)
	}
	if len(all.Commits) != 5 || all.HasMore {
		t.Fatalf("default limit: want 5 commits without HasMore, got %d / %v", len(all.Commits), all.HasMore)
	}
}

func TestLogMergeCommitHasTwoParents(t *testing.T) {
	s := NewService()
	repo := initEmptyTestRepo(t)
	commitFile(t, repo, "base.txt", "base\n", "base")
	runTestGit(t, repo, "checkout", "-q", "-b", "feature")
	commitFile(t, repo, "feature.txt", "feature\n", "feature work")
	runTestGit(t, repo, "checkout", "-q", "-")
	commitFile(t, repo, "main.txt", "main\n", "main work")
	runTestGit(t, repo, "merge", "--no-ff", "-q", "-m", "merge feature", "feature")

	page, err := s.Log(repo, "HEAD", 0, 10)
	if err != nil {
		t.Fatalf("Log: %v", err)
	}
	if len(page.Commits) == 0 || page.Commits[0].Subject != "merge feature" {
		t.Fatalf("expected merge commit first, got %+v", page.Commits)
	}
	if n := len(page.Commits[0].Parents); n != 2 {
		t.Fatalf("merge commit parents: want 2, got %d (%v)", n, page.Commits[0].Parents)
	}
}

func TestLogEmptyRepo(t *testing.T) {
	s := NewService()
	repo := initEmptyTestRepo(t)
	page, err := s.Log(repo, "", 0, 10)
	if err != nil {
		t.Fatalf("Log on empty repo should not error: %v", err)
	}
	if page == nil || page.Commits == nil || len(page.Commits) != 0 || page.HasMore {
		t.Fatalf("expected empty page, got %+v", page)
	}
}

func TestCommitDetailRootCommit(t *testing.T) {
	s := NewService()
	repo := initTestGitRepo(t)
	page, err := s.Log(repo, "HEAD", 0, 1)
	if err != nil || len(page.Commits) != 1 {
		t.Fatalf("Log: %v (%+v)", err, page)
	}
	detail, err := s.CommitDetail(repo, page.Commits[0].SHA)
	if err != nil {
		t.Fatalf("CommitDetail root: %v", err)
	}
	if detail.Commit.Subject != "initial" {
		t.Fatalf("unexpected subject %q", detail.Commit.Subject)
	}
	if len(detail.Files) != 1 || detail.Files[0].Path != "app.go" || detail.Files[0].Status != "A" {
		t.Fatalf("expected app.go added in root commit, got %+v", detail.Files)
	}
	if !strings.Contains(detail.Patch, "+func greet() string {") {
		t.Fatalf("root patch missing added content:\n%s", detail.Patch)
	}
	if detail.Truncated {
		t.Fatal("small root commit should not be truncated")
	}
}

func TestCommitDetailRefAndShortSHA(t *testing.T) {
	s := NewService()
	repo := initTestGitRepo(t)
	commitFile(t, repo, "notes.md", "# Notes\n", "add notes")
	detail, err := s.CommitDetail(repo, "HEAD")
	if err != nil {
		t.Fatalf("CommitDetail HEAD: %v", err)
	}
	if len(detail.Files) != 1 || detail.Files[0].Path != "notes.md" {
		t.Fatalf("unexpected files %+v", detail.Files)
	}
	short, err := s.CommitDetail(repo, detail.Commit.ShortSHA)
	if err != nil {
		t.Fatalf("CommitDetail short sha: %v", err)
	}
	if short.Commit.SHA != detail.Commit.SHA {
		t.Fatalf("short sha resolved to %s, want %s", short.Commit.SHA, detail.Commit.SHA)
	}
}

func TestCommitDetailRejectsInvalidSHA(t *testing.T) {
	s := NewService()
	repo := initTestGitRepo(t)
	for _, bad := range []string{
		"", "--output=/tmp/x", "not a sha!", "zz", "deadbeef00000000000000000000000000000000ffff",
	} {
		if _, err := s.CommitDetail(repo, bad); err == nil {
			t.Fatalf("CommitDetail(%q) should fail", bad)
		}
	}
}

func TestStashRoundTrip(t *testing.T) {
	s := NewService()
	repo := initTestGitRepo(t)
	runTestGit(t, repo, "config", "core.autocrlf", "false")
	appPath := filepath.Join(repo, "app.go")
	original, opErr := os.ReadFile(appPath)
	if opErr != nil {
		t.Fatal(opErr)
	}
	modified := []byte("package main\n\nfunc greet() string {\n\treturn \"stashed\"\n}\n")
	if err := os.WriteFile(appPath, modified, 0o644); err != nil {
		t.Fatal(err)
	}
	untracked := filepath.Join(repo, "scratch.txt")
	if err := os.WriteFile(untracked, []byte("scratch\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := s.StashPush(repo, "wip change", true); err != nil {
		t.Fatalf("StashPush: %v", err)
	}
	if got, err := os.ReadFile(appPath); err != nil {
		t.Fatalf("ReadFile appPath: %v", err)
	} else if string(got) != string(original) {
		t.Fatalf("stash push should revert tracked file, got %q", string(got))
	}
	if _, err := os.Stat(untracked); !os.IsNotExist(err) {
		t.Fatal("stash push with includeUntracked should remove untracked file")
	}

	list, opErr := s.StashList(repo)
	if opErr != nil {
		t.Fatalf("StashList: %v", opErr)
	}
	if len(list) != 1 {
		t.Fatalf("want 1 stash, got %+v", list)
	}
	entry := list[0]
	if entry.Index != 0 || entry.Ref != "stash@{0}" || entry.Message != "wip change" {
		t.Fatalf("unexpected stash entry %+v", entry)
	}
	if entry.Branch == "" || entry.CreatedAt == "" {
		t.Fatalf("stash entry missing branch or created_at: %+v", entry)
	}

	if err := s.StashPop(repo, 0); err != nil {
		t.Fatalf("StashPop: %v", err)
	}
	if got, err := os.ReadFile(appPath); err != nil {
		t.Fatalf("ReadFile appPath: %v", err)
	} else if string(got) != string(modified) {
		t.Fatalf("stash pop did not restore file content, got %q", string(got))
	}
	if got, err := os.ReadFile(untracked); err != nil {
		t.Fatalf("ReadFile untracked: %v", err)
	} else if string(got) != "scratch\n" {
		t.Fatalf("stash pop did not restore untracked file, got %q", string(got))
	}
	list, opErr = s.StashList(repo)
	if opErr != nil {
		t.Fatalf("StashList after pop: %v", opErr)
	}
	if len(list) != 0 {
		t.Fatalf("stash pop should drop entry, got %+v", list)
	}
}

func TestStashApplyAndDrop(t *testing.T) {
	s := NewService()
	repo := initTestGitRepo(t)
	runTestGit(t, repo, "config", "core.autocrlf", "false")
	appPath := filepath.Join(repo, "app.go")
	modified := []byte("package main\n\nfunc greet() string {\n\treturn \"applied\"\n}\n")
	if err := os.WriteFile(appPath, modified, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.StashPush(repo, "", false); err != nil {
		t.Fatalf("StashPush: %v", err)
	}
	if err := s.StashApply(repo, 0); err != nil {
		t.Fatalf("StashApply: %v", err)
	}
	if got, err := os.ReadFile(appPath); err != nil {
		t.Fatalf("ReadFile appPath: %v", err)
	} else if string(got) != string(modified) {
		t.Fatalf("stash apply did not restore content")
	}
	list, opErr := s.StashList(repo)
	if opErr != nil || len(list) != 1 {
		t.Fatalf("apply should keep stash entry, got %+v (%v)", list, opErr)
	}

	if err := s.StashDrop(repo, 0); err != nil {
		t.Fatalf("StashDrop: %v", err)
	}
	list, opErr = s.StashList(repo)
	if opErr != nil || len(list) != 0 {
		t.Fatalf("drop should remove stash entry, got %+v (%v)", list, opErr)
	}
}

func TestStashRejectsNegativeIndex(t *testing.T) {
	s := NewService()
	repo := initTestGitRepo(t)
	if err := s.StashPop(repo, -1); err == nil {
		t.Fatal("StashPop(-1) should fail")
	}
	if err := s.StashDrop(repo, -1); err == nil {
		t.Fatal("StashDrop(-1) should fail")
	}
}

func TestStashErrorIncludesGitStderr(t *testing.T) {
	s := NewService()
	repo := initTestGitRepo(t)
	err := s.StashDrop(repo, 3)
	if err == nil || !strings.Contains(err.Error(), "git stash") {
		t.Fatalf("expected git stderr in error, got %v", err)
	}
}
