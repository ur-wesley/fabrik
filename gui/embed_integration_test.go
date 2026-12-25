//go:build server && !headless

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/embedserver"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func isolateEmbedHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("USERPROFILE", filepath.Join(home, "userprofile"))
	t.Setenv("HOME", filepath.Join(home, "userprofile"))
	t.Setenv("APPDATA", filepath.Join(home, "appdata"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "localappdata"))
	t.Setenv("FABRIK_CANVAS_DIR", filepath.Join(home, "canvas"))
	t.Setenv("FABRIK_MEMORY_DIR", filepath.Join(home, "memory"))
	t.Setenv("TEMP", home)
	t.Setenv("TMP", home)
	t.Setenv("WAILS_SERVER_HOST", "")
	t.Setenv("WAILS_SERVER_PORT", "")
	return home
}

func gateLoginCookie(t *testing.T, s *embedserver.Server) *http.Cookie {
	t.Helper()
	client := &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Get(s.LoginURL())
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("login status = %d, want 303", resp.StatusCode)
	}
	for _, c := range resp.Cookies() {
		if c.Name == embedserver.SessionCookieName {
			return c
		}
	}
	t.Fatal("login set no session cookie")
	return nil
}

func waitTCP(t *testing.T, addr string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			conn.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("listener %s not ready after %v", addr, timeout)
}

func TestInnerWailsMiddlewareCoversRuntimeAndEventsStayOnGate(t *testing.T) {
	home := isolateEmbedHome(t)
	innerPort, err := pickLoopbackPort()
	if err != nil {
		t.Fatal(err)
	}
	hdr, tok, err := embedserver.NewInnerCredentials()
	if err != nil {
		t.Fatal(err)
	}
	gate, err := embedserver.New(embedserver.Options{
		Dir:         filepath.Join(home, "gate"),
		Upstream:    fmt.Sprintf("127.0.0.1:%d", innerPort),
		InnerHeader: hdr,
		InnerToken:  tok,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := gate.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = gate.Shutdown(ctx)
		cancel()
	}()

	wailsApp := application.New(application.Options{
		Name:   "EmbedTest",
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Assets: application.AssetOptions{
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/" {
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					_, _ = io.WriteString(w, "<html><head></head><body>inner-asset</body></html>")
					return
				}
				http.NotFound(w, r)
			}),
			Middleware:     embedserver.InnerMiddleware(hdr, tok),
			DisableLogging: true,
		},
		Server: embedWailsServerOptions(innerPort),
	})

	errCh := make(chan error, 1)
	go func() { errCh <- wailsApp.Run() }()
	innerAddr := fmt.Sprintf("127.0.0.1:%d", innerPort)
	waitTCP(t, innerAddr, 10*time.Second)

	// --- inner listener refuses requests without the inner header ---
	innerClient := &http.Client{Timeout: 5 * time.Second}

	reqNoHdr, _ := http.NewRequest(http.MethodPost, "http://"+innerAddr+"/wails/runtime", strings.NewReader(`{}`))
	resp, err := innerClient.Do(reqNoHdr)
	if err != nil {
		t.Fatalf("inner runtime without header: %v", err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("inner /wails/runtime without header = %d, want 403 (asset middleware must cover /wails/runtime)", resp.StatusCode)
	}

	reqHdr, _ := http.NewRequest(http.MethodPost, "http://"+innerAddr+"/wails/runtime", strings.NewReader(`{}`))
	reqHdr.Header.Set(hdr, tok)
	resp, err = innerClient.Do(reqHdr)
	if err != nil {
		t.Fatalf("inner runtime with header: %v", err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("inner /wails/runtime with header = %d, want 422 from Wails (proves it passed the middleware)", resp.StatusCode)
	}

	reqAsset, _ := http.NewRequest(http.MethodGet, "http://"+innerAddr+"/", nil)
	resp, err = innerClient.Do(reqAsset)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("inner / without header = %d, want 403", resp.StatusCode)
	}
	reqAsset.Header.Set(hdr, tok)
	resp, err = innerClient.Do(reqAsset)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "inner-asset") {
		t.Fatalf("inner / with header = %d %q, want 200", resp.StatusCode, body)
	}

	// --- events delivered through the gate and absent from the inner WebSocket ---
	cookie := gateLoginCookie(t, gate)
	ui := events.NewHub(gate.Events())

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	gateConn, _, err := websocket.Dial(ctx, "ws://"+gate.Addr()+"/wails/events", &websocket.DialOptions{
		HTTPHeader: http.Header{
			"Cookie": {cookie.Name + "=" + cookie.Value},
			"Origin": {gate.Origin()},
		},
	})
	if err != nil {
		t.Fatalf("dial gate WS: %v", err)
	}
	defer gateConn.CloseNow()

	innerConn, _, err := websocket.Dial(ctx, "ws://"+innerAddr+"/wails/events?clientId=test", nil)
	if err != nil {
		t.Fatalf("dial inner WS: %v", err)
	}
	defer innerConn.CloseNow()
	// Give the inner broadcaster a moment to register the client.
	time.Sleep(100 * time.Millisecond)

	// Read pumps keep both sockets alive across the negative checks (a timed-out
	// coder/websocket Read would close the connection).
	innerCh := make(chan string, 8)
	go func() {
		defer close(innerCh)
		for {
			_, raw, rerr := innerConn.Read(context.Background())
			if rerr != nil {
				return
			}
			innerCh <- string(raw)
		}
	}()
	gateCh := make(chan string, 8)
	go func() {
		defer close(gateCh)
		for {
			_, raw, rerr := gateConn.Read(context.Background())
			if rerr != nil {
				return
			}
			gateCh <- string(raw)
		}
	}()

	ui.Emit("gate:only", map[string]string{"ok": "1"})
	select {
	case raw, ok := <-gateCh:
		if !ok {
			t.Fatal("gate WS closed before delivering gate:only")
		}
		var ev struct {
			Name string         `json:"name"`
			Data map[string]any `json:"data"`
		}
		if err := json.Unmarshal([]byte(raw), &ev); err != nil || ev.Name != "gate:only" {
			t.Fatalf("gate WS event = %q (err %v), want gate:only", raw, err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("gate WS did not deliver gate:only")
	}
	select {
	case leaked, ok := <-innerCh:
		if ok {
			t.Fatalf("inner /wails/events leaked gate-routed event: %q", leaked)
		}
	case <-time.After(400 * time.Millisecond):
	}

	// Sanity: the inner WebSocket is live and would carry anything emitted via
	// Wails' own Event bus.
	wailsApp.Event.Emit("wails:probe", map[string]string{"x": "y"})
	select {
	case innerRaw, ok := <-innerCh:
		if !ok {
			t.Fatal("inner WS closed before the Wails probe")
		}
		if !strings.Contains(innerRaw, "wails:probe") {
			t.Fatalf("inner WS probe = %q, want wails:probe", innerRaw)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("inner WS probe event not received")
	}
	select {
	case raw, ok := <-gateCh:
		if ok {
			t.Fatalf("gate WS received Wails-bus event it should not see: %q", raw)
		}
	case <-time.After(400 * time.Millisecond):
	}

	innerConn.CloseNow()
	gateConn.CloseNow()

	wailsApp.Quit()
	select {
	case runErr := <-errCh:
		if runErr != nil {
			t.Fatalf("wails run error: %v", runErr)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("wails did not stop")
	}
}

func TestAppEventsRouteToGateEmitter(t *testing.T) {
	dir := useTempCanvasDir(t)
	hdr, tok, _ := embedserver.NewInnerCredentials()
	gate, err := embedserver.New(embedserver.Options{
		Dir:         filepath.Join(dir, "gate"),
		Upstream:    "127.0.0.1:1",
		InnerHeader: hdr,
		InnerToken:  tok,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := gate.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = gate.Shutdown(ctx)
		cancel()
	}()
	app := NewApp(gate.Events())
	app.eventSink = gate.Events()
	defer app.Shutdown()

	cookie := gateLoginCookie(t, gate)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws://"+gate.Addr()+"/wails/events", &websocket.DialOptions{
		HTTPHeader: http.Header{
			"Cookie": {cookie.Name + "=" + cookie.Value},
			"Origin": {gate.Origin()},
		},
	})
	if err != nil {
		t.Fatalf("dial gate WS: %v", err)
	}
	defer conn.CloseNow()

	app.emit.Emit("issue-wakeup-fired", map[string]any{"issue_id": "x"})
	readCtx, readCancel := context.WithTimeout(context.Background(), 2*time.Second)
	_, raw, err := conn.Read(readCtx)
	readCancel()
	if err != nil {
		t.Fatalf("read gate event: %v", err)
	}
	if !strings.Contains(string(raw), `"issue-wakeup-fired"`) {
		t.Fatalf("gate event = %q, want issue-wakeup-fired", raw)
	}
}

func TestEmbedLockConflictNamesHolder(t *testing.T) {
	home := isolateEmbedHome(t)
	dir := filepath.Join(home, "memory", "server")
	release, holder, err := remoteserver.AcquireEngineLock(dir, "gui")
	if err != nil {
		t.Fatalf("acquire fixture lock: %v", err)
	}
	defer release()

	err = runEmbed([]string{"start"}, io.Discard)
	if err == nil {
		t.Fatal("runEmbed(start) succeeded while the engine lock was held")
	}
	msg := err.Error()
	for _, want := range []string{
		fmt.Sprintf("pid=%d", holder.PID),
		"kind=" + holder.Kind,
		"since=" + holder.Since.UTC().Format(time.RFC3339),
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("lock conflict error %q missing %q", msg, want)
		}
	}
}

func TestEmbedURLCommand(t *testing.T) {
	home := isolateEmbedHome(t)
	dir := filepath.Join(home, "memory", "server")
	hdr, tok, _ := embedserver.NewInnerCredentials()
	gate, err := embedserver.New(embedserver.Options{
		Dir:         dir,
		Upstream:    "127.0.0.1:1",
		InnerHeader: hdr,
		InnerToken:  tok,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = gate.Shutdown(ctx)
		cancel()
	}()
	var buf bytes.Buffer
	if err := runEmbed([]string{"url"}, &buf); err != nil {
		t.Fatalf("runEmbed(url): %v", err)
	}
	if got := strings.TrimSpace(buf.String()); got != gate.LoginURL() {
		t.Fatalf("url command = %q, want %q", got, gate.LoginURL())
	}
	if err := runEmbed([]string{"bogus"}, io.Discard); err == nil {
		t.Fatal("runEmbed(bogus) succeeded")
	}
}

func TestEmbedWailsServerOptionsAllowLongCalls(t *testing.T) {
	opts := embedWailsServerOptions(12345)
	if opts.Host != "127.0.0.1" || opts.Port != 12345 {
		t.Fatalf("server bind options wrong: host=%q port=%d", opts.Host, opts.Port)
	}
	if opts.WriteTimeout <= 30*time.Second {
		t.Fatalf("WriteTimeout = %v, would cut long binding calls at 30s", opts.WriteTimeout)
	}
}

type readyWriter struct {
	mu  sync.Mutex
	buf strings.Builder
	ch  chan struct{}
}

func (w *readyWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	_, _ = w.buf.Write(p)
	if strings.Contains(w.buf.String(), "listening on") {
		select {
		case w.ch <- struct{}{}:
		default:
		}
	}
	return len(p), nil
}

func TestStartEmbedServerShutdownReleasesLock(t *testing.T) {
	// Wails' application.New returns the process-wide singleton, so this test
	// must run in its own test-binary process to get a fresh Wails app.
	if os.Getenv("FABRIK_EMBED_SUBPROC") != "1" {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestStartEmbedServerShutdownReleasesLock$", "-test.count=1")
		cmd.Env = append(os.Environ(), "FABRIK_EMBED_SUBPROC=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("subprocess failed: %v\n%s", err, out)
		}
		return
	}
	home := isolateEmbedHome(t)
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	t.Cleanup(canvasapi.ResetForTest)
	dir := filepath.Join(home, "memory", "server")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	out := &readyWriter{ch: make(chan struct{}, 1)}
	go func() { done <- startEmbedServer(ctx, out) }()

	select {
	case <-out.ch:
	case err := <-done:
		t.Fatalf("startEmbedServer exited before ready: %v", err)
	case <-time.After(25 * time.Second):
		cancel()
		<-done
		t.Fatal("embed server did not become ready")
	}
	raw, err := os.ReadFile(filepath.Join(dir, embedserver.PortFile))
	if err != nil {
		t.Fatalf("read persisted port: %v", err)
	}
	addr := "127.0.0.1:" + strings.TrimSpace(string(raw))
	if conn, err := net.DialTimeout("tcp", addr, time.Second); err != nil {
		t.Fatalf("embed gate %s not listening when ready was printed: %v", addr, err)
	} else {
		conn.Close()
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("startEmbedServer after cancel: %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("startEmbedServer did not stop after context cancel")
	}

	// Lock must be released so a new engine can start.
	rel, _, err := remoteserver.AcquireEngineLock(dir, "gui")
	if err != nil {
		t.Fatalf("engine lock not released on shutdown: %v", err)
	}
	rel()

	// Gate listener must be closed.
	if conn, err := net.DialTimeout("tcp", addr, 300*time.Millisecond); err == nil {
		conn.Close()
		t.Fatalf("gate %s still listening after shutdown", addr)
	}
}

// TestEmbedHelperProcess is a stand-in process owned by the test: it plays the
// part of a shared `fabrik mcp serve` daemon that another agent session started.
func TestEmbedHelperProcess(t *testing.T) {
	if os.Getenv("FABRIK_EMBED_HELPER") != "1" {
		return
	}
	time.Sleep(60 * time.Second)
}

// TestEmbedShutdownLeavesSharedMCPDaemonAlone: the embed server shares the
// detached `fabrik mcp serve` daemon with other agent sessions and, like the
// desktop app, must leave it running on quit. A daemon record that appears
// after startup belongs to somebody else and must never be stopped or killed.
func TestEmbedShutdownLeavesSharedMCPDaemonAlone(t *testing.T) {
	if os.Getenv("FABRIK_EMBED_SUBPROC") != "1" {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestEmbedShutdownLeavesSharedMCPDaemonAlone$", "-test.count=1")
		cmd.Env = append(os.Environ(), "FABRIK_EMBED_SUBPROC=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("subprocess failed: %v\n%s", err, out)
		}
		return
	}
	home := isolateEmbedHome(t)
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	t.Cleanup(canvasapi.ResetForTest)

	helper := exec.Command(os.Args[0], "-test.run=^TestEmbedHelperProcess$", "-test.count=1")
	helper.Env = append(os.Environ(), "FABRIK_EMBED_HELPER=1")
	if err := helper.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	helperDone := make(chan struct{})
	go func() {
		_ = helper.Wait()
		close(helperDone)
	}()
	t.Cleanup(func() {
		select {
		case <-helperDone:
		default:
			_ = helper.Process.Kill()
			<-helperDone
		}
	})

	var shutdownCalls atomic.Int32
	fakeDaemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.WriteHeader(http.StatusOK)
		case "/internal/shutdown":
			shutdownCalls.Add(1)
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{"ok":true}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer fakeDaemon.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	out := &readyWriter{ch: make(chan struct{}, 1)}
	go func() { done <- startEmbedServer(ctx, out) }()
	select {
	case <-out.ch:
	case err := <-done:
		t.Fatalf("startEmbedServer exited before ready: %v", err)
	case <-time.After(25 * time.Second):
		cancel()
		<-done
		t.Fatal("embed server did not become ready")
	}

	// Another session's daemon appears while the embed server is running.
	infoPath := filepath.Join(home, "memory", "mcp-daemon.json")
	if err := os.MkdirAll(filepath.Dir(infoPath), 0o700); err != nil {
		t.Fatal(err)
	}
	record := fmt.Sprintf(`{"base_url":%q,"token":"tok123","pid":%d}`, fakeDaemon.URL, helper.Process.Pid)
	if err := os.WriteFile(infoPath, []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("startEmbedServer after cancel: %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("startEmbedServer did not stop after context cancel")
	}

	if n := shutdownCalls.Load(); n != 0 {
		t.Fatalf("embed shutdown called the foreign daemon's /internal/shutdown %d time(s)", n)
	}
	select {
	case <-helperDone:
		t.Fatal("embed shutdown killed a daemon process another session started")
	default:
	}
	if raw, err := os.ReadFile(infoPath); err != nil {
		t.Fatalf("daemon record removed on embed shutdown: %v", err)
	} else if string(raw) != record {
		t.Fatalf("daemon record changed on embed shutdown: %q", raw)
	}
}
