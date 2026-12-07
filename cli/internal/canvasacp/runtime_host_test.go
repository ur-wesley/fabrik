package canvasacp

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestApplyProfileMCPEnvCarriesHostSession proves every provider backend
// (opencode, claude, cursor, antigravity share this helper) forwards the host
// IPC session token and its session/turn/board binding to the Fabrik MCP
// server.
func TestApplyProfileMCPEnvCarriesHostSession(t *testing.T) {
	env := map[string]string{}
	applyProfileMCPEnv(env, "/repo", RuntimeProfile{
		ParentProvider: "opencode",
		ParentAgent:    "build",
		HostToken:      "tok-123",
		SessionID:      "sess-1",
		TurnID:         "turn-9",
		BoardID:        "board-7",
	})
	assert.Equal(t, "tok-123", env["FABRIK_HOST_TOKEN"])
	assert.Equal(t, "sess-1", env["FABRIK_SESSION_ID"])
	assert.Equal(t, "turn-9", env["FABRIK_TURN_ID"])
	assert.Equal(t, "board-7", env["FABRIK_BOARD_ID"])
	assert.Equal(t, "opencode", env["FABRIK_PARENT_PROVIDER"])
}

// TestApplyProfileMCPEnvOmitsEmptyHostSession keeps older hosts lean: unset
// bindings add no env keys.
func TestApplyProfileMCPEnvOmitsEmptyHostSession(t *testing.T) {
	env := map[string]string{}
	applyProfileMCPEnv(env, "/repo", RuntimeProfile{ParentAgent: "general"})
	_, ok := env["FABRIK_HOST_TOKEN"]
	assert.False(t, ok)
	_, ok = env["FABRIK_SESSION_ID"]
	assert.False(t, ok)
	_, ok = env["FABRIK_TURN_ID"]
	assert.False(t, ok)
	assert.NotContains(t, env, "FABRIK_BOARD_ID")
}

// TestRuntimeProfileFromHandleCarriesHostSession maps the live handle's host
// binding (and board fallback) onto the profile every backend materializes.
func TestRuntimeProfileFromHandleCarriesHostSession(t *testing.T) {
	profile := runtimeProfileFromHandle(SessionHandle{
		ID:            "h-1",
		Provider:      ProviderClaude,
		BoardID:       "board-7",
		Agent:         "build",
		HostToken:     "tok-123",
		HostSessionID: "sess-1",
		HostTurnID:    "turn-9",
	})
	assert.Equal(t, "tok-123", profile.HostToken)
	assert.Equal(t, "sess-1", profile.SessionID)
	assert.Equal(t, "turn-9", profile.TurnID)
	assert.Equal(t, "board-7", profile.BoardID, "the handle board feeds FABRIK_BOARD_ID")

	explicit := runtimeProfileFromHandle(SessionHandle{
		ID: "h-2", Provider: ProviderCursor, BoardID: "board-b",
		HostBoardID: "board-explicit",
	})
	assert.Equal(t, "board-explicit", explicit.BoardID, "an explicit host board wins")
}
