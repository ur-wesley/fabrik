package canvasacp

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestChatToolSpecScope covers the deferred-discovery decision: an interactive
// chat/plan/discuss thread gets the narrow search-and-call surface, while the
// board-owning roles, headless queue jobs and delegated children keep the full
// tool set.
func TestChatToolSpecScope(t *testing.T) {
	cases := []struct {
		name string
		h    SessionHandle
		want string
	}{
		{"chat", SessionHandle{HostSessionID: "sess-1", Agent: "general"}, "chat"},
		{"plan", SessionHandle{HostSessionID: "sess-1", Agent: "architect"}, "chat"},
		{"discuss", SessionHandle{HostSessionID: "sess-1", Agent: "discuss"}, "chat"},
		{"canvas", SessionHandle{HostSessionID: "sess-1", Agent: "canvas"}, "all"},
		{"dispatch", SessionHandle{HostSessionID: "sess-1", Agent: "dispatch"}, "all"},
		{"headless", SessionHandle{HostSessionID: "sess-1", Agent: "general", Headless: true}, "all"},
		{"child", SessionHandle{HostSessionID: "sess-1", Agent: "general", SubagentDepth: 1}, "all"},
		{"no-host-session", SessionHandle{Agent: "general"}, "all"},
	}
	for _, tc := range cases {
		require.Equal(t, tc.want, runtimeProfileFromHandle(tc.h).toolSpec(), tc.name)
	}
}

func TestDeferredDiscoveryRetainsSkillConstraints(t *testing.T) {
	h := SessionHandle{
		HostSessionID: "sess-1", Agent: "general",
		DisabledSkills: []string{"example-skill"},
		MCPOverrides:   map[string]bool{"example-connector": false},
	}
	for _, prompt := range []string{buildOpenCodePrompt(h, "hello"), buildResumePrompt(h, "next")} {
		require.Contains(t, prompt, "example-skill")
		require.NotContains(t, prompt, "example-connector")
	}
}

// TestRuntimeEnvForChatToolSpec puts the same decision on the child process env
// so every provider backend spills the narrow spec to its Fabrik MCP.
func TestRuntimeEnvForChatToolSpec(t *testing.T) {
	chat := SessionHandle{HostSessionID: "sess-1", Agent: "general"}
	env := runtimeEnvFor(ProviderClaude, t.TempDir(), "", runtimeProfileFromHandle(chat))
	assert.Contains(t, env, "FABRIK_MCP_TOOLS=chat")
	assert.Contains(t, env, "FABRIK_SESSION_ID=sess-1")

	board := SessionHandle{HostSessionID: "sess-1", Agent: "canvas"}
	env = runtimeEnvFor(ProviderClaude, t.TempDir(), "", runtimeProfileFromHandle(board))
	assert.Contains(t, env, "FABRIK_MCP_TOOLS=all")
}

// TestExecTurnPromptHydratesInteractiveTurns gives the exec driver the same
// first-turn context as the other adapters, while headless packets stay raw.
func TestExecTurnPromptHydratesInteractiveTurns(t *testing.T) {
	interactive := SessionHandle{HostSessionID: "sess-1", Agent: "general", BoardID: "board-9"}
	p := execTurnPrompt(interactive, "What is a mutex?")
	assert.Contains(t, p, "Follow your Chat agent instructions")
	assert.NotContains(t, p, `Board "board-9".`)
	assert.Contains(t, p, "What is a mutex?")
	assert.True(t, strings.HasSuffix(p, "What is a mutex?"))

	headless := SessionHandle{HostSessionID: "sess-1", Agent: "general", Headless: true}
	assert.Equal(t, "compiled packet", execTurnPrompt(headless, "compiled packet"))
}

// TestACPSessionServersChatUsesFabrikOnly hides unrelated connectors from a chat
// ACP session: the Fabrik server with the narrow spec is the one explicit
// tool surface, and its env carries the chat directive.
func TestACPSessionServersChatUsesFabrikOnly(t *testing.T) {
	chat := SessionHandle{
		HostSessionID: "sess-1",
		Agent:         "general",
		MCPServers: []RuntimeMCPServer{
			{Name: "playwright", Enabled: true, Command: []string{"npx", "playwright"}},
		},
	}
	servers := acpSessionServers(chat)
	require.Len(t, servers, 1)
	assert.Equal(t, "fabrik", servers[0]["name"])
	assert.Contains(t, servers[0]["args"], "mcp")

	env := map[string]string{}
	for _, kv := range servers[0]["env"].([]map[string]string) {
		env[kv["name"]] = kv["value"]
	}
	assert.Equal(t, "chat", env["FABRIK_MCP_TOOLS"])

	// A disabled Fabrik MCP falls back to the session's own enabled servers.
	chat.MCPOverrides = map[string]bool{"fabrik": false}
	servers = acpSessionServers(chat)
	require.Len(t, servers, 1)
	assert.Equal(t, "playwright", servers[0]["name"])
}
