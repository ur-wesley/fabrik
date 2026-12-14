// All-provider exposure audit for the display tool.
//
// The inline frame itself comes from the backend sweep (canvasapi/
// acp_chat_html_renders.go), so what each provider has to get right is narrower:
// its Fabrik MCP server must offer chat_render_html, the handler must store the
// page into the chat session, the provider's decoder must put the result text in
// the tool step, and its prompt must tell the agent to draw. These tests pin
// every one of those cells for every provider adapter, on a regular turn and on
// a restricted turn:
//
//	claude     claude.go, claude_args.go, runtime_claude.go, stream_claude.go
//	opencode   opencode*.go, runtime_opencode.go, opencode_sse.go
//	cursor     cursor*.go, runtime.go (cursorCanvasMCPJSON)
//	agy        antigravity*.go, runtime_antigravity.go, stream_antigravity.go
//	acp        acp_stdio*.go
//	exec       exec_adapter.go, exec_command.go (the CLI template it wraps)
//
// The shared-daemon half (registerCanvasMCPSession / rebindDaemonSessionTurn)
// is pinned by TestRenderExposureOnSharedDaemonSession below.
package canvasacp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// renderAuditSessionID is the chat session every audit cell must bind the
// display tool to: the row's session_id has to be this id for the frame to
// reach the right thread.
const renderAuditSessionID = "cas-render-exposure-audit"

// renderAuditHandle is one chat turn of a thread for one provider.
func renderAuditHandle(provider Provider, policy string) SessionHandle {
	return SessionHandle{
		ID: string(provider) + "-audit-sess", Provider: provider, BoardID: "board-audit",
		Model: "default", Agent: "general", AccessMode: "full",
		HostSessionID: renderAuditSessionID, HostToken: "host-token",
		HostBoardID: "board-audit", HostTurnID: "turn-audit", TurnPolicy: policy,
	}
}

// renderAuditTurns is the matrix's turn axis. A restricted turn may be a
// read/tools or an agent-policy turn; both must keep the display tool.
//
//nolint:gochecknoglobals // read-only test table, intentionally package-level.
var renderAuditTurns = []struct {
	name     string
	policy   string
	restrict bool
}{
	{"regular", TurnPolicyRegular, false},
	{"read", TurnPolicyRead, true},
	{"tools", TurnPolicyTools, true},
	{"agent", TurnPolicyAgent, true},
}

// renderMCPServerEntry is the env contract of the fabrik server entry of one
// provider config file: Claude/Cursor/agy write "env", OpenCode writes
// "environment". A shared-daemon entry has no env at all (its url is served by
// resolveCanvasMCPSession instead), which is why the audit expects an env here:
// the tests run with the daemon isolated, on the stdio path.
type renderMCPServerEntry struct {
	Env map[string]string
}

// readRenderMCPServers parses the fabrik server entry out of one provider config
// file. key only names the file in failure messages.
func readRenderMCPServers(t *testing.T, path, key string) renderMCPServerEntry {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err, "read %s", path)
	var doc struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
		MCP        map[string]map[string]any `json:"mcp"`
	}
	require.NoError(t, json.Unmarshal(raw, &doc), "%s", string(raw))
	for _, servers := range []map[string]map[string]any{doc.MCPServers, doc.MCP} {
		entry, ok := servers["fabrik"]
		if !ok {
			continue
		}
		out := renderMCPServerEntry{Env: map[string]string{}}
		for _, key := range []string{"env", "environment"} {
			pairs, ok := entry[key].(map[string]any)
			if !ok {
				continue
			}
			for name, value := range pairs {
				if s, isStr := value.(string); isStr {
					out.Env[name] = s
				}
			}
		}
		if url, ok := entry["url"].(string); ok && url != "" {
			require.FailNow(t, "the Fabrik MCP entry is daemon-backed; un-isolate it before auditing env: "+url)
		}
		return out
	}
	require.FailNow(t, "no fabrik MCP server in "+key, "%s", string(raw))
	return renderMCPServerEntry{}
}

// assertRenderToolSpec keeps the tool-exposure cell honest: the Fabrik MCP
// surface this provider's server starts with includes the display tool. The tool
// tables themselves are pinned in internal/mcpserver (both the "chat" and the
// "all" spec register chat_render_html).
func assertRenderToolSpec(t *testing.T, spec, provider string) {
	t.Helper()
	switch strings.ToLower(strings.TrimSpace(spec)) {
	case "chat", "all":
		return
	case "":
		require.FailNow(t, provider+" starts the Fabrik MCP server without a tool spec")
	default:
		if !strings.Contains(spec, displayMCPToolName) {
			require.FailNow(t, provider+" MCP tool spec omits the display tool: "+spec)
		}
	}
}

// assertRenderSessionBound keeps the session-binding cell honest: the Fabrik MCP
// server this turn starts must answer with the chat session id, or the tool
// rejects every call with no_session.
func assertRenderSessionBound(t *testing.T, sessionID, provider string) {
	t.Helper()
	assert.Equal(t, renderAuditSessionID, sessionID, "%s binds the display tool to the chat session", provider)
}

// materializeRenderRuntime writes the provider runtime for one audit turn.
func materializeRenderRuntime(t *testing.T, provider Provider, policy string) (string, SessionHandle) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", home)
	h := renderAuditHandle(provider, policy)
	dir, cleanup, err := MaterializeRuntimeWithProfile(
		context.Background(), provider, "board-audit", home, runtimeProfileFromHandle(h),
	)
	require.NoError(t, err)
	t.Cleanup(cleanup)
	return dir, h
}

// TestClaudeRenderExposure covers Claude Code: the display config on a
// restricted turn, mcp.json on a regular one, the --allowedTools gate and the
// prompt directive.
func TestClaudeRenderExposure(t *testing.T) {
	for _, turn := range renderAuditTurns {
		t.Run(turn.name, func(t *testing.T) {
			dir, h := materializeRenderRuntime(t, ProviderClaude, turn.policy)

			// Regular turns load mcp.json; restricted turns load the
			// display-only config, which drops every other server and tool.
			configPath := filepath.Join(dir, "mcp.json")
			if turn.restrict {
				configPath = filepath.Join(dir, displayMCPConfigFile)
			}
			srv := readRenderMCPServers(t, configPath, configPath)
			assertRenderToolSpec(t, srv.Env["FABRIK_MCP_TOOLS"], "claude")
			assertRenderSessionBound(t, srv.Env["FABRIK_SESSION_ID"], "claude")
			assert.Equal(t, "turn-audit", srv.Env["FABRIK_TURN_ID"])
			if turn.restrict {
				assert.Equal(t, displayMCPToolName, srv.Env["FABRIK_MCP_TOOLS"],
					"a restricted Claude turn offers the display tool and nothing else")
			}

			// The permission gate: Claude only runs tools it allows.
			args := claudeRunArgsForTurn(h, AdapterOptions{}, "chart issue counts", dir, false, false)
			allowIdx := argIndex(args, "--allowedTools")
			if turn.restrict {
				require.GreaterOrEqual(t, allowIdx, 0, "restricted Claude allow-lists the display tool: %v", args)
				assert.Equal(t, claudeDisplayToolID, args[allowIdx+1])
				assert.Contains(t, args, "--strict-mcp-config")
			} else {
				assert.False(t, deniesTool(args, claudeDisplayToolID),
					"a regular Claude turn never denies the display tool: %v", args)
			}

			// The directive: the agent has to be told to draw.
			assert.Contains(t, buildClaudePrompt(h, "chart issue counts"), displayMCPToolName)
		})
	}
}

// TestOpenCodeRenderExposure covers OpenCode: the runtime MCP entry, the
// deny-by-default restricted agents (which keep the display tool allowed), the
// turn agent and the prompt directive.
func TestOpenCodeRenderExposure(t *testing.T) {
	for _, turn := range renderAuditTurns {
		t.Run(turn.name, func(t *testing.T) {
			dir, h := materializeRenderRuntime(t, ProviderOpenCode, turn.policy)

			srv := readRenderMCPServers(t, filepath.Join(dir, "opencode.json"), "opencode.json")
			assertRenderToolSpec(t, srv.Env["FABRIK_MCP_TOOLS"], "opencode")
			assertRenderSessionBound(t, srv.Env["FABRIK_SESSION_ID"], "opencode")

			// The provider agent of the turn: a restricted turn always runs the
			// deny-by-default agent, and that agent allows the display tool
			// under both name forms OpenCode may use.
			agent := resolveOpenCodeTurnAgent(h)
			switch {
			case turn.name == "agent":
				assert.Equal(t, openCodeAgentTurnAgent, agent)
			case turn.restrict:
				assert.Equal(t, openCodeRestrictedAgent, agent)
			default:
				assert.NotEmpty(t, agent)
			}
			if turn.restrict {
				perm := openCodeSessionPermission(h)
				require.NotNil(t, perm)
				assert.Equal(t, "allow", perm[displayMCPToolName], "the session permission keeps the display tool")
				assert.Equal(t, "allow", perm["fabrik_"+displayMCPToolName])
				assert.Equal(t, "deny", perm["*"], "the display tool is one allow in a deny-by-default map")
			}

			// The agent config that ships in the runtime carries the same
			// permission map, so an already-running server sees it too.
			raw, err := os.ReadFile(filepath.Clean(filepath.Join(dir, "opencode.json")))
			require.NoError(t, err)
			if turn.restrict {
				assert.Contains(t, string(raw), `"`+displayMCPToolName+`": "allow"`,
					"the materialized restricted agent allows the display tool")
			}

			assert.Contains(t, buildOpenCodePrompt(h, "chart issue counts"), displayMCPToolName)
		})
	}
}

// TestCursorRenderExposure covers Cursor: the plugin mcp.json, the MCP approval
// flag that keeps its calls from being rejected, and the prompt directive.
func TestCursorRenderExposure(t *testing.T) {
	for _, turn := range renderAuditTurns {
		t.Run(turn.name, func(t *testing.T) {
			dir, h := materializeRenderRuntime(t, ProviderCursor, turn.policy)

			srv := readRenderMCPServers(t, filepath.Join(dir, "mcp.json"), "cursor mcp.json")
			assertRenderToolSpec(t, srv.Env["FABRIK_MCP_TOOLS"], "cursor")
			assertRenderSessionBound(t, srv.Env["FABRIK_SESSION_ID"], "cursor")
			if turn.restrict {
				// A restricted turn keeps the Fabrik discovery surface and
				// nothing else.
				assert.Equal(t, "chat", srv.Env["FABRIK_MCP_TOOLS"])
			}

			// cursor-agent rejects every MCP call unless MCPs are approved.
			args := cursorRunArgsWithOptions(h, AdapterOptions{}, "chart issue counts", dir, h.RepoPath)
			assert.Contains(t, args, "--approve-mcps", "MCP calls stay approved: %v", args)
			assert.NotContains(t, args, "--mode", "a turn that needs the display tool never runs plan/ask mode")

			assert.Contains(t, buildCursorPrompt(h, "chart issue counts"), displayMCPToolName)
		})
	}
}

// TestAntigravityRenderExposure covers agy: the .agents MCP config, the
// permissions.deny settings payload (which must not deny the display tool), and
// the prompt directive.
func TestAntigravityRenderExposure(t *testing.T) {
	for _, turn := range renderAuditTurns {
		t.Run(turn.name, func(t *testing.T) {
			dir, h := materializeRenderRuntime(t, ProviderAntigravity, turn.policy)

			srv := readRenderMCPServers(t, filepath.Join(dir, ".agents", "mcp_config.json"), "agy mcp_config.json")
			assertRenderToolSpec(t, srv.Env["FABRIK_MCP_TOOLS"], "antigravity")
			assertRenderSessionBound(t, srv.Env["FABRIK_SESSION_ID"], "antigravity")

			args := antigravityRunArgsWithOptions(h, AdapterOptions{}, "chart issue counts", dir)
			assert.Contains(t, args, "--dangerously-skip-permissions")
			for i, arg := range args {
				if arg != "--settings" || i+1 >= len(args) {
					continue
				}
				var settings struct {
					Permissions struct {
						Deny []string `json:"deny"`
					} `json:"permissions"`
				}
				require.NoError(t, json.Unmarshal([]byte(args[i+1]), &settings), args[i+1])
				for _, rule := range settings.Permissions.Deny {
					assert.NotEqual(t, "mcp(fabrik/"+displayMCPToolName+")", rule,
						"the display tool is never denied: %s", args[i+1])
				}
			}

			assert.Contains(t, buildOpenCodePrompt(h, "chart issue counts"), displayMCPToolName)
		})
	}
}

// TestACPStdioRenderExposure covers the generic ACP backend: the single Fabrik
// server it advertises on a chat turn, its env contract, and the prompt.
func TestACPStdioRenderExposure(t *testing.T) {
	for _, turn := range renderAuditTurns {
		t.Run(turn.name, func(t *testing.T) {
			h := renderAuditHandle(ProviderACP, turn.policy)
			servers := acpSessionServers(h)
			require.Len(t, servers, 1, "a chat ACP turn advertises exactly the Fabrik server")
			entry := servers[0]
			assert.Equal(t, "fabrik", entry["name"])
			env := map[string]string{}
			rawEnv, ok := entry["env"].([]map[string]string)
			require.True(t, ok, "the ACP server carries env pairs: %#v", entry["env"])
			for _, pair := range rawEnv {
				env[pair["name"]] = pair["value"]
			}
			assertRenderToolSpec(t, env["FABRIK_MCP_TOOLS"], "acp")
			assertRenderSessionBound(t, env["FABRIK_SESSION_ID"], "acp")

			// ACP relays permission prompts to the host; Fabrik's own gate is
			// the server list above, so an unknown tool cannot appear. The
			// first-turn prompt carries the directive; a resumed regular turn
			// re-sends only what changed and relies on the instructions the
			// provider session already holds.
			assert.Contains(t, acpPromptText(h, "chart issue counts", false), displayMCPToolName)
		})
	}
}

// TestExecRenderExposure covers the headless CLI driver every exec instance
// wraps (the shipped one is Mistral Vibe): the env contract that scopes the
// child's Fabrik MCP server, and the prompt directive.
func TestExecRenderExposure(t *testing.T) {
	for _, turn := range renderAuditTurns {
		t.Run(turn.name, func(t *testing.T) {
			h := renderAuditHandle(Provider(DriverExec), turn.policy)
			env := execHandleEnv(h, SessionHandle{})
			assertRenderToolSpec(t, env["FABRIK_MCP_TOOLS"], "exec")
			assertRenderSessionBound(t, env["FABRIK_SESSION_ID"], "exec")
			assert.Contains(t, execTurnPrompt(h, "chart issue counts"), displayMCPToolName)
		})
	}
}

// TestRenderExposureOnSharedDaemonSession pins the shared-daemon half of the
// matrix: every provider that talks to the daemon registers the chat session and
// a tool spec that includes the display tool, and a warm rebind across turns
// moves that same binding forward.
func TestRenderExposureOnSharedDaemonSession(t *testing.T) {
	testRenderExposureOnDaemonPerProvider(t)
	daemon := startFakeDaemon(t)
	daemon.enableTurnRebind(t)
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	repo := t.TempDir()

	adapter := NewOpenCodeAdapter(nil)
	defer adapter.Close()

	ctx := context.Background()
	// A chat thread runs the general agent: a board-owning role keeps the wide
	// "all" surface on the daemon, a chat turn does not.
	regular := rebindTestHandle(repo, "turn-1", TurnPolicyRegular)
	regular.Agent, regular.HostSessionID = "general", renderAuditSessionID
	restricted := rebindTestHandle(repo, "turn-2", TurnPolicyRead)
	restricted.Agent, restricted.HostSessionID = "general", renderAuditSessionID

	_, _, warm, err := adapter.runtimeFor(ctx, regular)
	require.NoError(t, err)
	require.True(t, warm)
	_, _, warm, err = adapter.runtimeFor(ctx, restricted)
	require.NoError(t, err)
	require.True(t, warm)

	updates := daemon.turnUpdates()
	require.Len(t, updates, 2)
	for i, update := range updates {
		assert.Equal(t, renderAuditSessionID, update.Config.SessionID,
			"rebind %d keeps the chat session binding", i+1)
		assertRenderToolSpec(t, update.Config.RawTools, "rebind")
	}
	assert.Equal(t, []string{"chat", "chat"}, []string{updates[0].Config.RawTools, updates[1].Config.RawTools},
		"an interactive chat thread keeps the narrow chat surface on the daemon")
}

// testRenderExposureOnDaemonPerProvider checks the registered daemon session of
// every provider: the session config carries the chat session id and a tool
// spec that includes the display tool.
func testRenderExposureOnDaemonPerProvider(t *testing.T) {
	t.Helper()
	for _, provider := range []Provider{
		ProviderClaude, ProviderOpenCode, ProviderCursor, ProviderAntigravity, ProviderACP,
	} {
		for _, policy := range []string{TurnPolicyRegular, TurnPolicyRead} {
			h := renderAuditHandle(provider, policy)
			cfg := sessionConfigForCanvas(h.RepoPath, runtimeProfileFromHandle(h))
			assertRenderSessionBound(t, cfg.SessionID, string(provider))
			assertRenderToolSpec(t, cfg.RawTools, string(provider))
			assert.True(t, cfg.IsMCPAgent)
		}
	}
}

// argIndex returns the position of flag in args, or -1.
func argIndex(args []string, flag string) int {
	for i, arg := range args {
		if arg == flag {
			return i
		}
	}
	return -1
}

// deniesTool reports whether args carries a --disallowedTools list naming tool.
func deniesTool(args []string, tool string) bool {
	for i, arg := range args {
		if arg != "--disallowedTools" || i+1 >= len(args) {
			continue
		}
		for _, name := range strings.Split(args[i+1], ",") {
			if strings.TrimSpace(name) == tool {
				return true
			}
		}
	}
	return false
}
