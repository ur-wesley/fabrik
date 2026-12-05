package remoteclient

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// TestMain routes every client connection through retryDial. On the Windows
// test host the kernel sometimes drops a loopback SYN, so a connect fails
// after about one second even though the listener is up. A retry gets through.
func TestMain(m *testing.M) {
	baseDialContext = retryDial
	// Servers in these tests would otherwise bind the real discovery port.
	remoteserver.InstallDiscoveryTestHook()
	os.Exit(m.Run())
}

// TestDiscoveryTestHookGuard fails if the hook is missing from TestMain.
func TestDiscoveryTestHookGuard(t *testing.T) {
	if !remoteserver.DiscoveryTestHookInstalled() {
		t.Fatal("discovery test hook is not installed: tests would bind the real UDP 7421")
	}
}

// retryDial dials addr and retries a bounded number of times. Production code
// is unchanged; only the test binary swaps the dialer.
func retryDial(ctx context.Context, network, addr string) (net.Conn, error) {
	d := net.Dialer{Timeout: 3 * time.Second}
	var err error
	for attempt := 0; attempt < 8; attempt++ {
		var c net.Conn
		c, err = d.DialContext(ctx, network, addr)
		if err == nil {
			return c, nil
		}
		if ctx.Err() != nil {
			break
		}
	}
	return nil, err
}

// fakeSvc is the dispatchable service behind every test server.
type fakeSvc struct{}

func (fakeSvc) Echo(s string) string { return s }

// noResourceResolver is never consulted: the fake methods take no resource arguments.
type noResourceResolver struct{}

func (noResourceResolver) RepoFor(remoteserver.ResourceKind, string) (string, error) {
	return "", errors.New("no resources in the fake service")
}

func (fakeSvc) Slow(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

// fastBackoff shrinks the reconnect schedule so tests run quickly.
func fastBackoff(t *testing.T, min, max time.Duration) {
	t.Helper()
	oldMin, oldMax := reconnectMin, reconnectMax
	reconnectMin, reconnectMax = min, max
	t.Cleanup(func() { reconnectMin, reconnectMax = oldMin, oldMax })
}

// listenLoopback binds 127.0.0.1 on a free port and keeps it bound. Nothing is
// released and rebound, so no other socket can take the port in between.
func listenLoopback(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

// serveOn creates a remoteserver on ln's address and serves on ln. The server
// takes ownership of ln. It is closed at test cleanup.
func serveOn(t *testing.T, dir, root string, ln net.Listener, bc *remoteserver.Broadcaster, appVersion string) *remoteserver.Server {
	t.Helper()
	return serveOnWith(t, dir, root, ln, bc, appVersion, nil)
}

// serveOnWith is serveOn with an approver for pair requests. A nil approver disables approval.
func serveOnWith(t *testing.T, dir, root string, ln net.Listener, bc *remoteserver.Broadcaster, appVersion string, approver remoteserver.Approver) *remoteserver.Server {
	t.Helper()
	if bc == nil {
		bc = remoteserver.NewBroadcaster(5000, 10*time.Minute)
	}
	deps := remoteserver.Deps{
		Dispatcher:  remoteserver.NewDispatcher(map[string]any{"Fake": &fakeSvc{}}, nil),
		Broadcaster: bc,
		PathArgs:    nil,
		AppVersion:  appVersion,
		Access: remoteserver.AccessTable{
			"Fake.Echo": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
			"Fake.Slow": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
		},
		Resolver: noResourceResolver{},
		// The rig's events carry no project data, so they are global. Without a scoper every event is
		// unattributable and only full-access devices would receive it.
		EventScoper: func(string, json.RawMessage) (string, bool, error) { return "", true, nil },
		Approver:    approver,
	}
	srv, err := remoteserver.New(dir, remoteserver.Config{Addr: ln.Addr().String(), Roots: []string{root}}, deps)
	if err != nil {
		_ = ln.Close()
		t.Fatalf("remoteserver.New: %v", err)
	}
	if err := srv.Serve(context.Background(), ln); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv
}

// rebindAndServe serves again on addr, the port a closed server used. The old
// listener is released asynchronously, so it retries the bind for up to 2s.
func rebindAndServe(t *testing.T, dir, root, addr string, bc *remoteserver.Broadcaster, appVersion string) *remoteserver.Server {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			return serveOn(t, dir, root, ln, bc, appVersion)
		}
		if time.Now().After(deadline) {
			t.Fatalf("rebind %s: %v", addr, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// testRig is one server plus the directories it uses.
type testRig struct {
	dir  string
	root string
	addr string
	bc   *remoteserver.Broadcaster
	srv  *remoteserver.Server
}

func newRig(t *testing.T) *testRig {
	t.Helper()
	ln := listenLoopback(t)
	r := &testRig{dir: t.TempDir(), root: t.TempDir(), addr: ln.Addr().String()}
	r.bc = remoteserver.NewBroadcaster(5000, 10*time.Minute)
	r.srv = serveOn(t, r.dir, r.root, ln, r.bc, "2.1.0")
	return r
}

// pairEnv pairs a new device and returns the environment plus its token.
func pairEnv(t *testing.T, srv *remoteserver.Server, deviceID string) (Environment, string) {
	t.Helper()
	code, _, err := srv.CreatePairCode()
	if err != nil {
		t.Fatal(err)
	}
	link, err := ParsePairLink(srv.PairLink(code))
	if err != nil {
		t.Fatalf("ParsePairLink(server link): %v", err)
	}
	token, serverID, err := Pair(context.Background(), link, "Test laptop", deviceID)
	if err != nil {
		t.Fatalf("Pair: %v", err)
	}
	if !strings.HasPrefix(token, "fbt_") {
		t.Fatalf("token %q lacks fbt_ prefix", token)
	}
	return Environment{
		ID:          uuid.NewString(),
		Name:        "Test",
		URL:         link.URL,
		Fingerprint: link.Fingerprint,
		DeviceID:    deviceID,
		ServerID:    serverID,
		AddedAt:     time.Now(),
	}, token
}

type statusChange struct {
	status Status
	detail string
}

// recorder collects callbacks in buffered channels so the client never blocks.
type recorder struct {
	events   chan remoteserver.EventFrame
	statuses chan statusChange
	resyncs  chan struct{}
}

func newRecorder() *recorder {
	return &recorder{
		events:   make(chan remoteserver.EventFrame, 1000),
		statuses: make(chan statusChange, 1000),
		resyncs:  make(chan struct{}, 1000),
	}
}

func (r *recorder) onEvent(ev remoteserver.EventFrame) { r.events <- ev }
func (r *recorder) onStatus(s Status, detail string)   { r.statuses <- statusChange{s, detail} }
func (r *recorder) onResync()                          { r.resyncs <- struct{}{} }

func waitStatus(t *testing.T, r *recorder, want Status) statusChange {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case sc := <-r.statuses:
			if sc.status == want {
				return sc
			}
			t.Logf("status %s (%s) while waiting for %s", sc.status, sc.detail, want)
		case <-deadline:
			t.Fatalf("timed out waiting for status %q", want)
		}
	}
}

func waitEvent(t *testing.T, r *recorder) remoteserver.EventFrame {
	t.Helper()
	select {
	case ev := <-r.events:
		return ev
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for event")
	}
	return remoteserver.EventFrame{}
}

func waitResync(t *testing.T, r *recorder) {
	t.Helper()
	select {
	case <-r.resyncs:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for resync")
	}
}

func newClient(t *testing.T, env Environment, token, appVersion string, r *recorder) *Conn {
	t.Helper()
	c := Dial(env, token, appVersion, r.onEvent, r.onStatus, r.onResync)
	t.Cleanup(c.Close)
	return c
}

// breakConnForTest force-closes the live socket without telling the server.
func breakConnForTest(c *Conn) {
	c.mu.Lock()
	ws := c.ws
	c.mu.Unlock()
	if ws != nil {
		_ = ws.CloseNow()
	}
}

func TestParsePairLink(t *testing.T) {
	const fp = "3fa85f64e5717ce2ad7f7a1c0f2ba54a3e2c7f5d6b4e3a2c1d0f9e8d7c6b5a40"
	const code = "fbk-" + "aaaaaaaaaaaaaaaaaaaaaaaaaa"
	valid := "fabrik://pair?u=wss%3A%2F%2F100.64.0.7%3A7420&fp=" + fp + "&c=" + code
	cases := []struct {
		name    string
		link    string
		wantErr bool
	}{
		{"valid", valid, false},
		{"uppercase fingerprint is lowercased", "fabrik://pair?u=wss%3A%2F%2F10.0.0.2%3A7420&fp=" + strings.ToUpper(fp) + "&c=" + code, false},
		{"wrong scheme", "https://pair?u=wss%3A%2F%2F10.0.0.2%3A7420&fp=" + fp + "&c=" + code, true},
		{"wrong host", "fabrik://open?u=wss%3A%2F%2F10.0.0.2%3A7420&fp=" + fp + "&c=" + code, true},
		{"missing u", "fabrik://pair?fp=" + fp + "&c=" + code, true},
		{"https instead of wss", "fabrik://pair?u=https%3A%2F%2F10.0.0.2%3A7420&fp=" + fp + "&c=" + code, true},
		{"no port", "fabrik://pair?u=wss%3A%2F%2F10.0.0.2&fp=" + fp + "&c=" + code, true},
		{"short fingerprint", "fabrik://pair?u=wss%3A%2F%2F10.0.0.2%3A7420&fp=abc&c=" + code, true},
		{"non-hex fingerprint", "fabrik://pair?u=wss%3A%2F%2F10.0.0.2%3A7420&fp=" + strings.Repeat("g", 64) + "&c=" + code, true},
		{"code without prefix", "fabrik://pair?u=wss%3A%2F%2F10.0.0.2%3A7420&fp=" + fp + "&c=xyz", true},
		{"code wrong length", "fabrik://pair?u=wss%3A%2F%2F10.0.0.2%3A7420&fp=" + fp + "&c=fbk-abc", true},
		{"code uppercase", "fabrik://pair?u=wss%3A%2F%2F10.0.0.2%3A7420&fp=" + fp + "&c=FBK-" + strings.Repeat("A", 26), true},
		{"not a url", "::not a link", true},
		{"trailing slash accepted", "fabrik://pair?u=wss%3A%2F%2F10.0.0.2%3A7420%2F&fp=" + fp + "&c=" + code, false},
		{"path rejected", "fabrik://pair?u=wss%3A%2F%2F10.0.0.2%3A7420%2Fapi&fp=" + fp + "&c=" + code, true},
		{"query rejected", "fabrik://pair?u=wss%3A%2F%2F10.0.0.2%3A7420%3Fx%3D1&fp=" + fp + "&c=" + code, true},
		{"empty query marker rejected", "fabrik://pair?u=wss%3A%2F%2F10.0.0.2%3A7420%3F&fp=" + fp + "&c=" + code, true},
		{"fragment rejected", "fabrik://pair?u=wss%3A%2F%2F10.0.0.2%3A7420%23frag&fp=" + fp + "&c=" + code, true},
		{"userinfo rejected", "fabrik://pair?u=wss%3A%2F%2Fuser%4010.0.0.2%3A7420&fp=" + fp + "&c=" + code, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParsePairLink(tc.link)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParsePairLink err = %v, wantErr %v", err, tc.wantErr)
			}
			if err != nil {
				return
			}
			if !strings.HasPrefix(got.URL, "wss://") {
				t.Fatalf("URL = %q, want wss:// scheme", got.URL)
			}
			if got.Fingerprint != fp {
				t.Fatalf("Fingerprint = %q, want lowercase %q", got.Fingerprint, fp)
			}
			if got.Code != code {
				t.Fatalf("Code = %q, want %q", got.Code, code)
			}
		})
	}
}

func TestPairInvokeEcho(t *testing.T) {
	r := newRig(t)
	env, token := pairEnv(t, r.srv, "dev-echo")
	rec := newRecorder()
	c := newClient(t, env, token, "2.1.0", rec)
	waitStatus(t, rec, StatusConnected)
	if c.ServerVersion() != "2.1.0" {
		t.Fatalf("ServerVersion = %q", c.ServerVersion())
	}

	out, err := c.Invoke(context.Background(), "Fake.Echo", []json.RawMessage{json.RawMessage(`"hi"`)})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if string(out) != `"hi"` {
		t.Fatalf("Invoke result = %s", out)
	}
	if _, err := c.Invoke(context.Background(), "Fake.Nope", nil); err == nil || !strings.Contains(err.Error(), "unknown method") {
		t.Fatalf("unknown method err = %v", err)
	}
}

func TestInvokeCtxCancelReturnsAndConnectionStaysUsable(t *testing.T) {
	r := newRig(t)
	env, token := pairEnv(t, r.srv, "dev-cancel")
	rec := newRecorder()
	c := newClient(t, env, token, "2.1.0", rec)
	waitStatus(t, rec, StatusConnected)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := c.Invoke(ctx, "Fake.Slow", nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Invoke err = %v, want deadline exceeded", err)
	}
	if _, err := c.Invoke(context.Background(), "Fake.Echo", []json.RawMessage{json.RawMessage(`"again"`)}); err != nil {
		t.Fatalf("Invoke after cancel: %v", err)
	}
}

func TestInvokeWhileOfflineFailsImmediately(t *testing.T) {
	fastBackoff(t, 20*time.Millisecond, 50*time.Millisecond)
	r := newRig(t)
	env, token := pairEnv(t, r.srv, "dev-offline")
	_ = r.srv.Close()
	rec := newRecorder()
	c := newClient(t, env, token, "2.1.0", rec)
	waitStatus(t, rec, StatusOffline)
	start := time.Now()
	if _, err := c.Invoke(context.Background(), "Fake.Echo", nil); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("Invoke err = %v, want ErrNotConnected", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("Invoke while offline did not fail immediately")
	}
}

func TestPinMismatchIsTerminal(t *testing.T) {
	fastBackoff(t, 20*time.Millisecond, 50*time.Millisecond)
	r := newRig(t)
	env, token := pairEnv(t, r.srv, "dev-pin")
	wrong := []byte(env.Fingerprint)
	if wrong[0] == '0' {
		wrong[0] = '1'
	} else {
		wrong[0] = '0'
	}
	env.Fingerprint = string(wrong)

	rec := newRecorder()
	c := newClient(t, env, token, "2.1.0", rec)
	sc := waitStatus(t, rec, StatusPinMismatch)
	if sc.detail == "" {
		t.Fatal("pin-mismatch detail is empty")
	}
	time.Sleep(300 * time.Millisecond)
	if n := c.dials.Load(); n != 1 {
		t.Fatalf("dial attempts = %d after pin mismatch, want exactly 1", n)
	}
	select {
	case sc := <-rec.statuses:
		t.Fatalf("status changed after pin-mismatch: %+v", sc)
	default:
	}
}

func TestPairWithWrongFingerprintWrapsErrPinMismatch(t *testing.T) {
	r := newRig(t)
	code, _, err := r.srv.CreatePairCode()
	if err != nil {
		t.Fatal(err)
	}
	link, err := ParsePairLink(r.srv.PairLink(code))
	if err != nil {
		t.Fatal(err)
	}
	link.Fingerprint = strings.Repeat("0", 64)
	_, _, err = Pair(context.Background(), link, "Laptop", "dev-pin-pair")
	if !errors.Is(err, remoteserver.ErrPinMismatch) {
		t.Fatalf("Pair err = %v, want ErrPinMismatch", err)
	}
}

func TestPairErrorsForBadCodeAndRateLimit(t *testing.T) {
	r := newRig(t)
	link := PairLink{URL: "wss://" + r.addr, Fingerprint: r.srv.Fingerprint(), Code: "fbk-" + strings.Repeat("a", 26)}
	// One shared transport for every attempt, closed at the end, so the
	// attempts reuse connections instead of exhausting loopback ports.
	tr := &http.Transport{TLSClientConfig: remoteserver.PinnedClientTLSConfig(link.Fingerprint)}
	t.Cleanup(tr.CloseIdleConnections)
	client := &http.Client{Timeout: pairTimeout, Transport: tr}
	sawRateLimit := false
	for i := 0; i < 8 && !sawRateLimit; i++ {
		_, _, err := pairWith(context.Background(), client, link, "Laptop", "dev-bad-code")
		switch {
		case errors.Is(err, ErrPairRateLimited):
			sawRateLimit = true
		case errors.Is(err, ErrPairCodeInvalid):
		default:
			t.Fatalf("attempt %d: err = %v, want invalid or rate limited", i, err)
		}
	}
	if !sawRateLimit {
		t.Fatal("never rate limited after repeated bad codes")
	}
}

func TestVersionMismatchIsTerminal(t *testing.T) {
	fastBackoff(t, 20*time.Millisecond, 50*time.Millisecond)
	dir, root := t.TempDir(), t.TempDir()
	srv := serveOn(t, dir, root, listenLoopback(t), nil, "9.9.0")
	env, token := pairEnv(t, srv, "dev-version")

	rec := newRecorder()
	c := newClient(t, env, token, "2.1.0", rec)
	waitStatus(t, rec, StatusVersionMismatch)
	if got := c.ServerVersion(); got != "9.9.0" {
		t.Fatalf("ServerVersion = %q, want %q", got, "9.9.0")
	}
	time.Sleep(300 * time.Millisecond)
	if n := c.dials.Load(); n != 1 {
		t.Fatalf("dial attempts = %d after version mismatch, want 1", n)
	}
}

func TestClientDetectedMismatchSetsServerVersion(t *testing.T) {
	fastBackoff(t, 20*time.Millisecond, 50*time.Millisecond)
	ln := listenLoopback(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/ws", func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		_, data, err := ws.Read(r.Context())
		if err != nil {
			return
		}
		var env frameEnvelope
		_ = json.Unmarshal(data, &env)
		if env.Type != remoteserver.FrameHello {
			return
		}
		// Reply with an incompatible version without checking the client's
		// hello, so the client (not the server) detects the mismatch.
		resp := remoteserver.Hello{
			Type:       remoteserver.FrameHello,
			Protocol:   remoteserver.ProtocolVersion,
			AppVersion: "9.9.0",
			ServerID:   "test-server",
			BootID:     "0123456789abcdef0123456789abcdef",
		}
		raw, _ := json.Marshal(resp)
		_ = ws.Write(r.Context(), websocket.MessageText, raw)
		// Hold the socket until the client goes away.
		<-r.Context().Done()
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	env := Environment{
		ID:        uuid.NewString(),
		Name:      "Test",
		URL:       "ws://" + ln.Addr().String(),
		DeviceID:  "dev-client-detect",
		AddedAt:   time.Now(),
	}
	rec := newRecorder()
	c := newClient(t, env, "fbt_testtoken", "2.1.0", rec)
	waitStatus(t, rec, StatusVersionMismatch)
	if got := c.ServerVersion(); got != "9.9.0" {
		t.Fatalf("ServerVersion = %q, want %q", got, "9.9.0")
	}
	time.Sleep(300 * time.Millisecond)
	if n := c.dials.Load(); n != 1 {
		t.Fatalf("dial attempts = %d after client-detected mismatch, want 1", n)
	}
}

func TestRevokeWhileConnectedIsTerminal(t *testing.T) {
	fastBackoff(t, 20*time.Millisecond, 50*time.Millisecond)
	r := newRig(t)
	env, token := pairEnv(t, r.srv, "dev-revoke")
	rec := newRecorder()
	c := newClient(t, env, token, "2.1.0", rec)
	waitStatus(t, rec, StatusConnected)

	if err := r.srv.RevokeDevice("dev-revoke"); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, rec, StatusRevoked)
	time.Sleep(300 * time.Millisecond)
	if n := c.dials.Load(); n != 1 {
		t.Fatalf("dial attempts = %d after revoke, want 1 (no reconnect loop)", n)
	}
}

func TestRevokedTokenOnUpgradeIsRevoked(t *testing.T) {
	fastBackoff(t, 20*time.Millisecond, 50*time.Millisecond)
	r := newRig(t)
	env, token := pairEnv(t, r.srv, "dev-401")
	if err := r.srv.RevokeDevice("dev-401"); err != nil {
		t.Fatal(err)
	}
	rec := newRecorder()
	c := newClient(t, env, token, "2.1.0", rec)
	waitStatus(t, rec, StatusRevoked)
	time.Sleep(200 * time.Millisecond)
	if n := c.dials.Load(); n != 1 {
		t.Fatalf("dial attempts = %d, want 1", n)
	}
}

func TestServerRestartReconnectsAndResetsSequence(t *testing.T) {
	fastBackoff(t, 20*time.Millisecond, 100*time.Millisecond)
	r := newRig(t)
	env, token := pairEnv(t, r.srv, "dev-restart")
	rec := newRecorder()
	c := newClient(t, env, token, "2.1.0", rec)
	waitStatus(t, rec, StatusConnected)

	r.bc.Emit("job.updated", map[string]int{"n": 1})
	r.bc.Emit("job.updated", map[string]int{"n": 2})
	waitEvent(t, rec)
	waitEvent(t, rec)
	if c.LastSeq() != 2 {
		t.Fatalf("LastSeq before restart = %d, want 2", c.LastSeq())
	}

	_ = r.srv.Close()
	waitStatus(t, rec, StatusReconnecting)

	bc2 := remoteserver.NewBroadcaster(5000, 10*time.Minute)
	rebindAndServe(t, r.dir, r.root, r.addr, bc2, "2.1.0")
	waitStatus(t, rec, StatusConnected)
	waitResync(t, rec)

	for i := 1; i <= 3; i++ {
		bc2.Emit("job.updated", map[string]int{"n": i})
	}
	for i := uint64(1); i <= 3; i++ {
		ev := waitEvent(t, rec)
		if ev.Seq != i {
			t.Fatalf("event seq = %d, want %d", ev.Seq, i)
		}
	}
	if c.LastSeq() != 3 {
		t.Fatalf("LastSeq after restart = %d, want 3 (sequence reset)", c.LastSeq())
	}
}

func TestMissedEventsReplayedAfterNetworkDrop(t *testing.T) {
	fastBackoff(t, 300*time.Millisecond, 300*time.Millisecond)
	r := newRig(t)
	env, token := pairEnv(t, r.srv, "dev-drop")
	rec := newRecorder()
	c := newClient(t, env, token, "2.1.0", rec)
	waitStatus(t, rec, StatusConnected)

	r.bc.Emit("job.updated", map[string]int{"n": 1})
	r.bc.Emit("job.updated", map[string]int{"n": 2})
	waitEvent(t, rec)
	waitEvent(t, rec)

	breakConnForTest(c)
	waitStatus(t, rec, StatusReconnecting)
	for i := 3; i <= 5; i++ {
		r.bc.Emit("job.updated", map[string]int{"n": i})
	}

	waitStatus(t, rec, StatusConnected)
	for want := uint64(3); want <= 5; want++ {
		ev := waitEvent(t, rec)
		if ev.Seq != want {
			t.Fatalf("replayed seq = %d, want %d", ev.Seq, want)
		}
	}
	select {
	case <-rec.resyncs:
		t.Fatal("unexpected resync for a replay that fits the ring")
	default:
	}
}

func TestRingOverflowWhileDisconnectedCallsResync(t *testing.T) {
	fastBackoff(t, 300*time.Millisecond, 300*time.Millisecond)
	dir, root := t.TempDir(), t.TempDir()
	bc := remoteserver.NewBroadcaster(3, 10*time.Minute)
	srv := serveOn(t, dir, root, listenLoopback(t), bc, "2.1.0")
	env, token := pairEnv(t, srv, "dev-overflow")
	rec := newRecorder()
	c := newClient(t, env, token, "2.1.0", rec)
	waitStatus(t, rec, StatusConnected)

	bc.Emit("job.updated", 1)
	bc.Emit("job.updated", 2)
	waitEvent(t, rec)
	waitEvent(t, rec)

	breakConnForTest(c)
	waitStatus(t, rec, StatusReconnecting)
	for i := 3; i <= 12; i++ {
		bc.Emit("job.updated", i)
	}

	waitStatus(t, rec, StatusConnected)
	waitResync(t, rec)
	if c.LastSeq() != 12 {
		t.Fatalf("LastSeq after resync = %d, want 12", c.LastSeq())
	}
	bc.Emit("job.updated", 13)
	ev := waitEvent(t, rec)
	if ev.Seq != 13 {
		t.Fatalf("first event after resync seq = %d, want 13 (no stale replay)", ev.Seq)
	}
}

func TestEnvStoreRoundTripAndTokenStaysOutOfFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "environments.json")
	store, err := OpenEnvStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(store.List()) != 0 || store.Active() != LocalEnvID {
		t.Fatalf("fresh store: list=%v active=%q", store.List(), store.Active())
	}
	env := Environment{
		ID: uuid.NewString(), Name: "Desk", URL: "wss://100.64.0.7:7420",
		Fingerprint: strings.Repeat("a", 64), DeviceID: "dev-1", ServerID: "srv-1",
		AddedAt: time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC),
	}
	if err := store.Put(env); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(Environment{ID: LocalEnvID}); err == nil {
		t.Fatal("Put accepted the reserved local id")
	}

	tokens := NewMemoryTokenStore()
	const secret = "fbt_supersecrettokenvalue"
	if err := tokens.Set(env.ID, secret); err != nil {
		t.Fatal(err)
	}

	if err := store.SetActive("nope"); !errors.Is(err, ErrUnknownActive) {
		t.Fatalf("SetActive(unknown) err = %v", err)
	}
	if err := store.SetActive(env.ID); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenEnvStore(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := reopened.Get(env.ID)
	if !ok || got != env {
		t.Fatalf("Get after reopen = %+v ok=%v, want %+v", got, ok, env)
	}
	if reopened.Active() != env.ID {
		t.Fatalf("Active after reopen = %q", reopened.Active())
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), secret) || strings.Contains(string(raw), "fbt_") {
		t.Fatal("device token leaked into environments.json")
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(path)
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("environments.json perm = %v, want 0600", perm)
		}
	}

	if err := reopened.Delete(env.ID); err != nil {
		t.Fatal(err)
	}
	if reopened.Active() != LocalEnvID {
		t.Fatalf("deleting the active env should fall back to local, got %q", reopened.Active())
	}
	if err := reopened.Delete(env.ID); !errors.Is(err, ErrEnvNotFound) {
		t.Fatalf("second Delete err = %v", err)
	}
}

func TestMemoryTokenStore(t *testing.T) {
	ts := NewMemoryTokenStore()
	if _, err := ts.Get("env-1"); !errors.Is(err, ErrTokenNotFound) {
		t.Fatalf("Get missing err = %v", err)
	}
	if err := ts.Set("env-1", "fbt_a"); err != nil {
		t.Fatal(err)
	}
	if got, err := ts.Get("env-1"); err != nil || got != "fbt_a" {
		t.Fatalf("Get = %q, %v", got, err)
	}
	if err := ts.Delete("env-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.Get("env-1"); !errors.Is(err, ErrTokenNotFound) {
		t.Fatalf("Get after delete err = %v", err)
	}
}

func TestCloseIsIdempotentAndFailsPendingCalls(t *testing.T) {
	r := newRig(t)
	env, token := pairEnv(t, r.srv, "dev-close")
	rec := newRecorder()
	c := Dial(env, token, "2.1.0", rec.onEvent, rec.onStatus, rec.onResync)
	waitStatus(t, rec, StatusConnected)

	errCh := make(chan error, 1)
	go func() {
		_, err := c.Invoke(context.Background(), "Fake.Slow", nil)
		errCh <- err
	}()
	time.Sleep(150 * time.Millisecond)
	c.Close()
	c.Close()
	select {
	case err := <-errCh:
		if !errors.Is(err, ErrConnectionLost) && !errors.Is(err, ErrNotConnected) {
			t.Fatalf("pending call err = %v, want ErrConnectionLost", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("pending call did not fail after Close")
	}
	if _, err := c.Invoke(context.Background(), "Fake.Echo", nil); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("Invoke after Close err = %v", err)
	}
}
