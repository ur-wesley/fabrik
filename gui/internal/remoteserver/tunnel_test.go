package remoteserver

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// startTunnelServer starts an in-process loopback server with the port-forward ceiling given explicitly.
func startTunnelServer(t *testing.T, portForward bool) *testServer {
	t.Helper()
	bc := NewBroadcaster(5000, 10*time.Minute)
	dir := t.TempDir()
	root := t.TempDir()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	discoveryOff := false
	cfg := Config{
		Addr:        ln.Addr().String(),
		Roots:       []string{root},
		Terminal:    true,
		Discovery:   &discoveryOff,
		PortForward: &portForward,
	}
	srv, err := New(dir, cfg, testDeps(bc))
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

// dialTunnel upgrades /v1/tunnel for query and returns the client socket and dial response.
func (ts *testServer) dialTunnel(token, query string) (*websocket.Conn, *http.Response, error) {
	ts.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	hdr := http.Header{}
	if token != "" {
		hdr.Set("Authorization", "Bearer "+token)
	}
	return websocket.Dial(ctx, "wss://"+ts.srv.Addr()+"/v1/tunnel?"+query, &websocket.DialOptions{
		HTTPClient: ts.cli,
		HTTPHeader: hdr,
	})
}

// fullTunnelDevice pairs a device with the full preset, which includes CapPortForward.
func fullTunnelDevice(t *testing.T, ts *testServer, name, id string) string {
	t.Helper()
	return ts.pairScoped(name, id, fullTo(t))
}

// closedLoopbackPort returns a loopback port that was just released on both loopback families.
func closedLoopbackPort(t *testing.T) int {
	t.Helper()
	for attempt := 0; attempt < 16; attempt++ {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		_ = ln.Close()
		ln6, err := net.Listen("tcp", net.JoinHostPort("::1", strconv.Itoa(port)))
		if err != nil {
			continue
		}
		_ = ln6.Close()
		return port
	}
	t.Skip("no loopback port is free on both address families")
	return 0
}

func TestTunnelRoundTripsHTTP(t *testing.T) {
	ts := startTunnelServer(t, true)
	token := fullTunnelDevice(t, ts, "Laptop", "dev-tunnel-http")

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "tunneled")
	}))
	defer target.Close()
	u, err := url.Parse(target.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}

	c, resp, err := ts.dialTunnel(token, "port="+strconv.Itoa(port))
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("dial tunnel: %v (status %d)", err, status)
	}
	defer c.CloseNow()

	nc := websocket.NetConn(context.Background(), c, websocket.MessageBinary)
	defer nc.Close()
	_ = nc.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := fmt.Fprintf(nc, "GET / HTTP/1.1\r\nHost: test\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatalf("write request: %v", err)
	}
	httpResp, err := http.ReadResponse(bufio.NewReader(nc), nil)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	body, _ := io.ReadAll(httpResp.Body)
	_ = httpResp.Body.Close()
	if string(body) != "tunneled" {
		t.Fatalf("body = %q, want tunneled", body)
	}

	_ = nc.Close()
	_ = c.CloseNow()
	log := ""
	deadline := time.Now().Add(2 * time.Second)
	for {
		log = ts.auditLog()
		if strings.Contains(log, `"event":"tunnel_open"`) && strings.Contains(log, `"event":"tunnel_close"`) {
			break
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, want := range []string{`"event":"tunnel_open"`, `"event":"tunnel_close"`} {
		if !strings.Contains(log, want) {
			t.Errorf("audit log missing %s:\n%s", want, log)
		}
	}
}

func TestTunnelStreamsBytes(t *testing.T) {
	ts := startTunnelServer(t, true)
	token := fullTunnelDevice(t, ts, "Laptop", "dev-tunnel-stream")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}(conn)
		}
	}()

	c, resp, err := ts.dialTunnel(token, "port="+strconv.Itoa(ln.Addr().(*net.TCPAddr).Port))
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("dial tunnel: %v (status %d)", err, status)
	}
	defer c.CloseNow()
	nc := websocket.NetConn(context.Background(), c, websocket.MessageBinary)
	defer nc.Close()
	_ = nc.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := nc.Write([]byte("hello tunnel")); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, len("hello tunnel"))
	if _, err := io.ReadFull(nc, buf); err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(buf) != "hello tunnel" {
		t.Fatalf("echo = %q", buf)
	}
}

func TestTunnelRejectsUnauthorized(t *testing.T) {
	ts := startTunnelServer(t, true)
	if got := ts.tunnelStatus("", "port=1"); got != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", got)
	}
	if !strings.Contains(ts.auditLog(), `"event":"auth_fail"`) {
		t.Fatalf("audit log missing auth_fail:\n%s", ts.auditLog())
	}
}

func TestTunnelRejectsMissingCapability(t *testing.T) {
	ts := startTunnelServer(t, true)
	token := ts.pair("Laptop", "dev-tunnel-work") // work preset, no port_forward
	if got := ts.tunnelStatus(token, "port=1"); got != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", got)
	}
	if !strings.Contains(ts.auditLog(), `"event":"tunnel_denied"`) {
		t.Fatalf("audit log missing tunnel_denied:\n%s", ts.auditLog())
	}
}

func TestTunnelRejectsServerCeilingOff(t *testing.T) {
	ts := startTunnelServer(t, false)
	token := fullTunnelDevice(t, ts, "Laptop", "dev-tunnel-off")
	if got := ts.tunnelStatus(token, "port=1"); got != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", got)
	}
}

func TestTunnelRejectsBadTargets(t *testing.T) {
	ts := startTunnelServer(t, true)
	token := fullTunnelDevice(t, ts, "Laptop", "dev-tunnel-bad")
	cases := []string{
		"port=0",
		"port=70000",
		"port=notaport",
		"port=8080&host=example.com",
		"port=8080&host=8.8.8.8",
		"port=" + strconv.Itoa(ts.srv.listenPort()),
	}
	for _, q := range cases {
		if got := ts.tunnelStatus(token, q); got != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", q, got)
		}
	}
}

func TestTunnelRefusedTargetIsBadGateway(t *testing.T) {
	ts := startTunnelServer(t, true)
	token := fullTunnelDevice(t, ts, "Laptop", "dev-tunnel-502")
	port := closedLoopbackPort(t)
	if got := ts.tunnelStatus(token, "port="+strconv.Itoa(port)); got != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", got)
	}
}

func TestTunnelPerDeviceCap(t *testing.T) {
	ts := startTunnelServer(t, true)
	token := fullTunnelDevice(t, ts, "Laptop", "dev-tunnel-cap")

	ts.srv.mu.Lock()
	set := make(map[*tunnel]struct{}, maxTunnelsPerDevice)
	for i := 0; i < maxTunnelsPerDevice; i++ {
		set[newTunnel("dev-tunnel-cap", "127.0.0.1", 1)] = struct{}{}
	}
	ts.srv.tunnels["dev-tunnel-cap"] = set
	ts.srv.mu.Unlock()

	conn, resp, _ := ts.dialTunnel(token, "port=1")
	if conn != nil {
		_ = conn.CloseNow()
	}
	status := 0
	if resp != nil {
		status = resp.StatusCode
	}
	if status != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", status)
	}
}

func TestTunnelRevokeClosesActiveTunnel(t *testing.T) {
	ts := startTunnelServer(t, true)
	token := fullTunnelDevice(t, ts, "Laptop", "dev-tunnel-revoke")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
		}
	}()

	c, resp, err := ts.dialTunnel(token, "port="+strconv.Itoa(ln.Addr().(*net.TCPAddr).Port))
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("dial tunnel: %v (status %d)", err, status)
	}
	defer c.CloseNow()
	nc := websocket.NetConn(context.Background(), c, websocket.MessageBinary)
	defer nc.Close()

	waitUntil(t, func() bool {
		ts.srv.mu.Lock()
		defer ts.srv.mu.Unlock()
		return len(ts.srv.tunnels["dev-tunnel-revoke"]) == 1
	})

	if err := ts.srv.RevokeDevice("dev-tunnel-revoke"); err != nil {
		t.Fatalf("RevokeDevice: %v", err)
	}
	_ = nc.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := nc.Read(make([]byte, 1)); err == nil {
		t.Fatal("tunnel read succeeded after RevokeDevice")
	}
}

func TestTunnelMethodNotAllowed(t *testing.T) {
	ts := startTunnelServer(t, true)
	token := fullTunnelDevice(t, ts, "Laptop", "dev-tunnel-method")
	req, err := http.NewRequest(http.MethodPost, "https://"+ts.srv.Addr()+"/v1/tunnel?port=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := ts.cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", resp.StatusCode)
	}
}

// tunnelStatus requests /v1/tunnel without upgrading and returns the status code.
func (ts *testServer) tunnelStatus(token, query string) int {
	ts.t.Helper()
	req, err := http.NewRequest(http.MethodGet, "https://"+ts.srv.Addr()+"/v1/tunnel?"+query, nil)
	if err != nil {
		ts.t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := ts.cli.Do(req)
	if err != nil {
		ts.t.Fatalf("GET /v1/tunnel: %v", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

// newLocalHTTPTestServer starts an HTTP server on 127.0.0.1 and returns it.
func newLocalHTTPTestServer(t *testing.T, handler http.HandlerFunc) *http.Server {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	srv := &http.Server{Handler: handler}
	go func() { _ = srv.Serve(ln) }()
	srv.BaseContext = nil
	t.Cleanup(func() { _ = srv.Close() })
	return &http.Server{Addr: addr, Handler: handler}
}

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met before deadline")
}

// TestTunnelReachesIPv6OnlyLoopback: many dev servers (Vite, Next, Node 17+) listen on ::1 only. A tunnel that
// does not name a host must fall back to IPv6 after IPv4 is refused, and an explicit IPv4 host must still be
// dialed alone.
func TestTunnelReachesIPv6OnlyLoopback(t *testing.T) {
	ln, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 loopback unavailable: %v", err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}(conn)
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port

	ts := startTunnelServer(t, true)
	token := fullTunnelDevice(t, ts, "Laptop", "dev-tunnel-v6")

	if got := ts.tunnelStatus(token, "port="+strconv.Itoa(port)+"&host=127.0.0.1"); got != http.StatusBadGateway {
		t.Fatalf("explicit IPv4 host: status = %d, want 502 for an IPv6-only listener", got)
	}

	c, resp, err := ts.dialTunnel(token, "port="+strconv.Itoa(port))
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("dial tunnel without host: %v (status %d)", err, status)
	}
	defer c.CloseNow()
	nc := websocket.NetConn(context.Background(), c, websocket.MessageBinary)
	defer nc.Close()
	_ = nc.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := nc.Write([]byte("v6 tunnel")); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, len("v6 tunnel"))
	if _, err := io.ReadFull(nc, buf); err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(buf) != "v6 tunnel" {
		t.Fatalf("echo = %q", buf)
	}
}

// TestTunnelAcceptsLoopbackHostAliases: a missing host and the explicit auto alias probe loopback, an explicit
// loopback host is accepted, and every non-loopback host stays refused.
func TestTunnelAcceptsLoopbackHostAliases(t *testing.T) {
	cases := []struct {
		host string
		ok   bool
	}{
		{host: "", ok: true},
		{host: "auto", ok: true},
		{host: "127.0.0.1", ok: true},
		{host: "::1", ok: true},
		{host: "localhost", ok: false},
		{host: "0.0.0.0", ok: false},
		{host: "example.com", ok: false},
		{host: "8.8.8.8", ok: false},
	}
	for _, tc := range cases {
		if _, ok := tunnelDialHosts(tc.host); ok != tc.ok {
			t.Errorf("tunnelDialHosts(%q) accepted = %v, want %v", tc.host, ok, tc.ok)
		}
	}
	if hosts, _ := tunnelDialHosts(""); len(hosts) != 2 || hosts[0] != tunnelHostIPv4 || hosts[1] != tunnelHostIPv6 {
		t.Fatalf("tunnelDialHosts(\"\") = %v, want IPv4 then IPv6", hosts)
	}
}

// TestTunnelTerminatesWhenPortForwardCapabilityRemoved: withdrawing CapPortForward ends a live tunnel on the next
// revocation check instead of leaving it open until the device disconnects.
func TestTunnelTerminatesWhenPortForwardCapabilityRemoved(t *testing.T) {
	ts := startTunnelServer(t, true)
	token := fullTunnelDevice(t, ts, "Laptop", "dev-tunnel-demoted")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
		}
	}()

	c, resp, err := ts.dialTunnel(token, "port="+strconv.Itoa(ln.Addr().(*net.TCPAddr).Port))
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("dial tunnel: %v (status %d)", err, status)
	}
	defer c.CloseNow()
	nc := websocket.NetConn(context.Background(), c, websocket.MessageBinary)
	defer nc.Close()

	waitUntil(t, func() bool {
		ts.srv.mu.Lock()
		defer ts.srv.mu.Unlock()
		return len(ts.srv.tunnels["dev-tunnel-demoted"]) == 1
	})

	work, err := PresetPermissions("work") // no port_forward
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.srv.SetDevicePermissions("dev-tunnel-demoted", work); err != nil {
		t.Fatalf("SetDevicePermissions: %v", err)
	}

	_ = nc.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := nc.Read(make([]byte, 1)); err == nil {
		t.Fatal("tunnel read succeeded after CapPortForward was removed")
	}
}

// halfCloseConn is a net.Conn that records a write half-close.
type halfCloseConn struct {
	net.Conn
	wrote bool
}

func (c *halfCloseConn) CloseWrite() error {
	c.wrote = true
	return nil
}

// TestJoinTunnelHalfCloseAwaitsResponse: a clean end of the client-to-backend copy is a half-close. It must shut
// down the target's write side and wait for the backend's answer instead of tearing the tunnel down.
func TestJoinTunnelHalfCloseAwaitsResponse(t *testing.T) {
	tun := newTunnel("dev-half-close", "127.0.0.1", 1)
	target := &halfCloseConn{}
	upload := make(chan error, 1)
	download := make(chan error, 1)
	upload <- nil
	const answerDelay = 100 * time.Millisecond
	go func() {
		time.Sleep(answerDelay)
		download <- nil
	}()

	started := time.Now()
	joinTunnel(tun, target, upload, download)
	if elapsed := time.Since(started); elapsed < answerDelay {
		t.Fatalf("joinTunnel returned after %v, want it to wait for the response", elapsed)
	}
	if !target.wrote {
		t.Fatal("joinTunnel closed the target instead of half-closing its write side")
	}
	select {
	case <-tun.done:
	default:
		t.Fatal("joinTunnel left the tunnel open after both directions ended")
	}
}

// TestJoinTunnelErrorTearsDownBothDirections: a copy error ends the tunnel without waiting for the other copy.
func TestJoinTunnelErrorTearsDownBothDirections(t *testing.T) {
	tun := newTunnel("dev-half-close-err", "127.0.0.1", 1)
	target := &halfCloseConn{}
	upload := make(chan error, 1)
	download := make(chan error, 1)
	upload <- errors.New("websocket read failed")
	go func() {
		<-tun.done // terminate unblocks the real copy; the fake reports the same way
		download <- errors.New("closed")
	}()
	joinTunnel(tun, target, upload, download)
	if target.wrote {
		t.Fatal("joinTunnel half-closed the target after a copy error")
	}
	select {
	case <-tun.done:
	default:
		t.Fatal("joinTunnel left the tunnel open after a copy error")
	}
}
