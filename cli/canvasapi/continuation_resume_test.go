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

// TestEffectiveMaxAutoContinueTable pins the configured circuit-breaker
// limit semantics: 0 means unlimited, a negative falls back to the default,
// a positive is honored, and a fresh config carries the default.
func TestEffectiveMaxAutoContinueTable(t *testing.T) {
	setupContinuationBoard(t)
	ctx := background()
	cases := []struct {
		name string
		set  int
		want int
	}{
		{name: "default", set: -999, want: MaxAutoContinueTurns},
		{name: "zero unlimited", set: 0, want: 0},
		{name: "negative default", set: -1, want: MaxAutoContinueTurns},
		{name: "positive honored", set: 5, want: 5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.set != -999 {
				cfg, err := canvasstore.GetCanvasConfig(ctx)
				require.NoError(t, err)
				cfg.ACP.MaxAutoContinue = tc.set
				_, err = canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
				require.NoError(t, err)
			}
			assert.Equal(t, tc.want, effectiveMaxAutoContinue())
		})
	}
}

// TestMaxAutoContinueZeroUnlimited pins the maxTurns>0 gate: with 0
// configured, even a high auto-continue count never pauses the circuit
// breaker — the turn still enqueues and no pause notice fires.
func TestMaxAutoContinueZeroUnlimited(t *testing.T) {
	boardID, sess := setupContinuationBoard(t)
	ctx := background()
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	require.NoError(t, err)
	cfg.ACP.MaxAutoContinue = 0
	_, err = canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	for i := 0; i < 10; i++ {
		require.NoError(t, canvasstore.IncrementACPSessionAutoContinueCount(ctx, sess.ID))
	}
	var paused []map[string]any
	svc := NewChatContinuationService(func(name, bid, sid string, p map[string]any) {
		if p["paused_reason"] == "circuit_breaker" {
			paused = append(paused, p)
		}
	}, nil)
	require.NoError(t, svc.OnRunFinished(ctx, boardID, sess.ID, "run-zero-unlimited", BuildRunSummary{Status: "done"}))
	items, err := canvasstore.ListChatQueue(ctx, sess.ID)
	require.NoError(t, err)
	require.Len(t, items, 1, "0=unlimited must still enqueue past any count")
	assert.Empty(t, paused, "0=unlimited must never emit the circuit-breaker pause")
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
