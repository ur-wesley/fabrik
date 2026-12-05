package remoteserver

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// fakeService is the dispatchable service used by every server test.
type fakeService struct{}

func (fakeService) Echo(s string) string { return s }

func (fakeService) Slow(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

func (fakeService) Path(repo string) string { return repo }

func (fakeService) Shell() string { return "ok" }

// testAccess classifies the fake service. Fake.Shell needs the terminal capability.
var testAccess = AccessTable{
	"Fake.Echo":  {Cap: CapView, Scope: ScopeGlobal},
	"Fake.Slow":  {Cap: CapView, Scope: ScopeGlobal},
	"Fake.Path":  {Cap: CapView, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResPath}}},
	"Fake.Shell": {Cap: CapTerminal, Scope: ScopeGlobal},
}

// pathResolver resolves a path resource to itself, so Fake.Path checks the path as given.
type pathResolver struct{}

func (pathResolver) RepoFor(kind ResourceKind, id string) (string, error) {
	if kind != ResPath {
		return "", errors.New("unsupported kind")
	}
	return id, nil
}

// testServer is an in-process server on a loopback port with fake services.
type testServer struct {
	t    *testing.T
	srv  *Server
	dir  string
	root string
	bc   *Broadcaster
	cli  *http.Client
}

// retryDial dials addr and retries a bounded number of times. On the Windows
// test host, the kernel sometimes drops a loopback SYN. The client then fails
// after about one second even though the listener is up. A retry gets through
// on the next SYN. Production code is unchanged.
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

func testDeps(bc *Broadcaster) Deps {
	if bc == nil {
		bc = NewBroadcaster(5000, 10*time.Minute)
	}
	return Deps{
		Dispatcher:  NewDispatcher(map[string]any{"Fake": &fakeService{}}, nil),
		Broadcaster: bc,
		PathArgs:    PathArgs{"Fake.Path": {{Index: 0}}},
		AppVersion:  "2.1.0",
		Access:      testAccess,
		Resolver:    pathResolver{},
		EventScoper: testScoper,
	}
}

func startTestServer(t *testing.T, bc *Broadcaster) *testServer {
	t.Helper()
	if bc == nil {
		bc = NewBroadcaster(5000, 10*time.Minute)
	}
	return startTestServerWith(t, bc, testDeps(bc))
}

// startTestServerWith is startTestServer with the caller's Deps, for tests that need filters or a scoper.
func startTestServerWith(t *testing.T, bc *Broadcaster, deps Deps) *testServer {
	t.Helper()
	return startTestServerConfig(t, bc, deps, true)
}

// startTestServerConfig is startTestServerWith with the server-wide Terminal setting given explicitly.
func startTestServerConfig(t *testing.T, bc *Broadcaster, deps Deps, terminal bool) *testServer {
	t.Helper()
	dir := t.TempDir()
	root := t.TempDir()
	// The listener stays bound for the whole test: no release-and-rebind window.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	// Discovery stays off so tests never bind the real UDP port 7421.
	discoveryOff := false
	cfg := Config{Addr: ln.Addr().String(), Roots: []string{root}, Terminal: terminal, Discovery: &discoveryOff}
	srv, err := New(dir, cfg, deps)
	if err != nil {
		_ = ln.Close()
		t.Fatalf("New: %v", err)
	}
	if err := srv.Serve(context.Background(), ln); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	ts := &testServer{t: t, srv: srv, dir: dir, root: root, bc: bc}
	ts.cli = &http.Client{Transport: &http.Transport{
		TLSClientConfig: PinnedClientTLSConfig(srv.Fingerprint()),
		DialContext:     retryDial,
	}}
	t.Cleanup(func() {
		_ = srv.Close()
		ts.cli.CloseIdleConnections()
	})
	return ts
}

func (ts *testServer) postPair(body any) (*http.Response, []byte) {
	ts.t.Helper()
	raw, ok := body.([]byte)
	if !ok {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			ts.t.Fatal(err)
		}
	}
	resp, err := ts.cli.Post("https://"+ts.srv.Addr()+"/v1/pair", "application/json", strings.NewReader(string(raw)))
	if err != nil {
		ts.t.Fatalf("POST /v1/pair: %v", err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp, out
}

// pair redeems a fresh pair code and returns the device token.
func (ts *testServer) pair(name, deviceID string) string {
	ts.t.Helper()
	code, _, err := ts.srv.CreatePairCode()
	if err != nil {
		ts.t.Fatal(err)
	}
	resp, body := ts.postPair(proofBody(code, ts.srv.Fingerprint(), name, deviceID))
	if resp.StatusCode != http.StatusOK {
		ts.t.Fatalf("pair status %d: %s", resp.StatusCode, body)
	}
	var out pairResponse
	if err := json.Unmarshal(body, &out); err != nil {
		ts.t.Fatal(err)
	}
	return out.Token
}

// dial opens /v1/ws. An empty token sends no Authorization header.
func (ts *testServer) dial(token string) (*websocket.Conn, *http.Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	hdr := http.Header{}
	if token != "" {
		hdr.Set("Authorization", "Bearer "+token)
	}
	return websocket.Dial(ctx, "wss://"+ts.srv.Addr()+"/v1/ws", &websocket.DialOptions{
		HTTPClient: ts.cli,
		HTTPHeader: hdr,
	})
}

// connect dials with token and completes the hello exchange at app version 2.1.0.
func (ts *testServer) connect(token string) *websocket.Conn {
	ts.t.Helper()
	return ts.connectSince(token, 0)
}

// connectSince is connect with hello.since_seq set, asking for replay after sinceSeq.
func (ts *testServer) connectSince(token string, sinceSeq uint64) *websocket.Conn {
	ts.t.Helper()
	c, resp, err := ts.dial(token)
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		ts.t.Fatalf("dial: %v (status %d)", err, status)
	}
	ts.t.Cleanup(func() { _ = c.CloseNow() })
	send(ts.t, c, Hello{Type: "hello", Protocol: ProtocolVersion, AppVersion: "2.1.0", SinceSeq: sinceSeq})
	f := recv(ts.t, c, 5*time.Second)
	if f.Type != "hello" {
		ts.t.Fatalf("expected hello, got %q: %s", f.Type, f.raw)
	}
	return c
}

func (ts *testServer) auditLog() string {
	ts.t.Helper()
	raw, err := os.ReadFile(filepath.Join(ts.dir, "audit.log"))
	if err != nil {
		ts.t.Fatal(err)
	}
	return string(raw)
}

type frame struct {
	Type string
	raw  []byte
}

func send(t *testing.T, c *websocket.Conn, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageText, b); err != nil {
		t.Fatalf("write frame: %v", err)
	}
}

// recvErr reads one frame, returning the read error if the socket closed.
func recvErr(c *websocket.Conn, d time.Duration) (frame, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	_, b, err := c.Read(ctx)
	if err != nil {
		return frame{}, err
	}
	var env envelope
	if err := json.Unmarshal(b, &env); err != nil {
		return frame{}, err
	}
	return frame{Type: env.Type, raw: b}, nil
}

func recv(t *testing.T, c *websocket.Conn, d time.Duration) frame {
	t.Helper()
	f, err := recvErr(c, d)
	if err != nil {
		t.Fatalf("read frame: %v", err)
	}
	return f
}

func expectType(t *testing.T, c *websocket.Conn, typ string, v any) {
	t.Helper()
	f := recv(t, c, 5*time.Second)
	if f.Type != typ {
		t.Fatalf("expected %q frame, got %q: %s", typ, f.Type, f.raw)
	}
	if v != nil {
		if err := json.Unmarshal(f.raw, v); err != nil {
			t.Fatal(err)
		}
	}
}

func callFrame(t *testing.T, id, method string, args ...any) Call {
	t.Helper()
	c := Call{Type: "call", ID: id, Method: method}
	for _, a := range args {
		b, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		c.Args = append(c.Args, b)
	}
	return c
}

// awaitResult reads frames until the result for id, skipping others.
func awaitResult(t *testing.T, c *websocket.Conn, id string) Result {
	t.Helper()
	for {
		f := recv(t, c, 5*time.Second)
		if f.Type != "result" {
			continue
		}
		var r Result
		if err := json.Unmarshal(f.raw, &r); err != nil {
			t.Fatal(err)
		}
		if r.ID == id {
			return r
		}
	}
}

func TestPairIssuesTokenAndKeepsSecretsOutOfAudit(t *testing.T) {
	ts := startTestServer(t, nil)
	code, _, err := ts.srv.CreatePairCode()
	if err != nil {
		t.Fatal(err)
	}
	resp, body := ts.postPair(proofBody(code, ts.srv.Fingerprint(), "Laptop", "dev-1"))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	var out pairResponse
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.Token, "fbt_") {
		t.Fatalf("token prefix: %q", out.Token)
	}
	if out.Device.ID != "dev-1" || out.Device.Name != "Laptop" {
		t.Fatalf("device = %+v", out.Device)
	}
	if out.ServerID != ts.srv.serverID {
		t.Fatalf("server_id = %q, want %q", out.ServerID, ts.srv.serverID)
	}
	if n := len(ts.srv.Devices()); n != 1 {
		t.Fatalf("Devices() = %d, want 1", n)
	}
	log := ts.auditLog()
	if !strings.Contains(log, `"event":"pair_redeemed"`) {
		t.Fatalf("audit missing pair_redeemed:\n%s", log)
	}
	if strings.Contains(log, out.Token) || strings.Contains(log, code) {
		t.Fatal("audit log leaked the token or pair code")
	}
}

func TestPairRejectsBadRequests(t *testing.T) {
	ts := startTestServer(t, nil)

	if resp, _ := ts.postPair([]byte("{not json")); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad JSON status = %d, want 400", resp.StatusCode)
	}
	big := []byte(`{"code":"` + strings.Repeat("a", 70<<10) + `"}`)
	if resp, _ := ts.postPair(big); resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status = %d, want 413", resp.StatusCode)
	}
	if resp, _ := ts.postPair(map[string]string{"proof": strings.Repeat("0", 64), "device_name": "x", "device_id": "d"}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("invalid code status = %d, want 403", resp.StatusCode)
	}
	code, _, _ := ts.srv.CreatePairCode()
	if resp, _ := ts.postPair(proofBody(code, ts.srv.Fingerprint(), "   ", "d")); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("empty device name status = %d, want 403", resp.StatusCode)
	}
}

func TestRoutingMethodsAndNotFound(t *testing.T) {
	ts := startTestServer(t, nil)
	get, err := ts.cli.Get("https://" + ts.srv.Addr() + "/v1/pair")
	if err != nil {
		t.Fatal(err)
	}
	get.Body.Close()
	if get.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /v1/pair = %d, want 405", get.StatusCode)
	}
	for _, p := range []string{"/", "/v1/nope", "/v1/pair/extra"} {
		resp, err := ts.cli.Get("https://" + ts.srv.Addr() + p)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404", p, resp.StatusCode)
		}
	}
}

func TestPairRateLimitedAfterFiveFailures(t *testing.T) {
	ts := startTestServer(t, nil)
	body := map[string]string{"proof": strings.Repeat("0", 64), "device_name": "x", "device_id": "d"}
	for i := 0; i < 5; i++ {
		if resp, _ := ts.postPair(body); resp.StatusCode != http.StatusForbidden {
			t.Fatalf("attempt %d status = %d, want 403", i+1, resp.StatusCode)
		}
	}
	if resp, _ := ts.postPair(body); resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("sixth attempt status = %d, want 429", resp.StatusCode)
	}
}

func TestWebSocketRejectsBadToken(t *testing.T) {
	ts := startTestServer(t, nil)
	for _, tok := range []string{"", "fbt_bogus"} {
		c, resp, err := ts.dial(tok)
		if err == nil {
			c.CloseNow()
			t.Fatalf("dial with token %q succeeded", tok)
		}
		if resp == nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("token %q: want 401, got %+v (%v)", tok, resp, err)
		}
	}
	if !strings.Contains(ts.auditLog(), `"event":"auth_fail"`) {
		t.Fatal("audit missing auth_fail")
	}
}

func TestHelloVersionMismatchSendsBye(t *testing.T) {
	ts := startTestServer(t, nil)
	token := ts.pair("Laptop", "dev-v")
	c, _, err := ts.dial(token)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	send(t, c, Hello{Type: "hello", Protocol: ProtocolVersion, AppVersion: "3.0.0"})
	var bye Bye
	expectType(t, c, "bye", &bye)
	if bye.Reason != "version-mismatch" {
		t.Fatalf("bye reason = %q", bye.Reason)
	}
	if bye.AppVersion != "2.1.0" {
		t.Fatalf("bye app_version = %q, want %q", bye.AppVersion, "2.1.0")
	}
	if _, err := recvErr(c, 3*time.Second); err == nil {
		t.Fatal("socket should be closed after version mismatch")
	}
}

func TestEchoCall(t *testing.T) {
	ts := startTestServer(t, nil)
	c := ts.connect(ts.pair("Laptop", "dev-echo"))
	send(t, c, callFrame(t, "e1", "Fake.Echo", "hi"))
	r := awaitResult(t, c, "e1")
	if !r.OK || string(r.Value) != `"hi"` {
		t.Fatalf("result = %+v", r)
	}
}

func TestPathOutsideRootsRefused(t *testing.T) {
	ts := startTestServer(t, nil)
	c := ts.connect(ts.pair("Laptop", "dev-path"))

	outside := filepath.Dir(ts.root)
	send(t, c, callFrame(t, "p1", "Fake.Path", outside))
	r := awaitResult(t, c, "p1")
	if r.OK || r.Error != "permission_denied: project not permitted" || strings.Contains(r.Error, outside) {
		t.Fatalf("outside path result = %+v", r)
	}

	inside := filepath.Join(ts.root, "repo")
	send(t, c, callFrame(t, "p2", "Fake.Path", inside))
	r = awaitResult(t, c, "p2")
	if !r.OK {
		t.Fatalf("inside path result = %+v", r)
	}
}

func TestNewRequiresAccessAndResolver(t *testing.T) {
	noAccess := testDeps(nil)
	noAccess.Access = nil
	if _, err := New(t.TempDir(), Config{Roots: []string{t.TempDir()}}, noAccess); err == nil {
		t.Fatal("New without Access succeeded")
	}
	noResolver := testDeps(nil)
	noResolver.Resolver = nil
	if _, err := New(t.TempDir(), Config{Roots: []string{t.TempDir()}}, noResolver); err == nil {
		t.Fatal("New without Resolver succeeded")
	}
}

func TestPermissionChangeAppliesToNextCall(t *testing.T) {
	ts := startTestServer(t, nil)
	token := ts.pair("Laptop", "dev-perm")
	full, err := PresetPermissions("full")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.srv.devices.SetPermissions("dev-perm", full); err != nil {
		t.Fatal(err)
	}
	c := ts.connect(token)
	send(t, c, callFrame(t, "c1", "Fake.Shell"))
	if r := awaitResult(t, c, "c1"); !r.OK {
		t.Fatalf("full device terminal call result = %+v", r)
	}

	view, err := PresetPermissions("view")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.srv.devices.SetPermissions("dev-perm", view); err != nil {
		t.Fatal(err)
	}
	send(t, c, callFrame(t, "c2", "Fake.Shell"))
	if r := awaitResult(t, c, "c2"); r.OK || !strings.HasPrefix(r.Error, "permission_denied: capability terminal") {
		t.Fatalf("after downgrade result = %+v", r)
	}
	// The denial does not close the connection.
	send(t, c, callFrame(t, "c3", "Fake.Echo", "still"))
	if r := awaitResult(t, c, "c3"); !r.OK {
		t.Fatalf("view call after denial result = %+v", r)
	}
}

func TestDenialAudited(t *testing.T) {
	ts := startTestServer(t, nil)
	c := ts.connect(ts.pair("Laptop", "dev-audit"))
	send(t, c, callFrame(t, "a1", "Fake.Shell"))
	if r := awaitResult(t, c, "a1"); r.OK {
		t.Fatalf("work device terminal call allowed: %+v", r)
	}
	log := ts.auditLog()
	for _, want := range []string{`"event":"denied"`, `"method":"Fake.Shell"`, `"device_id":"dev-audit"`} {
		if !strings.Contains(log, want) {
			t.Fatalf("audit log missing %s:\n%s", want, log)
		}
	}
}

func TestUnknownServerMethodDenied(t *testing.T) {
	ts := startTestServer(t, nil)
	c := ts.connect(ts.pair("Laptop", "dev-srv"))
	send(t, c, callFrame(t, "s1", "$server.Shutdown"))
	r := awaitResult(t, c, "s1")
	if r.OK || r.Error != "permission_denied: unknown method" {
		t.Fatalf("result = %+v", r)
	}
}

func TestUnknownMethodErrors(t *testing.T) {
	ts := startTestServer(t, nil)
	c := ts.connect(ts.pair("Laptop", "dev-unk"))
	send(t, c, callFrame(t, "u1", "Fake.Nope"))
	r := awaitResult(t, c, "u1")
	if r.OK || r.Error != "unknown method" {
		t.Fatalf("result = %+v", r)
	}
}

func TestCancelPropagatesToCall(t *testing.T) {
	ts := startTestServer(t, nil)
	c := ts.connect(ts.pair("Laptop", "dev-cancel"))
	send(t, c, callFrame(t, "s1", "Fake.Slow"))
	time.Sleep(50 * time.Millisecond)
	send(t, c, Cancel{Type: "cancel", ID: "s1"})
	r := awaitResult(t, c, "s1")
	if r.OK {
		t.Fatalf("cancelled call reported ok: %+v", r)
	}
}

func TestSixtyFifthConcurrentCallIsBusy(t *testing.T) {
	ts := startTestServer(t, nil)
	c := ts.connect(ts.pair("Laptop", "dev-busy"))
	for i := 0; i < maxInFlightCalls; i++ {
		send(t, c, callFrame(t, fmt.Sprintf("s%d", i), "Fake.Slow"))
	}
	send(t, c, callFrame(t, "overflow", "Fake.Slow"))
	r := awaitResult(t, c, "overflow")
	if r.OK || r.Error != "busy" {
		t.Fatalf("overflow result = %+v, want busy", r)
	}
}

func TestEmittedEventArrivesAsEventFrame(t *testing.T) {
	ts := startTestServer(t, nil)
	c := ts.connect(ts.pair("Laptop", "dev-ev"))
	send(t, c, callFrame(t, "sub", "Fake.Echo", "x"))
	awaitResult(t, c, "sub")

	ts.bc.Emit("thing.happened", map[string]int{"n": 1})
	var ev EventFrame
	expectType(t, c, "event", &ev)
	if ev.Seq != 1 || ev.Name != "thing.happened" || string(ev.Data) != `{"n":1}` {
		t.Fatalf("event = %+v data=%s", ev, ev.Data)
	}
}

// TestHelloSinceSeqReplaysBeforeAnyCall covers (a): missed events arrive right
// after the server hello, with no call sent first.
func TestHelloSinceSeqReplaysBeforeAnyCall(t *testing.T) {
	ts := startTestServer(t, nil)
	token := ts.pair("Laptop", "dev-resume")

	a := ts.connect(token)
	// Sync: the server subscribes to live events before it reads any call, so
	// a call result proves the subscription exists before the emit below.
	send(t, a, callFrame(t, "sync", "Fake.Echo", "x"))
	awaitResult(t, a, "sync")
	ts.bc.Emit("e", 1)
	var first EventFrame
	expectType(t, a, "event", &first)
	a.Close(websocket.StatusNormalClosure, "bye")

	ts.bc.Emit("e", 2)
	ts.bc.Emit("e", 3)

	b := ts.connectSince(token, first.Seq)
	var second, third EventFrame
	expectType(t, b, "event", &second)
	expectType(t, b, "event", &third)
	if second.Seq != 2 || third.Seq != 3 {
		t.Fatalf("replayed seqs = %d, %d; want 2, 3", second.Seq, third.Seq)
	}
	send(t, b, callFrame(t, "live", "Fake.Echo", "ok"))
	if r := awaitResult(t, b, "live"); !r.OK {
		t.Fatalf("live call after replay: %+v", r)
	}
}

// TestHelloWithoutCallReceivesLiveEvents covers (b): a client that sends hello
// and then nothing still gets live events.
func TestHelloWithoutCallReceivesLiveEvents(t *testing.T) {
	ts := startTestServer(t, nil)
	c := ts.connect(ts.pair("Laptop", "dev-idle"))
	ts.bc.Emit("idle.event", map[string]bool{"ok": true})
	var ev EventFrame
	expectType(t, c, "event", &ev)
	if ev.Name != "idle.event" {
		t.Fatalf("event name = %q", ev.Name)
	}
}

// TestHelloSinceSeqTooOldGetsResync covers (c).
func TestHelloSinceSeqTooOldGetsResync(t *testing.T) {
	bc := NewBroadcaster(3, 10*time.Minute)
	ts := startTestServer(t, bc)
	for i := 0; i < 5; i++ {
		bc.Emit("e", i)
	}
	c := ts.connectSince(ts.pair("Laptop", "dev-resync"), 1)
	var rs Resync
	expectType(t, c, "resync", &rs)
	if rs.LastSeq != 5 {
		t.Fatalf("resync last_seq = %d, want 5", rs.LastSeq)
	}
}

// TestResumeFrameAfterHelloIsProtocolError covers (d).
func TestResumeFrameAfterHelloIsProtocolError(t *testing.T) {
	ts := startTestServer(t, nil)
	c := ts.connect(ts.pair("Laptop", "dev-proto"))
	send(t, c, map[string]any{"type": "resume", "since_seq": 0})
	var bye Bye
	expectType(t, c, "bye", &bye)
	if bye.Reason != "protocol-error" {
		t.Fatalf("bye reason = %q, want protocol-error", bye.Reason)
	}
	if _, err := recvErr(c, 3*time.Second); err == nil {
		t.Fatal("socket should close after protocol error")
	}
}

// TestCorruptDevicesFileDoesNotRevoke: a transient unreadable devices.json must
// not revoke a live device; a real revoke afterwards still closes the socket.
func TestCorruptDevicesFileDoesNotRevoke(t *testing.T) {
	ts := startTestServer(t, nil)
	token := ts.pair("Laptop", "dev-corrupt")
	c := ts.connect(token)

	path := filepath.Join(ts.dir, "devices.json")
	good, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	if err := os.WriteFile(path, good, 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2500 * time.Millisecond)

	send(t, c, callFrame(t, "alive", "Fake.Echo", "yes"))
	if r := awaitResult(t, c, "alive"); !r.OK {
		t.Fatalf("connection did not survive corrupt devices.json: %+v", r)
	}
	if err := ts.srv.RevokeDevice("dev-corrupt"); err != nil {
		t.Fatal(err)
	}
	expectRevoked(t, c, time.Now())
}

func TestRevokeDeviceClosesSocketWithinThreeSeconds(t *testing.T) {
	ts := startTestServer(t, nil)
	c := ts.connect(ts.pair("Laptop", "dev-rev"))
	start := time.Now()
	if err := ts.srv.RevokeDevice("dev-rev"); err != nil {
		t.Fatal(err)
	}
	expectRevoked(t, c, start)
}

func TestExternalRevokeDetectedByWatcher(t *testing.T) {
	ts := startTestServer(t, nil)
	c := ts.connect(ts.pair("Laptop", "dev-ext"))
	other, err := OpenDeviceStore(ts.dir)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := other.Revoke("dev-ext"); err != nil {
		t.Fatal(err)
	}
	expectRevoked(t, c, start)
}

func expectRevoked(t *testing.T, c *websocket.Conn, start time.Time) {
	t.Helper()
	for {
		f, err := recvErr(c, 3*time.Second)
		if err != nil {
			t.Fatalf("socket did not report revocation: %v", err)
		}
		if f.Type == "bye" {
			var bye Bye
			if err := json.Unmarshal(f.raw, &bye); err != nil {
				t.Fatal(err)
			}
			if bye.Reason != "revoked" {
				t.Fatalf("bye reason = %q, want revoked", bye.Reason)
			}
			if elapsed := time.Since(start); elapsed > 3*time.Second {
				t.Fatalf("revocation took %v", elapsed)
			}
			return
		}
	}
}

func TestRevokeSelfRevokesCaller(t *testing.T) {
	ts := startTestServer(t, nil)
	token := ts.pair("Laptop", "dev-self")
	c := ts.connect(token)
	send(t, c, callFrame(t, "r1", "$server.RevokeSelf"))
	expectRevoked(t, c, time.Now())

	if n := len(ts.srv.Devices()); n != 0 {
		t.Fatalf("Devices() = %d after RevokeSelf, want 0", n)
	}
	if _, resp, err := ts.dial(token); err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked token should get 401, got %v", err)
	}
}

func TestStartRejectsUnspecifiedAddress(t *testing.T) {
	srv, err := New(t.TempDir(), Config{Addr: "0.0.0.0:7420", Roots: []string{t.TempDir()}}, testDeps(nil))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	if err := srv.Start(context.Background()); err == nil {
		t.Fatal("Start accepted 0.0.0.0")
	}
}

func TestServerIDPersistsAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	// New does not bind, so any loopback address serves as the cert SAN here.
	cfg := Config{Addr: "127.0.0.1:7420", Roots: []string{t.TempDir()}}
	first, err := New(dir, cfg, testDeps(nil))
	if err != nil {
		t.Fatal(err)
	}
	id := first.serverID
	_ = first.Close()
	second, err := New(dir, cfg, testDeps(nil))
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if second.serverID != id || len(id) != 32 {
		t.Fatalf("server id changed: %q -> %q", id, second.serverID)
	}
}

func TestPairLinkFormat(t *testing.T) {
	ts := startTestServer(t, nil)
	link := ts.srv.PairLink("fbk-abc")
	want := fmt.Sprintf("fabrik://pair?u=%s&fp=%s&c=fbk-abc",
		url.QueryEscape("wss://"+ts.srv.Addr()), ts.srv.Fingerprint())
	if link != want {
		t.Fatalf("PairLink = %q\nwant %q", link, want)
	}
}

// fakeAddr, fakeConn and fakeListener drive newFilterListener without sockets.
type fakeAddr string

func (a fakeAddr) Network() string { return "tcp" }
func (a fakeAddr) String() string  { return string(a) }

type fakeConn struct {
	remote string
	closed bool
}

func (c *fakeConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (c *fakeConn) Write(b []byte) (int, error)      { return len(b), nil }
func (c *fakeConn) Close() error                     { c.closed = true; return nil }
func (c *fakeConn) LocalAddr() net.Addr              { return fakeAddr("127.0.0.1:7420") }
func (c *fakeConn) RemoteAddr() net.Addr             { return fakeAddr(c.remote) }
func (c *fakeConn) SetDeadline(time.Time) error      { return nil }
func (c *fakeConn) SetReadDeadline(time.Time) error  { return nil }
func (c *fakeConn) SetWriteDeadline(time.Time) error { return nil }

type fakeListener struct {
	conns   []net.Conn
	tcpAddr *net.TCPAddr
	closed  bool
}

func (l *fakeListener) Accept() (net.Conn, error) {
	if len(l.conns) == 0 {
		return nil, errors.New("no more conns")
	}
	c := l.conns[0]
	l.conns = l.conns[1:]
	return c, nil
}
func (l *fakeListener) Close() error {
	l.closed = true
	return nil
}
func (l *fakeListener) Addr() net.Addr {
	if l.tcpAddr != nil {
		return l.tcpAddr
	}
	return fakeAddr("127.0.0.1:7420")
}

func TestAcceptFilterDropsDisallowedPeers(t *testing.T) {
	refused := &fakeConn{remote: "8.8.8.8:5555"}
	allowed := &fakeConn{remote: "127.0.0.1:6000"}
	inner := &fakeListener{conns: []net.Conn{refused, allowed}}

	var refusedAddrs []string
	ln := newFilterListener(inner, AllowedPeer, func(addr string) {
		refusedAddrs = append(refusedAddrs, addr)
	})

	got, err := ln.Accept()
	if err != nil {
		t.Fatalf("Accept: %v", err)
	}
	if got != net.Conn(allowed) {
		t.Fatalf("Accept returned %v, want the loopback conn", got.RemoteAddr())
	}
	if !refused.closed {
		t.Fatal("disallowed peer was not closed")
	}
	if len(refusedAddrs) != 1 || refusedAddrs[0] != "8.8.8.8:5555" {
		t.Fatalf("refused callback = %v", refusedAddrs)
	}
}

func TestBuildPairLinkMatchesServerPairLink(t *testing.T) {
	got := BuildPairLink("wss://100.64.0.1:7420", "abcd", "fbk-xyz")
	want := "fabrik://pair?u=wss%3A%2F%2F100.64.0.1%3A7420&fp=abcd&c=fbk-xyz"
	if got != want {
		t.Fatalf("BuildPairLink = %q\nwant %q", got, want)
	}
}

// TestHelloCarriesBootIDThatDiffersPerServer lets clients detect a server
// restart: the boot ID is random per Server instance and is sent in the hello.
func TestHelloCarriesBootIDThatDiffersPerServer(t *testing.T) {
	bootIDOf := func(ts *testServer) string {
		t.Helper()
		c, _, err := ts.dial(ts.pair("Laptop", "dev-boot"))
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		defer c.CloseNow()
		send(t, c, Hello{Type: "hello", Protocol: ProtocolVersion, AppVersion: "2.1.0"})
		var h Hello
		expectType(t, c, "hello", &h)
		return h.BootID
	}
	first := bootIDOf(startTestServer(t, nil))
	second := bootIDOf(startTestServer(t, nil))
	if len(first) != 32 || len(second) != 32 {
		t.Fatalf("boot ids = %q, %q; want 32 hex chars each", first, second)
	}
	if first == second {
		t.Fatalf("two server instances share boot id %q", first)
	}
}

// Serve must refuse a listener bound to an unspecified address, and must close
// it so the caller does not leak the port.
func TestServeRefusesUnspecifiedListener(t *testing.T) {
	ln := &fakeListener{tcpAddr: &net.TCPAddr{IP: net.IPv4zero, Port: 9}}
	srv, err := New(t.TempDir(), Config{Addr: "127.0.0.1:7420", Roots: []string{t.TempDir()}}, testDeps(nil))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	err = srv.Serve(context.Background(), ln)
	if err == nil {
		t.Fatal("Serve accepted an unspecified listener")
	}
	if err.Error() != errBindPolicy {
		t.Fatalf("Serve error = %q, want %q", err, errBindPolicy)
	}
	if !ln.closed {
		t.Fatal("Serve did not close the listener")
	}
}

// An event emitted as soon as the client sees the server hello must arrive.
// The server subscribes before it sends the hello, so no event can fall in
// the gap. The loop repeats the race to catch a regression reliably.
func TestEventEmittedRightAfterHelloIsDelivered(t *testing.T) {
	ts := startTestServer(t, nil)
	token := ts.pair("Laptop", "dev-race")
	for i := 0; i < 25; i++ {
		c, _, err := ts.dial(token)
		if err != nil {
			t.Fatalf("dial %d: %v", i, err)
		}
		send(t, c, Hello{Type: "hello", Protocol: ProtocolVersion, AppVersion: "2.1.0"})
		var h Hello
		expectType(t, c, "hello", &h)
		ts.bc.Emit("race", i)
		var ev EventFrame
		expectType(t, c, "event", &ev)
		if string(ev.Data) != fmt.Sprint(i) {
			t.Fatalf("iteration %d: event data = %s", i, ev.Data)
		}
		_ = c.CloseNow()
	}
}

func TestBuiltinPermissionsReportsEffectiveView(t *testing.T) {
	ts := startTestServer(t, nil)
	token := ts.pair("Laptop", "dev-view")
	view, err := PresetPermissions("view")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.srv.SetDevicePermissions("dev-view", view); err != nil {
		t.Fatal(err)
	}
	c := ts.connect(token)
	send(t, c, callFrame(t, "p1", "$server.Permissions"))
	r := awaitResult(t, c, "p1")
	if !r.OK {
		t.Fatalf("$server.Permissions result = %+v", r)
	}
	var got PermissionsView
	if err := json.Unmarshal(r.Value, &got); err != nil {
		t.Fatal(err)
	}
	if got.Preset != "view" || capsString(got.Caps) != "view" {
		t.Fatalf("permissions = %+v, want view preset with caps view", got.Permissions)
	}
	if got.DeviceID != "dev-view" || got.DeviceName != "Laptop" {
		t.Fatalf("device = %q/%q, want dev-view/Laptop", got.DeviceID, got.DeviceName)
	}
	if len(got.Roots) != 1 || got.Terminal {
		t.Fatalf("roots = %v terminal = %v, want one root and terminal false", got.Roots, got.Terminal)
	}
}

func TestBuiltinPermissionsAppliesTerminalCeiling(t *testing.T) {
	ts := startTestServerConfig(t, nil, testDeps(nil), false)
	token := ts.pair("Laptop", "dev-ceiling")
	full, err := PresetPermissions("full")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.srv.SetDevicePermissions("dev-ceiling", full); err != nil {
		t.Fatal(err)
	}
	c := ts.connect(token)
	send(t, c, callFrame(t, "p1", "$server.Permissions"))
	r := awaitResult(t, c, "p1")
	if !r.OK {
		t.Fatalf("$server.Permissions result = %+v", r)
	}
	var got PermissionsView
	if err := json.Unmarshal(r.Value, &got); err != nil {
		t.Fatal(err)
	}
	if got.Terminal || got.Has(CapTerminal) {
		t.Fatalf("server terminal is off but view reports terminal=%v caps=%s", got.Terminal, capsString(got.Caps))
	}
	// Full minus terminal matches no preset, so the reported preset is recomputed to custom.
	if got.Preset != "custom" {
		t.Fatalf("preset = %q after the terminal ceiling, want custom", got.Preset)
	}
	if !got.Has(CapEdit) {
		t.Fatalf("caps = %s, want the other full capabilities kept", capsString(got.Caps))
	}
}

func TestSetDevicePermissionsDeniesNextCallImmediately(t *testing.T) {
	ts := startTestServer(t, nil)
	token := ts.pair("Laptop", "dev-live")
	full, err := PresetPermissions("full")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.srv.SetDevicePermissions("dev-live", full); err != nil {
		t.Fatal(err)
	}
	c := ts.connect(token)
	send(t, c, callFrame(t, "c1", "Fake.Shell"))
	if r := awaitResult(t, c, "c1"); !r.OK {
		t.Fatalf("full device terminal call result = %+v", r)
	}
	view, err := PresetPermissions("view")
	if err != nil {
		t.Fatal(err)
	}
	// The change goes through the running server's own store, so the very next call sees it.
	if _, err := ts.srv.SetDevicePermissions("dev-live", view); err != nil {
		t.Fatal(err)
	}
	send(t, c, callFrame(t, "c2", "Fake.Shell"))
	if r := awaitResult(t, c, "c2"); r.OK || !strings.HasPrefix(r.Error, "permission_denied: capability terminal") {
		t.Fatalf("terminal call right after downgrade = %+v, want permission_denied", r)
	}
}

func TestServerPicksAndReportsPort(t *testing.T) {
	srv, err := New(t.TempDir(), Config{Addr: "127.0.0.1", Roots: []string{t.TempDir()}}, testDeps(nil))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	if err := srv.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	_, port, err := net.SplitHostPort(srv.Addr())
	if err != nil || port == "" || port == "0" {
		t.Fatalf("Addr() = %q, want a real port", srv.Addr())
	}
}

func TestStartBusyPortNamesPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	port := ln.Addr().(*net.TCPAddr).Port
	srv, err := New(t.TempDir(), Config{Addr: "127.0.0.1:" + strconv.Itoa(port), Roots: []string{t.TempDir()}}, testDeps(nil))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	err = srv.Start(context.Background())
	if err == nil || !strings.Contains(err.Error(), strconv.Itoa(port)) {
		t.Fatalf("Start on busy port = %v, want an error naming port %d", err, port)
	}
}

func TestNewRejectsInvalidAdvertiseAddr(t *testing.T) {
	cfg := Config{Addr: "127.0.0.1:7420", AdvertiseAddr: "8.8.8.8", Roots: []string{t.TempDir()}}
	if _, err := New(t.TempDir(), cfg, testDeps(nil)); err == nil {
		t.Fatal("New accepted a public advertise address")
	}
}

func TestServerAdvertiseAddrDefaultsToListener(t *testing.T) {
	dir := t.TempDir()
	root := t.TempDir()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	off := false
	cfg := Config{Addr: ln.Addr().String(), Roots: []string{root}, Discovery: &off}
	srv, err := New(dir, cfg, testDeps(nil))
	if err != nil {
		_ = ln.Close()
		t.Fatalf("New: %v", err)
	}
	if err := srv.Serve(context.Background(), ln); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	if got, want := srv.AdvertiseAddr(), srv.Addr(); got != want {
		t.Fatalf("AdvertiseAddr = %q, want the listener %q", got, want)
	}
	if got, want := srv.URL(), "wss://"+srv.Addr(); got != want {
		t.Fatalf("URL = %q, want %q", got, want)
	}
}

func TestServerAdvertiseAddrBareIPUsesBoundPort(t *testing.T) {
	dir := t.TempDir()
	root := t.TempDir()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	boundPort := ln.Addr().(*net.TCPAddr).Port
	off := false
	cfg := Config{Addr: ln.Addr().String(), AdvertiseAddr: "100.64.1.2", Roots: []string{root}, Discovery: &off}
	srv, err := New(dir, cfg, testDeps(nil))
	if err != nil {
		_ = ln.Close()
		t.Fatalf("New: %v", err)
	}
	if err := srv.Serve(context.Background(), ln); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	want := net.JoinHostPort("100.64.1.2", strconv.Itoa(boundPort))
	if got := srv.AdvertiseAddr(); got != want {
		t.Fatalf("AdvertiseAddr = %q, want %q", got, want)
	}
	if got := srv.URL(); got != "wss://"+want {
		t.Fatalf("URL = %q, want %q", got, "wss://"+want)
	}
	if code := "abc"; !strings.Contains(srv.PairLink(code), url.QueryEscape(want)) {
		t.Fatalf("PairLink does not advertise %q: %s", want, srv.PairLink(code))
	}
}

func TestServerAdvertiseAddrKeepsExplicitPort(t *testing.T) {
	dir := t.TempDir()
	root := t.TempDir()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	off := false
	cfg := Config{Addr: ln.Addr().String(), AdvertiseAddr: "100.64.1.2:9999", Roots: []string{root}, Discovery: &off}
	srv, err := New(dir, cfg, testDeps(nil))
	if err != nil {
		_ = ln.Close()
		t.Fatalf("New: %v", err)
	}
	if err := srv.Serve(context.Background(), ln); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	if got := srv.AdvertiseAddr(); got != "100.64.1.2:9999" {
		t.Fatalf("AdvertiseAddr = %q, want the explicit address", got)
	}
}

func TestNewCertIncludesAdvertiseAddr(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{Addr: "127.0.0.1:7420", AdvertiseAddr: "100.64.9.9", Roots: []string{t.TempDir()}}
	srv, err := New(dir, cfg, testDeps(nil))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	raw, err := os.ReadFile(filepath.Join(dir, "cert.pem"))
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		t.Fatal("cert.pem is not PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	for _, ip := range cert.IPAddresses {
		if ip.String() == "100.64.9.9" {
			return
		}
	}
	t.Fatalf("certificate SANs do not include the advertise address: %v", cert.IPAddresses)
}

func TestBuiltinPermissionsReportsPortForward(t *testing.T) {
	ts := startTunnelServer(t, true)
	token := ts.pairScoped("Laptop", "dev-pf-view", fullTo(t))
	c := ts.connect(token)
	send(t, c, callFrame(t, "p1", "$server.Permissions"))
	r := awaitResult(t, c, "p1")
	if !r.OK {
		t.Fatalf("$server.Permissions result = %+v", r)
	}
	var got PermissionsView
	if err := json.Unmarshal(r.Value, &got); err != nil {
		t.Fatal(err)
	}
	if !got.PortForward || !got.Has(CapPortForward) {
		t.Fatalf("port forwarding is on but view reports port_forward=%v caps=%s", got.PortForward, capsString(got.Caps))
	}
}

func TestBuiltinPermissionsAppliesPortForwardCeiling(t *testing.T) {
	ts := startTunnelServer(t, false)
	token := ts.pairScoped("Laptop", "dev-pf-off", fullTo(t))
	c := ts.connect(token)
	send(t, c, callFrame(t, "p1", "$server.Permissions"))
	r := awaitResult(t, c, "p1")
	if !r.OK {
		t.Fatalf("$server.Permissions result = %+v", r)
	}
	var got PermissionsView
	if err := json.Unmarshal(r.Value, &got); err != nil {
		t.Fatal(err)
	}
	if got.PortForward || got.Has(CapPortForward) {
		t.Fatalf("ceiling off but view reports port_forward=%v caps=%s", got.PortForward, capsString(got.Caps))
	}
	if got.Preset != "custom" {
		t.Fatalf("preset = %q after the port-forward ceiling, want custom", got.Preset)
	}
	if !got.Has(CapEdit) {
		t.Fatalf("caps = %s, want other full capabilities kept", capsString(got.Caps))
	}
}
