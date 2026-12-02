package remoteserver

import (
	"errors"
	"net"
)

// discoveryHookInstalled is true while InstallDiscoveryTestHook's loopback listener is in place.
var discoveryHookInstalled bool

// InstallDiscoveryTestHook makes every server in this test binary open an ephemeral loopback UDP socket instead
// of the real discovery port, so tests never bind UDP 7421. Call it from TestMain. It returns a function that
// restores the previous listener. Production code never calls it.
func InstallDiscoveryTestHook() (restore func()) {
	prev := discoveryListen
	prevInstalled := discoveryHookInstalled
	discoveryListen = func(network string) (net.PacketConn, error) {
		if network != "udp4" {
			return nil, errors.New("discovery test hook: only udp4 is available in tests")
		}
		return net.ListenPacket("udp4", "127.0.0.1:0")
	}
	discoveryHookInstalled = true
	return func() {
		discoveryListen = prev
		discoveryHookInstalled = prevInstalled
	}
}

// DiscoveryTestHookInstalled reports whether InstallDiscoveryTestHook is in effect.
func DiscoveryTestHookInstalled() bool {
	return discoveryHookInstalled
}
