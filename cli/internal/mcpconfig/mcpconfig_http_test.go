package mcpconfig

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/apps"
	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
)

// isolateHostHome points home-scoped host configs at a temp directory.
func isolateHostHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", "")
	return home
}

// seedDeepSeekProfile creates one installed DeepSeek Harness profile, so
// registerDeepSeek has a Cordis patch to write.
func seedDeepSeekProfile(t *testing.T, home string) string {
	t.Helper()
	profile := filepath.Join(home, ".dsh", "profiles", "desktop")
	require.NoError(t, os.MkdirAll(profile, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(profile, "package.json"), []byte("{}"), 0o644))
	return filepath.Join(profile, "cordis.patch.yml")
}

// TestRegisterWithModeHTTPWritesRemoteEntries covers the shared-daemon
// transport: hosts that speak remote MCP get the daemon endpoint, stdio-only
// hosts get --connect so they still reach the same daemon.
func TestRegisterWithModeHTTPWritesRemoteEntries(t *testing.T) {
	stubPathHit(t)
	home := isolateHostHome(t)
	deepSeekPatch := seedDeepSeekProfile(t, home)
	repo := t.TempDir()
	info := &mcpdaemon.DaemonInfo{URL: "http://127.0.0.1:4321/mcp", Token: "daemon-token"}
	wantURL := "http://127.0.0.1:4321/mcp?cwd=" + url.QueryEscape(repo)

	require.NoError(t, RegisterWithMode(
		[]string{apps.OpenCode, apps.Cursor, apps.Gemini, apps.Pi, apps.Antigravity, apps.DeepSeek},
		repo, ModeHTTP, info,
	))

	// OpenCode: a remote server with bearer credentials.
	var oc map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(repo, "opencode.json")), &oc))
	ocFabrik := requireFabrik(t, requireServers(t, oc, "mcp"))
	assert.Equal(t, "remote", ocFabrik["type"])
	assert.Equal(t, wantURL, ocFabrik["url"])
	assert.Equal(t, "Bearer daemon-token", requireAuth(t, ocFabrik))
	assert.Equal(t, true, ocFabrik["enabled"])
	assert.NotContains(t, ocFabrik, "command")

	// Cursor: the mcpServers shape with url + headers, at both scopes.
	for _, path := range []string{
		filepath.Join(home, ".cursor", "mcp.json"),
		filepath.Join(repo, ".cursor", "mcp.json"),
	} {
		var root map[string]any
		require.NoError(t, json.Unmarshal(mustRead(t, path), &root))
		fabrik := requireFabrik(t, requireServers(t, root, "mcpServers"))
		assert.Equal(t, wantURL, fabrik["url"], path)
		assert.Equal(t, "Bearer daemon-token", requireAuth(t, fabrik), path)
		assert.NotContains(t, fabrik, "command", path)
	}

	// Gemini, Pi, and Antigravity keep a stdio proxy that ensures the daemon.
	for _, path := range []string{
		filepath.Join(home, ".gemini", "settings.json"),
		PiMCPConfigPath(home),
		filepath.Join(home, ".gemini", "antigravity", "mcp.json"),
	} {
		var root map[string]any
		require.NoError(t, json.Unmarshal(mustRead(t, path), &root))
		fabrik := requireFabrik(t, requireServers(t, root, "mcpServers"))
		assert.Equal(t, "fabrik", fabrik["command"], path)
		assert.Equal(t, []any{"mcp", "--connect"}, fabrik["args"], path)
	}

	// DeepSeek Harness patches its Cordis row with the same --connect proxy.
	body := string(mustRead(t, deepSeekPatch))
	assert.Contains(t, body, "args: ['mcp', '--connect']")
	assert.Contains(t, body, "cwd: '"+repo+"'")
}

// TestRegisterWithModeConnectUsesConnectProxy covers the middle transport: every
// host launches `fabrik mcp --connect`, which starts or reuses the daemon and
// proxies stdio to it.
func TestRegisterWithModeConnectUsesConnectProxy(t *testing.T) {
	stubPathHit(t)
	home := isolateHostHome(t)
	deepSeekPatch := seedDeepSeekProfile(t, home)
	repo := t.TempDir()

	require.NoError(t, RegisterWithMode(
		[]string{apps.OpenCode, apps.Cursor, apps.Gemini, apps.Pi, apps.Antigravity, apps.DeepSeek},
		repo, ModeConnect, nil,
	))

	// OpenCode keeps its local command array, with the extra argument.
	var oc map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(repo, "opencode.json")), &oc))
	ocFabrik := requireFabrik(t, requireServers(t, oc, "mcp"))
	assert.Equal(t, "local", ocFabrik["type"])
	assert.Equal(t, []any{"fabrik", "mcp", "--connect"}, ocFabrik["command"])

	for _, path := range []string{
		filepath.Join(home, ".cursor", "mcp.json"),
		filepath.Join(home, ".gemini", "settings.json"),
		PiMCPConfigPath(home),
		filepath.Join(home, ".gemini", "antigravity", "mcp.json"),
	} {
		var root map[string]any
		require.NoError(t, json.Unmarshal(mustRead(t, path), &root))
		fabrik := requireFabrik(t, requireServers(t, root, "mcpServers"))
		assert.Equal(t, "fabrik", fabrik["command"], path)
		assert.Equal(t, []any{"mcp", "--connect"}, fabrik["args"], path)
	}

	assert.Contains(t, string(mustRead(t, deepSeekPatch)), "args: ['mcp', '--connect']")
}

// TestRegisterWithModeStdioMatchesRegister keeps the default transport byte for
// byte what Register always wrote.
func TestRegisterWithModeStdioMatchesRegister(t *testing.T) {
	stubPathHit(t)
	isolateHostHome(t)

	first := t.TempDir()
	require.NoError(t, Register([]string{apps.Cursor, apps.OpenCode}, first))
	second := t.TempDir()
	require.NoError(t, RegisterWithMode([]string{apps.Cursor, apps.OpenCode}, second, ModeStdio, nil))

	assert.Equal(t, string(mustRead(t, filepath.Join(first, "opencode.json"))),
		string(mustRead(t, filepath.Join(second, "opencode.json"))))
}

// TestRegisterWithModeHTTPWithoutDaemonFallsBackToStdio proves a nil daemon
// never writes a remote entry: the hosts keep the local stdio server.
func TestRegisterWithModeHTTPWithoutDaemonFallsBackToStdio(t *testing.T) {
	stubPathHit(t)
	isolateHostHome(t)
	repo := t.TempDir()

	require.NoError(t, RegisterWithMode([]string{apps.OpenCode, apps.Cursor}, repo, ModeHTTP, nil))

	var oc map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(repo, "opencode.json")), &oc))
	ocFabrik := requireFabrik(t, requireServers(t, oc, "mcp"))
	assert.Equal(t, "local", ocFabrik["type"])
	assert.Equal(t, []any{"fabrik", "mcp", "--connect"}, ocFabrik["command"])
}

// TestDaemonURLWithCwd covers the query pinning used by the remote entries.
func TestDaemonURLWithCwd(t *testing.T) {
	assert.Equal(t, "http://127.0.0.1:1/mcp?cwd=%2Frepo",
		daemonURLWithCwd("http://127.0.0.1:1/mcp", "/repo"))
	assert.Equal(t, "http://127.0.0.1:1/mcp?session_token=t&cwd=%2Frepo",
		daemonURLWithCwd("http://127.0.0.1:1/mcp?session_token=t", "/repo"))
	assert.Equal(t, "http://127.0.0.1:1/mcp", daemonURLWithCwd("http://127.0.0.1:1/mcp", " "))
	assert.Equal(t, "", daemonURLWithCwd("  ", "/repo"))
}

// requireAuth returns the Authorization header of a host entry.
func requireAuth(t *testing.T, entry map[string]any) string {
	t.Helper()
	headers, ok := entry["headers"].(map[string]any)
	require.True(t, ok, "expected headers to be an object")
	auth, ok := headers["Authorization"].(string)
	require.True(t, ok, "expected an Authorization header")
	return auth
}
