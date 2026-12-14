package hostipc

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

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

func TestServerWithOptionsDescriptorAndHealth(t *testing.T) {
	dir := t.TempDir()
	exePath := filepath.Join(dir, "fabrik-gui.exe")
	srv, err := NewServerWithOptions(dir, ServerOptions{HostKind: "gui", ExePath: exePath}, nil)
	require.NoError(t, err)
	defer func() {
		_ = srv.Close() //nolint:errcheck // test teardown.
	}()

	c, err := LoadClient(dir)
	require.NoError(t, err)
	desc := c.Descriptor()
	assert.Equal(t, "gui", desc.HostKind)
	assert.Equal(t, exePath, desc.ExePath)

	info, err := c.Health(context.Background())
	require.NoError(t, err)
	assert.True(t, info.OK)
	assert.Equal(t, os.Getpid(), info.PID)
	assert.Equal(t, "gui", info.Kind)
	assert.Equal(t, exePath, info.ExePath)
	assert.Equal(t, dir, info.CanvasDir)

	// Raw /v1/health JSON carries kind and exe_path.
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, desc.URL+"/v1/health", nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() {
		_ = resp.Body.Close() //nolint:errcheck // test teardown.
	}()
	var raw map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&raw))
	assert.Equal(t, "gui", raw["kind"])
	assert.Equal(t, exePath, raw["exe_path"])
}

func TestClientMintAdmin(t *testing.T) {
	dir := t.TempDir()
	srv, err := NewServer(dir, nil)
	require.NoError(t, err)
	defer func() {
		_ = srv.Close() //nolint:errcheck // test teardown.
	}()
	c, err := LoadClient(dir)
	require.NoError(t, err)
	tok, err := c.MintAdmin()
	require.NoError(t, err)
	assert.True(t, VerifyAdminToken(srv.Secret(), tok))
	assert.Equal(t, srv.MintAdmin(), tok)
}

func TestAdminOnlyRoutesAuth(t *testing.T) {
	dir := t.TempDir()
	handlerHits := 0
	srv, err := NewServer(dir, &Handlers{
		CLIChatOpen: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			handlerHits++
			assert.True(t, admin)
			assert.Empty(t, sessionID)
			assert.Empty(t, boardID)
			return http.StatusOK, map[string]any{"ok": true, "echo": string(body)}
		},
	})
	require.NoError(t, err)
	defer func() {
		_ = srv.Close() //nolint:errcheck // test teardown.
	}()
	ctx := context.Background()
	c, err := LoadClient(dir)
	require.NoError(t, err)

	// No token -> 401.
	raw, status, err := c.Post(ctx, "/v1/cli/chat/open", []byte(`{"x":1}`))
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Contains(t, string(raw), "unauthorized")

	// Session token -> 403.
	raw, status, err = c.WithToken(srv.MintSession("cas-1", "cb-1")).Post(ctx, "/v1/cli/chat/open", []byte(`{}`))
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Contains(t, string(raw), "forbidden: admin token required")

	// Admin token -> 200.
	adminTok, err := c.MintAdmin()
	require.NoError(t, err)
	raw, status, err = c.WithToken(adminTok).Post(ctx, "/v1/cli/chat/open", []byte(`{"x":1}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	assert.Contains(t, string(raw), `"ok":true`)
	assert.Equal(t, 1, handlerHits, "only the admin call invokes the handler")

	// Nil handler -> 501 for authenticated admin.
	raw, status, err = c.WithToken(adminTok).Post(ctx, "/v1/cli/chat/list", []byte(`{}`))
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotImplemented, status)
	assert.Contains(t, string(raw), "not implemented")
}

func TestAdminOnlyStreamEndpointAndCancel(t *testing.T) {
	dir := t.TempDir()
	srv, err := NewServer(dir, &Handlers{
		CLIChatStream: func(w http.ResponseWriter, r *http.Request, body []byte) {
			flusher, ok := w.(http.Flusher)
			if !ok {
				http.Error(w, "no flusher", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/x-ndjson")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"n":1}` + "\n"))
			flusher.Flush()
			ticker := time.NewTicker(10 * time.Millisecond)
			defer ticker.Stop()
			n := 1
			for {
				select {
				case <-r.Context().Done():
					return
				case <-ticker.C:
					n++
					_, _ = w.Write([]byte(`{"n":` + strconv.Itoa(n) + `}` + "\n"))
					flusher.Flush()
				}
			}
		},
	})
	require.NoError(t, err)
	defer func() {
		_ = srv.Close() //nolint:errcheck // test teardown.
	}()
	c, err := LoadClient(dir)
	require.NoError(t, err)
	adminTok, err := c.MintAdmin()
	require.NoError(t, err)

	// Session token is rejected on stream too.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sessClient := c.WithToken(srv.MintSession("cas-1", "cb-1"))
	resp, err := sessClient.StreamPost(ctx, "/v1/cli/chat/stream", []byte(`{}`))
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	_ = resp.Body.Close() //nolint:errcheck // test teardown.

	// Admin stream delivers the first NDJSON line before completion.
	adminClient := c.WithToken(adminTok)
	resp2, err := adminClient.StreamPost(ctx, "/v1/cli/chat/stream", []byte(`{"chat":"c1"}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp2.StatusCode)

	reader := bufio.NewReader(resp2.Body)
	lineCh := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		line, rerr := reader.ReadString('\n')
		if rerr != nil {
			errCh <- rerr
			return
		}
		lineCh <- line
	}()
	select {
	case line := <-lineCh:
		assert.Equal(t, `{"n":1}`+"\n", line)
	case rerr := <-errCh:
		t.Fatalf("reading first line: %v", rerr)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for first streamed line")
	}

	// Cancelling the context terminates the stream promptly.
	cancel()
	done := make(chan error, 1)
	go func() {
		for {
			if _, rerr := reader.ReadString('\n'); rerr != nil {
				done <- rerr
				return
			}
		}
	}()
	select {
	case rerr := <-done:
		assert.Error(t, rerr)
	case <-time.After(3 * time.Second):
		t.Fatal("stream did not terminate after context cancel")
	}
	_ = resp2.Body.Close() //nolint:errcheck // test teardown.
}


