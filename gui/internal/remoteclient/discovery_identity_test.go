package remoteclient

import (
	"net"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// TestSameAddressAndFingerprintFromTwoSourcesIsOneMachine covers a multi-homed server: the LAN sighting is the
// bind host, and the same machine answers over Tailscale. That is one identity, not a conflict.
func TestSameAddressAndFingerprintFromTwoSourcesIsOneMachine(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	s := newHardeningSession(t, clk, nil)
	n1 := allowNonce(s, 1, clk.Now())
	s.handleReply(net.ParseIP("192.168.1.20"), discoveryReplyJSON(t, n1, remoteserver.DiscoveryReply{
		ServerID: "srv-a", Port: 7420, Host: "192.168.1.20", Fingerprint: "sha256:aa",
	}))
	clk.Advance(10 * time.Second)
	n2 := allowNonce(s, 2, clk.Now())
	s.handleReply(net.ParseIP("100.100.1.2"), discoveryReplyJSON(t, n2, remoteserver.DiscoveryReply{
		ServerID: "srv-a", Port: 7420, Host: "192.168.1.20", Fingerprint: "sha256:aa",
	}))

	list := s.Snapshot()
	if len(list) != 1 {
		t.Fatalf("got %d entries, want 1", len(list))
	}
	got := list[0]
	if got.Conflict {
		t.Fatal("multi-homed server flagged as a conflict")
	}
	if got.Address != "192.168.1.20:7420" || got.Via != "lan" {
		t.Fatalf("first sighting not kept: address %q via %q", got.Address, got.Via)
	}
	if !got.LastSeen.Equal(clk.Now()) {
		t.Fatalf("LastSeen = %v, want the second sighting's time %v", got.LastSeen, clk.Now())
	}
	if !got.Reachable {
		t.Fatal("Reachable is false though the bind host itself replied")
	}
}

// TestBindHostLaterReplyMarksReachable: the first sighting came over Tailscale (LAN only). The bind host then
// answers directly, which makes the entry reachable without changing Via or Address.
func TestBindHostLaterReplyMarksReachable(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	s := newHardeningSession(t, clk, nil)
	n1 := allowNonce(s, 1, clk.Now())
	s.handleReply(net.ParseIP("100.100.1.2"), discoveryReplyJSON(t, n1, remoteserver.DiscoveryReply{
		ServerID: "srv-a", Port: 7420, Host: "192.168.1.20", Fingerprint: "sha256:aa",
	}))
	if s.Snapshot()[0].Reachable {
		t.Fatal("tailscale sighting of a LAN bind address marked reachable")
	}
	n2 := allowNonce(s, 2, clk.Now())
	s.handleReply(net.ParseIP("192.168.1.20"), discoveryReplyJSON(t, n2, remoteserver.DiscoveryReply{
		ServerID: "srv-a", Port: 7420, Host: "192.168.1.20", Fingerprint: "sha256:aa",
	}))
	got := s.Snapshot()
	if len(got) != 1 || got[0].Conflict || !got[0].Reachable || got[0].Via != "tailscale" {
		t.Fatalf("unexpected entry after bind-host reply: %+v", got)
	}
}

func TestDifferentHostIsConflict(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	s := newHardeningSession(t, clk, nil)
	n1 := allowNonce(s, 1, clk.Now())
	s.handleReply(net.ParseIP("192.168.1.20"), discoveryReplyJSON(t, n1, remoteserver.DiscoveryReply{
		ServerID: "srv-a", Port: 7420, Host: "192.168.1.20", Fingerprint: "sha256:aa",
	}))
	n2 := allowNonce(s, 2, clk.Now())
	s.handleReply(net.ParseIP("100.100.1.2"), discoveryReplyJSON(t, n2, remoteserver.DiscoveryReply{
		ServerID: "srv-a", Port: 7420, Host: "100.100.1.2", Fingerprint: "sha256:aa",
	}))
	got := s.Snapshot()
	if len(got) != 1 || !got[0].Conflict {
		t.Fatalf("different Host did not conflict: %+v", got)
	}
	if got[0].Address != "192.168.1.20:7420" {
		t.Fatalf("conflicting reply changed Address to %q", got[0].Address)
	}
}

func TestSameHostDifferentFingerprintIsConflict(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	s := newHardeningSession(t, clk, nil)
	n1 := allowNonce(s, 1, clk.Now())
	s.handleReply(net.ParseIP("192.168.1.20"), discoveryReplyJSON(t, n1, remoteserver.DiscoveryReply{
		ServerID: "srv-a", Port: 7420, Host: "192.168.1.20", Fingerprint: "sha256:aa",
	}))
	n2 := allowNonce(s, 2, clk.Now())
	s.handleReply(net.ParseIP("100.100.1.2"), discoveryReplyJSON(t, n2, remoteserver.DiscoveryReply{
		ServerID: "srv-a", Port: 7420, Host: "192.168.1.20", Fingerprint: "sha256:bb",
	}))
	got := s.Snapshot()
	if len(got) != 1 || !got[0].Conflict {
		t.Fatalf("same Host with a different fingerprint did not conflict: %+v", got)
	}
	if got[0].Fingerprint != "sha256:aa" {
		t.Fatalf("conflicting reply replaced the fingerprint with %q", got[0].Fingerprint)
	}
}
