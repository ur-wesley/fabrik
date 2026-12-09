package canvasacp

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
	"github.com/ur-wesley/fabrik/cli/internal/mcpsession"
)

// fakeDaemon stands in for the shared MCP daemon's control surface: /health and
// /internal/sessions. It pins a real discovery file so the Canvas runtime code
// takes its HTTP path without pulling the daemon's tool registry (and this
// package's own importers) into this test binary.
type fakeDaemon struct {
	server   *httptest.Server
	info     mcpdaemon.DaemonInfo
	infoPath string

	mu       sync.Mutex
	sessions []mcpsession.SessionConfig
}

// startFakeDaemon publishes a discovery record for a fresh fake daemon and
// points FABRIK_MCP_DAEMON_JSON at it, which un-isolates the canvas MCP path.
func startFakeDaemon(t *testing.T) *fakeDaemon {
	t.Helper()
	d := &fakeDaemon{}
	mux := http.NewServeMux()
	mux.HandleFunc(mcpdaemon.HealthPath, func(w http.ResponseWriter, r *http.Request) {
		if !d.authorized(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		writeFakeJSON(t, w, map[string]any{"ok": true, "sessions": d.sessionCount()})
	})
	mux.HandleFunc(mcpdaemon.SessionsPath, func(w http.ResponseWriter, r *http.Request) {
		if !d.authorized(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var cfg mcpsession.SessionConfig
		if err := json.NewDecoder(io.LimitReader(r.Body, mcpdaemon.MaxInternalBody)).Decode(&cfg); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		token := d.register(cfg)
		writeFakeJSON(t, w, mcpdaemon.SessionRegisterResponse{
			SessionToken: token,
			MCPURL:       d.info.BaseURL + mcpdaemon.MCPPath + "?" + mcpdaemon.SessionQueryParam + "=" + token,
			SSEURL:       d.info.BaseURL + mcpdaemon.SSEPath + "?" + mcpdaemon.SessionQueryParam + "=" + token,
		})
	})
	d.server = httptest.NewServer(mux)
	t.Cleanup(d.server.Close)

	d.infoPath = filepath.Join(t.TempDir(), mcpdaemon.InfoFileName)
	d.info = mcpdaemon.DaemonInfo{
		PID:           os.Getpid(),
		BaseURL:       d.server.URL,
		URL:           d.server.URL + mcpdaemon.MCPPath,
		SSEURL:        d.server.URL + mcpdaemon.SSEPath,
		Token:         "daemon-token",
		Version:       "test",
		SchemaVersion: mcpdaemon.SchemaVersion(),
	}
	require.NoError(t, mcpdaemon.WriteInfo(d.infoPath, d.info))
	t.Setenv(mcpdaemon.InfoPathEnv, d.infoPath)
	return d
}

// stop makes the daemon unreachable but leaves the discovery record behind, so
// callers exercise the "record without a live owner" fallback.
func (d *fakeDaemon) stop() {
	d.server.Close()
}

func (d *fakeDaemon) authorized(r *http.Request) bool {
	return r.Header.Get("Authorization") == "Bearer "+d.info.Token
}

func (d *fakeDaemon) register(cfg mcpsession.SessionConfig) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sessions = append(d.sessions, cfg)
	return "sess-" + strconv.Itoa(len(d.sessions))
}

func (d *fakeDaemon) sessionCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.sessions)
}

func (d *fakeDaemon) lastSession() (mcpsession.SessionConfig, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.sessions) == 0 {
		return mcpsession.SessionConfig{}, false
	}
	return d.sessions[len(d.sessions)-1], true
}

func writeFakeJSON(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	require.NoError(t, json.NewEncoder(w).Encode(v))
}

// hostProfile is a Canvas session carrying every host binding the daemon
// session must reproduce.
func hostProfile() RuntimeProfile {
	return RuntimeProfile{
		ParentProvider:      "opencode",
		ParentAgent:         "build",
		AccessMode:          "full",
		HostToken:           "host-token",
		SessionID:           "sess-1",
		TurnID:              "turn-1",
		BoardID:             "board-1",
		AllowedSubagents:    []string{"explore", "builder", "ENGINEER"},
		HasAllowedSubagents: true,
		SubagentModels:      map[string]string{"builder": "cursor:composer-1"},
		FastModel:           "fast-1",
		SubagentDepth:       2,
	}
}

// TestFabrikMCPEntryUsesDaemonSession proves the opencode entry becomes a remote
// server pointed at a scoped daemon session instead of a spawned stdio process.
func TestFabrikMCPEntryUsesDaemonSession(t *testing.T) {
	daemon := startFakeDaemon(t)
	repo := t.TempDir()

	entry := fabrikMCPEntryWithProfile(repo, hostProfile(), true)

	require.Equal(t, "remote", entry["type"])
	url, ok := entry["url"].(string)
	require.True(t, ok)
	assert.Contains(t, url, mcpdaemon.MCPPath)
	assert.Contains(t, url, mcpdaemon.SessionQueryParam+"=sess-1", "the entry carries the scoped session token")
	assert.Equal(t, true, entry["enabled"])

	headers, ok := entry["headers"].(map[string]string)
	require.True(t, ok, "headers must stay a string map for the opencode config")
	assert.Equal(t, "Bearer "+daemon.info.Token, headers["Authorization"])
	assert.NotContains(t, url, daemon.info.Token, "the daemon bearer token never leaks into the URL")

	// A disabled Fabrik server keeps the remote shape but stays off.
	disabled := fabrikMCPEntryWithProfile(repo, hostProfile(), false)
	assert.Equal(t, false, disabled["enabled"])

	// The registered session pins the host binding on the daemon side.
	pinned, ok := daemon.lastSession()
	require.True(t, ok)
	assert.Equal(t, repo, pinned.Cwd)
	assert.Equal(t, repo, pinned.RepoPath)
	assert.Equal(t, "all", pinned.RawTools)
	assert.True(t, pinned.IsMCPAgent)
	assert.Equal(t, "host-token", pinned.HostToken)
	assert.Equal(t, "sess-1", pinned.SessionID)
	assert.Equal(t, "turn-1", pinned.TurnID)
	assert.Equal(t, "board-1", pinned.BoardID)
	assert.Equal(t, "opencode", pinned.ParentProvider)
	assert.Equal(t, "build", pinned.ParentAgent)
	assert.Equal(t, "full", pinned.AccessMode)
	assert.Equal(t, []string{"explore", "builder"}, pinned.AllowedSubagents)
	assert.True(t, pinned.HasAllowedSubagents)
	assert.Equal(t, map[string]string{"builder": "cursor:composer-1"}, pinned.SubagentModels)
	assert.Equal(t, "fast-1", pinned.FastModel)
	assert.Equal(t, 2, pinned.SubagentDepth)
	assert.True(t, pinned.HasSubagentDepth)
}

// TestStandardMCPServersMapUsesDaemonSession covers the Cursor/Claude/Pi/Gemini
// shape: url + Authorization headers, no command, no env block.
func TestStandardMCPServersMapUsesDaemonSession(t *testing.T) {
	daemon := startFakeDaemon(t)
	repo := t.TempDir()

	servers := buildStandardMCPServersMap(repo, RuntimeProfile{})
	fabrik, ok := servers["fabrik"].(map[string]any)
	require.True(t, ok)

	url, ok := fabrik["url"].(string)
	require.True(t, ok, "the standard map writes a remote url")
	assert.Contains(t, url, mcpdaemon.SessionQueryParam+"=")
	assert.NotContains(t, fabrik, "command")
	assert.NotContains(t, fabrik, "env")

	headers, ok := fabrik["headers"].(map[string]string)
	require.True(t, ok)
	assert.Equal(t, "Bearer "+daemon.info.Token, headers["Authorization"])
	assert.Equal(t, 1, daemon.sessionCount())
}

// TestCanvasMCPEntriesFallBackToStdio proves both entry builders keep a working
// stdio server when the daemon is gone: the record may still be on disk, but a
// dead owner is treated as absent.
func TestCanvasMCPEntriesFallBackToStdio(t *testing.T) {
	daemon := startFakeDaemon(t)
	daemon.stop()
	repo := t.TempDir()
	bin := resolveFabrikMCPBin(repo)

	entry := fabrikMCPEntryWithProfile(repo, hostProfile(), true)
	assert.Equal(t, "local", entry["type"], "a stopped daemon falls back to the stdio server")
	assert.Equal(t, []string{bin, "mcp"}, entry["command"])
	env, ok := entry["environment"].(map[string]string)
	require.True(t, ok)
	assert.Equal(t, "all", env["FABRIK_MCP_TOOLS"])
	assert.Equal(t, "1", env[FabrikMCPAgentEnv])
	assert.Equal(t, "host-token", env["FABRIK_HOST_TOKEN"])

	servers := buildStandardMCPServersMap(repo, RuntimeProfile{})
	fabrik, ok := servers["fabrik"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, bin, fabrik["command"])
	assert.Equal(t, []string{"mcp"}, fabrik["args"])
	assert.NotContains(t, fabrik, "url")
}

// TestCanvasMCPSessionIsolated pins the isolation rule: tests and the fake
// provider never reach a machine-wide daemon unless the test asks for one by
// setting its own discovery path.
func TestCanvasMCPSessionIsolated(t *testing.T) {
	t.Setenv(mcpdaemon.InfoPathEnv, "")
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	assert.True(t, canvasMCPSessionIsolated(), "the fake provider never touches the daemon")

	t.Setenv("FABRIK_CANVAS_FAKE", "")
	assert.True(t, canvasMCPSessionIsolated(), "unit tests stay deterministic by default")

	t.Setenv(mcpdaemon.InfoPathEnv, filepath.Join(t.TempDir(), mcpdaemon.InfoFileName))
	assert.False(t, canvasMCPSessionIsolated(), "an explicit discovery file opts the test in")
}

// TestTryRegisterDaemonSessionRequiresDaemon proves a missing daemon is not
// spawned from a Canvas session unless FABRIK_MCP_AUTO_DAEMON opts in.
func TestTryRegisterDaemonSessionRequiresDaemon(t *testing.T) {
	t.Setenv(mcpdaemon.InfoPathEnv, filepath.Join(t.TempDir(), mcpdaemon.InfoFileName))
	t.Setenv(FabrikMCPAutoDaemonEnv, "")

	url, token, ok := tryRegisterDaemonSession(t.TempDir(), RuntimeProfile{})
	assert.False(t, ok)
	assert.Empty(t, url)
	assert.Empty(t, token)
}

// TestSessionConfigForCanvasPinsProfile checks the daemon-side session config
// carries the profile and the canvas dir.
func TestSessionConfigForCanvasPinsProfile(t *testing.T) {
	canvasDir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", canvasDir)

	cfg := sessionConfigForCanvas(" /repo ", hostProfile())
	assert.Equal(t, "/repo", cfg.Cwd)
	assert.Equal(t, "/repo", cfg.RepoPath)
	assert.Equal(t, "all", cfg.RawTools)
	assert.True(t, cfg.IsMCPAgent)
	assert.Equal(t, "host-token", cfg.HostToken)
	assert.Equal(t, []string{"explore", "builder"}, cfg.AllowedSubagents)
	assert.Equal(t, 2, cfg.SubagentDepth)
	assert.True(t, cfg.HasSubagentDepth)
	assert.Equal(t, filepath.Clean(canvasDir), cfg.CanvasDir)

	empty := sessionConfigForCanvas("", RuntimeProfile{})
	assert.False(t, empty.HasSubagentDepth, "depth 0 is not a pinned depth")
	assert.Empty(t, empty.Cwd)
}
