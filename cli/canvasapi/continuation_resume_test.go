package canvasapi

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestResumeAutoContinueResetsAndDrains(t *testing.T) {
	boardID, sess := setupContinuationBoard(t)
	ctx := background()
	require.NoError(t, canvasstore.IncrementACPSessionAutoContinueCount(ctx, sess.ID))
	require.NoError(t, canvasstore.IncrementACPSessionAutoContinueCount(ctx, sess.ID))

	var drained []string
	svc := NewChatContinuationService(nil, func(_, sid string) { drained = append(drained, sid) })
	SetControlPlaneHooks(nil, svc)
	t.Cleanup(func() { SetControlPlaneHooks(nil, nil) })

	resumed, err := ResumeAutoContinue(boardID, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, sess.ID, resumed.ID)
	assert.Equal(t, 0, resumed.AutoContinueCount)

	items, err := canvasstore.ListChatQueue(ctx, sess.ID)
	require.NoError(t, err)
	require.Len(t, items, 1, "resume must enqueue one manual continuation turn")
	assert.Equal(t, "Continue.", items[0].Body)
	assert.Equal(t, "continuation", items[0].Source)
	assert.NotEmpty(t, items[0].DedupeKey)
	assert.Equal(t, []string{sess.ID}, drained, "resume must trigger a drain when idle")
}

func TestResumeAutoContinueRejectsWrongBoard(t *testing.T) {
	_, sess := setupContinuationBoard(t)
	SetControlPlaneHooks(nil, NewChatContinuationService(nil, nil))
	t.Cleanup(func() { SetControlPlaneHooks(nil, nil) })
	_, err := ResumeAutoContinue("board-nope", sess.ID)
	require.Error(t, err)
}

func TestResumeAutoContinueSkipsEnqueueWhenTurnActive(t *testing.T) {
	boardID, sess := setupContinuationBoard(t)
	ctx := background()
	require.NoError(t, canvasstore.IncrementACPSessionAutoContinueCount(ctx, sess.ID))
	require.NoError(t, canvasstore.IncrementACPSessionAutoContinueCount(ctx, sess.ID))

	// Hold the session's turn slot so a turn counts as in flight.
	running, err := defaultActiveTurns.begin(sess.ID, func() {})
	require.NoError(t, err)
	t.Cleanup(func() { defaultActiveTurns.end(sess.ID, running) })

	var drained []string
	svc := NewChatContinuationService(nil, func(_, sid string) { drained = append(drained, sid) })
	SetControlPlaneHooks(nil, svc)
	t.Cleanup(func() { SetControlPlaneHooks(nil, nil) })

	resumed, err := ResumeAutoContinue(boardID, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, resumed.AutoContinueCount, "the count still resets while a turn runs")

	items, err := canvasstore.ListChatQueue(ctx, sess.ID)
	require.NoError(t, err)
	assert.Empty(t, items, "resume must not queue an extra turn while one is active")
	assert.Empty(t, drained, "resume must not trigger a drain while a turn is active")
}

func TestResumeAutoContinueSkipsEnqueueWhenContinuationQueued(t *testing.T) {
	boardID, sess := setupContinuationBoard(t)
	ctx := background()
	require.NoError(t, canvasstore.IncrementACPSessionAutoContinueCount(ctx, sess.ID))

	_, inserted, err := canvasstore.EnqueueChatMessageWithOptions(
		ctx, sess.ID, "Automatic follow-up: run done. Continue the thread with the next step.",
		"", "continuation", "cont:run:run-pending")
	require.NoError(t, err)
	require.True(t, inserted)

	var drained []string
	svc := NewChatContinuationService(nil, func(_, sid string) { drained = append(drained, sid) })
	SetControlPlaneHooks(nil, svc)
	t.Cleanup(func() { SetControlPlaneHooks(nil, nil) })

	resumed, err := ResumeAutoContinue(boardID, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, resumed.AutoContinueCount, "the count still resets when a continuation is queued")

	items, err := canvasstore.ListChatQueue(ctx, sess.ID)
	require.NoError(t, err)
	require.Len(t, items, 1, "resume must not queue a second turn when one is already pending")
	assert.Equal(t, "cont:run:run-pending", items[0].DedupeKey)
	assert.Equal(t, []string{sess.ID}, drained, "the pending turn still needs its drain when idle")
}

func TestMaxAutoContinueFromConfig(t *testing.T) {
	boardID, sess := setupContinuationBoard(t)
	ctx := background()
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	require.NoError(t, err)
	cfg.ACP.MaxAutoContinue = 5
	_, err = canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	for i := 0; i < 4; i++ {
		require.NoError(t, canvasstore.IncrementACPSessionAutoContinueCount(ctx, sess.ID))
	}
	var paused []map[string]any
	svc := NewChatContinuationService(func(name, bid, sid string, p map[string]any) {
		assert.Equal(t, CanvasEventChatContinuation, name)
		if p["paused_reason"] == "circuit_breaker" {
			paused = append(paused, p)
		}
	}, nil)
	require.NoError(t, svc.OnRunFinished(ctx, boardID, sess.ID, "run-cfg5-allowed", BuildRunSummary{Status: "done"}))
	items, err := canvasstore.ListChatQueue(ctx, sess.ID)
	require.NoError(t, err)
	require.Len(t, items, 1, "4 prior turns with limit 5 must still enqueue")
	assert.Empty(t, paused)

	require.NoError(t, canvasstore.IncrementACPSessionAutoContinueCount(ctx, sess.ID))
	require.NoError(t, svc.OnRunFinished(ctx, boardID, sess.ID, "run-cfg5-blocked", BuildRunSummary{Status: "done"}))
	items, err = canvasstore.ListChatQueue(ctx, sess.ID)
	require.NoError(t, err)
	assert.Len(t, items, 1, "config 5 must pause at 5, not at 3")
	require.Len(t, paused, 1)
	assert.Equal(t, "circuit_breaker", paused[0]["paused_reason"])
	msgs, err := canvasstore.ListChatMessages(ctx, sess.ID)
	require.NoError(t, err)
	found := false
	for _, m := range msgs {
		if contains(m.Body, "press Continue") {
			found = true
		}
	}
	assert.True(t, found, "pause notice must point at the Continue control")
}
