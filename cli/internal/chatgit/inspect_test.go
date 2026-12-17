package chatgit

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestInspectReportsEveryKindOfChange covers staged hunks, a staged rename,
// unstaged hunks, a deletion and an untracked file in one checkout.
func TestInspectReportsEveryKindOfChange(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{
		"a.txt": tenLines,
		"b.txt": "bee\n",
		"c.txt": "see\n",
	})
	repo.write("a.txt", strings.ReplaceAll(strings.ReplaceAll(tenLines, "two", "TWO"), "nine", "NINE"))
	repo.git("add", "a.txt")
	repo.git("mv", "b.txt", "b2.txt")
	repo.write("a.txt", strings.ReplaceAll(strings.ReplaceAll(repo.read("a.txt"), "five", "FIVE"), "ten", "TEN"))
	repo.remove("c.txt")
	repo.write("new.txt", "fresh\n")

	snapshot := repo.mustInspect()
	wantRoot := filepath.Clean(repo.dir)
	if resolved, err := filepath.EvalSymlinks(wantRoot); err == nil {
		wantRoot = filepath.Clean(resolved)
	}
	assert.Equal(t, wantRoot, snapshot.Root)
	assert.Equal(t, "main", snapshot.Branch)
	assert.Equal(t, repo.head(), snapshot.Head)
	assert.False(t, snapshot.Clean)
	assert.False(t, snapshot.Conflicts)
	assert.False(t, snapshot.Detached)
	assert.False(t, snapshot.Unborn)
	assert.Empty(t, snapshot.Upstream)
	assert.Equal(t, 0, snapshot.Ahead)
	assert.Equal(t, 0, snapshot.Behind)
	assert.Len(t, snapshot.ID, 64)

	staged := repo.changeByID(snapshot, "staged:a.txt")
	assert.Equal(t, SourceStaged, staged.Source)
	assert.Equal(t, KindModified, staged.Kind)
	assert.Equal(t, 2, staged.Additions)
	assert.Equal(t, 2, staged.Deletions)
	require.Len(t, staged.Hunks, 2, "staged hunks are listed for information only")
	assert.Equal(t, 1, staged.Hunks[0].Index)
	assert.Contains(t, staged.Hunks[0].Preview, "two")

	renamed := repo.changeByID(snapshot, "staged:b2.txt")
	assert.Equal(t, KindRenamed, renamed.Kind)
	assert.Equal(t, "b2.txt", renamed.Path)
	assert.Equal(t, "b.txt", renamed.OldPath)

	hunks := findChanges(snapshot, func(change Change) bool {
		return change.Source == SourceUnstaged && strings.HasPrefix(change.ID, "unstaged:a.txt:h")
	})
	require.Len(t, hunks, 2)
	for _, hunk := range hunks {
		require.NotNil(t, hunk.Hunk)
		assert.Equal(t, 1, hunk.Additions)
		assert.Equal(t, 1, hunk.Deletions)
		assert.False(t, hunk.Unsplittable)
		assert.NotEmpty(t, hunk.Hunk.Preview)
	}

	deleted := repo.changeByID(snapshot, "unstaged:c.txt")
	assert.Equal(t, KindDeleted, deleted.Kind)
	assert.Equal(t, SourceUnstaged, deleted.Source)

	untracked := repo.changeByID(snapshot, "untracked:new.txt")
	assert.Equal(t, KindAdded, untracked.Kind)
	assert.Equal(t, SourceUntracked, untracked.Source)
	assert.Equal(t, 1, untracked.Additions)

	seen := make(map[string]bool, len(snapshot.Changes))
	for _, change := range snapshot.Changes {
		require.False(t, seen[change.ID], "duplicate change ID %q", change.ID)
		seen[change.ID] = true
		require.LessOrEqual(t, len(change.Hunks), 32)
		if change.Hunk != nil {
			require.LessOrEqual(t, len(change.Hunk.Preview), maxPreviewBytes+maxPreviewLineBytes)
		}
	}
}

// TestInspectReportsTrackingState covers upstream, ahead and behind.
func TestInspectReportsTrackingState(t *testing.T) {
	fx := newRemoteFixture(t)
	fx.peer.commitFile("b.txt", "b\n", "peer: add b")
	fx.peer.git("push", "-q")
	_, err := Fetch(context.Background(), fx.origin.dir, "")
	require.NoError(t, err)

	behind := fx.origin.mustInspect()
	assert.Equal(t, "origin/main", behind.Upstream)
	assert.Equal(t, 0, behind.Ahead)
	assert.Equal(t, 1, behind.Behind)

	fx.origin.commitFile("c.txt", "c\n", "origin: add c")
	diverged := fx.origin.mustInspect()
	assert.Equal(t, "origin/main", diverged.Upstream)
	assert.Equal(t, 1, diverged.Ahead)
	assert.Equal(t, 1, diverged.Behind)
}

// TestInspectCleanTree covers a checkout with nothing to commit.
func TestInspectCleanTree(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"a.txt": "a\n"})

	snapshot := repo.mustInspect()
	assert.True(t, snapshot.Clean)
	require.NotNil(t, snapshot.Changes)
	assert.Empty(t, snapshot.Changes)

	encoded, err := json.Marshal(snapshot)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"changes":[]`)

	result, commitErr := Commit(context.Background(), repo.dir, snapshot.ID, nil, nil)
	require.NoError(t, commitErr)
	assert.Empty(t, result.Commits)
	assert.Empty(t, result.Remaining)
}

// TestInspectSubdirectoryUsesRepositoryRoot covers a selected subdirectory.
func TestInspectSubdirectoryUsesRepositoryRoot(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"nested/a.txt": "a\n"})
	repo.write("nested/b.txt", "b\n")
	repo.git("add", "-A")

	fromRoot := repo.mustInspect()
	fromSub := mustInspectDir(t, filepath.Join(repo.dir, "nested"))
	assert.Equal(t, fromRoot.Root, fromSub.Root)
	assert.Equal(t, fromRoot.ID, fromSub.ID)
	assert.Contains(t, changeIDs(fromSub), "staged:nested/b.txt")
}

// TestInspectMissingWorktreeAndNotRepository covers both preconditions.
func TestInspectMissingWorktreeAndNotRepository(t *testing.T) {
	_, err := Inspect(context.Background(), "")
	requireKind(t, err, KindMissingWorktree)

	missing := filepath.Join(t.TempDir(), "gone")
	_, err = Inspect(context.Background(), missing)
	requireKind(t, err, KindMissingWorktree)

	plain := t.TempDir()
	if insideRepository(t, plain) {
		t.Skip("the temporary directory already belongs to a git worktree")
	}
	_, err = Inspect(context.Background(), plain)
	requireKind(t, err, KindNotRepository)
}

// TestInspectUnbornBranch covers a repository without a first commit.
func TestInspectUnbornBranch(t *testing.T) {
	repo := newTestRepo(t)
	repo.write("x.txt", "x\n")
	repo.git("add", "x.txt")

	snapshot := repo.mustInspect()
	assert.True(t, snapshot.Unborn)
	assert.Empty(t, snapshot.Head)
	assert.Equal(t, "main", snapshot.Branch)
	change := repo.changeByID(snapshot, "staged:x.txt")
	assert.Equal(t, KindAdded, change.Kind)

	groups := []Group{{Subject: "feat: add x", IDs: []string{"staged:x.txt"}}}
	result, err := Commit(context.Background(), repo.dir, snapshot.ID, groups, nil)
	require.NoError(t, err)
	require.Len(t, result.Commits, 1)
	assert.Equal(t, result.Commits[0].SHA, repo.head())
	assert.Equal(t, "feat: add x", result.Commits[0].Subject)
	assert.Empty(t, result.Remaining)
}

// TestInspectConflictStopsCommit covers an unresolved merge.
func TestInspectConflictStopsCommit(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"f.txt": "base\n"})
	repo.git("checkout", "-q", "-b", "side")
	repo.write("f.txt", "side\n")
	repo.git("commit", "-q", "-am", "side")
	repo.git("checkout", "-q", "main")
	repo.write("f.txt", "main\n")
	repo.git("commit", "-q", "-am", "main")
	cmd := execGit(t, repo.dir, "merge", "side")
	require.Error(t, cmd, "the merge must conflict")

	snapshot := repo.mustInspect()
	assert.True(t, snapshot.Conflicts)
	conflict := repo.changeByID(snapshot, "conflict:f.txt")
	assert.Equal(t, KindUnmerged, conflict.Kind)
	assert.True(t, conflict.Unsplittable)
	require.NotEmpty(t, conflict.Note)

	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "fix: resolve", IDs: []string{"conflict:f.txt"}},
	}, nil)
	requireCommitError(t, result, err, KindConflict)
	assert.Empty(t, result.Commits)
}

// TestSnapshotIDBindsRepositoryState covers the digest contract.
func TestSnapshotIDBindsRepositoryState(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"a.txt": "a\n"})
	repo.write("draft.txt", "one\n")

	first, err := Inspect(context.Background(), repo.dir)
	require.NoError(t, err)
	second, err := Inspect(context.Background(), repo.dir)
	require.NoError(t, err)
	assert.Equal(t, first.ID, second.ID, "inspecting twice must not change the ID")

	repo.write("draft.txt", "one\ntwo\n")
	third, err := Inspect(context.Background(), repo.dir)
	require.NoError(t, err)
	assert.NotEqual(t, first.ID, third.ID, "untracked content is part of the state")

	repo.git("add", "draft.txt")
	fourth, err := Inspect(context.Background(), repo.dir)
	require.NoError(t, err)
	assert.NotEqual(t, third.ID, fourth.ID, "staging is part of the state")

	repo.git("commit", "-q", "-m", "test: draft")
	fifth, err := Inspect(context.Background(), repo.dir)
	require.NoError(t, err)
	assert.NotEqual(t, fourth.ID, fifth.ID, "HEAD is part of the state")
}

// TestInspectReportsUpstreamTracking covers the optional branch tracking fields.
func TestInspectReportsUpstreamTracking(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"a.txt": "a\n"})
	base := repo.head()
	repo.write("a.txt", "local\n")
	repo.git("commit", "-q", "-am", "local")

	repo.git("checkout", "-q", "-b", "peer", base)
	repo.write("b.txt", "remote\n")
	repo.git("add", "-A")
	repo.git("commit", "-q", "-m", "remote")
	remoteHead := repo.head()
	repo.git("checkout", "-q", "main")

	repo.git("update-ref", "refs/remotes/origin/main", remoteHead)
	repo.git("remote", "add", "origin", "https://example.invalid/repo.git")
	repo.git("config", "branch.main.remote", "origin")
	repo.git("config", "branch.main.merge", "refs/heads/main")

	untracked := newTestRepo(t)
	untracked.commitBase(map[string]string{"a.txt": "a\n"})
	plain := untracked.mustInspect()
	assert.Empty(t, plain.Upstream)
	assert.Zero(t, plain.Ahead)
	assert.Zero(t, plain.Behind)

	snapshot := repo.mustInspect()
	assert.Equal(t, "origin/main", snapshot.Upstream)
	assert.Equal(t, 1, snapshot.Ahead)
	assert.Equal(t, 1, snapshot.Behind)
}

// mustInspectDir inspects an arbitrary directory.
func mustInspectDir(t *testing.T, dir string) Snapshot {
	t.Helper()
	snapshot, err := Inspect(context.Background(), dir)
	require.NoError(t, err)
	return snapshot
}
