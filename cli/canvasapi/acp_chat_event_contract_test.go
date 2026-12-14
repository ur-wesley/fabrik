package canvasapi

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
)

func TestDrainChatEventsStampsTSAndOmitsSessionFromActivity(t *testing.T) {
	startEv := PatchEvent{Kind: canvasacp.EventKindActivity, Title: "Starting agent", Status: "running", TS: 1}
	ch := make(chan PatchEvent, 3)
	ch <- PatchEvent{Kind: canvasacp.EventKindSession, Title: "Claude Code session", Status: canvasacp.StatusInfo}
	ch <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "hello"}
	close(ch)

	var emitted []PatchEvent
	events, activity, _, err := drainChatEvents(context.Background(), "sid-session", ch, startEv,
		func(ev PatchEvent, _ int) {
			emitted = append(emitted, ev)
		}, nil)
	require.NoError(t, err)

	// Session markers are emitted live with a stamped time.
	require.Len(t, emitted, 2)
	assert.Equal(t, canvasacp.EventKindSession, emitted[0].Kind)
	assert.NotZero(t, emitted[0].TS, "live event must carry a timestamp")
	assert.NotZero(t, emitted[1].TS, "live event must carry a timestamp")
	assert.Len(t, events, 3, "session stays in the turn events")

	// Session markers are never persisted; the pre-stamped start event keeps its own time.
	for _, ev := range activity {
		assert.NotEqual(t, canvasacp.EventKindSession, ev.Kind, "session must not persist to activity")
	}
	require.Len(t, activity, 2)
	assert.Equal(t, int64(1), activity[0].TS, "existing TS must not be overwritten")
	assert.NotZero(t, activity[1].TS)
}

func TestDrainChatEventsSessionIsNotSubstantiveOutput(t *testing.T) {
	session := PatchEvent{Kind: canvasacp.EventKindSession, Title: "Claude Code session", Status: canvasacp.StatusInfo}
	assert.False(t, hasSubstantiveTurnOutput([]PatchEvent{session}))
	assert.False(t, hasNonErrorSubstantiveOutput([]PatchEvent{session}))
}

// toolOnlyTurn mirrors the provider behaviour that lost replies: read-only tool
// calls, then an exit without any text, thinking, patch or error event.
func toolOnlyTurn() []PatchEvent {
	return []PatchEvent{
		{Kind: canvasacp.EventKindActivity, Title: "Starting agent", Status: canvasacp.StatusRunning, TS: 1},
		{Kind: canvasacp.EventKindToolStart, Tool: "read_file", Status: canvasacp.StatusRunning, TS: 2},
		{Kind: canvasacp.EventKindToolEnd, Tool: "read_file", Status: canvasacp.StatusCompleted, TS: 3},
	}
}

func TestHasSubstantiveTurnOutputIgnoresToolOnlyTurns(t *testing.T) {
	toolOnly := toolOnlyTurn()
	require.False(t, hasSubstantiveTurnOutput(toolOnly), "tool_start/tool_end alone are not substantive output")
	require.False(t, hasNonErrorSubstantiveOutput(toolOnly), "a tool-only turn may retry on a fresh session")

	substantive := map[string]PatchEvent{
		"text reply":  {Kind: canvasacp.EventKindText, Reply: "done"},
		"board dirty": {Kind: canvasacp.EventKindBoardDirty, BoardDirty: true},
		"patch op":    {Kind: canvasacp.EventKindPatch, Op: canvasacp.PatchOpUpdate},
		"error":       {Kind: canvasacp.EventKindError, Title: "boom", Status: canvasacp.StatusFailed},
		"thinking":    {Kind: canvasacp.EventKindThinking, Detail: "pondering"},
	}
	for name, extra := range substantive {
		t.Run(name, func(t *testing.T) {
			events := append(append([]PatchEvent{}, toolOnly...), extra)
			assert.True(t, hasSubstantiveTurnOutput(events))
		})
	}
}

func TestApplySilentTurnErrorFlagsToolOnlyTurn(t *testing.T) {
	toolOnly := toolOnlyTurn()
	var recorded []PatchEvent
	emit := func(ev PatchEvent, _ int) { recorded = append(recorded, ev) }

	events, activity, err, silentFailed := applySilentTurnError(
		toolOnly, toolOnly, nil, context.Background(), emit,
	)
	require.True(t, silentFailed, "a tool-only turn must fail silently instead of persisting an empty bubble")
	require.Error(t, err)
	require.Len(t, events, len(toolOnly)+1)
	assert.Equal(t, canvasacp.EventKindError, events[len(events)-1].Kind)
	assert.Equal(t, "Agent produced no output", events[len(events)-1].Title)
	require.Len(t, activity, len(toolOnly)+1, "the synthetic error joins the persisted activity feed")
	require.Len(t, recorded, 1, "the synthetic error is emitted live")

	replyTurn := append(append([]PatchEvent{}, toolOnly...),
		PatchEvent{Kind: canvasacp.EventKindText, Reply: "here you go"})
	events, _, err, silentFailed = applySilentTurnError(
		replyTurn, replyTurn, nil, context.Background(), emit,
	)
	assert.False(t, silentFailed, "a turn with a text reply is substantive")
	assert.NoError(t, err)
	assert.Len(t, events, len(replyTurn))
}
