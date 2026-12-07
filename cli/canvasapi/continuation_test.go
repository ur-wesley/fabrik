package canvasapi

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func setupContinuationBoard(t *testing.T) (string, ACPSession) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)
	project, err := canvasstore.CreateProject(background(), "Cont", "")
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(background(), project.ID, "Board")
	require.NoError(t, err)
	sess, err := canvasstore.CreateACPSession(background(), board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	return board.ID, sess
}

func TestContinuationEnqueuesOnceAndDedupes(t *testing.T) {
	boardID, sess := setupContinuationBoard(t)
	ctx := background()
	var drained int
	svc := NewChatContinuationService(func(name, bid, sid string, p map[string]any) {
		assert.Equal(t, CanvasEventChatContinuation, name)
	}, func(bid, sid string) { drained++ })

	require.NoError(t, svc.OnRunFinished(ctx, boardID, sess.ID, "run-1", BuildRunSummary{Status: "done", Title: "ok"}))
	require.NoError(t, svc.OnRunFinished(ctx, boardID, sess.ID, "run-1", BuildRunSummary{Status: "done", Title: "ok"}))

	items, err := canvasstore.ListChatQueue(ctx, sess.ID)
	require.NoError(t, err)
	require.Len(t, items, 1, "duplicate run notification must not enqueue twice")
	assert.Equal(t, "continuation", items[0].Source)
	assert.Equal(t, "cont:run:run-1", items[0].DedupeKey)
	assert.Equal(t, 1, drained)
}

func TestContinuationRespectsQueuePaused(t *testing.T) {
	boardID, sess := setupContinuationBoard(t)
	ctx := background()
	require.NoError(t, canvasstore.SetChatQueuePaused(ctx, sess.ID, true))
	svc := NewChatContinuationService(nil, func(bid, sid string) {
		t.Fatal("drain must not fire while paused")
	})
	require.NoError(t, svc.OnRunFinished(ctx, boardID, sess.ID, "run-p", BuildRunSummary{Status: "failed"}))
	items, err := canvasstore.ListChatQueue(ctx, sess.ID)
	require.NoError(t, err)
	assert.Empty(t, items)
	msgs, err := canvasstore.ListChatMessages(ctx, sess.ID)
	require.NoError(t, err)
	assert.NotEmpty(t, msgs, "passive summary must still persist while paused")
}

func TestContinuationRespectsAutoContinueOff(t *testing.T) {
	boardID, sess := setupContinuationBoard(t)
	ctx := background()
	require.NoError(t, canvasstore.SetACPSessionAutoContinue(ctx, sess.ID, false))
	svc := NewChatContinuationService(nil, nil)
	require.NoError(t, svc.OnRunFinished(ctx, boardID, sess.ID, "run-off", BuildRunSummary{Status: "done"}))
	items, err := canvasstore.ListChatQueue(ctx, sess.ID)
	require.NoError(t, err)
	assert.Empty(t, items)
}

func TestContinuationCircuitBreakerAfterThree(t *testing.T) {
	boardID, sess := setupContinuationBoard(t)
	ctx := background()
	for i := 0; i < MaxAutoContinueTurns; i++ {
		require.NoError(t, canvasstore.IncrementACPSessionAutoContinueCount(ctx, sess.ID))
	}
	var emitted bool
	svc := NewChatContinuationService(func(name, bid, sid string, p map[string]any) { emitted = true }, nil)
	require.NoError(t, svc.OnRunFinished(ctx, boardID, sess.ID, "run-cb", BuildRunSummary{Status: "failed"}))
	items, err := canvasstore.ListChatQueue(ctx, sess.ID)
	require.NoError(t, err)
	assert.Empty(t, items, "circuit breaker must block the 4th automatic turn")
	assert.True(t, emitted, "circuit breaker must emit a visible notice")
	msgs, err := canvasstore.ListChatMessages(ctx, sess.ID)
	require.NoError(t, err)
	found := false
	for _, m := range msgs {
		if len(m.Body) >= 20 && contains(m.Body, "Auto-continue paused") {
			found = true
		}
	}
	assert.True(t, found, "circuit breaker notice must persist as a system message")
}

func TestContinuationResetsOnHumanSend(t *testing.T) {
	_, sess := setupContinuationBoard(t)
	ctx := background()
	require.NoError(t, canvasstore.IncrementACPSessionAutoContinueCount(ctx, sess.ID))
	require.NoError(t, canvasstore.IncrementACPSessionAutoContinueCount(ctx, sess.ID))
	_, _, err := EnqueueChat(sess.ID, "human follow-up", "")
	require.NoError(t, err)
	got, err := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, got.AutoContinueCount)
}

func TestDelegatedTaskFinishedWakesParent(t *testing.T) {
	boardID, sess := setupContinuationBoard(t)
	ctx := background()
	child, err := canvasstore.CreateACPSession(ctx, boardID, "opencode", "m", `{}`)
	require.NoError(t, err)
	task, err := canvasstore.CreateDelegatedTask(ctx, canvasstore.DelegatedTaskInput{
		ParentSessionID: sess.ID, ChildSessionID: child.ID,
		BoardID: boardID, Agent: "general", Provider: "opencode", Model: "m",
	})
	require.NoError(t, err)
	_, err = canvasstore.UpdateDelegatedTask(ctx, task.ID, canvasstore.DelegatedStatusDone, "child summary", "", 0)
	require.NoError(t, err)
	svc := NewChatContinuationService(nil, nil)
	require.NoError(t, svc.OnDelegatedTaskFinished(ctx, boardID, sess.ID, task.ID))
	items, err := canvasstore.ListChatQueue(ctx, sess.ID)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "cont:task:"+task.ID, items[0].DedupeKey)
	_ = time.Now
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && searchSub(s, sub)
}

func searchSub(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
