package mcpserver

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSessionSwitchAgentDescriptionNoAsk guards Task 7 (F6): the
// session_switch_agent tool description must not tell the agent to stop and
// ask before switching. Case-insensitive and covers confirm / ask-the-user
// stems so reworded stops still fail.
func TestSessionSwitchAgentDescriptionNoAsk(t *testing.T) {
	t.Setenv("FABRIK_MCP_TOOLS", "all")
	srv := NewServer()
	cs := connectTestClient(t, srv)

	res, err := cs.ListTools(t.Context(), nil)
	require.NoError(t, err)
	var desc string
	for _, tool := range res.Tools {
		if tool.Name == "session_switch_agent" {
			desc = tool.Description
		}
	}
	require.NotEmpty(t, desc, "session_switch_agent is registered")
	lowered := strings.ToLower(desc)
	assert.NotContains(t, lowered, "ask the user")
	assert.NotContains(t, lowered, "confirm")
}
