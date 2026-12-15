package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
	"github.com/ur-wesley/fabrik/cli/internal/mcpsession"
)

func TestScopedSessionTokenCannotAccessInternalEndpoints(t *testing.T) {
	isolateEnv(t)
	srv, _ := startTestDaemon(t, Options{})
	info := srv.Info()
	repo := t.TempDir()

	reg, err := mcpdaemon.RegisterSession(t.Context(), info, mcpsession.SessionConfig{
		Cwd: repo, RepoPath: repo, Tools: []string{"mem_current_project"},
	})
	require.NoError(t, err)

	// A scoped session token authenticates the MCP endpoint...
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, mcpdaemon.MCPPath+"?"+
		mcpdaemon.SessionQueryParam+"="+reg.SessionToken, nil)
	assert.True(t, srv.requestAuthorized(req))
	bearerReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, mcpdaemon.MCPPath, nil)
	bearerReq.Header.Set("Authorization", "Bearer "+reg.SessionToken)
	assert.True(t, srv.requestAuthorized(bearerReq))

	// ...but never the daemon-admin control endpoints.
	cases := []struct{ method, path string }{
		{http.MethodGet, mcpdaemon.HealthPath},
		{http.MethodPost, mcpdaemon.SessionsPath},
		{http.MethodDelete, mcpdaemon.SessionsPath + "/" + reg.SessionToken},
		{http.MethodPost, mcpdaemon.SessionTurnPath(reg.SessionToken)},
		{http.MethodPost, mcpdaemon.ShutdownPath},
	}
	for _, tc := range cases {
		r := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, strings.NewReader("{}"))
		r.Header.Set("Authorization", "Bearer "+reg.SessionToken)
		r.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.routes().ServeHTTP(rec, r)
		assert.Equal(t, http.StatusUnauthorized, rec.Code, "%s %s", tc.method, tc.path)
	}

	// The session survived the refused delete/turn/shutdown attempts.
	_, ok := srv.session(reg.SessionToken)
	assert.True(t, ok)
	assert.Equal(t, 1, srv.sessionCount())
}

func TestScopedSessionIgnoresRequestOverrides(t *testing.T) {
	isolateEnv(t)
	srv, _ := startTestDaemon(t, Options{})
	repo := t.TempDir()
	other := t.TempDir()

	cfg := mcpsession.SessionConfig{
		Cwd:       repo,
		RepoPath:  repo,
		Tools:     []string{"mem_current_project"},
		Trim2Mode: "off",
	}
	token := "scoped-token"
	srv.saveSession(token, cfg)

	q := url.Values{}
	q.Set(mcpdaemon.SessionQueryParam, token)
	q.Set("cwd", other)
	q.Set("tools", "all")
	q.Set("trim2", "max")
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, mcpdaemon.MCPPath+"?"+q.Encode(), nil)
	r.Header.Set(mcpdaemon.CwdHeader, other)
	r.Header.Set(mcpdaemon.ToolsHeader, "all")
	r.Header.Set(mcpdaemon.Trim2Header, "max")
	auth, ok := srv.authenticateRequest(r)
	require.True(t, ok)
	r = r.WithContext(withRequestAuth(r.Context(), auth))

	got := srv.configForRequest(r)
	assert.Equal(t, repo, got.Cwd)
	assert.Equal(t, repo, got.RepoPath)
	assert.Equal(t, []string{"mem_current_project"}, got.Tools)
	assert.Empty(t, got.RawTools)
	assert.Equal(t, "off", got.Trim2Mode)

	// Even an empty bound cwd must not be filled from request overrides.
	emptyToken := "empty-scoped-token"
	srv.saveSession(emptyToken, mcpsession.SessionConfig{})
	q.Set(mcpdaemon.SessionQueryParam, emptyToken)
	r2 := httptest.NewRequestWithContext(t.Context(), http.MethodPost, mcpdaemon.MCPPath+"?"+q.Encode(), nil)
	auth2, ok := srv.authenticateRequest(r2)
	require.True(t, ok)
	r2 = r2.WithContext(withRequestAuth(r2.Context(), auth2))
	got2 := srv.configForRequest(r2)
	assert.Empty(t, got2.Cwd)
	assert.Empty(t, got2.RawTools)
	assert.Empty(t, got2.Tools)

	// Missing auth context fails closed: no unscoped cwd/tools override.
	bare := httptest.NewRequestWithContext(t.Context(), http.MethodPost, mcpdaemon.MCPPath+"?"+q.Encode(), nil)
	assert.Equal(t, mcpsession.SessionConfig{}, srv.configForRequest(bare))
}

func TestDeletedScopedSessionCannotFallThroughToUnscopedOverrides(t *testing.T) {
	isolateEnv(t)
	srv, _ := startTestDaemon(t, Options{})
	repo := t.TempDir()
	other := t.TempDir()

	cfg := mcpsession.SessionConfig{
		Cwd:   repo,
		Tools: []string{"mem_current_project"},
	}
	token := "race-scoped-token"
	srv.saveSession(token, cfg)

	q := url.Values{}
	q.Set(mcpdaemon.SessionQueryParam, token)
	q.Set("cwd", other)
	q.Set("tools", "all")
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, mcpdaemon.MCPPath+"?"+q.Encode(), nil)

	var got mcpsession.SessionConfig
	var scoped bool
	h := srv.authed(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Simulate concurrent deletion/eviction/expiry after authed resolved
		// the session but before configForRequest runs.
		require.True(t, srv.deleteSession(token))
		auth, ok := requestAuthFromContext(r.Context())
		require.True(t, ok)
		scoped = auth.scoped
		got = srv.configForRequest(r)
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.True(t, scoped, "request remains pinned to its authenticated scoped session")
	assert.Equal(t, repo, got.Cwd, "request cwd override must not be used after session deletion")
	assert.Equal(t, []string{"mem_current_project"}, got.Tools)
	assert.Empty(t, got.RawTools)
}

func TestUnscopedRequestCwdValidationAndNormalization(t *testing.T) {
	isolateEnv(t)
	srv, _ := startTestDaemon(t, Options{})
	info := srv.Info()
	repo := t.TempDir()
	notDir := filepath.Join(t.TempDir(), "file.txt")
	require.NoError(t, os.WriteFile(notDir, []byte("x"), 0o644))

	// Valid cwd is normalized (cleaned) and applied.
	raw := repo + string(filepath.Separator) + "."
	q := url.Values{}
	q.Set("token", info.Token)
	q.Set("cwd", raw)
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, mcpdaemon.MCPPath+"?"+q.Encode(), nil)
	auth, ok := srv.authenticateRequest(r)
	require.True(t, ok)
	assert.False(t, auth.scoped)
	got := srv.configForRequest(r.WithContext(withRequestAuth(r.Context(), auth)))
	assert.Equal(t, filepath.Clean(repo), got.Cwd)

	// Invalid cases are rejected by validation.
	bad := []string{
		filepath.Join(t.TempDir(), "does-not-exist"),
		notDir,
		"relative/path",
		repo + string(filepath.Separator) + ".." + string(filepath.Separator) + "escape",
		repo + "\ncontrol",
	}
	for _, cwd := range bad {
		_, err := validateRequestCwd(cwd)
		require.Error(t, err, "cwd %q must be rejected", cwd)
	}

	// The HTTP guard rejects an invalid cwd before reaching the MCP handler.
	for _, cwd := range bad {
		q := url.Values{}
		q.Set("token", info.Token)
		q.Set("cwd", cwd)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, mcpdaemon.MCPPath+"?"+q.Encode(),
			strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.routes().ServeHTTP(rec, req)
		assert.Equal(t, http.StatusBadRequest, rec.Code, "cwd %q", cwd)
	}
}

func TestSessionRegisterRejectsUnsafeCwd(t *testing.T) {
	isolateEnv(t)
	srv, _ := startTestDaemon(t, Options{})
	info := srv.Info()
	repo := t.TempDir()

	for _, cwd := range []string{
		repo + string(filepath.Separator) + ".." + string(filepath.Separator) + "escape",
		repo + "\x00evil",
	} {
		body, merr := json.Marshal(map[string]string{"cwd": cwd})
		require.NoError(t, merr)
		raw, status, err := mcpdaemon.DoJSON(t.Context(), info, http.MethodPost,
			mcpdaemon.SessionsPath, body)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, status, string(raw))
		assert.Zero(t, srv.sessionCount())
	}
}

func TestSessionIdleExpirationAndCapEviction(t *testing.T) {
	isolateEnv(t)
	srv, _ := startTestDaemon(t, Options{})

	now := time.Now()
	srv.now = func() time.Time { return now }
	srv.sessionTTL = time.Minute
	srv.maxSessions = 2

	srv.saveSession("token-a", mcpsession.SessionConfig{Cwd: "/a"})
	now = now.Add(30 * time.Second)
	srv.saveSession("token-b", mcpsession.SessionConfig{Cwd: "/b"})
	// Touch token-a so token-b becomes the least recently used session.
	now = now.Add(10 * time.Second)
	_, ok := srv.session("token-a")
	require.True(t, ok)
	now = now.Add(10 * time.Second)
	srv.saveSession("token-c", mcpsession.SessionConfig{Cwd: "/c"})

	assert.Equal(t, 2, srv.sessionCount())
	_, okA := srv.session("token-a")
	_, okB := srv.session("token-b")
	_, okC := srv.session("token-c")
	assert.True(t, okA)
	assert.False(t, okB, "least recently used session is evicted at the cap")
	assert.True(t, okC)

	// Idle sessions expire after the TTL.
	now = now.Add(2 * time.Minute)
	assert.Equal(t, 0, srv.sessionCount())
	_, okA = srv.session("token-a")
	assert.False(t, okA)
}
