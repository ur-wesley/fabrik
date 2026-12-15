package export

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

func setupDivergedRepoBranches(t *testing.T) (ctx context.Context, repoA, repoB string) {
	t.Helper()
	ctx = context.Background()
	t.Setenv("FABRIK_DATA_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", "")
	t.Setenv("FABRIK_CANVAS_DIR", "")

	bare := filepath.Join(t.TempDir(), "remote.git")
	mustGit(t, filepath.Dir(bare), "init", "--bare", bare)
	mustGit(t, bare, "symbolic-ref", "HEAD", "refs/heads/main")

	repoA = newTestGitRepo(t)
	writeSyncConfig(t, repoA, "", true, false, false, true)
	mustGit(t, repoA, "add", ".fabrik/config.toml")
	mustGit(t, repoA, "commit", "-m", "sync config")
	mustGit(t, repoA, "remote", "add", "origin", bare)
	mustGit(t, repoA, "push", "origin", "main")

	createExportedIssue(t, ctx, repoA, "base issue")
	mustGit(t, repoA, "add", ".fabrik/export/issues.jsonl")
	mustGit(t, repoA, "commit", "-m", "base snapshot")
	mustGit(t, repoA, "push", "origin", "main")

	repoB = filepath.Join(t.TempDir(), "repoB")
	mustGit(t, filepath.Dir(repoB), "clone", bare, repoB)
	mustGit(t, repoB, "config", "user.name", "Test")
	mustGit(t, repoB, "config", "user.email", "test@example.com")

	// Advance A and push.
	createExportedIssue(t, ctx, repoA, "issue from A")
	mustGit(t, repoA, "add", ".fabrik/export/issues.jsonl")
	mustGit(t, repoA, "commit", "-m", "issue from A")
	mustGit(t, repoA, "push", "origin", "main")

	// Advance B without pulling: the next pull/push must merge semantically.
	createExportedIssue(t, ctx, repoB, "issue from B")
	mustGit(t, repoB, "add", ".fabrik/export/issues.jsonl")
	mustGit(t, repoB, "commit", "-m", "issue from B")
	return ctx, repoA, repoB
}

func storeTitles(t *testing.T, ctx context.Context, repo string) []string {
	t.Helper()
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	defer st.Close()
	list, err := st.List(ctx, "")
	require.NoError(t, err)
	out := make([]string, 0, len(list))
	for _, iss := range list {
		out = append(out, iss.Title)
	}
	return out
}

func TestSyncRepoPullResolvesJSONLConflictSemantically(t *testing.T) {
	ctx, repoA, repoB := setupDivergedRepoBranches(t)

	res, err := SyncRepoPull(ctx, repoB)
	require.NoError(t, err)
	assert.True(t, res.Pulled)

	body, err := os.ReadFile(filepath.Join(repoB, ".fabrik", "export", "issues.jsonl"))
	require.NoError(t, err)
	assert.NotContains(t, string(body), "<<<<<<<", "conflict markers must not remain")
	assert.Empty(t, mustGit(t, repoB, "status", "--porcelain"))

	titles := storeTitles(t, ctx, repoB)
	assert.Contains(t, titles, "base issue")
	assert.Contains(t, titles, "issue from A")
	assert.Contains(t, titles, "issue from B")

	pushed, err := SyncRepoPush(ctx, repoB)
	require.NoError(t, err)
	assert.True(t, pushed.Pushed)

	pulledA, err := SyncRepoPull(ctx, repoA)
	require.NoError(t, err)
	_ = pulledA
	titlesA := storeTitles(t, ctx, repoA)
	assert.Contains(t, titlesA, "issue from B")
}

func TestSyncBranchPushMergesRemoteSnapshotBeforeExport(t *testing.T) {
	ctx := context.Background()
	t.Setenv("FABRIK_DATA_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", "")
	t.Setenv("FABRIK_CANVAS_DIR", "")

	bare := filepath.Join(t.TempDir(), "remote.git")
	mustGit(t, filepath.Dir(bare), "init", "--bare", bare)
	mustGit(t, bare, "symbolic-ref", "HEAD", "refs/heads/main")

	repoA := newTestGitRepo(t)
	writeSyncConfig(t, repoA, "fabrik-sync", true, false, false, true)
	mustGit(t, repoA, "add", ".fabrik/config.toml")
	mustGit(t, repoA, "commit", "-m", "sync config")
	mustGit(t, repoA, "remote", "add", "origin", bare)
	mustGit(t, repoA, "push", "origin", "main")

	repoB := filepath.Join(t.TempDir(), "repoB")
	mustGit(t, filepath.Dir(repoB), "clone", bare, repoB)
	require.NoError(t, os.WriteFile(filepath.Join(repoB, ".fabrik", "issues.db"), nil, 0o600))

	issueA := createIssueOnly(t, ctx, repoA, "branch issue A")
	pushA, err := SyncRepoPush(ctx, repoA)
	require.NoError(t, err)
	assert.True(t, pushA.Pushed)

	issueB := createIssueOnly(t, ctx, repoB, "branch issue B")
	pushB, err := SyncRepoPush(ctx, repoB)
	require.NoError(t, err)
	assert.True(t, pushB.Pushed)

	// B's push sits on top of remote A and must still carry A's issue.
	pullA, err := SyncRepoPull(ctx, repoA)
	require.NoError(t, err)
	_ = pullA
	stA, err := issuestore.Open(ctx, repoA)
	require.NoError(t, err)
	defer stA.Close()
	_, err = stA.Get(ctx, issueA)
	require.NoError(t, err)
	_, err = stA.Get(ctx, issueB)
	require.NoError(t, err)
}

func TestSyncRepoPushResolvesNonFastForwardSemantically(t *testing.T) {
	ctx, repoA, repoB := setupDivergedRepoBranches(t)

	res, err := SyncRepoPush(ctx, repoB)
	require.NoError(t, err)
	assert.True(t, res.Pushed)

	body, err := os.ReadFile(filepath.Join(repoB, ".fabrik", "export", "issues.jsonl"))
	require.NoError(t, err)
	assert.NotContains(t, string(body), "<<<<<<<")
	assert.Empty(t, mustGit(t, repoB, "status", "--porcelain"))

	titles := storeTitles(t, ctx, repoB)
	assert.Contains(t, titles, "issue from A")
	assert.Contains(t, titles, "issue from B")

	pulledA, err := SyncRepoPull(ctx, repoA)
	require.NoError(t, err)
	assert.True(t, pulledA.Pulled)
	titlesA := storeTitles(t, ctx, repoA)
	assert.Contains(t, titlesA, "issue from B")
}

func TestGlobalSyncPushResolvesNonFastForwardSemantically(t *testing.T) {
	ctx := context.Background()
	bare := filepath.Join(t.TempDir(), "global.git")
	mustGit(t, filepath.Dir(bare), "init", "--bare", bare)
	mustGit(t, bare, "symbolic-ref", "HEAD", "refs/heads/main")

	data1 := t.TempDir()
	data2 := t.TempDir()
	setData := func(dir string) {
		t.Setenv("FABRIK_DATA_DIR", dir)
		t.Setenv("FABRIK_MEMORY_DIR", "")
		t.Setenv("FABRIK_CANVAS_DIR", "")
	}

	setData(data1)
	_, err := memory.Save(ctx, memory.SaveOptions{Title: "base obs", Body: "base", Kind: "decision"})
	require.NoError(t, err)
	_, err = GlobalSyncInit(ctx, bare, filepath.Join(data1, "global-sync"))
	require.NoError(t, err)
	_, err = GlobalSyncPush(ctx)
	require.NoError(t, err)

	setData(data2)
	_, err = GlobalSyncInit(ctx, bare, filepath.Join(data2, "global-sync"))
	require.NoError(t, err)
	_, err = GlobalSyncPull(ctx)
	require.NoError(t, err)
	_, err = memory.Save(ctx, memory.SaveOptions{Title: "m2 obs", Body: "m2", Kind: "decision"})
	require.NoError(t, err)

	setData(data1)
	_, err = memory.Save(ctx, memory.SaveOptions{Title: "m1 obs", Body: "m1", Kind: "decision"})
	require.NoError(t, err)
	_, err = GlobalSyncPush(ctx)
	require.NoError(t, err)

	setData(data2)
	pushRes, err := GlobalSyncPush(ctx)
	require.NoError(t, err)
	assert.True(t, pushRes.Pushed)
	list, err := memory.List(ctx, memory.ListOptions{Limit: 20})
	require.NoError(t, err)
	titles := make([]string, 0, len(list.Observations))
	for _, o := range list.Observations {
		titles = append(titles, o.Title)
	}
	assert.Contains(t, titles, "base obs")
	assert.Contains(t, titles, "m1 obs")
	assert.Contains(t, titles, "m2 obs")

	setData(data1)
	_, err = GlobalSyncPull(ctx)
	require.NoError(t, err)
	list, err = memory.List(ctx, memory.ListOptions{Limit: 20})
	require.NoError(t, err)
	foundM2 := false
	for _, o := range list.Observations {
		if o.Title == "m2 obs" {
			foundM2 = true
		}
	}
	assert.True(t, foundM2, "machine one must receive machine two's observation")
}

func TestGlobalSyncPullResolvesJSONLConflictSemantically(t *testing.T) {
	ctx := context.Background()
	bare := filepath.Join(t.TempDir(), "global.git")
	mustGit(t, filepath.Dir(bare), "init", "--bare", bare)
	mustGit(t, bare, "symbolic-ref", "HEAD", "refs/heads/main")

	data1 := t.TempDir()
	data2 := t.TempDir()
	setData := func(dir string) {
		t.Setenv("FABRIK_DATA_DIR", dir)
		t.Setenv("FABRIK_MEMORY_DIR", "")
		t.Setenv("FABRIK_CANVAS_DIR", "")
	}

	setData(data1)
	_, err := memory.Save(ctx, memory.SaveOptions{Title: "base observation", Body: "base", Kind: "decision"})
	require.NoError(t, err)
	_, err = GlobalSyncInit(ctx, bare, filepath.Join(data1, "global-sync"))
	require.NoError(t, err)
	_, err = GlobalSyncPush(ctx)
	require.NoError(t, err)

	setData(data2)
	_, err = GlobalSyncInit(ctx, bare, filepath.Join(data2, "global-sync"))
	require.NoError(t, err)
	_, err = GlobalSyncPull(ctx)
	require.NoError(t, err)
	_, err = memory.Save(ctx, memory.SaveOptions{Title: "machine two observation", Body: "m2", Kind: "decision"})
	require.NoError(t, err)

	setData(data1)
	_, err = memory.Save(ctx, memory.SaveOptions{Title: "machine one observation", Body: "m1", Kind: "decision"})
	require.NoError(t, err)
	_, err = GlobalSyncPush(ctx)
	require.NoError(t, err)

	setData(data2)
	res, err := GlobalSyncPull(ctx)
	require.NoError(t, err)
	assert.True(t, res.Pulled)
	snapshot, err := os.ReadFile(filepath.Join(data2, "global-sync", "memory", "observations.jsonl"))
	require.NoError(t, err)
	assert.NotContains(t, string(snapshot), "<<<<<<<")

	list, err := memory.List(ctx, memory.ListOptions{Limit: 20})
	require.NoError(t, err)
	titles := make([]string, 0, len(list.Observations))
	for _, o := range list.Observations {
		titles = append(titles, o.Title)
	}
	assert.Contains(t, titles, "base observation")
	assert.Contains(t, titles, "machine one observation")
	assert.Contains(t, titles, "machine two observation")

	pushRes, err := GlobalSyncPush(ctx)
	require.NoError(t, err)
	assert.True(t, pushRes.Pushed)
}
