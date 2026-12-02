package remoteclient

import (
	"fmt"
	"net"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// newHardeningSession builds an unstarted session with a fake clock. Replies are fed to handleReply directly.
func newHardeningSession(t *testing.T, clk *fakeClock, own func() string) *DiscoverySession {
	t.Helper()
	return NewDiscoverySession(DiscoveryOptions{
		Tailscale:   noTailscale,
		OwnServerID: own,
		Now:         clk.Now,
		Interval:    time.Hour,
	})
}

// allowNonce records a probe nonce sent now, so replies carrying it are accepted.
func allowNonce(s *DiscoverySession, n byte, now time.Time) [16]byte {
	var nonce [16]byte
	nonce[0] = n
	s.nonces[nonce] = now
	return nonce
}

func TestForgedReplyFromOtherIPKeepsEntry(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	s := newHardeningSession(t, clk, nil)
	n1 := allowNonce(s, 1, clk.Now())
	s.handleReply(net.ParseIP("192.168.1.20"), discoveryReplyJSON(t, n1, remoteserver.DiscoveryReply{ServerID: "srv-a", Port: 7420}))
	clk.Advance(10 * time.Second)
	n2 := allowNonce(s, 2, clk.Now())
	// A forged reply for the same identity from another IP tries to redirect Pair to a new address.
	s.handleReply(net.ParseIP("10.9.9.9"), discoveryReplyJSON(t, n2, remoteserver.DiscoveryReply{ServerID: "srv-a", Port: 7420, Host: "10.9.9.9"}))

	list := s.Snapshot()
	if len(list) != 1 {
		t.Fatalf("got %d entries, want 1", len(list))
	}
	got := list[0]
	if got.Address != "192.168.1.20:7420" {
		t.Fatalf("forged reply changed Address to %q", got.Address)
	}
	if !got.Conflict {
		t.Fatal("Conflict = false after a reply from another IP")
	}
	if !got.LastSeen.Equal(time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("LastSeen moved to %v from the forged source", got.LastSeen)
	}
}

func TestSameSourceRefreshesLastSeen(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	s := newHardeningSession(t, clk, nil)
	n := allowNonce(s, 1, clk.Now())
	rep := discoveryReplyJSON(t, n, remoteserver.DiscoveryReply{ServerID: "srv-a", Port: 7420})
	s.handleReply(net.ParseIP("192.168.1.20"), rep)
	clk.Advance(10 * time.Second)
	n2 := allowNonce(s, 2, clk.Now())
	s.handleReply(net.ParseIP("192.168.1.20"), discoveryReplyJSON(t, n2, remoteserver.DiscoveryReply{ServerID: "srv-a", Port: 7420}))
	clk.Advance(10 * time.Second) // 20 s after the first reply, 10 s after the refresh
	list := s.Snapshot()
	if len(list) != 1 {
		t.Fatalf("refreshed entry expired: %d entries", len(list))
	}
	if list[0].Conflict {
		t.Fatal("same-source refresh set Conflict")
	}
}

func TestHostValidationDropsInvalidHosts(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	s := newHardeningSession(t, clk, nil)
	n := allowNonce(s, 1, clk.Now())
	for _, host := range []string{"u@evil.example", "evil.example", "[::1]", "fe80::1%eth0", "10.0.0.1:7420"} {
		s.handleReply(net.ParseIP("127.0.0.1"), discoveryReplyJSON(t, n, remoteserver.DiscoveryReply{ServerID: "srv-" + host, Port: 7420, Host: host}))
	}
	if got := s.Snapshot(); len(got) != 0 {
		t.Fatalf("invalid hosts produced entries: %+v", got)
	}
	s.handleReply(net.ParseIP("127.0.0.1"), discoveryReplyJSON(t, n, remoteserver.DiscoveryReply{ServerID: "srv-ok", Port: 7420, Host: "::1"}))
	if got := s.Snapshot(); len(got) != 1 || got[0].Address != "[::1]:7420" {
		t.Fatalf("valid IPv6 literal not accepted: %+v", got)
	}
}

func TestPortValidationDropsOutOfRange(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	s := newHardeningSession(t, clk, nil)
	n := allowNonce(s, 1, clk.Now())
	for _, port := range []int{0, -1, 65536, 70000} {
		s.handleReply(net.ParseIP("127.0.0.1"), discoveryReplyJSON(t, n, remoteserver.DiscoveryReply{ServerID: fmt.Sprintf("srv-%d", port), Port: port}))
	}
	if got := s.Snapshot(); len(got) != 0 {
		t.Fatalf("out-of-range ports produced entries: %+v", got)
	}
}

func TestEntryCapIgnoresNewIDsWhenFull(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	s := newHardeningSession(t, clk, nil)
	n := allowNonce(s, 1, clk.Now())
	for i := 0; i < discoveryMaxEntries+10; i++ {
		s.handleReply(net.ParseIP("127.0.0.1"), discoveryReplyJSON(t, n, remoteserver.DiscoveryReply{ServerID: fmt.Sprintf("srv-%04d", i), Port: 7420}))
	}
	if got := len(s.Snapshot()); got != discoveryMaxEntries {
		t.Fatalf("list holds %d entries, want the cap %d", got, discoveryMaxEntries)
	}
	// An existing identity still refreshes when the list is full.
	s.handleReply(net.ParseIP("127.0.0.1"), discoveryReplyJSON(t, n, remoteserver.DiscoveryReply{ServerID: "srv-0000", Port: 7420, Name: "renamed"}))
	found := false
	for _, e := range s.Snapshot() {
		if e.ServerID == "srv-0000" && e.Name == "renamed" {
			found = true
		}
	}
	if !found {
		t.Fatal("full list blocked an update for an existing server")
	}
}

func TestOwnServerIDReadOnce(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	calls := 0
	s := newHardeningSession(t, clk, func() string { calls++; return "own" })
	n := allowNonce(s, 1, clk.Now())
	for i := 0; i < 20; i++ {
		s.handleReply(net.ParseIP("127.0.0.1"), discoveryReplyJSON(t, n, remoteserver.DiscoveryReply{ServerID: fmt.Sprintf("srv-%d", i), Port: 7420}))
	}
	if calls != 1 {
		t.Fatalf("OwnServerID called %d times for 20 replies, want 1", calls)
	}
	s.handleReply(net.ParseIP("127.0.0.1"), discoveryReplyJSON(t, n, remoteserver.DiscoveryReply{ServerID: "own", Port: 7420}))
	if len(s.Snapshot()) != 20 {
		t.Fatal("own server listed after the cached lookup")
	}
}

func TestNameCleaningStripsControlAndBidi(t *testing.T) {
	if got := cleanDisplayName("Off\u202Ece\x07\u200B"); got != "Offce" {
		t.Fatalf("cleanDisplayName = %q, want Offce", got)
	}
	clk := &fakeClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	s := newHardeningSession(t, clk, nil)
	n := allowNonce(s, 1, clk.Now())
	s.handleReply(net.ParseIP("127.0.0.1"), discoveryReplyJSON(t, n, remoteserver.DiscoveryReply{ServerID: "srv-a", Port: 7420, Name: "Lap\u202Etop"}))
	if got := s.Snapshot(); len(got) != 1 || got[0].Name != "Laptop" {
		t.Fatalf("name not cleaned: %+v", got)
	}
}

func TestNotifyIsCoalesced(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	var mu sync.Mutex
	emits := 0
	s := NewDiscoverySession(DiscoveryOptions{
		Tailscale: noTailscale,
		Now:       clk.Now,
		Interval:  time.Hour,
		OnChange: func([]DiscoveredServer) {
			mu.Lock()
			emits++
			mu.Unlock()
		},
	})
	n := allowNonce(s, 1, clk.Now())
	for i := 0; i < 50; i++ {
		s.handleReply(net.ParseIP("127.0.0.1"), discoveryReplyJSON(t, n, remoteserver.DiscoveryReply{ServerID: fmt.Sprintf("srv-%d", i), Port: 7420}))
	}
	waitFor(t, "the debounced notify", func() bool { mu.Lock(); defer mu.Unlock(); return emits > 0 })
	time.Sleep(2 * discoveryNotifyDebounce)
	mu.Lock()
	defer mu.Unlock()
	if emits != 1 {
		t.Fatalf("50 replies in one burst produced %d notifications, want 1", emits)
	}
}

func TestTailscaleCandidates(t *testing.T) {
	cases := []struct {
		goos, pf string
		want     []string
	}{
		{"windows", `C:\Program Files`, []string{"tailscale", `C:\Program Files\Tailscale\tailscale.exe`}},
		{"windows", "", []string{"tailscale"}},
		{"darwin", "", []string{"tailscale", "/Applications/Tailscale.app/Contents/MacOS/Tailscale"}},
		{"linux", "", []string{"tailscale"}},
	}
	for _, c := range cases {
		got := tailscaleCandidates(c.goos, c.pf)
		if !reflect.DeepEqual(got, c.want) {
			t.Fatalf("tailscaleCandidates(%s, %q) = %v, want %v", c.goos, c.pf, got, c.want)
		}
	}
	if !strings.HasSuffix(tailscaleCandidates("windows", `C:\PF`)[1], "tailscale.exe") {
		t.Fatal("windows candidate is not tailscale.exe")
	}
}
