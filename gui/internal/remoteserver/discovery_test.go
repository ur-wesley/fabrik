package remoteserver

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// discoveryTestNonce is a fixed nonce for probes in these tests.
var discoveryTestNonce = [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}

func allowAll(string) bool { return true }

// testInfo returns a reply source with a fixed port, so tests can check the port echoed back.
func testInfo(port int) func() DiscoveryReply {
	return func() DiscoveryReply {
		return DiscoveryReply{
			ServerID:    "0123456789abcdef0123456789abcdef",
			Name:        "office-box",
			Host:        "127.0.0.1",
			Port:        port,
			Fingerprint: "ab",
			AppVersion:  "2.1.0",
			Approval:    true,
		}
	}
}

// startLoopbackResponder runs a responder on an ephemeral loopback UDP socket. It returns the responder and the
// address probes must be sent to.
func startLoopbackResponder(t *testing.T, info func() DiscoveryReply, allow func(string) bool) (*Responder, *net.UDPAddr) {
	t.Helper()
	listen := func() (net.PacketConn, error) { return net.ListenPacket("udp4", "127.0.0.1:0") }
	r, err := StartResponder(context.Background(), listen, info, allow)
	if err != nil {
		t.Fatalf("StartResponder: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r, r.conn.LocalAddr().(*net.UDPAddr)
}

// newProbeClient opens the socket that sends probes and reads replies.
func newProbeClient(t *testing.T) net.PacketConn {
	t.Helper()
	c, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// exchange sends payload to target and waits up to wait for one reply. ok is false on timeout.
func exchange(t *testing.T, client net.PacketConn, target *net.UDPAddr, payload []byte, wait time.Duration) (reply []byte, ok bool) {
	t.Helper()
	if _, err := client.WriteTo(payload, target); err != nil {
		t.Fatalf("send probe: %v", err)
	}
	if err := client.SetReadDeadline(time.Now().Add(wait)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 2048)
	n, _, err := client.ReadFrom(buf)
	if err != nil {
		return nil, false
	}
	return buf[:n], true
}

func TestEncodeProbeLayout(t *testing.T) {
	p := EncodeProbe(discoveryTestNonce)
	if len(p) != 512 {
		t.Fatalf("probe length = %d, want 512", len(p))
	}
	if string(p[:5]) != "FBKD1" {
		t.Fatalf("magic = %q, want FBKD1", p[:5])
	}
	if !bytes.Equal(p[5:21], discoveryTestNonce[:]) {
		t.Fatalf("nonce bytes = %x", p[5:21])
	}
	if !bytes.Equal(p[21:], make([]byte, 512-21)) {
		t.Fatal("padding is not zero")
	}
}

func TestDiscoveryValidProbeGetsReplyWithNonceAndPort(t *testing.T) {
	_, target := startLoopbackResponder(t, testInfo(7443), allowAll)
	client := newProbeClient(t)

	raw, ok := exchange(t, client, target, EncodeProbe(discoveryTestNonce), 2*time.Second)
	if !ok {
		t.Fatal("no reply to a valid probe")
	}
	var rep DiscoveryReply
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatalf("reply is not JSON: %v", err)
	}
	if rep.V != 1 {
		t.Errorf("V = %d, want 1", rep.V)
	}
	if rep.Nonce != hex.EncodeToString(discoveryTestNonce[:]) {
		t.Errorf("nonce = %q, want the probe nonce in hex", rep.Nonce)
	}
	if rep.Port != 7443 {
		t.Errorf("port = %d, want 7443", rep.Port)
	}
	if rep.ServerID != "0123456789abcdef0123456789abcdef" || rep.Fingerprint != "ab" || rep.AppVersion != "2.1.0" {
		t.Errorf("reply fields = %+v", rep)
	}
	if rep.Name != "office-box" || !rep.Approval {
		t.Errorf("name/approval = %q/%t", rep.Name, rep.Approval)
	}
	if len(raw) > 512 {
		t.Errorf("reply is %d bytes, want <= 512", len(raw))
	}
}

func TestDiscoveryShortProbeIgnored(t *testing.T) {
	_, target := startLoopbackResponder(t, testInfo(7443), allowAll)
	client := newProbeClient(t)

	short := EncodeProbe(discoveryTestNonce)[:511]
	if _, ok := exchange(t, client, target, short, 300*time.Millisecond); ok {
		t.Fatal("a probe shorter than 512 bytes got a reply")
	}
}

func TestDiscoveryWrongMagicIgnored(t *testing.T) {
	_, target := startLoopbackResponder(t, testInfo(7443), allowAll)
	client := newProbeClient(t)

	probe := EncodeProbe(discoveryTestNonce)
	probe[4] = '2' // FBKD2
	if _, ok := exchange(t, client, target, probe, 300*time.Millisecond); ok {
		t.Fatal("a probe with the wrong magic got a reply")
	}
}

func TestDiscoveryDisallowedSourceIgnored(t *testing.T) {
	var asked []string
	var mu sync.Mutex
	deny := func(ip string) bool {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, ip)
		return false
	}
	_, target := startLoopbackResponder(t, testInfo(7443), deny)
	client := newProbeClient(t)

	if _, ok := exchange(t, client, target, EncodeProbe(discoveryTestNonce), 300*time.Millisecond); ok {
		t.Fatal("a probe from a disallowed source got a reply")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 || asked[0] != "127.0.0.1" {
		t.Fatalf("allow asked with %v, want the probe source 127.0.0.1", asked)
	}
}

func TestDiscoveryRateLimitFivePerWindow(t *testing.T) {
	_, target := startLoopbackResponder(t, testInfo(7443), allowAll)
	client := newProbeClient(t)

	replies := 0
	for i := 0; i < 6; i++ {
		if _, ok := exchange(t, client, target, EncodeProbe(discoveryTestNonce), 500*time.Millisecond); ok {
			replies++
		}
	}
	if replies != 5 {
		t.Fatalf("got %d replies to 6 probes from one IP in 10 s, want 5", replies)
	}
}

func TestDiscoveryReplyNeverOversized(t *testing.T) {
	long := func() DiscoveryReply {
		rep := testInfo(7443)()
		rep.Name = strings.Repeat("n", 300)
		return rep
	}
	_, target := startLoopbackResponder(t, long, allowAll)
	client := newProbeClient(t)

	raw, ok := exchange(t, client, target, EncodeProbe(discoveryTestNonce), 2*time.Second)
	if !ok {
		t.Fatal("no reply")
	}
	if len(raw) > 512 {
		t.Fatalf("reply is %d bytes, want <= 512", len(raw))
	}
	var rep DiscoveryReply
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Name) != 64 {
		t.Errorf("name length = %d, want the 64-character cap", len(rep.Name))
	}
}

func TestDiscoveryNameSanitized(t *testing.T) {
	info := func() DiscoveryReply {
		rep := testInfo(7443)()
		rep.Name = "bad\x00na\nme\t!"
		return rep
	}
	_, target := startLoopbackResponder(t, info, allowAll)
	client := newProbeClient(t)

	raw, ok := exchange(t, client, target, EncodeProbe(discoveryTestNonce), 2*time.Second)
	if !ok {
		t.Fatal("no reply")
	}
	var rep DiscoveryReply
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Name != "badname!" {
		t.Errorf("name = %q, want control characters removed", rep.Name)
	}
}

func TestReplyLimiterBoundedAndExpires(t *testing.T) {
	now := time.Unix(1000, 0)
	l := newReplyLimiter(func() time.Time { return now })

	for i := 0; i < discoveryMaxSources+100; i++ {
		l.allow(net.IPv4(10, 0, byte(i>>8), byte(i)).String())
	}
	if len(l.hits) > discoveryMaxSources {
		t.Fatalf("tracked sources = %d, want at most %d", len(l.hits), discoveryMaxSources)
	}

	// After the window passes, old entries are pruned and a new source is accepted again.
	now = now.Add(discoveryWindow + time.Second)
	if !l.allow("192.168.1.99") {
		t.Fatal("a new source was refused after the window expired")
	}
	if len(l.hits) > 1 {
		t.Fatalf("expired entries were not pruned: %d tracked", len(l.hits))
	}
}

func TestStartResponderReturnsListenError(t *testing.T) {
	listen := func() (net.PacketConn, error) { return nil, errors.New("address in use") }
	if _, err := StartResponder(context.Background(), listen, testInfo(1), allowAll); err == nil {
		t.Fatal("StartResponder must return the listen error")
	}
}

func TestConfigDiscoveryDefaultsOn(t *testing.T) {
	if !(Config{}).DiscoveryEnabled() {
		t.Fatal("discovery must default on when the key is absent")
	}
	off := false
	if (Config{Discovery: &off}).DiscoveryEnabled() {
		t.Fatal("discovery: false must turn the responder off")
	}
}

// swapDiscoveryListen replaces the UDP listener used by servers and returns a slice of the sockets it opened.
func swapDiscoveryListen(t *testing.T, fail bool) *[]net.PacketConn {
	t.Helper()
	var opened []net.PacketConn
	var mu sync.Mutex
	old := discoveryListen
	discoveryListen = func(network string) (net.PacketConn, error) {
		// The IPv6 socket is optional; the tests treat it as unavailable so each server opens one socket.
		if network == "udp6" {
			return nil, errors.New("no IPv6 in tests")
		}
		if fail {
			return nil, errors.New("bind: address already in use")
		}
		c, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err == nil {
			mu.Lock()
			opened = append(opened, c)
			mu.Unlock()
		}
		return c, err
	}
	t.Cleanup(func() { discoveryListen = old })
	return &opened
}

// startDiscoveryServer starts a server on a loopback bare IP (random TCP port) with cfg's discovery setting.
func startDiscoveryServer(t *testing.T, discovery *bool) *Server {
	t.Helper()
	cfg := Config{Addr: "127.0.0.1", Roots: []string{t.TempDir()}, Discovery: discovery}
	srv, err := New(t.TempDir(), cfg, testDeps(nil))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := srv.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv
}

func TestServerRunsResponderByDefault(t *testing.T) {
	opened := swapDiscoveryListen(t, false)
	srv := startDiscoveryServer(t, nil)

	if !srv.DiscoveryActive() {
		t.Fatal("DiscoveryActive = false, want true with discovery on by default")
	}
	if len(*opened) == 0 {
		t.Fatal("no discovery socket was opened")
	}
	target := (*opened)[0].LocalAddr().(*net.UDPAddr)
	client := newProbeClient(t)

	raw, ok := exchange(t, client, target, EncodeProbe(discoveryTestNonce), 2*time.Second)
	if !ok {
		t.Fatal("running server did not answer a probe")
	}
	var rep DiscoveryReply
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatal(err)
	}
	tcp := srv.Addr()
	_, port, _ := net.SplitHostPort(tcp)
	if rep.Host != "127.0.0.1" || rep.Port == 0 || port == "" {
		t.Errorf("reply host/port = %q/%d, server addr %q", rep.Host, rep.Port, tcp)
	}
	if rep.Fingerprint != srv.Fingerprint() || rep.ServerID == "" {
		t.Errorf("reply fingerprint/server id not set from the server: %+v", rep)
	}
}

func TestServerWithDiscoveryOffOpensNoSocket(t *testing.T) {
	opened := swapDiscoveryListen(t, false)
	off := false
	srv := startDiscoveryServer(t, &off)

	if srv.DiscoveryActive() {
		t.Fatal("DiscoveryActive = true with discovery off")
	}
	if len(*opened) != 0 {
		t.Fatalf("%d discovery sockets opened with discovery off", len(*opened))
	}
	if srv.Addr() == "" {
		t.Fatal("TCP server must still run")
	}
}

func TestServerKeepsTCPWhenDiscoveryPortInUse(t *testing.T) {
	swapDiscoveryListen(t, true)
	srv := startDiscoveryServer(t, nil)

	if srv.DiscoveryActive() {
		t.Fatal("DiscoveryActive = true although the port is in use")
	}
	if srv.Addr() == "" {
		t.Fatal("TCP server must keep running when discovery cannot bind")
	}
}

func TestServerSetDiscoveryStartsAndStopsResponder(t *testing.T) {
	opened := swapDiscoveryListen(t, false)
	off := false
	srv := startDiscoveryServer(t, &off)

	srv.SetDiscovery(true)
	if !srv.DiscoveryActive() || len(*opened) != 1 {
		t.Fatalf("after SetDiscovery(true): active=%t sockets=%d", srv.DiscoveryActive(), len(*opened))
	}
	srv.SetDiscovery(false)
	if srv.DiscoveryActive() {
		t.Fatal("still active after SetDiscovery(false)")
	}
	if _, err := (*opened)[0].WriteTo([]byte("x"), (*opened)[0].LocalAddr()); err == nil {
		t.Fatal("responder socket still open after SetDiscovery(false)")
	}
	if srv.Addr() == "" {
		t.Fatal("toggling discovery must not stop the TCP server")
	}
}

func TestServerCloseStopsResponder(t *testing.T) {
	opened := swapDiscoveryListen(t, false)
	srv := startDiscoveryServer(t, nil)
	if err := srv.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := (*opened)[0].WriteTo([]byte("x"), (*opened)[0].LocalAddr()); err == nil {
		t.Fatal("responder socket still open after Close")
	}
}

func TestDiscoveryReplyUsesAdvertiseAddr(t *testing.T) {
	srv, err := New(t.TempDir(), Config{
		Addr:          "127.0.0.1",
		AdvertiseAddr: "100.64.1.2",
		Roots:         []string{t.TempDir()},
	}, testDeps(nil))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	reply := srv.discoveryReplyFor(&net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 7234})()
	if reply.Host != "100.64.1.2" || reply.Port != 7234 {
		t.Fatalf("reply host/port = %q/%d, want 100.64.1.2/7234", reply.Host, reply.Port)
	}
}

func TestDiscoveryReplyUsesAdvertisePort(t *testing.T) {
	srv, err := New(t.TempDir(), Config{
		Addr:          "127.0.0.1",
		AdvertiseAddr: "100.64.1.2:9999",
		Roots:         []string{t.TempDir()},
	}, testDeps(nil))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	reply := srv.discoveryReplyFor(&net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 7234})()
	if reply.Host != "100.64.1.2" || reply.Port != 9999 {
		t.Fatalf("reply host/port = %q/%d, want 100.64.1.2/9999", reply.Host, reply.Port)
	}
}
