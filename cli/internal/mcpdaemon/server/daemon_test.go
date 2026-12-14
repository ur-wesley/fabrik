package server

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
	"github.com/ur-wesley/fabrik/cli/internal/mcpsession"
	"github.com/ur-wesley/fabrik/cli/internal/version"
)

// testStoreDir holds the machine stores for this test binary. The daemon turns
// on the shared SQLite pools, so those handles outlive individual tests and the
// directory must not be a t.TempDir() (its cleanup would fail on an open
// database, and a later test would inherit a handle bound to a removed path).
//
//nolint:gochecknoglobals // per-process test store, set once in TestMain
var testStoreDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "fabrik-mcpdaemon-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "mcpdaemon tests: temp dir: %v\n", err)
		os.Exit(1)
	}
	testStoreDir = dir
	code := m.Run()
	// Best-effort: Windows keeps the open database handle, so the OS reclaims
	// this directory later.
	if rerr := os.RemoveAll(dir); rerr != nil {
		fmt.Fprintf(os.Stderr, "mcpdaemon tests: cleanup %s: %v\n", dir, rerr)
	}
	os.Exit(code)
}

// isolateEnv pins the daemon's process environment to temp stores and clears
// every FABRIK_* override the per-session config reads.
func isolateEnv(t *testing.T) {
	t.Helper()
	t.Setenv("FABRIK_MEMORY_DIR", filepath.Join(testStoreDir, "memory"))
	t.Setenv("FABRIK_CANVAS_DIR", filepath.Join(testStoreDir, "canvas"))
	for _, name := range []string{
		"FABRIK_MCP_TOOLS", "FABRIK_TRIM2_MODE", "FABRIK_MCP_AGENT", "FABRIK_HOST_TOKEN",
		"FABRIK_BOARD_ID", "FABRIK_SESSION_ID", "FABRIK_TURN_ID", "FABRIK_REPO_PATH",
		"FABRIK_ACCESS_MODE", "FABRIK_ALLOWED_SUBAGENTS", "FABRIK_SUBAGENT_MODELS",
		"FABRIK_FAST_SUBAGENT_MODEL", "FABRIK_SUBAGENT_DEPTH", mcpdaemon.InfoPathEnv,
	} {
		t.Setenv(name, "")
	}
}

// startTestDaemon starts a daemon whose discovery file lives in a temp dir and
// registers its shutdown as cleanup.
func startTestDaemon(t *testing.T, opts Options) (*Server, string) {
	t.Helper()
	if opts.InfoPath == "" {
		opts.InfoPath = filepath.Join(t.TempDir(), mcpdaemon.InfoFileName)
	}
	srv, err := NewServer(opts)
	require.NoError(t, err)
	t.Cleanup(func() { stopTestDaemon(t, srv) })
	return srv, opts.InfoPath
}

func stopTestDaemon(t *testing.T, srv *Server) {
	t.Helper()
	if err := srv.Close(); err != nil {
		t.Logf("close daemon: %v", err)
	}
}

func TestNewServerPublishesLoopbackRecord(t *testing.T) {
	isolateEnv(t)
	srv, infoPath := startTestDaemon(t, Options{})
	info := srv.Info()

	assert.Equal(t, os.Getpid(), info.PID)
	assert.True(t, len(info.Token) >= 32, "token is a random hex secret")
	assert.Equal(t, version.Get(), info.Version)
	assert.Equal(t, mcpdaemon.SchemaVersion(), info.SchemaVersion)
	assert.Contains(t, info.URL, mcpdaemon.MCPPath)
	assert.Contains(t, info.SSEURL, mcpdaemon.SSEPath)

	// The published record answers /health with the recorded token.
	live, ok := mcpdaemon.ReadInfo(infoPath)
	require.True(t, ok)
	assert.Equal(t, info.Token, live.Token)
	assert.Equal(t, info.URL, live.URL)

	// The lock is a sidecar of the discovery file and owned by this process.
	assert.Equal(t, os.Getpid(), mcpdaemon.ReadLockPID(mcpdaemon.LockPathFor(infoPath)))
}

func TestNewServerRefusesRemoteBind(t *testing.T) {
	isolateEnv(t)
	infoPath := filepath.Join(t.TempDir(), mcpdaemon.InfoFileName)
	_, err := NewServer(Options{BindAddr: "0.0.0.0:0", InfoPath: infoPath})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "remote bind refused")
}

func TestNewServerRejectsSecondInstance(t *testing.T) {
	isolateEnv(t)
	_, infoPath := startTestDaemon(t, Options{})

	_, err := NewServer(Options{InfoPath: infoPath})
	require.ErrorIs(t, err, mcpdaemon.ErrAlreadyRunning)
}

func TestNewServerReplacesOlderDaemon(t *testing.T) {
	isolateEnv(t)
	srv1, infoPath := startTestDaemon(t, Options{})
	old := srv1.Info()

	// Forge an older record: same owner, older version and schema capability.
	forged := old
	forged.Version = "0.0.1"
	if cur := mcpdaemon.SchemaVersion(); cur > 1 {
		forged.SchemaVersion = cur - 1
	}
	require.True(t, mcpdaemon.NeedsUpgrade(forged, version.Get(), mcpdaemon.SchemaVersion()))
	require.NoError(t, mcpdaemon.WriteInfo(infoPath, forged))

	srv2, err := NewServer(Options{InfoPath: infoPath})
	require.NoError(t, err)
	t.Cleanup(func() { stopTestDaemon(t, srv2) })

	require.NoError(t, srv1.Serve(), "hand-over stops the older daemon")
	live, ok := mcpdaemon.ReadInfo(infoPath)
	require.True(t, ok)
	assert.NotEqual(t, old.Token, live.Token, "successor publishes its own token")
	assert.Equal(t, version.Get(), live.Version)
	assert.Equal(t, mcpdaemon.SchemaVersion(), live.SchemaVersion)

	require.NoError(t, srv2.Close())
	_, ok = mcpdaemon.ReadInfo(infoPath)
	assert.False(t, ok, "Close removes the daemon's own record")
}

func TestNewServerReplaceFlagTakesOverCurrentDaemon(t *testing.T) {
	isolateEnv(t)
	srv1, infoPath := startTestDaemon(t, Options{})
	old := srv1.Info()

	srv2, err := NewServer(Options{InfoPath: infoPath, Replace: true})
	require.NoError(t, err)
	t.Cleanup(func() { stopTestDaemon(t, srv2) })

	require.NoError(t, srv1.Serve())
	live, ok := mcpdaemon.ReadInfo(infoPath)
	require.True(t, ok)
	assert.NotEqual(t, old.Token, live.Token)
}

// doRaw performs an unauthenticated request, optionally with a token header.
func doRaw(t *testing.T, method, url, token string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader("{}"))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func readAll(t *testing.T, resp *http.Response) string {
	t.Helper()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return string(raw)
}

func TestNeedsUpgrade(t *testing.T) {
	cases := []struct {
		name   string
		cur    string
		info   mcpdaemon.DaemonInfo
		schema int
		want   bool
	}{
		{
			name: "current", cur: "1.2.3", schema: 4, want: false,
			info: mcpdaemon.DaemonInfo{Version: "1.2.3", SchemaVersion: 4},
		},
		{
			name: "older version", cur: "1.2.3", schema: 4, want: true,
			info: mcpdaemon.DaemonInfo{Version: "1.2.2", SchemaVersion: 4},
		},
		{
			name: "newer daemon", cur: "1.2.3", schema: 4, want: false,
			info: mcpdaemon.DaemonInfo{Version: "1.2.4", SchemaVersion: 4},
		},
		{
			name: "older schema", cur: "1.2.3", schema: 4, want: true,
			info: mcpdaemon.DaemonInfo{Version: "1.2.3", SchemaVersion: 3},
		},
		{
			name: "unknown daemon schema", cur: "1.2.3", schema: 4, want: false,
			info: mcpdaemon.DaemonInfo{Version: "1.2.3"},
		},
		{
			name: "dev rebuild same version", cur: "dev", schema: 3, want: true,
			info: mcpdaemon.DaemonInfo{Version: "dev", SchemaVersion: 2},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, mcpdaemon.NeedsUpgrade(tc.info, tc.cur, tc.schema))
		})
	}
}

func TestUnauthorizedRequestsAreRejected(t *testing.T) {
	isolateEnv(t)
	srv, _ := startTestDaemon(t, Options{})
	base := srv.Info().BaseURL

	cases := []struct{ method, path string }{
		{http.MethodGet, mcpdaemon.HealthPath},
		{http.MethodPost, mcpdaemon.MCPPath},
		{http.MethodGet, mcpdaemon.SSEPath},
		{http.MethodPost, mcpdaemon.SessionsPath},
		{http.MethodDelete, mcpdaemon.SessionsPath + "/deadbeef"},
		{http.MethodPost, mcpdaemon.SessionTurnPath("deadbeef")},
		{http.MethodPost, mcpdaemon.ShutdownPath},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			//nolint:bodyclose // doRaw hands the body to the caller.
			resp := doRaw(t, tc.method, base+tc.path, "")
			require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
			mcpdaemon.CloseBody(resp.Body)
		})
	}

	// A wrong token is not a valid credential either.
	//nolint:bodyclose // doRaw hands the body to the caller.
	resp := doRaw(t, http.MethodGet, base+mcpdaemon.HealthPath, "not-the-token")
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	mcpdaemon.CloseBody(resp.Body)

	// The real token opens the health endpoint.
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+mcpdaemon.HealthPath, nil)
	require.NoError(t, err)
	mcpdaemon.SetAuthHeaders(req, srv.Info())
	//nolint:bodyclose // closed below once the health payload is read.
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer mcpdaemon.CloseBody(resp.Body)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	body := readAll(t, resp)
	assert.Contains(t, body, `"ok":true`)
	assert.Contains(t, body, `"schema_version"`)
	assert.Contains(t, body, `"sessions"`)
}

// TestSessionTurnRebindMovesOnlyTurnState proves a rebind moves one live
// session to the next host turn while its registration identity — repo, board,
// host session and host token — stays pinned.
func TestSessionTurnRebindMovesOnlyTurnState(t *testing.T) {
	isolateEnv(t)
	srv, _ := startTestDaemon(t, Options{})
	info := srv.Info()
	require.True(t, info.ChatTurnRebind, "the current daemon advertises the rebind capability")
	require.True(t, info.ChatRenderHTML, "the current daemon advertises the inline page tool")

	reg, err := mcpdaemon.RegisterSession(t.Context(), info, mcpsession.SessionConfig{
		Cwd: "/repo", RepoPath: "/repo", SessionID: "sess-1", TurnID: "turn-1",
		RawTools: "all", AccessMode: "full", HostToken: "host-token", BoardID: "board-1",
	})
	require.NoError(t, err)

	require.NoError(t, mcpdaemon.UpdateSessionTurn(t.Context(), info, reg.SessionToken, mcpsession.SessionConfig{
		// The identity fields deliberately differ: a turn patch must never
		// re-home the session onto another repo, host session or board.
		Cwd: "/elsewhere", RepoPath: "/elsewhere", SessionID: "sess-2", BoardID: "board-2",
		HostToken: "other-token", TurnID: "turn-2", RawTools: "chat", AccessMode: "read-only",
		ParentAgent: "build", ParentProvider: "opencode",
	}))
	cfg, ok := srv.session(reg.SessionToken)
	require.True(t, ok)
	assert.Equal(t, "turn-2", cfg.TurnID)
	assert.Equal(t, "chat", cfg.RawTools)
	assert.Equal(t, "read-only", cfg.AccessMode)
	assert.Equal(t, "build", cfg.ParentAgent)
	assert.Equal(t, "opencode", cfg.ParentProvider)

	assert.Equal(t, "/repo", cfg.Cwd)
	assert.Equal(t, "/repo", cfg.RepoPath)
	assert.Equal(t, "sess-1", cfg.SessionID)
	assert.Equal(t, "board-1", cfg.BoardID)
	assert.Equal(t, "host-token", cfg.HostToken)

	// An unknown session is a 404 and the endpoint accepts POST only.
	_, status, err := mcpdaemon.DoJSON(t.Context(), info, http.MethodPost,
		mcpdaemon.SessionTurnPath("deadbeef"), []byte(`{"turn_id":"turn-3"}`))
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, status)
	_, status, err = mcpdaemon.DoJSON(t.Context(), info, http.MethodGet,
		mcpdaemon.SessionTurnPath(reg.SessionToken), nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusMethodNotAllowed, status)

	// A record without the capability refuses the rebind before any request.
	legacy := info
	legacy.ChatTurnRebind = false
	require.ErrorContains(t,
		mcpdaemon.UpdateSessionTurn(t.Context(), legacy, reg.SessionToken, mcpsession.SessionConfig{TurnID: "turn-3"}),
		"rebind")
}

func TestInternalShutdownStopsDaemon(t *testing.T) {
	isolateEnv(t)
	srv, infoPath := startTestDaemon(t, Options{})
	info := srv.Info()

	raw, status, err := mcpdaemon.DoJSON(t.Context(), info, http.MethodPost, mcpdaemon.ShutdownPath, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	assert.Contains(t, string(raw), `"ok":true`)

	require.NoError(t, srv.Serve(), "Serve returns once the daemon stopped")
	// Close is idempotent and waits for the in-flight async shutdown.
	require.NoError(t, srv.Close())
	_, ok := mcpdaemon.ReadInfo(infoPath)
	assert.False(t, ok)
	assert.NoFileExists(t, mcpdaemon.LockPathFor(infoPath))
}
