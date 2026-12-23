package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/apps"
	"github.com/ur-wesley/fabrik/cli/internal/mcpconfig"
	mcpdaemonserver "github.com/ur-wesley/fabrik/cli/internal/mcpdaemon/server"
)

// isolateRegisterHome points home-scoped host configs at a temp directory.
func isolateRegisterHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", "")
	return home
}

func TestMCPRegisterSubcommandFlags(t *testing.T) {
	mcpCmd := findSubcommand(t, newRootCmd(), "mcp")
	names := map[string]bool{}
	for _, sub := range mcpCmd.Commands() {
		names[sub.Name()] = true
	}
	require.True(t, names["register"], "mcp register subcommand")

	register := findSubcommand(t, mcpCmd, "register")
	for _, flag := range []string{"app", "transport", "repo", "all"} {
		require.NotNil(t, register.Flags().Lookup(flag), "register --%s flag", flag)
	}
	out, err := run(t, "mcp", "register", "--help")
	require.NoError(t, err)
	for _, want := range []string{"--app", "--transport", "--repo", "--all"} {
		assert.Contains(t, out, want)
	}
}

// TestMCPRegisterStdioIsFailSafe covers the transport that needs no daemon: a
// plain stdio server in every selected host config.
func TestMCPRegisterStdioIsFailSafe(t *testing.T) {
	home := isolateRegisterHome(t)
	repo := t.TempDir()

	out, err := run(t, "mcp", "register",
		"--transport", "stdio", "--app", "cursor,opencode", "--repo", repo)
	require.NoError(t, err)
	assert.Contains(t, out, "stdio")
	assert.Contains(t, out, "cursor,opencode")

	var oc map[string]any
	require.NoError(t, json.Unmarshal(readRegisterFile(t, filepath.Join(repo, "opencode.json")), &oc))
	fabrik := ocFabrikEntry(t, oc)
	assert.Equal(t, "local", fabrik["type"])
	assert.Equal(t, []any{mcpconfig.Command(), "mcp"}, fabrik["command"])

	var cursor map[string]any
	require.NoError(t, json.Unmarshal(readRegisterFile(t, filepath.Join(home, ".cursor", "mcp.json")), &cursor))
	cursorFabrik := cursorFabrikEntry(t, cursor)
	assert.Equal(t, mcpconfig.Command(), cursorFabrik["command"])
	assert.Equal(t, []any{"mcp"}, cursorFabrik["args"])
}

// TestMCPRegisterConnectWritesProxy covers the --connect transport: the host
// launches `fabrik mcp --connect`, which ensures the shared daemon and still
// falls back to in-process stdio.
func TestMCPRegisterConnectWritesProxy(t *testing.T) {
	isolateRegisterHome(t)
	repo := t.TempDir()

	out, err := run(t, "mcp", "register",
		"--transport", "connect", "--all", "--repo", repo)
	require.NoError(t, err)
	assert.Contains(t, out, "connect")
	assert.Contains(t, out, apps.Gemini)
	assert.Contains(t, out, apps.T3Code)

	var oc map[string]any
	require.NoError(t, json.Unmarshal(readRegisterFile(t, filepath.Join(repo, "opencode.json")), &oc))
	assert.Equal(t, []any{mcpconfig.Command(), "mcp", "--connect"}, ocFabrikEntry(t, oc)["command"])

	var t3 map[string]any
	require.NoError(t, json.Unmarshal(readRegisterFile(t, filepath.Join(repo, ".mcp.json")), &t3))
	assert.Equal(t, []any{"mcp", "--connect"}, cursorFabrikEntry(t, t3)["args"])

	var gemini map[string]any
	require.NoError(t, json.Unmarshal(readRegisterFile(t, filepath.Join(
		os.Getenv("HOME"), ".gemini", "settings.json")), &gemini))
	assert.Equal(t, []any{"mcp", "--connect"}, cursorFabrikEntry(t, gemini)["args"])
}

// TestMCPRegisterDefaultsToCursorAndOpenCode pins the default host selection.
func TestMCPRegisterDefaultsToCursorAndOpenCode(t *testing.T) {
	isolateRegisterHome(t)
	repo := t.TempDir()

	out, err := run(t, "mcp", "register", "--transport", "stdio", "--repo", repo)
	require.NoError(t, err)
	assert.Contains(t, out, apps.Cursor+","+apps.OpenCode)
	assert.FileExists(t, filepath.Join(repo, "opencode.json"))
	assert.FileExists(t, filepath.Join(os.Getenv("HOME"), ".cursor", "mcp.json"))
	assert.NoFileExists(t, filepath.Join(os.Getenv("HOME"), ".gemini", "settings.json"))
}

// TestMCPRegisterRejectsUnknownTransport keeps typos loud.
func TestMCPRegisterRejectsUnknownTransport(t *testing.T) {
	isolateRegisterHome(t)
	_, err := run(t, "mcp", "register", "--transport", "carrier-pigeon", "--repo", t.TempDir())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown transport")
}

// TestResolveRegisterApps covers app selection without touching host configs.
func TestResolveRegisterApps(t *testing.T) {
	selected, err := resolveRegisterApps(nil, false)
	require.NoError(t, err)
	assert.Equal(t, []string{apps.Cursor, apps.OpenCode}, selected)

	selected, err = resolveRegisterApps(nil, true)
	require.NoError(t, err)
	assert.Equal(t, apps.All, selected)

	selected, err = resolveRegisterApps([]string{"pi,gemini,t3code"}, false)
	require.NoError(t, err)
	assert.Equal(t, []string{apps.Pi, apps.Gemini, apps.T3Code}, selected)

	_, err = resolveRegisterApps([]string{"nope"}, false)
	require.Error(t, err)
}

func TestMCPRegisterT3CodeStdioWritesDotMCPJSON(t *testing.T) {
	isolateRegisterHome(t)
	repo := t.TempDir()
	dotMCP := filepath.Join(repo, ".mcp.json")
	require.NoError(t, os.WriteFile(dotMCP, []byte(`{"mcpServers":{"other":{"command":"other"}}}`), 0o644))

	out, err := run(t, "mcp", "register",
		"--transport", "stdio", "--app", "t3code", "--repo", repo)
	require.NoError(t, err)
	assert.Contains(t, out, "t3code")

	var doc map[string]any
	require.NoError(t, json.Unmarshal(readRegisterFile(t, dotMCP), &doc))
	servers := doc["mcpServers"].(map[string]any)
	assert.Contains(t, servers, "other")
	t3Fabrik := cursorFabrikEntry(t, doc)
	assert.Equal(t, mcpconfig.Command(), t3Fabrik["command"])
	assert.Equal(t, []any{"mcp"}, t3Fabrik["args"])
}

// TestResolveRegisterTransport covers transport resolution against a live
// daemon: auto and http reuse it, stdio and connect need no daemon at all.
func TestResolveRegisterTransport(t *testing.T) {
	root := t.TempDir()
	t.Setenv("FABRIK_MCP_DAEMON_JSON", filepath.Join(root, "mcp-daemon.json"))
	t.Setenv("FABRIK_MEMORY_DIR", filepath.Join(root, "memory"))
	t.Setenv("FABRIK_CANVAS_DIR", filepath.Join(root, "canvas"))

	// No daemon: the two daemon-free transports still resolve.
	cmd := newMCPCmd()
	cmd.SetContext(t.Context())
	mode, daemon, err := resolveRegisterTransport(cmd, "stdio")
	require.NoError(t, err)
	assert.Equal(t, mcpconfig.ModeStdio, mode)
	assert.Nil(t, daemon)

	mode, daemon, err = resolveRegisterTransport(cmd, "connect")
	require.NoError(t, err)
	assert.Equal(t, mcpconfig.ModeConnect, mode)
	assert.Nil(t, daemon)

	_, _, err = resolveRegisterTransport(cmd, "carrier-pigeon")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown transport")

	// A live daemon: auto and http both select the HTTP transport and hand the
	// record to the host writers.
	srv, err := mcpdaemonserver.NewServer(mcpdaemonserver.Options{})
	require.NoError(t, err)
	t.Cleanup(func() {
		if cerr := srv.Close(); cerr != nil {
			t.Logf("close daemon: %v", cerr)
		}
		resetSharedStores()
	})

	for _, transport := range []string{"auto", "http", ""} {
		mode, daemon, err = resolveRegisterTransport(cmd, transport)
		require.NoError(t, err, transport)
		assert.Equal(t, mcpconfig.ModeHTTP, mode, transport)
		require.NotNil(t, daemon, transport)
		assert.Equal(t, srv.Info().URL, daemon.URL, transport)
	}
}

func readRegisterFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	return raw
}

func ocFabrikEntry(t *testing.T, doc map[string]any) map[string]any {
	t.Helper()
	mcp, ok := doc["mcp"].(map[string]any)
	require.True(t, ok, "expected an mcp map")
	fabrik, ok := mcp["fabrik"].(map[string]any)
	require.True(t, ok, "expected a fabrik entry")
	return fabrik
}

func cursorFabrikEntry(t *testing.T, doc map[string]any) map[string]any {
	t.Helper()
	servers, ok := doc["mcpServers"].(map[string]any)
	require.True(t, ok, "expected an mcpServers map")
	fabrik, ok := servers["fabrik"].(map[string]any)
	require.True(t, ok, "expected a fabrik entry")
	return fabrik
}
