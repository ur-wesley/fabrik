package export

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
	defer func() { assert.NoError(t, st.Close()) }()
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
	parents := strings.Fields(mustGit(t, repoB, "rev-list", "--parents", "-n", "1", "HEAD"))
	assert.GreaterOrEqual(t, len(parents), 3, "semantic conflict resolution must create a merge commit")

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
	defer func() { assert.NoError(t, stA.Close()) }()
	_, err = stA.Get(ctx, issueA)
	require.NoError(t, err)
	_, err = stA.Get(ctx, issueB)
	require.NoError(t, err)
}

func TestSyncRepoPullPreservesUnimportedHeadSnapshotRecords(t *testing.T) {
	ctx, repoA, repoB := setupDivergedRepoBranches(t)

	// Add a committed HEAD snapshot record that B's local SQLite has never
	// imported; semantic resolution must import HEAD before re-exporting.
	headLine := `{"id":"f-aaaaaaaaaaaaaaaa","title":"head only issue","body":"head","status":"open",` +
		`"priority":2,"kind":"task","created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}`
	snap := filepath.Join(repoB, ".fabrik", "export", "issues.jsonl")
	f, err := os.OpenFile(snap, os.O_APPEND|os.O_WRONLY, 0o644)
	require.NoError(t, err)
	_, err = f.WriteString(headLine + "\n")
	require.NoError(t, err)
	require.NoError(t, f.Close())
	mustGit(t, repoB, "add", ".fabrik/export/issues.jsonl")
	mustGit(t, repoB, "commit", "-m", "head-only snapshot record")

	res, err := SyncRepoPull(ctx, repoB)
	require.NoError(t, err)
	assert.True(t, res.Pulled)
	parents := strings.Fields(mustGit(t, repoB, "rev-list", "--parents", "-n", "1", "HEAD"))
	assert.GreaterOrEqual(t, len(parents), 3)

	titles := storeTitles(t, ctx, repoB)
	assert.Contains(t, titles, "issue from A")
	assert.Contains(t, titles, "issue from B")
	assert.Contains(t, titles, "head only issue", "committed HEAD snapshot record must survive semantic merge")
	_ = repoA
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
	// Commit machine 2's snapshot locally (without pushing) so the later pull
	// genuinely conflicts with machine 1's pushed snapshot. Include a HEAD-only
	// observation record that local SQLite has not imported yet.
	cfg2, err := loadEnabledGlobalConfig()
	require.NoError(t, err)
	var expGlobal GlobalSyncResult
	require.NoError(t, exportGlobalData(ctx, cfg2, &expGlobal))
	headObs := memory.Observation{
		ID: "o-1111111111111111", Kind: "decision", Title: "head only observation",
		Body: "head", CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-01T00:00:00Z",
	}
	headLine, err := json.Marshal(headObs)
	require.NoError(t, err)
	obsSnap := filepath.Join(cfg2.Dir, "memory", "observations.jsonl")
	obsFile, err := os.OpenFile(obsSnap, os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	_, err = fmt.Fprintln(obsFile, string(headLine))
	require.NoError(t, err)
	require.NoError(t, obsFile.Close())
	committedLocal, err := commitPaths(ctx, cfg2.Dir, existingGlobalPaths(cfg2.Dir),
		"test: machine two snapshot")
	require.NoError(t, err)
	require.True(t, committedLocal)

	setData(data1)
	_, err = memory.Save(ctx, memory.SaveOptions{Title: "machine one observation", Body: "m1", Kind: "decision"})
	require.NoError(t, err)
	_, err = GlobalSyncPush(ctx)
	require.NoError(t, err)

	setData(data2)
	res, err := GlobalSyncPull(ctx)
	require.NoError(t, err)
	assert.True(t, res.Pulled)
	parents := strings.Fields(mustGit(t, filepath.Join(data2, "global-sync"),
		"rev-list", "--parents", "-n", "1", "HEAD"))
	assert.GreaterOrEqual(t, len(parents), 3,
		"global pull must have gone through semantic conflict resolution merge commit")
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
	assert.Contains(t, titles, "head only observation",
		"HEAD snapshot record not yet in SQLite must survive semantic merge")

	pushRes, err := GlobalSyncPush(ctx)
	require.NoError(t, err)
	assert.True(t, pushRes.Pushed)
}
