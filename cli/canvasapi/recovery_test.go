package canvasapi

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func setupRecoveryBoard(t *testing.T) (Board, ACPSession) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)
	project, err := canvasstore.CreateProject(background(), "Recovery", "")
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(background(), project.ID, "Board")
	require.NoError(t, err)
	sess, err := canvasstore.CreateACPSession(background(), board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	return Board{ID: board.ID}, sess
}

func TestReconcileRuntimeMarksOrphansFailed(t *testing.T) {
	board, sess := setupRecoveryBoard(t)
	ctx := background()

	job, err := canvasstore.CreateQueueJob(ctx, board.ID, canvasstore.QueueJobInput{
		Title: "run", Kind: "build", Status: "queued",
		OriginSessionID: sess.ID, OriginTurnID: "turn-1",
	})
	require.NoError(t, err)
	claimed, ok, err := canvasstore.ClaimQueueJobForRun(ctx, job.ID, "")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, canvasstore.QueueStatusRunning, claimed.Status)

	summary, err := ReconcileRuntimeOnStartup()
	require.NoError(t, err)
	assert.Equal(t, 1, summary.FailedJobs)
	assert.Equal(t, 1, summary.PausedSessions)

	got, err := canvasstore.GetQueueJob(ctx, job.ID)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.QueueStatusFailed, got.Status)
	assert.Contains(t, got.ErrorText, "interrupted: app restarted")

	paused, err := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.True(t, paused.QueuePaused, "origin session stays paused so no turn auto-fires")
}

func TestReconcileRuntimeCascadesDependents(t *testing.T) {
	board, sess := setupRecoveryBoard(t)
	ctx := background()

	parent, err := canvasstore.CreateQueueJob(ctx, board.ID, canvasstore.QueueJobInput{
		Title: "parent", Kind: "build", Status: "queued", OriginSessionID: sess.ID,
	})
	require.NoError(t, err)
	child, err := canvasstore.CreateQueueJob(ctx, board.ID, canvasstore.QueueJobInput{
		Title: "child", Kind: "verify", Status: "queued",
		DependsOnJobID: parent.ID, OriginSessionID: sess.ID,
	})
	require.NoError(t, err)
	_, ok, err := canvasstore.ClaimQueueJobForRun(ctx, parent.ID, "")
	require.NoError(t, err)
	require.True(t, ok)

	summary, err := ReconcileRuntimeOnStartup()
	require.NoError(t, err)
	assert.Equal(t, 1, summary.FailedJobs)
	assert.Equal(t, 1, summary.CascadedJobs)

	got, err := canvasstore.GetQueueJob(ctx, child.ID)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.QueueStatusFailed, got.Status)
}

func TestReconcileRuntimeMarksDelegatesFailed(t *testing.T) {
	board, sess := setupRecoveryBoard(t)
	ctx := background()

	child, err := canvasstore.CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	delegate, err := canvasstore.CreateDelegatedTask(ctx, canvasstore.DelegatedTaskInput{
		ParentSessionID: sess.ID, ChildSessionID: child.ID,
		BoardID: board.ID, Agent: "build", Provider: "opencode", Model: "m",
	})
	require.NoError(t, err)

	summary, err := ReconcileRuntimeOnStartup()
	require.NoError(t, err)
	assert.Equal(t, 1, summary.FailedDelegates)

	got, err := canvasstore.GetDelegatedTask(ctx, delegate.ID)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.DelegatedStatusFailed, got.Status)
	assert.Contains(t, got.ErrorText, "interrupted: app restarted")
}

func TestReconcileRuntimeIdempotentWhenIdle(t *testing.T) {
	setupRecoveryBoard(t)
	summary, err := ReconcileRuntimeOnStartup()
	require.NoError(t, err)
	assert.Equal(t, StartupRecoverySummary{}, summary)
}
