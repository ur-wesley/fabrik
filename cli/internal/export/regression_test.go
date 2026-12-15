package export

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

type fakeIssuesStore struct {
	commentsErr error
	repoPath    string
	issues      []issuestore.Issue
	comments    []issuestore.Comment
}

func (f *fakeIssuesStore) List(context.Context, string) ([]issuestore.Issue, error) {
	return f.issues, nil
}
func (f *fakeIssuesStore) IssueDeps(context.Context) ([]issuestore.Dep, error) {
	return nil, nil
}
func (f *fakeIssuesStore) IssueNotes(context.Context, string) ([]issuestore.Note, error) {
	return nil, nil
}
func (f *fakeIssuesStore) ListComments(context.Context, string) ([]issuestore.Comment, error) {
	return f.comments, f.commentsErr
}
func (f *fakeIssuesStore) RepoPath() string { return f.repoPath }

func TestIssuesToPropagatesCommentErrorAtomically(t *testing.T) {
	ctx := context.Background()
	repo := t.TempDir()
	path := filepath.Join(repo, ".fabrik", "export", "issues.jsonl")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("old-snapshot\n"), 0o644))

	st := &fakeIssuesStore{
		repoPath:    repo,
		issues:      []issuestore.Issue{{ID: "f-12345678", Title: "one"}},
		commentsErr: errors.New("comments unavailable"),
	}
	_, err := IssuesTo(ctx, st, path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "comments unavailable")

	body, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, "old-snapshot\n", string(body), "failed export must not truncate the live snapshot")

	entries, readDirErr := os.ReadDir(filepath.Dir(path))
	require.NoError(t, readDirErr)
	for _, entry := range entries {
		assert.False(t, strings.HasSuffix(entry.Name(), ".tmp"), "temp file leaked: %s", entry.Name())
	}

	st.commentsErr = nil
	st.comments = []issuestore.Comment{{ID: "c-1", Body: "note"}}
	n, err := IssuesTo(ctx, st, path)
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	body, readErr = os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Contains(t, string(body), `"id":"f-12345678"`)
	assert.Contains(t, string(body), `"body":"note"`)
}

func TestRepoPublishDebounceKeepsBothRepos(t *testing.T) {
	ctx := context.Background()
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	t.Setenv("FABRIK_DATA_DIR", "")
	t.Setenv("FABRIK_CANVAS_DIR", "")
	ResetImportStatCacheForTest()
	t.Cleanup(CancelPendingForTest)

	makeRepo := func(name, title string) string {
		dir := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(dir, ".fabrik"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, ".fabrik", "issues.db"), nil, 0o600))
		writeSyncConfig(t, dir, "", false, true, false, true)
		_, err := memory.Save(ctx, memory.SaveOptions{
			Title: title, Body: "body", Kind: "decision", Cwd: dir,
		})
		require.NoError(t, err)
		return dir
	}
	repoA := makeRepo("A", "observation A")
	repoB := makeRepo("B", "observation B")

	require.NoError(t, PublishMemoryAfterSave(repoA))
	require.NoError(t, PublishMemoryAfterSave(repoB))

	deadline := time.Now().Add(5 * time.Second)
	pathA := filepath.Join(repoA, ".fabrik", "export", "observations.jsonl")
	pathB := filepath.Join(repoB, ".fabrik", "export", "observations.jsonl")
	for time.Now().Before(deadline) {
		_, errA := os.Stat(pathA)
		_, errB := os.Stat(pathB)
		if errA == nil && errB == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	bodyA, errA := os.ReadFile(pathA)
	require.NoError(t, errA, "repo A must not be dropped by a later repo B save")
	bodyB, errB := os.ReadFile(pathB)
	require.NoError(t, errB, "repo B must export")
	assert.Contains(t, string(bodyA), "observation A")
	assert.Contains(t, string(bodyB), "observation B")
}

func TestPublishAfterSaveKeepsBothRepos(t *testing.T) {
	ctx := context.Background()
	t.Setenv("FABRIK_DATA_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", "")
	t.Setenv("FABRIK_CANVAS_DIR", "")
	t.Cleanup(CancelPendingForTest)

	repoA := newTestGitRepo(t)
	repoB := newTestGitRepo(t)
	writeSyncConfig(t, repoA, "", true, false, false, true)
	writeSyncConfig(t, repoB, "", true, false, false, true)
	createExportedIssue(t, ctx, repoA, "issue from A")
	createExportedIssue(t, ctx, repoB, "issue from B")

	stA, err := issuestore.Open(ctx, repoA)
	require.NoError(t, err)
	defer func() { assert.NoError(t, stA.Close()) }()
	stB, err := issuestore.Open(ctx, repoB)
	require.NoError(t, err)
	defer func() { assert.NoError(t, stB.Close()) }()

	require.NoError(t, PublishAfterSave(ctx, stA, "f-1", "write"))
	require.NoError(t, PublishAfterSave(ctx, stB, "f-2", "write"))

	pathA := filepath.Join(repoA, ".fabrik", "export", "issues.jsonl")
	pathB := filepath.Join(repoB, ".fabrik", "export", "issues.jsonl")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, errA := os.Stat(pathA)
		_, errB := os.Stat(pathB)
		if errA == nil && errB == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	_, errA := os.Stat(pathA)
	require.NoError(t, errA, "repo A debounce entry must survive repo B's save")
	_, errB := os.Stat(pathB)
	require.NoError(t, errB)
}

func TestCopyFileAtomicLeavesDestinationOnMissingSource(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	dst := filepath.Join(dir, "sub", "dst.txt")
	require.NoError(t, os.MkdirAll(filepath.Dir(dst), 0o755))
	require.NoError(t, os.WriteFile(dst, []byte("keep"), 0o600))
	require.NoError(t, os.WriteFile(src, []byte("new payload"), 0o600))
	require.NoError(t, copyFile(src, dst))
	body, err := os.ReadFile(dst)
	require.NoError(t, err)
	assert.Equal(t, "new payload", string(body))

	require.NoError(t, os.Remove(src))
	require.Error(t, copyFile(src, dst))
	body, err = os.ReadFile(dst)
	require.NoError(t, err)
	assert.Equal(t, "new payload", string(body), "failed copy must preserve existing destination")
}

func TestSyncHookPreservesExistingPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permission bits")
	}
	ctx := context.Background()
	repo := newTestGitRepo(t)
	hooks := filepath.Join(repo, ".git", "hooks")
	require.NoError(t, os.MkdirAll(hooks, 0o755))
	postMerge := filepath.Join(hooks, "post-merge")
	require.NoError(t, os.WriteFile(postMerge, []byte("#!/bin/sh\necho hi\n"), 0o755))
	preCommit := filepath.Join(hooks, "pre-commit")
	require.NoError(t, os.WriteFile(preCommit, []byte("#!/bin/sh\necho hi\n"), 0o640))

	_, err := InstallSyncHooks(ctx, repo)
	require.NoError(t, err)

	info, err := os.Stat(postMerge)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o755), info.Mode().Perm())
	info, err = os.Stat(preCommit)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o740), info.Mode().Perm())
}

func TestPendingExportStaleGenDoesNotFire(t *testing.T) {
	ctx := context.Background()
	t.Setenv("FABRIK_DATA_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", "")
	t.Setenv("FABRIK_CANVAS_DIR", "")
	t.Cleanup(CancelPendingForTest)

	repo := newTestGitRepo(t)
	writeSyncConfig(t, repo, "", true, false, false, true)
	issueID := createIssueOnly(t, ctx, repo, "stale gen issue")
	root, err := normalizeRepoRoot(repo)
	require.NoError(t, err)

	p := &pendingExport{repo: root, issueID: issueID, op: "write", gen: 2}
	exportMu.Lock()
	exportPending[root] = p
	exportMu.Unlock()

	// An already-fired timer (gen 1) blocked on the run mutex must not steal
	// the rescheduled gen 2 window.
	runPendingExport(root, p, 1)
	exportMu.Lock()
	stillPending := exportPending[root]
	exportMu.Unlock()
	assert.Same(t, p, stillPending, "stale generation must leave pending entry intact")
	_, statErr := os.Stat(filepath.Join(repo, ".fabrik", "export", "issues.jsonl"))
	assert.True(t, os.IsNotExist(statErr), "stale generation must not export")

	runPendingExport(root, p, 2)
	exportMu.Lock()
	_, exists := exportPending[root]
	exportMu.Unlock()
	assert.False(t, exists)
	_, statErr = os.Stat(filepath.Join(repo, ".fabrik", "export", "issues.jsonl"))
	require.NoError(t, statErr)
}

func TestRepoPublishStaleGenDoesNotFire(t *testing.T) {
	ctx := context.Background()
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	t.Setenv("FABRIK_DATA_DIR", "")
	t.Setenv("FABRIK_CANVAS_DIR", "")
	t.Cleanup(CancelPendingForTest)

	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".fabrik", "issues.db"), nil, 0o600))
	writeSyncConfig(t, repo, "", false, true, false, true)
	_, err := memory.Save(ctx, memory.SaveOptions{
		Title: "stale repo gen", Body: "body", Kind: "decision", Cwd: repo,
	})
	require.NoError(t, err)
	root, err := normalizeRepoRoot(repo)
	require.NoError(t, err)

	p := &pendingRepoPublish{repo: root, memory: true, gen: 2}
	repoPublishMu.Lock()
	repoPublishPending[root] = p
	repoPublishMu.Unlock()

	runRepoPublish(root, p, 1)
	repoPublishMu.Lock()
	stillPending := repoPublishPending[root]
	repoPublishMu.Unlock()
	assert.Same(t, p, stillPending, "stale generation must not delete pending repo publish")
	_, statErr := os.Stat(filepath.Join(repo, ".fabrik", "export", "observations.jsonl"))
	assert.True(t, os.IsNotExist(statErr), "stale generation must not export")

	runRepoPublish(root, p, 2)
	repoPublishMu.Lock()
	_, exists := repoPublishPending[root]
	repoPublishMu.Unlock()
	assert.False(t, exists)
	_, statErr = os.Stat(filepath.Join(repo, ".fabrik", "export", "observations.jsonl"))
	require.NoError(t, statErr)
}

func TestGlobalSyncInitPropagatesCloneError(t *testing.T) {
	ctx := context.Background()
	t.Setenv("FABRIK_DATA_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", "")
	t.Setenv("FABRIK_CANVAS_DIR", "")

	dir := filepath.Join(t.TempDir(), "global-sync")
	badRemote := filepath.Join(t.TempDir(), "no-such-remote.git")
	_, err := GlobalSyncInit(ctx, badRemote, dir)
	require.Error(t, err)
	_, statErr := os.Stat(filepath.Join(dir, ".git"))
	assert.True(t, os.IsNotExist(statErr), "failed clone must not fall back to git init")
}

func TestGlobalSyncInitLocalOnlyRefusesNonEmptyUnrelatedDir(t *testing.T) {
	ctx := context.Background()
	t.Setenv("FABRIK_DATA_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", "")
	t.Setenv("FABRIK_CANVAS_DIR", "")

	dir := filepath.Join(t.TempDir(), "unrelated")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("user data"), 0o644))
	_, err := GlobalSyncInit(ctx, "", dir)
	require.Error(t, err)
	_, statErr := os.Stat(filepath.Join(dir, ".git"))
	assert.True(t, os.IsNotExist(statErr))

	empty := filepath.Join(t.TempDir(), "local-only")
	_, err = GlobalSyncInit(ctx, "", empty)
	require.NoError(t, err)
	_, statErr = os.Stat(filepath.Join(empty, ".git"))
	assert.NoError(t, statErr)
}
