//go:build !headless

package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/remoteclient"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// startDiscoveryResponder answers every probe on loopback with one reply for serverID. It never binds 7421.
func startDiscoveryResponder(t *testing.T, serverID string) netip.AddrPort {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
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
			raw, _ := json.Marshal(remoteserver.DiscoveryReply{
				V: 1, ServerID: serverID, Name: "Office", Host: "", Port: 7420,
				Fingerprint: "sha256:aa", AppVersion: "3.0.0", Nonce: hex.EncodeToString(buf[5:21]), Approval: true,
			})
			_, _ = conn.WriteTo(raw, addr)
		}
	}()
	return netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), conn.LocalAddr().(*net.UDPAddr).AddrPort().Port())
}

// newDiscoveryRig is a rig whose discovery probes only target responder, over a loopback socket.
func newDiscoveryRig(t *testing.T, responder netip.AddrPort, ownID string) *envRig {
	t.Helper()
	rig := newEnvRig(t)
	rig.probe = remoteclient.DiscoveryOptions{
		Listen:    func() (net.PacketConn, error) { return net.ListenPacket("udp4", "127.0.0.1:0") },
		Targets:   func([]netip.Addr) []netip.AddrPort { return []netip.AddrPort{responder} },
		Tailscale: func(context.Context) ([]netip.Addr, error) { return nil, remoteclient.ErrNoTailscale },
		Interval:  time.Hour,
	}
	rig.ownID = ownID
	rig.svc = rig.build(rig.tokens)
	return rig
}

func TestDiscoveryStartIsIdempotentAndStops(t *testing.T) {
	rig := newDiscoveryRig(t, netip.MustParseAddrPort("127.0.0.1:9"), "")
	svc := rig.svc
	if err := svc.StartDiscovery(); err != nil {
		t.Fatalf("StartDiscovery: %v", err)
	}
	if err := svc.StartDiscovery(); err != nil {
		t.Fatalf("second StartDiscovery: %v", err)
	}
	if got := svc.Discovered(); got == nil || len(got) != 0 {
		t.Fatalf("Discovered with no replies = %v, want empty non-nil", got)
	}
	svc.StopDiscovery()
	if got := svc.Discovered(); len(got) != 0 {
		t.Fatalf("Discovered after stop = %v, want empty", got)
	}
	if err := svc.StartDiscovery(); err != nil {
		t.Fatalf("StartDiscovery after stop: %v", err)
	}
	svc.StopDiscovery()
}

func TestDiscoveredReportsPairedAndEmitsEvent(t *testing.T) {
	responder := startDiscoveryResponder(t, "srv-a")
	rig := newDiscoveryRig(t, responder, "")
	if err := rig.store.Put(remoteclient.Environment{ID: "office", Name: "Office", URL: "wss://127.0.0.1:7420", ServerID: "srv-a"}); err != nil {
		t.Fatal(err)
	}
	if err := rig.svc.StartDiscovery(); err != nil {
		t.Fatal(err)
	}
	defer rig.svc.StopDiscovery()

	deadline := time.Now().Add(3 * time.Second)
	for len(rig.svc.Discovered()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	got := rig.svc.Discovered()
	if len(got) != 1 {
		t.Fatalf("Discovered = %+v, want one server", got)
	}
	if got[0].ServerID != "srv-a" || got[0].Address != "127.0.0.1:7420" || !got[0].Paired || !got[0].Approval {
		t.Fatalf("unexpected entry: %+v", got[0])
	}
	// The event is debounced, so it can lag the list by up to the debounce window.
	for rig.ui.count("env:discovered") == 0 && time.Now().Before(deadline.Add(3*time.Second)) {
		time.Sleep(10 * time.Millisecond)
	}
	if rig.ui.count("env:discovered") == 0 {
		t.Fatalf("no env:discovered event emitted; events = %v", rig.ui.names())
	}
}

func TestDiscoveredExcludesOwnServer(t *testing.T) {
	responder := startDiscoveryResponder(t, "srv-own")
	rig := newDiscoveryRig(t, responder, "srv-own")
	if err := rig.svc.StartDiscovery(); err != nil {
		t.Fatal(err)
	}
	defer rig.svc.StopDiscovery()
	time.Sleep(300 * time.Millisecond)
	if got := rig.svc.Discovered(); len(got) != 0 {
		t.Fatalf("own server listed: %+v", got)
	}
}

func TestDiscoveryStopsOnShutdown(t *testing.T) {
	rig := newDiscoveryRig(t, netip.MustParseAddrPort("127.0.0.1:9"), "")
	if err := rig.svc.StartDiscovery(); err != nil {
		t.Fatal(err)
	}
	rig.svc.shutdown()
	if got := rig.svc.Discovered(); len(got) != 0 {
		t.Fatalf("Discovered after shutdown = %v, want empty", got)
	}
	if err := rig.svc.StartDiscovery(); err == nil {
		t.Fatal("StartDiscovery after shutdown succeeded, want an error")
	}
}
