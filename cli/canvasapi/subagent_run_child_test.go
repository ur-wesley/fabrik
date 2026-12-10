package canvasapi

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// TestStartSubagentSessionChildGetsFabrikMCP: a child session gets exactly one
// MCP server — the built-in Fabrik one — so a delegated run keeps its board,
// issue, and memory tools on every driver, not only on the parent chat.
func TestStartSubagentSessionChildGetsFabrikMCP(t *testing.T) {
	setupSubagentTest(t)
	repo := t.TempDir()

	handle, prov, err := startSubagentSession(context.Background(), subagentSessionStart{
		agent: "explore", provider: "opencode", model: "fake-default",
		boardID: "board-1", repoPath: repo,
		accessMode: canvasstore.AccessModeReadOnly, depth: 0,
	})
	require.NoError(t, err)
	require.NotNil(t, prov)

	require.Len(t, handle.MCPServers, 1, "exactly one MCP server reaches the child")
	srv := handle.MCPServers[0]
	assert.Equal(t, "fabrik", srv.Name)
	assert.True(t, srv.Enabled)
	assert.Equal(t, "stdio", srv.Transport)
	require.GreaterOrEqual(t, len(srv.Command), 2)
	assert.Contains(t, strings.ToLower(srv.Command[0]), "fabrik")
	assert.Equal(t, "mcp", srv.Command[len(srv.Command)-1])

	require.NotNil(t, srv.Env)
	assert.Equal(t, "board-1", srv.Env["FABRIK_BOARD_ID"])
	assert.Equal(t, repo, srv.Env["FABRIK_REPO_PATH"])
	assert.Equal(t, "1", srv.Env["FABRIK_SUBAGENT_DEPTH"], "the child runs one level deeper")
	assert.Equal(t, canvasstore.AccessModeReadOnly, srv.Env["FABRIK_ACCESS_MODE"])
	assert.Equal(t, "all", srv.Env["FABRIK_MCP_TOOLS"])
	assert.Equal(t, "1", srv.Env[canvasacp.FabrikMCPAgentEnv])

	// The handle stays scoped to the child: no further builders may be spawned.
	assert.Empty(t, handle.AllowedSubagents)
	assert.True(t, handle.HasAllowedSubagents)
	assert.Equal(t, 1, handle.SubagentDepth)
	assert.Equal(t, canvasstore.AccessModeReadOnly, handle.AccessMode)
}

// TestStartSubagentSessionCarriesHostCallbackEnv: a child Fabrik MCP server
// inherits the host token context of the process running the parent's MCP
// server, so child tool calls reach the live host instead of running headless.
func TestStartSubagentSessionCarriesHostCallbackEnv(t *testing.T) {
	setupSubagentTest(t)
	t.Setenv("FABRIK_HOST_TOKEN", "host-token")
	t.Setenv("FABRIK_SESSION_ID", "sess-1")

	handle, _, err := startSubagentSession(context.Background(), subagentSessionStart{
		agent: "builder", provider: "opencode", model: "fake-default",
		boardID: "board-1", repoPath: t.TempDir(),
		accessMode: canvasstore.AccessModeFull, depth: 1,
	})
	require.NoError(t, err)

	require.Len(t, handle.MCPServers, 1)
	env := handle.MCPServers[0].Env
	assert.Equal(t, "host-token", env["FABRIK_HOST_TOKEN"])
	assert.Equal(t, "sess-1", env["FABRIK_SESSION_ID"])
	assert.Equal(t, canvasstore.AccessModeFull, env["FABRIK_ACCESS_MODE"])
	assert.Equal(t, "2", env["FABRIK_SUBAGENT_DEPTH"])
}

// TestSubagentChildFabrikMCPServerOmitsEmptyEnv: nothing blank is exported to
// the child MCP server, and the repo root resolution keeps a repo-relative
// board working.
func TestSubagentChildFabrikMCPServerOmitsEmptyEnv(t *testing.T) {
	setupSubagentTest(t)
	t.Setenv("FABRIK_HOST_TOKEN", "")

	servers := subagentChildFabrikMCPServers(context.Background(), subagentSessionStart{
		agent: "explore", provider: "opencode", accessMode: "", depth: 0,
	})
	require.Len(t, servers, 1)
	env := servers[0].Env
	for key, value := range env {
		assert.NotEmpty(t, value, "blank env %q must not reach the child MCP server", key)
	}
	_, hasRepo := env["FABRIK_REPO_PATH"]
	assert.False(t, hasRepo, "no repo path, no env entry")
	_, hasBoard := env["FABRIK_BOARD_ID"]
	assert.False(t, hasBoard)
	assert.NotEmpty(t, servers[0].Command)
}
