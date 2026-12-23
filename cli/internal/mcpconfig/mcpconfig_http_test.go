package mcpconfig

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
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
	origHome := userHomeDir
	userHomeDir = func() (string, error) { return home, nil }
	t.Cleanup(func() { userHomeDir = origHome })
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
// transport: the user-scoped Cursor config gets the daemon endpoint with
// owner-only permissions, while committable repo-local configs (opencode.json,
// repo/.cursor/mcp.json) stay token-free and use the --connect proxy.
func TestRegisterWithModeHTTPWritesRemoteEntries(t *testing.T) {
	stubPathHit(t)
	home := isolateHostHome(t)
	deepSeekPatch := seedDeepSeekProfile(t, home)
	repo := t.TempDir()
	info := &mcpdaemon.DaemonInfo{URL: "http://127.0.0.1:4321/mcp", Token: "daemon-token"}
	wantURL := "http://127.0.0.1:4321/mcp?cwd=" + url.QueryEscape(repo)

	require.NoError(t, RegisterWithMode(
		[]string{apps.OpenCode, apps.Cursor, apps.Gemini, apps.Pi, apps.Antigravity, apps.DeepSeek, apps.T3Code},
		repo, ModeHTTP, info,
	))

	// OpenCode is repo-local: a local --connect proxy with no daemon token.
	var oc map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(repo, "opencode.json")), &oc))
	ocFabrik := requireFabrik(t, requireServers(t, oc, "mcp"))
	assert.Equal(t, "local", ocFabrik["type"])
	assert.Equal(t, []any{"fabrik", "mcp", "--connect"}, ocFabrik["command"])
	assert.Equal(t, true, ocFabrik["enabled"])
	assert.NotContains(t, ocFabrik, "url")
	assert.NotContains(t, ocFabrik, "headers")

	// Repo-local Cursor config never carries the daemon bearer token.
	repoCursorPath := filepath.Join(repo, ".cursor", "mcp.json")
	var repoCursor map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, repoCursorPath), &repoCursor))
	repoFabrik := requireFabrik(t, requireServers(t, repoCursor, "mcpServers"))
	assert.Equal(t, "fabrik", repoFabrik["command"])
	assert.Equal(t, []any{"mcp", "--connect"}, repoFabrik["args"])
	assert.NotContains(t, repoFabrik, "url")
	assert.NotContains(t, repoFabrik, "headers")
	assert.NotContains(t, string(mustRead(t, repoCursorPath)), "daemon-token")
	assert.NotContains(t, string(mustRead(t, filepath.Join(repo, "opencode.json"))), "daemon-token")

	// User-scoped Cursor config may use the daemon HTTP endpoint with a bearer
	// header, and must be written owner-only.
	homeCursorPath := filepath.Join(home, ".cursor", "mcp.json")
	var homeCursor map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, homeCursorPath), &homeCursor))
	homeFabrik := requireFabrik(t, requireServers(t, homeCursor, "mcpServers"))
	assert.Equal(t, wantURL, homeFabrik["url"])
	assert.Equal(t, "Bearer daemon-token", requireAuth(t, homeFabrik))
	assert.NotContains(t, homeFabrik, "command")
	if runtime.GOOS != "windows" {
		st, err := os.Stat(homeCursorPath)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), st.Mode().Perm(), "token-bearing user config must be 0600")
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

	// T3 Code (.mcp.json) is repo-local: credential-free --connect proxy.
	t3Path := filepath.Join(repo, ".mcp.json")
	var t3Root map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, t3Path), &t3Root))
	t3Fabrik := requireFabrik(t, requireServers(t, t3Root, "mcpServers"))
	assert.Equal(t, "fabrik", t3Fabrik["command"])
	assert.Equal(t, []any{"mcp", "--connect"}, t3Fabrik["args"])
	assert.NotContains(t, t3Fabrik, "url")
	assert.NotContains(t, t3Fabrik, "headers")
	assert.NotContains(t, string(mustRead(t, t3Path)), "daemon-token")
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
		[]string{apps.OpenCode, apps.Cursor, apps.Gemini, apps.Pi, apps.Antigravity, apps.DeepSeek, apps.T3Code},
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

	var t3Root map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(repo, ".mcp.json")), &t3Root))
	t3Fabrik := requireFabrik(t, requireServers(t, t3Root, "mcpServers"))
	assert.Equal(t, "fabrik", t3Fabrik["command"])
	assert.Equal(t, []any{"mcp", "--connect"}, t3Fabrik["args"])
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

// TestRegisterStdioPreservesStricterCursorPermissions verifies a credential
// file that was already 0600 is not widened to 0644 when a later stdio
// registration rewrites it.
func TestRegisterStdioPreservesStricterCursorPermissions(t *testing.T) {
	stubPathHit(t)
	home := isolateHostHome(t)
	repo := t.TempDir()
	cursorPath := filepath.Join(home, ".cursor", "mcp.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(cursorPath), 0o755))
	require.NoError(t, os.WriteFile(cursorPath, []byte(`{"mcpServers":{"Fabrik":{"command":"old"}}}`), 0o600))
	require.NoError(t, os.Chmod(cursorPath, 0o600))

	require.NoError(t, Register([]string{apps.Cursor}, repo))

	var root map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, cursorPath), &root))
	servers := requireServers(t, root, "mcpServers")
	require.Len(t, servers, 1, "case-variant Fabrik key must be replaced, not duplicated")
	require.Contains(t, servers, "fabrik")
	if runtime.GOOS != "windows" {
		st, err := os.Stat(cursorPath)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), st.Mode().Perm(),
			"stdio re-registration must not widen an existing 0600 file")
	}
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
