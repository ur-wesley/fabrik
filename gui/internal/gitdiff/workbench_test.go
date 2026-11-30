package gitdiff

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// initRepoWithRemote returns a repo with one commit on "main" pushed to a bare
// "origin" remote, plus the remote path.
func initRepoWithRemote(t *testing.T) (repo, remote string) {
	t.Helper()
	repo = initEmptyTestRepo(t)
	runTestGit(t, repo, "checkout", "-b", "main")
	commitFile(t, repo, "a.txt", "one\n", "first")
	remote = t.TempDir()
	runTestGit(t, remote, "init", "--bare")
	runTestGit(t, repo, "remote", "add", "origin", remote)
	runTestGit(t, repo, "push", "-u", "origin", "main")
	return repo, remote
}

func cloneRemote(t *testing.T, remote string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "clone")
	runTestGit(t, filepath.Dir(dir), "clone", "--branch", "main", remote, dir)
	runTestGit(t, dir, "config", "user.email", "other@example.com")
	runTestGit(t, dir, "config", "user.name", "Other")
	runTestGit(t, dir, "config", "commit.gpgsign", "false")
	return dir
}

func TestSanitizedRemotes(t *testing.T) {
	repo := initEmptyTestRepo(t)
	runTestGit(t, repo, "remote", "add", "origin", "https://user:secret@example.com/o/r.git")
	runTestGit(t, repo, "remote", "add", "up", "git@example.com:o/r.git")
	remotes, err := NewService().Remotes(repo)
	if err != nil {
		t.Fatalf("Remotes: %v", err)
	}
	if len(remotes) != 2 || remotes[0].Name != "origin" || remotes[1].Name != "up" {
		t.Fatalf("unexpected remotes %+v", remotes)
	}
	if strings.Contains(remotes[0].FetchURL, "secret") || strings.Contains(remotes[0].PushURL, "user") {
		t.Fatalf("credentials leaked: %+v", remotes[0])
	}
	if remotes[0].FetchURL != "https://example.com/o/r.git" {
		t.Fatalf("fetch url = %q", remotes[0].FetchURL)
	}
	if remotes[1].PushURL != "git@example.com:o/r.git" {
		t.Fatalf("scp url changed: %q", remotes[1].PushURL)
	}
}

func TestCommitAndAmend(t *testing.T) {
	svc := NewService()
	repo := initEmptyTestRepo(t)

	if err := svc.Commit(repo, "  ", false); err == nil {
		t.Fatal("expected empty message error")
	}
	if err := svc.Commit(repo, "", true); err == nil || !strings.Contains(err.Error(), "nothing to amend") {
		t.Fatalf("expected nothing-to-amend error, got %v", err)
	}
	if msg, err := svc.LastCommitMessage(repo); err != nil || msg != "" {
		t.Fatalf("empty repo LastCommitMessage = %q, %v", msg, err)
	}

	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := svc.Commit(repo, "nothing staged", false); err == nil {
		t.Fatal("expected git error when nothing is staged")
	}
	runTestGit(t, repo, "add", "a.txt")
	if err := svc.Commit(repo, "first\n\nbody line", false); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	msg, err := svc.LastCommitMessage(repo)
	if err != nil || msg != "first\n\nbody line" {
		t.Fatalf("LastCommitMessage = %q, %v", msg, err)
	}

	if err := os.WriteFile(filepath.Join(repo, "b.txt"), []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, repo, "add", "b.txt")
	if err := svc.Commit(repo, "", true); err != nil {
		t.Fatalf("amend --no-edit: %v", err)
	}
	if n := strings.TrimSpace(runTestGit(t, repo, "rev-list", "--count", "HEAD")); n != "1" {
		t.Fatalf("amend created a new commit, count=%s", n)
	}
	if err := svc.Commit(repo, "renamed", true); err != nil {
		t.Fatalf("amend with message: %v", err)
	}
	if msg, err := svc.LastCommitMessage(repo); err != nil {
		t.Fatalf("LastCommitMessage: %v", err)
	} else if msg != "renamed" {
		t.Fatalf("amended message = %q", msg)
	}
	files := runTestGit(t, repo, "show", "--name-only", "--format=", "HEAD")
	if !strings.Contains(files, "a.txt") || !strings.Contains(files, "b.txt") {
		t.Fatalf("amended commit files = %q", files)
	}
}

// newBranchRepo creates a repo with a remote plus feature/x and topic branches checked out to topic.
func newBranchRepo(t *testing.T) (*Service, string, string) {
	t.Helper()
	svc := NewService()
	repo, remote := initRepoWithRemote(t)
	if err := svc.CreateBranch(repo, "feature/x", "", false); err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	if err := svc.CreateBranch(repo, "topic", "", true); err != nil {
		t.Fatalf("CreateBranch checkout: %v", err)
	}
	return svc, repo, remote
}

func TestBranchCreateValidation(t *testing.T) {
	svc := NewService()
	repo, _ := initRepoWithRemote(t)

	if err := svc.CreateBranch(repo, "feature/x", "", false); err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	if err := svc.CreateBranch(repo, "bad..name", "", false); err == nil {
		t.Fatal("expected invalid branch name error")
	}
	if err := svc.CreateBranch(repo, "-f", "", false); err == nil {
		t.Fatal("expected option-like name to be rejected")
	}
	if err := svc.CreateBranch(repo, "topic", "", true); err != nil {
		t.Fatalf("CreateBranch checkout: %v", err)
	}
}

func TestBranchesList(t *testing.T) {
	svc, repo, _ := newBranchRepo(t)

	list, opErr := svc.Branches(repo)
	if opErr != nil {
		t.Fatalf("Branches: %v", opErr)
	}
	if list.Current != "topic" || list.Detached {
		t.Fatalf("current = %q detached=%v", list.Current, list.Detached)
	}
	names := []string{}
	for _, b := range list.Local {
		names = append(names, b.Name)
	}
	if strings.Join(names, ",") != "feature/x,main,topic" {
		t.Fatalf("local branches = %v", names)
	}
	if len(list.Remote) != 1 || list.Remote[0].Name != "origin/main" || !list.Remote[0].Remote {
		t.Fatalf("remote branches = %+v", list.Remote)
	}
}

func TestBranchRemoteTracking(t *testing.T) {
	svc, repo, remote := newBranchRepo(t)

	// Remote-only branch: switching creates a tracking local branch.
	other := cloneRemote(t, remote)
	runTestGit(t, other, "checkout", "-b", "shared")
	commitFile(t, other, "s.txt", "s\n", "shared work")
	runTestGit(t, other, "push", "-u", "origin", "shared")
	if err := svc.Fetch(repo, ""); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if err := svc.SwitchBranch(repo, "origin/shared"); err != nil {
		t.Fatalf("SwitchBranch remote: %v", err)
	}
	list, opErr := svc.Branches(repo)
	if opErr != nil {
		t.Fatalf("Branches: %v", opErr)
	}
	var shared *Branch
	for i := range list.Local {
		if list.Local[i].Name == "shared" {
			shared = &list.Local[i]
		}
	}
	if shared == nil || shared.Upstream != "origin/shared" || !shared.Current {
		t.Fatalf("tracking branch = %+v", shared)
	}
}

func TestBranchSwitch(t *testing.T) {
	svc, repo, _ := newBranchRepo(t)

	if err := svc.SwitchBranch(repo, "main"); err != nil {
		t.Fatalf("SwitchBranch main: %v", err)
	}
	if err := svc.SwitchBranch(repo, "nope"); err == nil {
		t.Fatal("expected unknown branch error")
	}
}

func TestBranchDelete(t *testing.T) {
	svc, repo, _ := newBranchRepo(t)

	// Merged branch deletes without force; an unmerged one needs force.
	if err := svc.DeleteBranch(repo, "feature/x", false); err != nil {
		t.Fatalf("DeleteBranch merged: %v", err)
	}
	runTestGit(t, repo, "checkout", "-b", "local-only")
	commitFile(t, repo, "l.txt", "l\n", "local work")
	runTestGit(t, repo, "checkout", "main")
	if err := svc.DeleteBranch(repo, "local-only", false); err == nil {
		t.Fatal("expected not-fully-merged error")
	}
	if err := svc.DeleteBranch(repo, "local-only", true); err != nil {
		t.Fatalf("force DeleteBranch: %v", err)
	}
	if err := svc.DeleteBranch(repo, "main", true); err == nil {
		t.Fatal("expected error deleting the current branch")
	}
	if err := svc.DeleteBranch(repo, "--all", true); err == nil {
		t.Fatal("expected option-like name to be rejected")
	}
}

func TestBranchesDetachedAndUnborn(t *testing.T) {
	svc := NewService()
	empty := initEmptyTestRepo(t)
	list, err := svc.Branches(empty)
	if err != nil {
		t.Fatalf("Branches unborn: %v", err)
	}
	if list.Detached || list.Current == "" || len(list.Local) != 0 {
		t.Fatalf("unborn list = %+v", list)
	}

	repo, _ := initRepoWithRemote(t)
	runTestGit(t, repo, "checkout", "--detach", "HEAD")
	list, err = svc.Branches(repo)
	if err != nil {
		t.Fatalf("Branches detached: %v", err)
	}
	if !list.Detached || list.Current != "" {
		t.Fatalf("detached list = %+v", list)
	}
	if err := svc.Push(repo, false); err == nil || !strings.Contains(err.Error(), "detached") {
		t.Fatalf("expected detached push error, got %v", err)
	}
}

func TestParseTrack(t *testing.T) {
	cases := []struct {
		in            string
		ahead, behind int
		gone          bool
	}{
		{"", 0, 0, false},
		{"[ahead 2]", 2, 0, false},
		{"[behind 3]", 0, 3, false},
		{"[ahead 1, behind 4]", 1, 4, false},
		{"[gone]", 0, 0, true},
	}
	for _, c := range cases {
		a, b, g := parseTrack(c.in)
		if a != c.ahead || b != c.behind || g != c.gone {
			t.Errorf("parseTrack(%q) = %d,%d,%v", c.in, a, b, g)
		}
	}
}

func TestPushPullFetch(t *testing.T) {
	svc := NewService()
	repo, remote := initRepoWithRemote(t)

	// New branch without upstream: push sets origin upstream.
	runTestGit(t, repo, "checkout", "-b", "fresh")
	commitFile(t, repo, "f.txt", "f\n", "fresh")
	if err := svc.Push(repo, false); err != nil {
		t.Fatalf("Push new branch: %v", err)
	}
	st, opErr := svc.RepoStatus(repo)
	if opErr != nil || st.Upstream != "origin/fresh" || st.Ahead != 0 {
		t.Fatalf("after push status = %+v, %v", st, opErr)
	}

	// Someone else pushes to main; fetch shows behind, pull fast-forwards.
	runTestGit(t, repo, "checkout", "main")
	other := cloneRemote(t, remote)
	commitFile(t, other, "o.txt", "o\n", "other work")
	runTestGit(t, other, "push", "origin", "main")
	if err := svc.Fetch(repo, "origin"); err != nil {
		t.Fatalf("Fetch origin: %v", err)
	}
	if err := svc.Fetch(repo, "missing"); err == nil {
		t.Fatal("expected unknown remote error")
	}
	st, opErr = svc.RepoStatus(repo)
	if opErr != nil {
		t.Fatalf("RepoStatus: %v", opErr)
	}
	if st.Behind != 1 {
		t.Fatalf("behind = %d", st.Behind)
	}
	if err := svc.Pull(repo); err != nil {
		t.Fatalf("Pull: %v", err)
	}
	st, opErr = svc.RepoStatus(repo)
	if opErr != nil {
		t.Fatalf("RepoStatus: %v", opErr)
	}
	if st.Behind != 0 || st.Ahead != 0 {
		t.Fatalf("after pull +%d -%d", st.Ahead, st.Behind)
	}

	// Rewrite a pushed commit: plain push is rejected, force-with-lease works.
	if err := os.WriteFile(filepath.Join(repo, "o.txt"), []byte("rewritten\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, repo, "add", "o.txt")
	if err := svc.Commit(repo, "rewritten", true); err != nil {
		t.Fatalf("amend: %v", err)
	}
	if err := svc.Push(repo, false); err == nil {
		t.Fatal("expected non-fast-forward rejection")
	}
	if err := svc.Push(repo, true); err != nil {
		t.Fatalf("force push: %v", err)
	}
	remoteMsg := strings.TrimSpace(runTestGit(t, remote, "log", "-1", "--format=%s", "main"))
	if remoteMsg != "rewritten" {
		t.Fatalf("remote head = %q", remoteMsg)
	}
}

func TestSyncWithoutRemote(t *testing.T) {
	svc := NewService()
	repo := initEmptyTestRepo(t)
	commitFile(t, repo, "a.txt", "a\n", "first")
	if err := svc.Fetch(repo, ""); err == nil || !strings.Contains(err.Error(), "no remote") {
		t.Fatalf("Fetch err = %v", err)
	}
	if err := svc.Push(repo, false); err == nil || !strings.Contains(err.Error(), "no remote") {
		t.Fatalf("Push err = %v", err)
	}
}

// singleHunkPatch mirrors the frontend's buildHunkPatch: the file header up to
// the first "@@" plus exactly one hunk.
func singleHunkPatch(t *testing.T, raw string, hunkIndex int) string {
	t.Helper()
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	var header []string
	var hunks [][]string
	for _, l := range lines {
		if strings.HasPrefix(l, "@@") {
			hunks = append(hunks, []string{l})
			continue
		}
		if len(hunks) == 0 {
			header = append(header, l)
			continue
		}
		hunks[len(hunks)-1] = append(hunks[len(hunks)-1], l)
	}
	if hunkIndex >= len(hunks) {
		t.Fatalf("want hunk %d, diff has %d:\n%s", hunkIndex, len(hunks), raw)
	}
	return strings.Join(append(header, hunks[hunkIndex]...), "\n") + "\n"
}

func TestHunkStageUnstageDiscard(t *testing.T) {
	svc := NewService()
	repo := initEmptyTestRepo(t)
	var orig []string
	for i := 1; i <= 30; i++ {
		orig = append(orig, "line "+strings.Repeat("x", i%5)+string(rune('a'+i%26)))
	}
	commitFile(t, repo, "f.txt", strings.Join(orig, "\n")+"\n", "base")

	changed := append([]string{}, orig...)
	changed[1] = "TOP CHANGE"
	changed[27] = "BOTTOM CHANGE"
	path := filepath.Join(repo, "f.txt")
	if err := os.WriteFile(path, []byte(strings.Join(changed, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	snap, opErr := svc.GetDiff(repo, "unstaged", false)
	if opErr != nil {
		t.Fatal(opErr)
	}
	// Stage only the bottom hunk.
	if err := svc.ApplyPatch(repo, singleHunkPatch(t, snap.RawDiff, 1), true, false); err != nil {
		t.Fatalf("stage hunk: %v", err)
	}
	cached := runTestGit(t, repo, "diff", "--cached")
	if !strings.Contains(cached, "+BOTTOM CHANGE") || strings.Contains(cached, "TOP CHANGE") {
		t.Fatalf("staged diff = %s", cached)
	}

	// Unstage it again from the staged diff.
	staged, opErr := svc.GetDiff(repo, "staged", false)
	if opErr != nil {
		t.Fatal(opErr)
	}
	if err := svc.ApplyPatch(repo, singleHunkPatch(t, staged.RawDiff, 0), true, true); err != nil {
		t.Fatalf("unstage hunk: %v", err)
	}
	if out := runTestGit(t, repo, "diff", "--cached"); strings.TrimSpace(out) != "" {
		t.Fatalf("expected empty index diff, got %s", out)
	}

	// Discard only the top hunk in the working tree.
	snap, opErr = svc.GetDiff(repo, "unstaged", false)
	if opErr != nil {
		t.Fatal(opErr)
	}
	if err := svc.ApplyPatch(repo, singleHunkPatch(t, snap.RawDiff, 0), false, true); err != nil {
		t.Fatalf("discard hunk: %v", err)
	}
	data, opErr := os.ReadFile(path)
	if opErr != nil {
		t.Fatal(opErr)
	}
	if strings.Contains(string(data), "TOP CHANGE") || !strings.Contains(string(data), "BOTTOM CHANGE") {
		t.Fatalf("working tree after discard:\n%s", data)
	}
}

func TestStagedSummary(t *testing.T) {
	svc := NewService()
	ctx := context.Background()
	repo := initEmptyTestRepo(t)

	sum, opErr := svc.StagedSummaryContext(ctx, repo)
	if opErr != nil || !sum.Empty {
		t.Fatalf("empty repo summary = %+v, %v", sum, opErr)
	}

	commitFile(t, repo, "a.txt", "one\n", "feat: first")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "go.sum"), []byte(strings.Repeat("lock\n", 50)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "unstaged.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, repo, "add", "a.txt", "go.sum")

	sum, opErr = svc.StagedSummaryContext(ctx, repo)
	if opErr != nil {
		t.Fatalf("StagedSummary: %v", opErr)
	}
	if sum.Empty || sum.Truncated {
		t.Fatalf("flags = %+v", sum)
	}
	if !strings.Contains(sum.Diff, "+two") || strings.Contains(sum.Diff, "lock") {
		t.Fatalf("diff should hold a.txt but not the lock file:\n%s", sum.Diff)
	}
	if !strings.Contains(sum.Stat, "go.sum") || !strings.Contains(sum.Stat, "a.txt") {
		t.Fatalf("stat should list every staged file:\n%s", sum.Stat)
	}
	if strings.Contains(sum.Stat+sum.Diff, "unstaged.txt") {
		t.Fatal("unstaged files must not be included")
	}
	if len(sum.RecentSubjects) != 1 || sum.RecentSubjects[0] != "feat: first" || sum.Branch == "" {
		t.Fatalf("context = branch %q subjects %v", sum.Branch, sum.RecentSubjects)
	}

	// Only a lock file staged: fall back to the plain diff.
	runTestGit(t, repo, "reset", "-q", "HEAD", "--", "a.txt")
	sum, opErr = svc.StagedSummaryContext(ctx, repo)
	if opErr != nil || !strings.Contains(sum.Diff, "+lock") {
		t.Fatalf("lock-only diff = %q, %v", sum.Diff, opErr)
	}

	// Large diffs are cut on a line boundary.
	runTestGit(t, repo, "reset", "-q")
	big := strings.Repeat("a fairly long line of generated content\n", 3000)
	if err := os.WriteFile(filepath.Join(repo, "big.txt"), []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, repo, "add", "big.txt")
	sum, opErr = svc.StagedSummaryContext(ctx, repo)
	if opErr != nil || !sum.Truncated || len(sum.Diff) > maxSummaryDiffBytes || strings.HasSuffix(sum.Diff, "lin") {
		t.Fatalf("truncation: truncated=%v len=%d err=%v", sum.Truncated, len(sum.Diff), opErr)
	}
}
