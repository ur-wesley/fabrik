package canvasapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// setupAgentSwitchSession starts one idle chat session on a fresh fake board and
// returns the board and session ids the switch tests act on.
func setupAgentSwitchSession(t *testing.T, accessMode string) (boardID, sessionID string) {
	t.Helper()
	_, b := setupToolsTestBoard(t)
	ResetForTest()
	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{AccessMode: accessMode})
	require.NoError(t, err)
	return b.ID, sess.ID
}

// TestSwitchSessionAgentRecordsAgentForNextTurn proves the switch lands on the
// session row and that the next turn's handle carries the new agent, which is
// what makes the provider adapter report agentChanged for that turn.
func TestSwitchSessionAgentRecordsAgentForNextTurn(t *testing.T) {
	_, sid := setupAgentSwitchSession(t, "")
	ctx := background()

	before, err := canvasstore.GetACPSession(ctx, sid)
	require.NoError(t, err)
	require.Equal(t, canvasstore.CanvasAgentGeneral, before.Agent)

	res, err := SwitchSessionAgent(sid, SessionAgentSwitch{Agent: "plan", Reason: "unclear spec"})
	require.NoError(t, err)
	assert.True(t, res.OK)
	assert.Equal(t, canvasstore.CanvasAgentArchitect, res.Agent)
	assert.False(t, res.Queued)

	stored, err := canvasstore.GetACPSession(ctx, sid)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.CanvasAgentArchitect, stored.Agent)

	// The next turn hydrates its handle from the session row, so this is the
	// agent the provider sees (and differs from the cached last agent -> agentChanged).
	entry, err := liveEntry(ctx, stored, "")
	require.NoError(t, err)
	assert.Equal(t, canvasstore.CanvasAgentArchitect, entry.handle.Agent)
}

// TestSwitchSessionAgentOrchestratorAlias maps the build-queue orchestrator name
// onto the chat-side orchestrator (the canvas agent).
func TestSwitchSessionAgentOrchestratorAlias(t *testing.T) {
	_, sid := setupAgentSwitchSession(t, "")

	res, err := SwitchSessionAgent(sid, SessionAgentSwitch{Agent: "orchestrator", Reason: "multi-issue wave"})
	require.NoError(t, err)
	assert.Equal(t, canvasstore.CanvasAgentCanvas, res.Agent)

	stored, err := canvasstore.GetACPSession(background(), sid)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.CanvasAgentCanvas, stored.Agent)
}

// TestSwitchSessionAgentQueuesContinuePrompt proves a continue_prompt is queued
// as exactly one next turn and recorded as an activity message.
func TestSwitchSessionAgentQueuesContinuePrompt(t *testing.T) {
	_, sid := setupAgentSwitchSession(t, "")

	res, err := SwitchSessionAgent(sid, SessionAgentSwitch{
		Agent:          "architect",
		Reason:         "spec is unclear",
		ContinuePrompt: "Write the spec cards for the login flow.",
	})
	require.NoError(t, err)
	assert.True(t, res.Queued)

	items, err := ListChatQueue(sid)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "Write the spec cards for the login flow.", items[0].Body)

	msgs, err := canvasstore.ListChatMessages(background(), sid)
	require.NoError(t, err)
	var activity string
	for _, m := range msgs {
		if m.ActivityJSON != nil && strings.Contains(*m.ActivityJSON, "Switched to architect") {
			activity = *m.ActivityJSON
		}
	}
	require.NotEmpty(t, activity, "expected an activity entry naming the switch, got %+v", msgs)
	assert.Contains(t, activity, "spec is unclear")
}

// TestSwitchSessionAgentRejectsUnknownAgent refuses an agent name the chat code
// does not know.
func TestSwitchSessionAgentRejectsUnknownAgent(t *testing.T) {
	_, sid := setupAgentSwitchSession(t, "")

	_, err := SwitchSessionAgent(sid, SessionAgentSwitch{Agent: "wizard"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid canvas agent")

	stored, gerr := canvasstore.GetACPSession(background(), sid)
	require.NoError(t, gerr)
	assert.Equal(t, canvasstore.CanvasAgentGeneral, stored.Agent)
}

// TestSwitchSessionAgentRefusesWriteAgentInReadOnly refuses a build switch on a
// read-only session instead of silently downgrading it.
func TestSwitchSessionAgentRefusesWriteAgentInReadOnly(t *testing.T) {
	_, sid := setupAgentSwitchSession(t, canvasstore.AccessModeReadOnly)

	_, err := SwitchSessionAgent(sid, SessionAgentSwitch{Agent: canvasstore.CanvasAgentBuild})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read-only")

	stored, gerr := canvasstore.GetACPSession(background(), sid)
	require.NoError(t, gerr)
	assert.Equal(t, canvasstore.CanvasAgentGeneral, stored.Agent)

	// A read-only session may still switch to a non-writing agent.
	res, okErr := SwitchSessionAgent(sid, SessionAgentSwitch{Agent: canvasstore.CanvasAgentDiscuss})
	require.NoError(t, okErr)
	assert.Equal(t, canvasstore.CanvasAgentDiscuss, res.Agent)
}

// TestHostDispatchSwitchAgentAction drives the switch through the host control
// plane action the MCP tool calls.
func TestHostDispatchSwitchAgentAction(t *testing.T) {
	boardID, sessionID := setupAgentSwitchSession(t, "")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	status, decoded := postHostAction(t, c, token, "/v1/queue/dispatch", "session.switch_agent", map[string]any{
		"agent":           "build",
		"reason":          "spec approved",
		"continue_prompt": "Implement issue 12.",
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["ok"])
	assert.Equal(t, canvasstore.CanvasAgentBuild, decoded["agent"])
	assert.Equal(t, true, decoded["queued"])

	stored, err := canvasstore.GetACPSession(background(), sessionID)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.CanvasAgentBuild, stored.Agent)
	items, err := ListChatQueue(sessionID)
	require.NoError(t, err)
	require.Len(t, items, 1)

	// An invalid agent is a bad request, not a silent no-op.
	status, decoded = postHostAction(t, c, token, "/v1/queue/dispatch", "session.switch_agent", map[string]any{
		"agent": "wizard",
	})
	require.Equal(t, http.StatusBadRequest, status, "body: %v", decoded)
	assert.Equal(t, false, decoded["ok"])
}

// TestHostDispatchSwitchAgentReadOnlyRefused refuses a write agent over the host
// control plane for a read-only session.
func TestHostDispatchSwitchAgentReadOnlyRefused(t *testing.T) {
	boardID, sessionID := setupAgentSwitchSession(t, canvasstore.AccessModeReadOnly)
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	status, decoded := postHostAction(t, c, token, "/v1/queue/dispatch", "session.switch_agent", map[string]any{
		"agent": canvasstore.CanvasAgentBuild,
	})
	require.Equal(t, http.StatusForbidden, status, "body: %v", decoded)
	assert.Equal(t, false, decoded["ok"])
	assert.Contains(t, errorField(t, decoded), "read-only")
}
