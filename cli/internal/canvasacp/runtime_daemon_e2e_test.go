package canvasacp_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
	daemonserver "github.com/ur-wesley/fabrik/cli/internal/mcpdaemon/server"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

// TestMaterializeRuntimeWithSharedDaemon drives the Canvas runtime against a
// real in-process loopback daemon: every generated host config must point at a
// scoped HTTP session of that daemon, and must fall back to the stdio server
// once the daemon is gone.
//
// The test lives in the external canvasacp_test package because the daemon
// server imports the Fabrik tool registry, which imports Canvas — an internal
// test package would close that import cycle.
func TestMaterializeRuntimeWithSharedDaemon(t *testing.T) {
	root := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", filepath.Join(root, "canvas"))
	t.Setenv("FABRIK_MEMORY_DIR", filepath.Join(root, "memory"))
	t.Setenv("FABRIK_MCP_AUTO_DAEMON", "")
	infoPath := filepath.Join(root, mcpdaemon.InfoFileName)
	t.Setenv(mcpdaemon.InfoPathEnv, infoPath)

	srv, err := daemonserver.NewServer(daemonserver.Options{InfoPath: infoPath})
	require.NoError(t, err)
	t.Cleanup(func() {
		if cerr := srv.Close(); cerr != nil {
			t.Logf("close daemon: %v", cerr)
		}
		memory.EnableSharedPool(false)
		canvasstore.ResetSharedPoolForTest()
	})
	live, ok := liveDaemonInfo(infoPath)
	require.True(t, ok)

	repo := filepath.Join(root, "repo")
	require.NoError(t, os.MkdirAll(repo, 0o750))
	profile := canvasacp.RuntimeProfile{
		ParentProvider: "opencode",
		ParentAgent:    "build",
		AccessMode:     "full",
		HostToken:      "host-token",
		SessionID:      "sess-1",
		TurnID:         "turn-1",
		BoardID:        "board-1",
	}

	ocDir, _, err := canvasacp.MaterializeRuntimeWithProfile(
		context.Background(), canvasacp.ProviderOpenCode, "board-1", repo, profile)
	require.NoError(t, err)
	ocMCP := readMCPDoc(t, filepath.Join(ocDir, "opencode.json"), "mcp")
	fabrikOC := requireEntry(t, ocMCP, "fabrik")
	assert.Equal(t, "remote", fabrikOC["type"])
	assertRemoteEntry(t, fabrikOC, live)

	cuDir, _, err := canvasacp.MaterializeRuntimeWithProfile(
		context.Background(), canvasacp.ProviderCursor, "board-1", repo, profile)
	require.NoError(t, err)
	cuMCP := readMCPDoc(t, filepath.Join(cuDir, "mcp.json"), "mcpServers")
	fabrikCU := requireEntry(t, cuMCP, "fabrik")
	assertRemoteEntry(t, fabrikCU, live)
	assert.NotContains(t, fabrikCU, "command", "a remote entry needs no stdio command")

	// A stopped daemon must not break a Canvas session: the next materialize
	// returns the stdio server that always works.
	require.NoError(t, srv.Close())
	t.Setenv("FABRIK_CANVAS_DIR", filepath.Join(root, "canvas-after-stop"))

	cuDir, _, err = canvasacp.MaterializeRuntimeWithProfile(
		context.Background(), canvasacp.ProviderCursor, "board-2", repo, canvasacp.RuntimeProfile{})
	require.NoError(t, err)
	localMCP := readMCPDoc(t, filepath.Join(cuDir, "mcp.json"), "mcpServers")
	fabrikLocal := requireEntry(t, localMCP, "fabrik")
	assert.NotContains(t, fabrikLocal, "url", "no daemon: stdio server")
	require.Contains(t, fabrikLocal, "command")
	assert.Equal(t, []any{"mcp", "--standalone"}, fabrikLocal["args"],
		"the stdio fallback pins --standalone so it cannot proxy to the stopped daemon")
	env, ok := fabrikLocal["env"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "all", env["FABRIK_MCP_TOOLS"])
	assert.Equal(t, "1", env["FABRIK_MCP_AGENT"])
}

// liveDaemonInfo reads the record the daemon just published.
func liveDaemonInfo(infoPath string) (mcpdaemon.DaemonInfo, bool) {
	return mcpdaemon.ReadInfo(infoPath)
}

// readMCPDoc parses a host config and returns its server map.
func readMCPDoc(t *testing.T, path, key string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(raw, &doc), path)
	servers, ok := doc[key].(map[string]any)
	require.True(t, ok, "%s: expected %q to be an object", path, key)
	return servers
}

// requireEntry returns one named server entry.
func requireEntry(t *testing.T, servers map[string]any, name string) map[string]any {
	t.Helper()
	entry, ok := servers[name].(map[string]any)
	require.True(t, ok, "expected a %q entry", name)
	return entry
}

// assertRemoteEntry checks the entry points at a scoped session of info.
func assertRemoteEntry(t *testing.T, entry map[string]any, info mcpdaemon.DaemonInfo) {
	t.Helper()
	url, ok := entry["url"].(string)
	require.True(t, ok, "expected a remote url")
	assert.Contains(t, url, mcpdaemon.SessionQueryParam+"=")
	assert.Contains(t, url, info.BaseURL, "the entry targets the running daemon")
	assert.NotContains(t, url, info.Token, "the daemon token stays in the headers")

	headers, ok := entry["headers"].(map[string]any)
	require.True(t, ok, "expected authorization headers")
	assert.Equal(t, "Bearer "+info.Token, headers["Authorization"])
}
