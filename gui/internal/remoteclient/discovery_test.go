package remoteclient

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/netip"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// fakeClock is the injected clock for discovery tests. Nothing in these tests waits on wall-clock expiry.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// startFakeResponder answers every probe on a loopback socket with rep and the probe's nonce. It never binds
// the real discovery port. The returned address is what the session probes.
func startFakeResponder(t *testing.T, rep remoteserver.DiscoveryReply) (netip.AddrPort, func()) {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			if n < 512 {
				continue
			}
			r := rep
			r.V = 1
			r.Nonce = hex.EncodeToString(buf[5:21])
			raw, err := json.Marshal(r)
			if err != nil {
				return
			}
			_, _ = conn.WriteTo(raw, addr)
		}
	}()
	port := conn.LocalAddr().(*net.UDPAddr).AddrPort().Port()
	return netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port), func() { _ = conn.Close() }
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func loopbackListen() (net.PacketConn, error) { return net.ListenPacket("udp4", "127.0.0.1:0") }

func noTailscale(context.Context) ([]netip.Addr, error) { return nil, ErrNoTailscale }

func TestProbeTargetsPrivateOnly(t *testing.T) {
	local := []netip.Prefix{
		netip.MustParsePrefix("192.168.1.10/24"),
		netip.MustParsePrefix("8.8.8.8/24"),
		netip.MustParsePrefix("100.64.0.5/10"),
		netip.MustParsePrefix("10.0.0.5/32"),
		netip.MustParsePrefix("fd00::1/64"),
	}
	peers := []netip.Addr{netip.MustParseAddr("100.100.1.2")}
	got := ProbeTargets(local, peers)
	want := []netip.AddrPort{
		netip.MustParseAddrPort("192.168.1.255:7421"),
		netip.MustParseAddrPort("100.100.1.2:7421"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ProbeTargets = %v, want %v", got, want)
	}
}

func TestDiscoverCollectsAndExpires(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	target, stop := startFakeResponder(t, remoteserver.DiscoveryReply{
		ServerID: "srv-a", Name: "Office", Port: 7420, Fingerprint: "sha256:aa", AppVersion: "3.0.0", Approval: true,
	})
	defer stop()
	s := NewDiscoverySession(DiscoveryOptions{
		Listen:    loopbackListen,
		Targets:   func([]netip.Addr) []netip.AddrPort { return []netip.AddrPort{target} },
		Tailscale: noTailscale,
		Now:       clk.Now,
		Interval:  time.Hour,
	})
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()

	waitFor(t, "the fake responder's reply", func() bool { return len(s.Snapshot()) == 1 })
	got := s.Snapshot()[0]
	if got.ServerID != "srv-a" || got.Name != "Office" || got.Address != "127.0.0.1:7420" ||
		!got.Reachable || got.Via != "lan" || !got.Approval || got.Fingerprint != "sha256:aa" ||
		got.AppVersion != "3.0.0" || got.Paired {
		t.Fatalf("unexpected entry: %+v", got)
	}
	if !s.TailscaleMissing() {
		t.Fatal("TailscaleMissing = false, want true when the binary is absent")
	}

	clk.Advance(16 * time.Second)
	if n := len(s.Snapshot()); n != 0 {
		t.Fatalf("entry still listed 16 s after its last reply: %d entries", n)
	}
}

func TestPairedFlagByServerID(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	target, stop := startFakeResponder(t, remoteserver.DiscoveryReply{ServerID: "srv-a", Port: 7420})
	defer stop()
	s := NewDiscoverySession(DiscoveryOptions{
		Listen:    loopbackListen,
		Targets:   func([]netip.Addr) []netip.AddrPort { return []netip.AddrPort{target} },
		Tailscale: noTailscale,
		IsPaired:  func(id string) bool { return id == "srv-a" },
		Now:       clk.Now,
		Interval:  time.Hour,
	})
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	waitFor(t, "the reply", func() bool { return len(s.Snapshot()) == 1 })
	if !s.Snapshot()[0].Paired {
		t.Fatal("entry with a saved server_id is not marked Paired")
	}
}

func discoveryReplyJSON(t *testing.T, nonce [16]byte, rep remoteserver.DiscoveryReply) []byte {
	t.Helper()
	rep.V = 1
	rep.Nonce = hex.EncodeToString(nonce[:])
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestDiscoverDropsUnmatchedReplies(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	s := NewDiscoverySession(DiscoveryOptions{
		Tailscale:   noTailscale,
		OwnServerID: func() string { return "own" },
		Now:         clk.Now,
		Interval:    time.Hour,
	})
	var sent [16]byte
	sent[0] = 1
	s.nonces[sent] = clk.Now()
	good := remoteserver.DiscoveryReply{ServerID: "srv-a", Port: 7420}

	s.handleReply(net.ParseIP("8.8.8.8"), discoveryReplyJSON(t, sent, good))                                                       // public source
	s.handleReply(net.ParseIP("127.0.0.1"), discoveryReplyJSON(t, [16]byte{9}, good))                                              // unknown nonce
	s.handleReply(net.ParseIP("127.0.0.1"), []byte("not json"))                                                                    // unparseable
	s.handleReply(net.ParseIP("127.0.0.1"), discoveryReplyJSON(t, sent, remoteserver.DiscoveryReply{ServerID: "own", Port: 7420})) // own server
	if n := len(s.Snapshot()); n != 0 {
		t.Fatalf("dropped replies produced %d entries", n)
	}

	clk.Advance(16 * time.Second) // the nonce is now older than 15 s
	s.handleReply(net.ParseIP("127.0.0.1"), discoveryReplyJSON(t, sent, good))
	if n := len(s.Snapshot()); n != 0 {
		t.Fatalf("reply for an expired nonce produced %d entries", n)
	}

	s.nonces[sent] = clk.Now()
	s.handleReply(net.ParseIP("127.0.0.1"), discoveryReplyJSON(t, sent, good))
	if n := len(s.Snapshot()); n != 1 {
		t.Fatalf("valid reply produced %d entries, want 1", n)
	}
}

func TestDedupeKeepsReachableEntry(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	s := NewDiscoverySession(DiscoveryOptions{Tailscale: noTailscale, Now: clk.Now, Interval: time.Hour})
	var n1, n2 [16]byte
	n1[0], n2[0] = 1, 2
	s.nonces[n1] = clk.Now()
	s.nonces[n2] = clk.Now()

	// Reachable on the LAN: the wildcard host takes the probed IP.
	s.handleReply(net.ParseIP("192.168.1.20"), discoveryReplyJSON(t, n1, remoteserver.DiscoveryReply{ServerID: "srv-a", Port: 7420, Name: "Office"}))
	// Same server seen over Tailscale with a host that is not the probed IP: LAN only, so it must not replace the reachable entry.
	s.handleReply(net.ParseIP("100.100.1.2"), discoveryReplyJSON(t, n2, remoteserver.DiscoveryReply{ServerID: "srv-a", Port: 7420, Host: "192.168.1.20", Name: "Office"}))

	list := s.Snapshot()
	if len(list) != 1 {
		t.Fatalf("dedupe left %d entries, want 1", len(list))
	}
	if !list[0].Reachable || list[0].Via != "lan" || list[0].Address != "192.168.1.20:7420" {
		t.Fatalf("dedupe replaced the reachable entry: %+v", list[0])
	}
}
