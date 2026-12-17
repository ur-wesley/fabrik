package canvasacp

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
	"github.com/ur-wesley/fabrik/cli/internal/mcpsession"
)

// fakeDaemon stands in for the shared MCP daemon's control surface: /health,
// /internal/sessions and the per-turn rebind. It pins a real discovery file so
// the Canvas runtime code takes its HTTP path without pulling the daemon's tool
// registry (and this package's own importers) into this test binary.
type fakeDaemon struct {
	server      *httptest.Server
	infoPath    string
	sessions    []mcpsession.SessionConfig
	turns       []fakeTurnUpdate
	info        mcpdaemon.DaemonInfo
	mu          sync.Mutex
	rejectTurns bool
}

// fakeTurnUpdate is one POST /internal/sessions/{token}/turn the runtime sent.
type fakeTurnUpdate struct {
	SessionToken string
	Config       mcpsession.SessionConfig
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
	mux.HandleFunc(mcpdaemon.SessionsPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if !d.authorized(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, mcpdaemon.SessionsPath+"/")
		token, action, _ := strings.Cut(rest, "/")
		if action != mcpdaemon.TurnPathSegment || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var cfg mcpsession.SessionConfig
		if err := json.NewDecoder(io.LimitReader(r.Body, mcpdaemon.MaxInternalBody)).Decode(&cfg); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if !d.recordTurn(token, cfg) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		writeFakeJSON(t, w, map[string]any{"ok": true})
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
		// A current daemon serves the narrow chat surface, honors the
		// per-turn policy a Canvas session registers with, and carries the
		// action tools an agent turn requests.
		ChatTools:      true,
		ChatTurnPolicy: true,
		ChatActions:    true,
		ChatGitRemote:  true,
		ChatRenderHTML: true,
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

// recordTurn stores one rebind request, reporting false for an unknown token so
// the fake answers like the real daemon.
func (d *fakeDaemon) recordTurn(token string, cfg mcpsession.SessionConfig) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.rejectTurns {
		return false
	}
	known := false
	for i := range d.sessions {
		if "sess-"+strconv.Itoa(i+1) == token {
			known = true
			break
		}
	}
	if !known {
		return false
	}
	d.turns = append(d.turns, fakeTurnUpdate{SessionToken: token, Config: cfg})
	return true
}

// rejectTurnRebinds makes the fake refuse every rebind, modelling a daemon that
// lost the session between registration and the turn.
func (d *fakeDaemon) rejectTurnRebinds() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.rejectTurns = true
}

// turnUpdates returns the rebind calls the runtime made, oldest first.
func (d *fakeDaemon) turnUpdates() []fakeTurnUpdate {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]fakeTurnUpdate(nil), d.turns...)
}

// enableTurnRebind publishes the ChatTurnRebind capability on the daemon record.
func (d *fakeDaemon) enableTurnRebind(t *testing.T) {
	t.Helper()
	d.info.ChatTurnRebind = true
	require.NoError(t, mcpdaemon.WriteInfo(d.infoPath, d.info))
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
// dead owner is treated as absent. The fallback always runs --standalone so a
// bare `fabrik mcp` cannot re-proxy to a daemon this runtime already skipped.
func TestCanvasMCPEntriesFallBackToStdio(t *testing.T) {
	daemon := startFakeDaemon(t)
	daemon.stop()
	repo := t.TempDir()
	bin := resolveFabrikMCPBin(repo)

	entry := fabrikMCPEntryWithProfile(repo, hostProfile(), true)
	assert.Equal(t, "local", entry["type"], "a stopped daemon falls back to the stdio server")
	assert.Equal(t, []string{bin, "mcp", "--standalone"}, entry["command"])
	env, ok := entry["environment"].(map[string]string)
	require.True(t, ok)
	assert.Equal(t, "all", env["FABRIK_MCP_TOOLS"])
	assert.Equal(t, "1", env[FabrikMCPAgentEnv])
	assert.Equal(t, "host-token", env["FABRIK_HOST_TOKEN"])

	servers := buildStandardMCPServersMap(repo, RuntimeProfile{})
	fabrik, ok := servers["fabrik"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, bin, fabrik["command"])
	assert.Equal(t, []string{"mcp", "--standalone"}, fabrik["args"])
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

// TestAgentTurnAvoidsOldDaemon proves an older daemon cannot break an agent turn:
// without the chat surface and per-turn policy it is skipped, so discovery uses
// the bundled stdio server that matches this build — pinned with --standalone so
// the child CLI never auto-proxies back to the daemon that was just rejected.
func TestAgentTurnAvoidsOldDaemon(t *testing.T) {
	daemon := startFakeDaemon(t)
	repo := t.TempDir()
	profile := runtimeProfileFromHandle(SessionHandle{
		HostSessionID: "sess-1", HostTurnID: "turn-1", Agent: "build",
		AccessMode: "full", TurnPolicy: TurnPolicyAgent,
	})
	standalone := []string{resolveFabrikMCPBin(repo), "mcp", "--standalone"}

	// A current daemon registers the agent turn on its own scoped session.
	entry := fabrikMCPEntryWithProfile(repo, profile, true)
	assert.Equal(t, "remote", entry["type"], "a current daemon serves the agent turn")
	pinned, ok := daemon.lastSession()
	require.True(t, ok)
	assert.Equal(t, "chat", pinned.RawTools)
	assert.Equal(t, "turn-1", pinned.TurnID)

	// The previous release advertised the chat surface and per-turn policy but
	// never served the action tools an agent turn requests. Its live daemon must
	// be skipped too: the older flags alone cannot prove the tools exist.
	previous := daemon.info
	previous.ChatActions = false
	require.NoError(t, mcpdaemon.WriteInfo(daemon.infoPath, previous))
	before := daemon.sessionCount()
	fallback := fabrikMCPEntryWithProfile(repo, profile, true)
	assert.Equal(t, "local", fallback["type"], "a daemon without the action surface falls back to stdio")
	assert.Equal(t, standalone, fallback["command"], "the fallback never re-proxies to the rejected daemon")
	assert.Equal(t, before, daemon.sessionCount(), "a daemon without the action surface must not receive the agent session")

	// The Cursor/Claude entry has the same guard: its stdio command is
	// standalone too, so it cannot proxy to the stale daemon.
	cursorEntry, ok := buildStandardMCPServersMap(repo, profile)["fabrik"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, []string{"mcp", "--standalone"}, cursorEntry["args"])
	assert.NotContains(t, cursorEntry, "url")

	// A read turn stays backwards compatible: it needs neither the action
	// surface nor a per-turn policy, so the same daemon still serves it.
	readProfile := runtimeProfileFromHandle(SessionHandle{
		HostSessionID: "sess-1", HostTurnID: "turn-2", Agent: "build",
		AccessMode: "full", TurnPolicy: TurnPolicyRead,
	})
	assert.Equal(t, "remote", fabrikMCPEntryWithProfile(repo, readProfile, true)["type"],
		"a read turn still uses the daemon without the action surface")

	// An older daemon without the per-turn chat policy is skipped entirely.
	old := daemon.info
	old.ChatTurnPolicy = false
	require.NoError(t, mcpdaemon.WriteInfo(daemon.infoPath, old))
	before = daemon.sessionCount()
	fallback = fabrikMCPEntryWithProfile(repo, profile, true)
	assert.Equal(t, "local", fallback["type"], "an old daemon falls back to the bundled stdio server")
	assert.Equal(t, []string{resolveFabrikMCPBin(repo), "mcp", "--standalone"}, fallback["command"],
		"the stdio fallback must pin --standalone so it cannot auto-proxy to the stale daemon")
	assert.Equal(t, before, daemon.sessionCount(), "an old daemon must not receive the agent session")

	// A current daemon without the chat discovery surface is skipped too.
	older := daemon.info
	older.ChatTools = false
	require.NoError(t, mcpdaemon.WriteInfo(daemon.infoPath, older))
	assert.Equal(t, "local", fabrikMCPEntryWithProfile(repo, profile, true)["type"])
}

// TestAgentTurnAvoidsDaemonWithoutRemoteGit proves an older daemon that serves
// the base action surface but not the remote-Git chat actions is skipped for an
// agent turn, so the turn never loses git_fetch/git_pull/git_push. Other turn
// policies still use the daemon.
func TestAgentTurnAvoidsDaemonWithoutRemoteGit(t *testing.T) {
	daemon := startFakeDaemon(t)
	repo := t.TempDir()
	stale := daemon.info
	stale.ChatGitRemote = false
	require.NoError(t, mcpdaemon.WriteInfo(daemon.infoPath, stale))

	agent := runtimeProfileFromHandle(SessionHandle{
		HostSessionID: "sess-1", HostTurnID: "turn-1", Agent: "build",
		AccessMode: "full", TurnPolicy: TurnPolicyAgent,
	})
	before := daemon.sessionCount()
	entry := fabrikMCPEntryWithProfile(repo, agent, true)
	assert.Equal(t, "local", entry["type"], "a daemon without remote Git actions falls back to stdio")
	assert.Equal(t, []string{resolveFabrikMCPBin(repo), "mcp", "--standalone"}, entry["command"])
	assert.Equal(t, before, daemon.sessionCount(), "the stale daemon must not receive the agent turn session")

	read := runtimeProfileFromHandle(SessionHandle{
		HostSessionID: "sess-1", HostTurnID: "turn-2", Agent: "build",
		AccessMode: "full", TurnPolicy: TurnPolicyRead,
	})
	assert.Equal(t, "remote", fabrikMCPEntryWithProfile(repo, read, true)["type"],
		"a read turn does not need the remote Git actions")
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

// TestTurnsAvoidDaemonWithoutRenderTool proves a live daemon built before
// chat_render_html never serves a chat turn of any policy: the agent would lose
// the inline page tool on every provider. The turn falls back to the bundled
// stdio server, which always carries it.
func TestTurnsAvoidDaemonWithoutRenderTool(t *testing.T) {
	daemon := startFakeDaemon(t)
	repo := t.TempDir()
	stale := daemon.info
	stale.ChatRenderHTML = false
	require.NoError(t, mcpdaemon.WriteInfo(daemon.infoPath, stale))

	for _, policy := range []string{TurnPolicyRegular, TurnPolicyRead, TurnPolicyTools, TurnPolicyAgent} {
		t.Run(policy, func(t *testing.T) {
			profile := runtimeProfileFromHandle(SessionHandle{
				HostSessionID: "sess-1", HostTurnID: "turn-1", Agent: "build",
				AccessMode: "full", TurnPolicy: policy,
			})
			before := daemon.sessionCount()
			entry := fabrikMCPEntryWithProfile(repo, profile, true)
			assert.Equal(t, "local", entry["type"], "a daemon without the page tool falls back to stdio")
			assert.Equal(t, []string{resolveFabrikMCPBin(repo), "mcp", "--standalone"}, entry["command"])
			assert.Equal(t, before, daemon.sessionCount(), "the stale daemon must not receive the session")
		})
	}
}
