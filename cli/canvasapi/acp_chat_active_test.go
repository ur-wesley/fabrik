package canvasapi

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestActiveChatTurnStartsListsInFlightSessions: a session with an in-flight turn is listed with its start time,
// and drops out once the turn ends. The list is what a window uses to adopt chats started elsewhere.
func TestActiveChatTurnStartsListsInFlightSessions(t *testing.T) {
	ResetForTest()
	t.Cleanup(ResetForTest)

	turn, err := defaultActiveTurns.begin("sess-active", func() {})
	require.NoError(t, err)
	starts := ActiveChatTurnStarts()
	require.Contains(t, starts, "sess-active")
	assert.False(t, starts["sess-active"].IsZero())
	assert.Equal(t, turn.startedAt, starts["sess-active"])

	defaultActiveTurns.end("sess-active", turn)
	assert.NotContains(t, ActiveChatTurnStarts(), "sess-active")
}

// TestActiveChatTurnSnapshotCarriesTurnID: a turn's id is its start time. It is the same while the turn is active
// and after it ends, so a window can tell a late patch of an old turn from a new one.
func TestActiveChatTurnSnapshotCarriesTurnID(t *testing.T) {
	ResetForTest()
	t.Cleanup(ResetForTest)

	turn, err := defaultActiveTurns.begin("sess-id", func() {})
	require.NoError(t, err)
	active := GetActiveChatTurn("sess-id")
	assert.True(t, active.Active)
	assert.Equal(t, turn.startedAt.Format(time.RFC3339Nano), active.TurnID)
	assert.Equal(t, active.StartedAt, active.TurnID)

	defaultActiveTurns.end("sess-id", turn)
	ended := GetActiveChatTurn("sess-id")
	assert.False(t, ended.Active)
	assert.Equal(t, active.TurnID, ended.TurnID)
}
