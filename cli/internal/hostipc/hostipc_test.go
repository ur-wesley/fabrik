package hostipc

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionTokenRoundTrip(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	token := MintSessionToken(secret, "cas-1", "cb-1")
	sid, bid, ok := VerifySessionToken(secret, token)
	require.True(t, ok)
	assert.Equal(t, "cas-1", sid)
	assert.Equal(t, "cb-1", bid)
}

func TestSessionTokenRejectsTampering(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	other := []byte("fedcba9876543210fedcba9876543210")
	token := MintSessionToken(secret, "cas-1", "cb-1")
	_, _, ok := VerifySessionToken(other, token)
	assert.False(t, ok, "wrong secret must fail")
	_, _, ok = VerifySessionToken(secret, token+"x")
	assert.False(t, ok, "tampered token must fail")
	_, _, ok = VerifySessionToken(secret, "not-a-token")
	assert.False(t, ok)
	_, _, ok = VerifySessionToken(secret, "")
	assert.False(t, ok)
}

func TestAdminTokenRoundTrip(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	other := []byte("fedcba9876543210fedcba9876543210")
	token := MintAdminToken(secret)
	assert.True(t, VerifyAdminToken(secret, token))
	assert.False(t, VerifyAdminToken(other, token))
	assert.False(t, VerifyAdminToken(secret, token+"x"))
	// A session token must not verify as admin and vice versa.
	sess := MintSessionToken(secret, "cas-1", "cb-1")
	assert.False(t, VerifyAdminToken(secret, sess))
	_, _, ok := VerifySessionToken(secret, token)
	assert.False(t, ok)
}

func TestServerHealthAndAuth(t *testing.T) {
	dir := t.TempDir()
	srv, err := NewServer(dir, &Handlers{
		QueueDispatch: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			return http.StatusOK, map[string]any{"ok": true, "sid": sessionID, "bid": boardID, "admin": admin}
		},
	})
	require.NoError(t, err)
	defer func() {
		_ = srv.Close() //nolint:errcheck // test teardown.
	}()

	// host.json written atomically with 0600 (Unix; Windows ACLs don't carry mode bits).
	fi, err := os.Stat(filepath.Join(dir, "host.json"))
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		assert.Equal(t, os.FileMode(0600), fi.Mode().Perm())
	} else {
		assert.NotZero(t, fi.Size())
	}

	ctx := context.Background()
	c, err := LoadClient(dir)
	require.NoError(t, err)
	require.True(t, c.Available(ctx))

	// No token -> 401.
	raw, status, err := c.Post(ctx, "/v1/queue/dispatch", []byte(`{}`))
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, status)
	_ = raw

	// Wrong token -> 401.
	raw, status, err = c.WithToken("bogus").Post(ctx, "/v1/queue/dispatch", []byte(`{}`))
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, status)
	_ = raw

	// Scoped session token -> handler sees session/board, not admin.
	got, status, err := c.WithToken(srv.MintSession("cas-9", "cb-9")).Post(ctx, "/v1/queue/dispatch", []byte(`{}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(got, &decoded))
	assert.Equal(t, "cas-9", decoded["sid"])
	assert.Equal(t, "cb-9", decoded["bid"])
	assert.Equal(t, false, decoded["admin"])

	// Admin token works for non-session internal calls.
	got, status, err = c.WithToken(srv.MintAdmin()).Post(ctx, "/v1/queue/dispatch", []byte(`{}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	require.NoError(t, json.Unmarshal(got, &decoded))
	assert.Equal(t, true, decoded["admin"])
}

func TestServerSubagentEventEndpoint(t *testing.T) {
	type subagentCall struct {
		sessionID string
		boardID   string
		body      string
		admin     bool
	}
	dir := t.TempDir()
	calls := make(chan subagentCall, 1)
	srv, err := NewServer(dir, &Handlers{
		SubagentEvent: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			calls <- subagentCall{sessionID: sessionID, boardID: boardID, admin: admin, body: string(body)}
			return http.StatusOK, map[string]any{"ok": true}
		},
	})
	require.NoError(t, err)
	defer func() {
		_ = srv.Close() //nolint:errcheck // test teardown.
	}()

	ctx := context.Background()
	c, err := LoadClient(dir)
	require.NoError(t, err)

	// No token -> 401, handler must not run.
	_, status, err := c.Post(ctx, "/v1/subagent/event", []byte(`{"agent":"builder"}`))
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, status)
	select {
	case got := <-calls:
		t.Fatalf("handler must not run unauthenticated (got %+v)", got)
	default:
	}

	// Scoped session token -> verified (sessionID, boardID, admin=false).
	body := []byte(`{"agent":"builder","status":"running"}`)
	raw, status, err := c.WithToken(srv.MintSession("cas-7", "cb-7")).Post(ctx, "/v1/subagent/event", body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	assert.Equal(t, true, decoded["ok"])

	select {
	case got := <-calls:
		assert.Equal(t, "cas-7", got.sessionID)
		assert.Equal(t, "cb-7", got.boardID)
		assert.False(t, got.admin)
		assert.JSONEq(t, string(body), got.body)
	default:
		t.Fatal("SubagentEvent handler was not invoked")
	}
}

func TestServerSubagentPromptEndpoint(t *testing.T) {
	type subagentPromptCall struct {
		sessionID string
		boardID   string
		body      string
		admin     bool
	}
	dir := t.TempDir()
	calls := make(chan subagentPromptCall, 1)
	srv, err := NewServer(dir, &Handlers{
		SubagentPrompt: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			calls <- subagentPromptCall{sessionID: sessionID, boardID: boardID, admin: admin, body: string(body)}
			return http.StatusOK, map[string]any{"ok": true}
		},
	})
	require.NoError(t, err)
	defer func() {
		_ = srv.Close() //nolint:errcheck // test teardown.
	}()

	ctx := context.Background()
	c, err := LoadClient(dir)
	require.NoError(t, err)

	// No token -> 401, handler must not run.
	_, status, err := c.Post(ctx, "/v1/subagent/prompt", []byte(`{"run_id":"r1"}`))
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, status)
	select {
	case got := <-calls:
		t.Fatalf("handler must not run unauthenticated (got %+v)", got)
	default:
	}

	// Scoped session token -> verified (sessionID, boardID, admin=false).
	body := []byte(`{"run_id":"r1","question":{"id":"q1"}}`)
	raw, status, err := c.WithToken(srv.MintSession("cas-8", "cb-8")).Post(ctx, "/v1/subagent/prompt", body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	assert.Equal(t, true, decoded["ok"])

	select {
	case got := <-calls:
		assert.Equal(t, "cas-8", got.sessionID)
		assert.Equal(t, "cb-8", got.boardID)
		assert.False(t, got.admin)
		assert.JSONEq(t, string(body), got.body)
	default:
		t.Fatal("SubagentPrompt handler was not invoked")
	}
}

func TestServerCloseOnlyRemovesOwnDescriptor(t *testing.T) {
	dir := t.TempDir()
	srv, err := NewServer(dir, nil)
	require.NoError(t, err)
	ownURL := srv.URL()

	// Another host overwrites host.json: Close must not delete it.
	srv2, err := NewServer(dir, nil)
	require.NoError(t, err)
	defer func() {
		_ = srv2.Close() //nolint:errcheck // test teardown.
	}()
	require.NotEqual(t, ownURL, srv2.URL())

	require.NoError(t, srv.Close())
	_, err = os.Stat(filepath.Join(dir, "host.json"))
	require.NoError(t, err, "foreign descriptor must survive Close")
}

func TestAvailableHonorsCanvasDir(t *testing.T) {
	empty := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", empty)
	assert.False(t, Available(context.Background(), ""), "no host.json -> unavailable")

	live := t.TempDir()
	srv, err := NewServer(live, nil)
	require.NoError(t, err)
	defer func() {
		_ = srv.Close() //nolint:errcheck // test teardown.
	}()
	assert.True(t, Available(context.Background(), live))
	assert.False(t, Available(context.Background(), empty))
}
