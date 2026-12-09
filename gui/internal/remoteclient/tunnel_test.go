package remoteclient

import (
	"bufio"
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

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// fullTunnelEnv pairs a device with the full preset, which includes CapPortForward.
func fullTunnelEnv(t *testing.T, rig *testRig) (Environment, string) {
	t.Helper()
	env, token := pairEnv(t, rig.srv, "dev-client-tunnel")
	perms, err := remoteserver.PresetPermissions("full")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rig.srv.SetDevicePermissions(env.DeviceID, perms); err != nil {
		t.Fatalf("SetDevicePermissions: %v", err)
	}
	return env, token
}

// loopbackPortOf returns the port of a server URL.
func loopbackPortOf(t *testing.T, rawURL string) int {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	return port
}

// startEchoServer accepts loopback TCP connections and echoes every byte back.
func startEchoServer(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// freeLoopbackPort returns a loopback port that was just released.
func freeLoopbackPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

// dialLocal opens the forward's local listener.
func dialLocal(t *testing.T, f ForwardedPort) net.Conn {
	t.Helper()
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", f.LocalPort))
	if err != nil {
		t.Fatalf("dial local forward: %v", err)
	}
	return c
}

func TestDialTunnelValidatesTarget(t *testing.T) {
	env := Environment{URL: "wss://127.0.0.1:7420", Fingerprint: "00"}
	cases := []struct {
		name string
		port int
		host string
	}{
		{"zero port", 0, ""},
		{"high port", 70000, ""},
		{"external host", 8080, "example.com"},
		{"loopback alias", 8080, "localhost"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := DialTunnel(t.Context(), env, "fbt_x", tc.port, tc.host); err == nil {
				t.Fatal("DialTunnel accepted an invalid target")
			}
		})
	}
}

func TestPortForwardForwardHTTP(t *testing.T) {
	rig := newRig(t)
	env, token := fullTunnelEnv(t, rig)

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "tunneled")
	}))
	defer target.Close()
	remotePort := loopbackPortOf(t, target.URL)

	mgr := NewPortForwardManager(nil, nil)
	t.Cleanup(mgr.Close)
	f, err := mgr.Start(env, token, remotePort, 0, "web", false)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if f.RemoteHost != "127.0.0.1" || f.RemotePort != remotePort {
		t.Fatalf("forward = %+v", f)
	}
	if f.LocalURL != fmt.Sprintf("http://127.0.0.1:%d", f.LocalPort) {
		t.Fatalf("LocalURL = %q", f.LocalURL)
	}

	client := &http.Client{Transport: &http.Transport{Proxy: nil}}
	resp, err := client.Get(f.LocalURL)
	if err != nil {
		t.Fatalf("GET %s: %v", f.LocalURL, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "tunneled" {
		t.Fatalf("body = %q, want tunneled", body)
	}

	waitFor(t, "one active connection", func() bool {
		list := mgr.List(env.ID)
		return len(list) == 1 && list[0].ActiveConns == 1
	})
}

func TestPortForwardBidirectionalEcho(t *testing.T) {
	rig := newRig(t)
	env, token := fullTunnelEnv(t, rig)
	remotePort := startEchoServer(t)

	mgr := NewPortForwardManager(nil, nil)
	t.Cleanup(mgr.Close)
	f, err := mgr.Start(env, token, remotePort, 0, "echo", false)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	c := dialLocal(t, f)
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write([]byte("hello tunnel")); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, len("hello tunnel"))
	if _, err := io.ReadFull(c, buf); err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(buf) != "hello tunnel" {
		t.Fatalf("echo = %q", buf)
	}
}

func TestPortForwardPreferredAndFallbackLocalPort(t *testing.T) {
	rig := newRig(t)
	env, token := fullTunnelEnv(t, rig)
	remotePort := startEchoServer(t)
	preferred := freeLoopbackPort(t)

	mgr := NewPortForwardManager(nil, nil)
	t.Cleanup(mgr.Close)

	got, err := mgr.Start(env, token, remotePort, preferred, "preferred", false)
	if err != nil {
		t.Fatalf("Start preferred: %v", err)
	}
	if got.LocalPort != preferred {
		t.Fatalf("LocalPort = %d, want preferred %d", got.LocalPort, preferred)
	}

	same, err := mgr.Start(env, token, remotePort, 0, "renamed", false)
	if err != nil {
		t.Fatalf("Start again: %v", err)
	}
	if same.LocalPort != preferred || same.Label != "renamed" {
		t.Fatalf("restart not idempotent: %+v", same)
	}

	// remotePort is busy on the remote host, so a zero preference falls back to an OS port.
	fallback, err := mgr.Start(env, token, startEchoServer(t), 0, "fallback", false)
	if err != nil {
		t.Fatalf("Start fallback: %v", err)
	}
	if fallback.LocalPort <= 0 || fallback.LocalPort == fallback.RemotePort {
		t.Fatalf("fallback LocalPort = %d, remote = %d", fallback.LocalPort, fallback.RemotePort)
	}
}

func TestPortForwardRejectsBusyPreferredPort(t *testing.T) {
	rig := newRig(t)
	env, token := fullTunnelEnv(t, rig)
	mgr := NewPortForwardManager(nil, nil)
	t.Cleanup(mgr.Close)

	first, err := mgr.Start(env, token, startEchoServer(t), 0, "first", false)
	if err != nil {
		t.Fatalf("Start first: %v", err)
	}
	if _, err := mgr.Start(env, token, startEchoServer(t), first.LocalPort, "busy", false); err == nil {
		t.Fatal("Start accepted a busy preferred local port")
	}
}

func TestPortForwardStopClosesActiveConnections(t *testing.T) {
	rig := newRig(t)
	env, token := fullTunnelEnv(t, rig)
	mgr := NewPortForwardManager(nil, nil)
	t.Cleanup(mgr.Close)

	f, err := mgr.Start(env, token, startEchoServer(t), 0, "echo", false)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	c := dialLocal(t, f)
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write([]byte("x")); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, 1)
	if _, err := io.ReadFull(c, buf); err != nil {
		t.Fatalf("read echo: %v", err)
	}
	waitFor(t, "active connection", func() bool {
		list := mgr.List(env.ID)
		return len(list) == 1 && list[0].ActiveConns == 1
	})

	if err := mgr.Stop(env.ID, f.RemotePort); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if list := mgr.List(env.ID); len(list) != 0 {
		t.Fatalf("List after Stop = %+v", list)
	}
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Fatal("active connection survived Stop")
	}
	if _, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", f.LocalPort), time.Second); err == nil {
		t.Fatal("listener survived Stop")
	}
	if err := mgr.Stop(env.ID, f.RemotePort); err != nil {
		t.Fatalf("second Stop: %v", err)
	}
}

func TestPortForwardStopEnvAndClose(t *testing.T) {
	rig := newRig(t)
	env, token := fullTunnelEnv(t, rig)
	mgr := NewPortForwardManager(nil, nil)
	t.Cleanup(mgr.Close)

	for i := 0; i < 2; i++ {
		if _, err := mgr.Start(env, token, startEchoServer(t), 0, "echo", false); err != nil {
			t.Fatalf("Start %d: %v", i, err)
		}
	}
	if len(mgr.List(env.ID)) != 2 {
		t.Fatalf("List len = %d, want 2", len(mgr.List(env.ID)))
	}
	mgr.StopEnv(env.ID)
	if list := mgr.List(env.ID); len(list) != 0 {
		t.Fatalf("List after StopEnv = %+v", list)
	}

	if _, err := mgr.Start(env, token, startEchoServer(t), 0, "again", false); err != nil {
		t.Fatalf("Start after StopEnv: %v", err)
	}
	mgr.Close()
	if list := mgr.List(env.ID); len(list) != 0 {
		t.Fatalf("List after Close = %+v", list)
	}
	mgr.Close()
	if _, err := mgr.Start(env, token, startEchoServer(t), 0, "closed", false); err == nil {
		t.Fatal("Start on a closed manager succeeded")
	}
}

func TestPortForwardRevokeDropsActiveTunnels(t *testing.T) {
	rig := newRig(t)
	env, token := fullTunnelEnv(t, rig)
	mgr := NewPortForwardManager(nil, nil)
	t.Cleanup(mgr.Close)

	f, err := mgr.Start(env, token, startEchoServer(t), 0, "echo", false)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	c := dialLocal(t, f)
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write([]byte("y")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := io.ReadFull(c, make([]byte, 1)); err != nil {
		t.Fatalf("read echo: %v", err)
	}
	waitFor(t, "active tunnel", func() bool {
		list := mgr.List(env.ID)
		return len(list) == 1 && list[0].ActiveConns == 1
	})

	if err := rig.srv.RevokeDevice(env.DeviceID); err != nil {
		t.Fatalf("RevokeDevice: %v", err)
	}
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Fatal("tunnel survived RevokeDevice")
	}
}

func TestPortForwardHTTPRoundTripThroughBufio(t *testing.T) {
	rig := newRig(t)
	env, token := fullTunnelEnv(t, rig)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer target.Close()

	mgr := NewPortForwardManager(nil, nil)
	t.Cleanup(mgr.Close)
	f, err := mgr.Start(env, token, loopbackPortOf(t, target.URL), 0, "raw", false)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	c := dialLocal(t, f)
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := fmt.Fprintf(c, "GET / HTTP/1.1\r\nHost: test\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatalf("write request: %v", err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "ok" {
		t.Fatalf("body = %q", body)
	}
}

// TestTunnelHostParam: only loopback targets are accepted, and the auto probe is sent as no host parameter so an
// older server keeps its 127.0.0.1 default.
func TestTunnelHostParam(t *testing.T) {
	cases := []struct {
		name   string
		remote string
		want   string
		ok     bool
	}{
		{"empty is auto", "", "", true},
		{"auto", "auto", "", true},
		{"ipv4", "127.0.0.1", "127.0.0.1", true},
		{"ipv6", "::1", "::1", true},
		{"wildcard", "0.0.0.0", "", false},
		{"localhost", "localhost", "", false},
		{"external", "example.com", "", false},
	}
	for _, tc := range cases {
		got, err := tunnelHostParam(tc.remote)
		if tc.ok != (err == nil) {
			t.Fatalf("%s: err = %v, want ok = %v", tc.name, err, tc.ok)
		}
		if got != tc.want {
			t.Fatalf("%s: host = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestPortForwardHalfCloseReadsDelayedResponse: a local client that half-closes its write side after the request
// must still receive the whole delayed response. Truncating the reverse direction on the first copy end loses it.
func TestPortForwardHalfCloseReadsDelayedResponse(t *testing.T) {
	rig := newRig(t)
	env, token := fullTunnelEnv(t, rig)

	const body = "delayed response body"
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		_, _ = io.WriteString(w, body)
	}))
	defer target.Close()

	mgr := NewPortForwardManager(nil, nil)
	t.Cleanup(mgr.Close)
	f, err := mgr.Start(env, token, loopbackPortOf(t, target.URL), 0, "slow", false)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	c := dialLocal(t, f)
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := fmt.Fprintf(c, "GET / HTTP/1.0\r\nHost: test\r\n\r\n"); err != nil {
		t.Fatalf("write request: %v", err)
	}
	tcp, ok := c.(*net.TCPConn)
	if !ok {
		t.Fatalf("local conn is %T, want *net.TCPConn", c)
	}
	if err := tcp.CloseWrite(); err != nil {
		t.Fatalf("CloseWrite: %v", err)
	}

	got, err := io.ReadAll(c)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if !strings.Contains(string(got), body) {
		t.Fatalf("response = %q, want it to contain %q", got, body)
	}
}

// TestPortForwardReachesIPv6OnlyLoopback: a remote service that listens on ::1 only is reachable through the
// forward's local listener, because the tunnel asks the server to probe both loopback families.
func TestPortForwardReachesIPv6OnlyLoopback(t *testing.T) {
	ln, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 loopback unavailable: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}(c)
		}
	}()

	rig := newRig(t)
	env, token := fullTunnelEnv(t, rig)
	mgr := NewPortForwardManager(nil, nil)
	t.Cleanup(mgr.Close)
	// Ask for a local port other than the remote one. The client and the server run on this host, so a local
	// listener on the remote port number would answer the server's 127.0.0.1 probe: the tunnel would forward
	// into itself until the per-device tunnel cap (64) turns every later dial into a 429.
	remotePort := ln.Addr().(*net.TCPAddr).Port
	localPort := freeLoopbackPort(t)
	f, err := mgr.Start(env, token, remotePort, localPort, "v6", false)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if f.LocalPort != localPort {
		t.Fatalf("LocalPort = %d, want the distinct local port %d", f.LocalPort, localPort)
	}

	c := dialLocal(t, f)
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write([]byte("hello v6")); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, len("hello v6"))
	if _, err := io.ReadFull(c, buf); err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(buf) != "hello v6" {
		t.Fatalf("echo = %q", buf)
	}
}
