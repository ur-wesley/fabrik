package chatgit

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// divergedRepo builds a repository with one unstaged line change per file and
// returns the repository and its first inspection.
func divergedRepo(t *testing.T, files ...string) (*testRepo, Snapshot) {
	t.Helper()
	repo := newTestRepo(t)
	base := make(map[string]string, len(files))
	for _, name := range files {
		base[name] = tenLines
	}
	repo.commitBase(base)
	for _, name := range files {
		repo.write(name, strings.Replace(tenLines, "two", "TWO", 1))
	}
	return repo, repo.mustInspect()
}

// TestCommitStopsWhenHeadMovesBetweenGroups covers a HEAD move after the first
// group: the second group must not be committed on the new history.
func TestCommitStopsWhenHeadMovesBetweenGroups(t *testing.T) {
	repo, snapshot := divergedRepo(t, "a.txt", "b.txt")
	aHunk := hunkIDFor(t, snapshot, "a.txt")
	bHunk := hunkIDFor(t, snapshot, "b.txt")

	calls := 0
	beforeEach := func() error {
		calls++
		if calls == 2 {
			// Another writer commits while the second group waits.
			repo.write("intruder.txt", "intruder\n")
			repo.git("add", "intruder.txt")
			repo.git("commit", "-q", "-m", "chore: intruder")
		}
		return nil
	}
	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "feat: rename two in a", IDs: []string{aHunk}},
		{Subject: "feat: rename two in b", IDs: []string{bHunk}},
	}, beforeEach)
	requireCommitError(t, result, err, KindStaleSnapshot)
	require.Len(t, result.Commits, 1)
	assert.Equal(t, "feat: rename two in a", result.Commits[0].Subject)
	assert.Equal(t, 3, commitCount(t, repo), "only the moved HEAD's commit may follow the first group")
	assert.NotEqual(t, result.Commits[0].SHA, repo.head())
	assert.NotContains(t, repo.git("log", "--format=%s"), "feat: rename two in b")
	assert.Equal(t, []string{bHunk}, result.Remaining)
	assert.Empty(t, repo.stagedPaths(), "the stopped group must not stay staged")
	assert.Equal(t, tenLinesWith("two", "TWO"), repo.read("b.txt"), "the stopped group's content is intact")
	assert.Contains(t, repo.status(), "b.txt")
}

// TestCommitStopsWhenBranchSwitchesBetweenGroups covers a switch to another
// branch at the same commit after the first group.
func TestCommitStopsWhenBranchSwitchesBetweenGroups(t *testing.T) {
	repo, snapshot := divergedRepo(t, "a.txt", "b.txt")
	aHunk := hunkIDFor(t, snapshot, "a.txt")
	bHunk := hunkIDFor(t, snapshot, "b.txt")

	calls := 0
	beforeEach := func() error {
		calls++
		if calls == 2 {
			repo.git("checkout", "-q", "-b", "other")
		}
		return nil
	}
	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "feat: rename two in a", IDs: []string{aHunk}},
		{Subject: "feat: rename two in b", IDs: []string{bHunk}},
	}, beforeEach)
	requireCommitError(t, result, err, KindStaleSnapshot)
	require.Len(t, result.Commits, 1)
	assert.Equal(t, "other", repo.git("rev-parse", "--abbrev-ref", "HEAD"))
	assert.Equal(t, 2, commitCount(t, repo), "the second group must not be committed")
	assert.Equal(t, []string{bHunk}, result.Remaining)
	assert.Empty(t, repo.stagedPaths())
	assert.Equal(t, tenLinesWith("two", "TWO"), repo.read("b.txt"))
}

// TestCommitStopsWhenRemainingChangeIsEdited covers an edit to a change that
// waits for a later group: the approved grouping no longer describes the tree.
func TestCommitStopsWhenRemainingChangeIsEdited(t *testing.T) {
	repo, snapshot := divergedRepo(t, "a.txt", "b.txt", "c.txt")
	aHunk := hunkIDFor(t, snapshot, "a.txt")
	bHunk := hunkIDFor(t, snapshot, "b.txt")

	calls := 0
	beforeEach := func() error {
		calls++
		if calls == 2 {
			repo.write("c.txt", "see three\n")
		}
		return nil
	}
	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "feat: rename two in a", IDs: []string{aHunk}},
		{Subject: "feat: rename two in b", IDs: []string{bHunk}},
		{Subject: "feat: rename two in c", IDs: []string{hunkIDFor(t, snapshot, "c.txt")}},
	}, beforeEach)
	requireCommitError(t, result, err, KindStaleSnapshot)
	require.Len(t, result.Commits, 1)
	assert.Equal(t, 2, commitCount(t, repo), "the unapproved checkout must stop before group two")
	require.Len(t, result.Remaining, 2)
	assert.NotContains(t, result.Remaining, aHunk)
	assert.Equal(t, "see three\n", repo.read("c.txt"), "the edited change is untouched")
	assert.Contains(t, repo.status(), "c.txt")
}

// TestCommitReportsCommitWithUnexpectedTree covers a hook that changes the tree
// Git records: the commit is real, so it is reported, not rolled back.
func TestCommitReportsCommitWithUnexpectedTree(t *testing.T) {
	repo, snapshot := divergedRepo(t, "a.txt", "b.txt")
	repo.git("add", "b.txt")
	snapshot = repo.mustInspect()
	aHunk := hunkIDFor(t, snapshot, "a.txt")
	repo.writeHook("pre-commit", "#!/bin/sh\necho extra > extra.txt\ngit add extra.txt\n")

	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "feat: rename two", IDs: []string{aHunk}},
	}, nil)
	typed := requireTypedKind(t, err, KindCommit)
	require.Len(t, result.Commits, 1, "a commit that landed is reported")
	assert.Equal(t, repo.head(), result.Commits[0].SHA)
	assert.Equal(t, 2, commitCount(t, repo), "history is kept, not rewritten")
	assert.Contains(t, typed.Message, "tree")
	assert.Contains(t, repo.git("ls-tree", "--name-only", "HEAD"), "extra.txt")
	assert.Contains(t, repo.stagedPaths(), "b.txt", "unrelated staging is untouched")
}

// TestCommitPostCommitHookFailureKeepsTheCommit covers a hook that reports
// failure after Git created the commit.
func TestCommitPostCommitHookFailureKeepsTheCommit(t *testing.T) {
	repo, snapshot := divergedRepo(t, "a.txt")
	repo.writeHook("post-commit", "#!/bin/sh\necho warning >&2\nexit 1\n")

	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "feat: rename two", IDs: []string{hunkIDFor(t, snapshot, "a.txt")}},
	}, nil)
	require.NoError(t, err)
	require.Len(t, result.Commits, 1)
	assert.Equal(t, repo.head(), result.Commits[0].SHA)
	assert.Empty(t, result.Remaining)
	assert.Empty(t, repo.status())
}
