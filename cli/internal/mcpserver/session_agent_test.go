package mcpserver

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionSwitchAgentToolRegistered(t *testing.T) {
	t.Setenv("FABRIK_MCP_TOOLS", "all")
	assert.Contains(t, EnabledToolNames(), "session_switch_agent")
	assert.True(t, knownTools["session_switch_agent"])

	srv := NewServer()
	cs := connectTestClient(t, srv)
	assert.Contains(t, listToolNames(t, cs), "session_switch_agent")
}

func TestSessionSwitchAgentPostsSwitchToHost(t *testing.T) {
	startStubHost(t)
	ctx := context.Background()

	out, err := SessionSwitchAgent(ctx, sessionSwitchAgentIn{
		Agent:          "build",
		Reason:         "spec approved",
		ContinuePrompt: "Implement issue 12.",
	})
	require.NoError(t, err)
	m, ok := out.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "session.switch_agent", m["action"])
	assert.Equal(t, "cas-test", m["sid"], "the switch must target the calling session")

	_, err = SessionSwitchAgent(ctx, sessionSwitchAgentIn{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "agent")
}

func TestSessionSwitchAgentOfflineHostError(t *testing.T) {
	t.Setenv("FABRIK_HOST_TOKEN", "")
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())

	_, err := SessionSwitchAgent(context.Background(), sessionSwitchAgentIn{Agent: "plan"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not running")
}
