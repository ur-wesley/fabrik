package canvasapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/apps"
	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
)

func setTestHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
}

func TestCanvasMCPHostStatusAndRegistration(t *testing.T) {
	home := t.TempDir()
	repo := filepath.Join(t.TempDir(), "repo")
	require.NoError(t, os.MkdirAll(repo, 0o755))
	setTestHome(t, home)

	before, err := CanvasGetMCPHostStatus(repo)
	require.NoError(t, err)
	require.Len(t, before, len(apps.All))
	for _, host := range before {
		require.False(t, host.Registered, "expected %s unregistered initially", host.App)
		require.Empty(t, host.Error, "expected no error for missing config on %s", host.App)
	}

	selected := []string{
		apps.Cursor,
		apps.OpenCode,
		apps.Pi,
		apps.Antigravity,
		apps.Gemini,
		apps.T3Code,
	}
	after, err := CanvasRegisterFabrikMCP(selected, repo)
	require.NoError(t, err)

	byApp := make(map[string]MCPHostRegistration, len(after))
	for _, host := range after {
		byApp[host.App] = host
	}
	for _, app := range selected {
		reg, ok := byApp[app]
		require.True(t, ok, "missing host status for %s", app)
		require.True(t, reg.Registered, "expected %s to be registered", app)
		require.NotEmpty(t, reg.Command, "expected command populated for %s", app)
		require.NotEmpty(t, reg.ConfigPath, "expected config path populated for %s", app)
	}
	require.False(t, byApp[apps.DeepSeek].Registered)
}

func TestCanvasRegisterFabrikMCPValidation(t *testing.T) {
	home := t.TempDir()
	setTestHome(t, home)

	_, err := CanvasRegisterFabrikMCP(nil, "")
	require.Error(t, err)

	_, err = CanvasRegisterFabrikMCP([]string{"unknown-ide"}, "")
	require.Error(t, err)

	_, err = CanvasRegisterFabrikMCP([]string{apps.OpenCode}, "")
	require.Error(t, err)

	_, err = CanvasRegisterFabrikMCP([]string{apps.T3Code}, "")
	require.Error(t, err)
	require.Contains(t, err.Error(), "T3 Code registration requires an active repository path")

	noRepoStatus, err := CanvasGetMCPHostStatus("")
	require.NoError(t, err)
	byApp := hostByApp(noRepoStatus)
	openCodeStatus := byApp[apps.OpenCode]
	require.False(t, openCodeStatus.Registered)
	require.Contains(t, openCodeStatus.Error, "repository")

	t3Status := byApp[apps.T3Code]
	require.False(t, t3Status.Registered)
	require.Equal(t, "T3 Code", t3Status.Label)
	require.Equal(t, ".mcp.json", t3Status.ConfigPath)
	require.Equal(t, "repo", t3Status.Scope)
	require.Contains(t, t3Status.Error, "Select a repository to inspect or register .mcp.json")
}

// hostByApp indexes a status list by app name.
func hostByApp(list []MCPHostRegistration) map[string]MCPHostRegistration {
	out := make(map[string]MCPHostRegistration, len(list))
	for _, host := range list {
		out[host.App] = host
	}
	return out
}

// TestCanvasGetMCPHostStatusReportsRemoteEndpoints covers remote-mode entries:
// OpenCode `type: remote` and Cursor `url` carry no command, so the status row
// must surface the daemon endpoint instead of a blank line in Settings.
func TestCanvasGetMCPHostStatusReportsRemoteEndpoints(t *testing.T) {
	home := t.TempDir()
	repo := filepath.Join(t.TempDir(), "repo")
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".cursor"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".cursor"), 0o755))
	setTestHome(t, home)

	openCodeURL := "http://127.0.0.1:4321/mcp?cwd=" + url.QueryEscape(repo)
	writeJSONFile(t, filepath.Join(repo, "opencode.json"), map[string]any{
		"mcp": map[string]any{
			"fabrik": map[string]any{
				"type":    "remote",
				"url":     openCodeURL,
				"headers": map[string]any{"Authorization": "Bearer daemon-token"},
				"enabled": true,
			},
		},
	})
	cursorURL := "http://127.0.0.1:4321/mcp?cwd=" + url.QueryEscape(repo)
	writeJSONFile(t, filepath.Join(home, ".cursor", "mcp.json"), map[string]any{
		"mcpServers": map[string]any{
			"fabrik": map[string]any{
				"url":     cursorURL,
				"headers": map[string]any{"Authorization": "Bearer daemon-token"},
			},
		},
	})

	status, err := CanvasGetMCPHostStatus(repo)
	require.NoError(t, err)
	byApp := hostByApp(status)

	openCode := byApp[apps.OpenCode]
	require.True(t, openCode.Registered)
	require.Equal(t, openCodeURL, openCode.Command)
	require.True(t, strings.HasPrefix(openCode.Command, "http://127.0.0.1:"))

	cursor := byApp[apps.Cursor]
	require.True(t, cursor.Registered)
	require.Equal(t, cursorURL, cursor.Command)
	require.True(t, strings.HasPrefix(cursor.Command, "http://127.0.0.1:"))
}

// TestCanvasRegisterFabrikMCPUsesHTTPModeWithLiveDaemon proves registration
// credits a running shared daemon: the user-scoped Cursor config gets the HTTP
// endpoint with its bearer token, while repo-local files (opencode.json and
// repo/.cursor/mcp.json) stay credential-free with the --connect proxy.
func TestCanvasRegisterFabrikMCPUsesHTTPModeWithLiveDaemon(t *testing.T) {
	home := t.TempDir()
	repo := filepath.Join(t.TempDir(), "repo")
	require.NoError(t, os.MkdirAll(repo, 0o755))
	setTestHome(t, home)

	daemonSrv, infoPath := startTestMCPDaemon(t)
	wantURL := daemonSrv.URL + mcpdaemon.MCPPath + "?cwd=" + url.QueryEscape(repo)

	status, err := CanvasRegisterFabrikMCP([]string{apps.OpenCode, apps.Cursor, apps.T3Code}, repo)
	require.NoError(t, err)
	byApp := hostByApp(status)

	require.True(t, byApp[apps.OpenCode].Registered)
	require.NotEmpty(t, byApp[apps.OpenCode].Command)
	require.True(t, byApp[apps.Cursor].Registered)
	require.NotEmpty(t, byApp[apps.Cursor].Command)
	require.True(t, byApp[apps.T3Code].Registered)
	require.NotEmpty(t, byApp[apps.T3Code].Command)

	ocFabrik := requireMCPEntry(t, readJSONFile(t, filepath.Join(repo, "opencode.json")), "mcp")
	require.Equal(t, "local", ocFabrik["type"])
	require.Contains(t, ocFabrik, "command")
	require.NotContains(t, ocFabrik, "url")
	require.NotContains(t, ocFabrik, "headers")
	rawOC, err := os.ReadFile(filepath.Join(repo, "opencode.json"))
	require.NoError(t, err)
	require.NotContains(t, string(rawOC), "daemon-token")

	repoCursorPath := filepath.Join(repo, ".cursor", "mcp.json")
	repoEntry := requireMCPEntry(t, readJSONFile(t, repoCursorPath), "mcpServers")
	require.Contains(t, repoEntry, "command")
	require.NotContains(t, repoEntry, "url")
	require.NotContains(t, repoEntry, "headers")
	rawRepoCursor, err := os.ReadFile(repoCursorPath)
	require.NoError(t, err)
	require.NotContains(t, string(rawRepoCursor), "daemon-token")

	homeEntry := requireMCPEntry(t, readJSONFile(t, filepath.Join(home, ".cursor", "mcp.json")), "mcpServers")
	require.Equal(t, wantURL, homeEntry["url"])
	require.NotContains(t, homeEntry, "command")

	t3Path := filepath.Join(repo, ".mcp.json")
	t3Entry := requireMCPEntry(t, readJSONFile(t, t3Path), "mcpServers")
	require.Contains(t, t3Entry, "command")
	require.NotContains(t, t3Entry, "url")
	require.NotContains(t, t3Entry, "headers")
	rawT3, err := os.ReadFile(t3Path)
	require.NoError(t, err)
	require.NotContains(t, string(rawT3), "daemon-token")

	require.FileExists(t, infoPath)
}

// TestCanvasRegisterFabrikMCPFallsBackToStdioWithoutDaemon keeps the local
// transport when no daemon is running: registration never writes a dead URL.
func TestCanvasRegisterFabrikMCPFallsBackToStdioWithoutDaemon(t *testing.T) {
	home := t.TempDir()
	repo := filepath.Join(t.TempDir(), "repo")
	require.NoError(t, os.MkdirAll(repo, 0o755))
	setTestHome(t, home)
	// An isolated discovery path with no record: no daemon is running.
	t.Setenv(mcpdaemon.InfoPathEnv, filepath.Join(t.TempDir(), mcpdaemon.InfoFileName))

	status, err := CanvasRegisterFabrikMCP([]string{apps.OpenCode, apps.Cursor, apps.T3Code}, repo)
	require.NoError(t, err)
	byApp := hostByApp(status)
	require.True(t, byApp[apps.OpenCode].Registered)
	require.NotEmpty(t, byApp[apps.OpenCode].Command)
	require.True(t, byApp[apps.Cursor].Registered)
	require.NotEmpty(t, byApp[apps.Cursor].Command)
	require.True(t, byApp[apps.T3Code].Registered)
	require.NotEmpty(t, byApp[apps.T3Code].Command)

	ocFabrik := requireMCPEntry(t, readJSONFile(t, filepath.Join(repo, "opencode.json")), "mcp")
	require.Equal(t, "local", ocFabrik["type"])
	require.Contains(t, ocFabrik, "command")
	require.NotContains(t, ocFabrik, "url")

	entry := requireMCPEntry(t, readJSONFile(t, filepath.Join(home, ".cursor", "mcp.json")), "mcpServers")
	require.Contains(t, entry, "command")
	require.NotContains(t, entry, "url")

	t3Entry := requireMCPEntry(t, readJSONFile(t, filepath.Join(repo, ".mcp.json")), "mcpServers")
	require.Contains(t, t3Entry, "command")
	require.NotContains(t, t3Entry, "url")
}

// startTestMCPDaemon publishes a discovery record for a stub daemon that answers
// the health probe, and points FABRIK_MCP_DAEMON_JSON at it.
func startTestMCPDaemon(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	infoPath := filepath.Join(t.TempDir(), mcpdaemon.InfoFileName)
	require.NoError(t, mcpdaemon.WriteInfo(infoPath, mcpdaemon.DaemonInfo{
		PID:     os.Getpid(),
		BaseURL: srv.URL,
		URL:     srv.URL + mcpdaemon.MCPPath,
		SSEURL:  srv.URL + mcpdaemon.SSEPath,
		Token:   "daemon-token",
	}))
	t.Setenv(mcpdaemon.InfoPathEnv, infoPath)
	return srv, infoPath
}

// writeJSONFile writes one JSON document, creating parent directories.
func writeJSONFile(t *testing.T, path string, doc map[string]any) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	raw, err := json.MarshalIndent(doc, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, append(raw, '\n'), 0o600))
}

// readJSONFile decodes one JSON object written by a host registration.
func readJSONFile(t *testing.T, path string) map[string]any {
	t.Helper()
	//nolint:gosec // G304: test-owned temp config path
	raw, err := os.ReadFile(path)
	require.NoError(t, err, path)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(raw, &doc), path)
	return doc
}

// requireMCPEntry returns the fabrik entry under rootKey.
func requireMCPEntry(t *testing.T, doc map[string]any, rootKey string) map[string]any {
	t.Helper()
	servers, ok := doc[rootKey].(map[string]any)
	require.True(t, ok, "expected %q to be an object", rootKey)
	entry, ok := servers["fabrik"].(map[string]any)
	require.True(t, ok, "expected a fabrik entry under %q", rootKey)
	return entry
}
