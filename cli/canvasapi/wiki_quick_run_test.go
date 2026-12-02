package canvasapi

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/graph"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// captureWikiEvents routes the wiki progress emitter into a slice for the test's lifetime.
func captureWikiEvents(t *testing.T) func() []WikiBuildProgressEvent {
	t.Helper()
	var mu sync.Mutex
	var evs []WikiBuildProgressEvent
	SetWikiProgressEmitter(func(event string, data any) {
		ev, ok := data.(WikiBuildProgressEvent)
		if !ok || event != "wiki-build-progress" {
			return
		}
		mu.Lock()
		evs = append(evs, ev)
		mu.Unlock()
	})
	t.Cleanup(func() { SetWikiProgressEmitter(nil) })
	return func() []WikiBuildProgressEvent {
		mu.Lock()
		defer mu.Unlock()
		return append([]WikiBuildProgressEvent(nil), evs...)
	}
}

func deterministicWikiFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("# QuickRepo\n\nSummary.\n"), 0o644))
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	db, err := graph.Open(context.Background(), dir)
	require.NoError(t, err)
	_, err = db.Build(context.Background())
	require.NoError(t, err)
	require.NoError(t, db.Close())
	return dir
}

// TestWikiBuildQuickRegistersRunAndEmitsStartAndDone: a synchronous quick build is a run too. It has a run id,
// is listed in the registry while it works, emits a start and a done event under that run id, and leaves the
// registry on return. The synchronous result is still returned.
func TestWikiBuildQuickRegistersRunAndEmitsStartAndDone(t *testing.T) {
	resetWikiRunsForTest(t)
	events := captureWikiEvents(t)
	dir := deterministicWikiFixture(t)

	res, err := WikiBuild(context.Background(), WikiBuildOpts{RepoPath: dir, Mode: "deterministic"})
	require.NoError(t, err)
	assert.Equal(t, "deterministic", res.ModeUsed)

	evs := events()
	require.GreaterOrEqual(t, len(evs), 2)
	first, last := evs[0], evs[len(evs)-1]
	assert.NotEmpty(t, first.RunID)
	assert.Equal(t, "graph", first.Stage)
	assert.Equal(t, "deterministic", first.Mode)
	assert.Equal(t, "done", last.Stage)
	assert.Equal(t, first.RunID, last.RunID)
	assert.Equal(t, last.TotalPages, last.CompletedPages)
	assert.Empty(t, ActiveWikiBuilds(), "a finished quick build must leave the registry")
}

// TestWikiBuildQuickFailureEmitsTerminalAndLeavesRegistry: a quick build that fails ends with a terminal event
// under its run id, and the registry is empty afterwards.
func TestWikiBuildQuickFailureEmitsTerminalAndLeavesRegistry(t *testing.T) {
	resetWikiRunsForTest(t)
	events := captureWikiEvents(t)
	dir := deterministicWikiFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := WikiBuild(ctx, WikiBuildOpts{RepoPath: dir, Mode: "deterministic"})
	require.Error(t, err)
	evs := events()
	require.NotEmpty(t, evs)
	last := evs[len(evs)-1]
	assert.Contains(t, []string{"error", "cancelled"}, last.Stage)
	assert.NotEmpty(t, last.RunID)
	assert.Empty(t, ActiveWikiBuilds())
}

// TestWikiBuildQuickCancelByRunID: a synchronous quick build is cancellable by its run id while it works, like an
// async build. The first event finds the build in the cancel registry, WikiCancelBuild stops it, and the registry
// is empty afterwards.
func TestWikiBuildQuickCancelByRunID(t *testing.T) {
	resetWikiRunsForTest(t)
	captureWikiEvents(t)
	dir := deterministicWikiFixture(t)
	const runID = "wiki-quick-cancel"
	var registered bool
	var cancelErr error
	progress := func(ev WikiBuildProgressEvent) {
		if ev.Stage != "graph" || registered {
			return
		}
		activeWikiBuildsMu.Lock()
		_, registered = activeWikiBuilds[runID]
		activeWikiBuildsMu.Unlock()
		cancelErr = WikiCancelBuild(runID)
	}

	_, err := WikiBuild(context.Background(), WikiBuildOpts{
		RepoPath: dir, Mode: "deterministic", RunID: runID, Progress: progress,
	})
	require.True(t, registered, "a quick build must be in the cancel registry while it runs")
	require.NoError(t, cancelErr)
	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, ActiveWikiBuilds(), "a cancelled quick build must leave the registry")
	activeWikiBuildsMu.Lock()
	_, still := activeWikiBuilds[runID]
	activeWikiBuildsMu.Unlock()
	assert.False(t, still, "a finished quick build must leave the cancel registry")
}
