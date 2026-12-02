package main

import (
	"os"
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// TestMain routes discovery to a loopback socket so no test in this package binds the real UDP 7421.
func TestMain(m *testing.M) {
	remoteserver.InstallDiscoveryTestHook()
	os.Exit(m.Run())
}

// TestDiscoveryTestHookGuard fails if the hook is missing from this package's TestMain.
func TestDiscoveryTestHookGuard(t *testing.T) {
	if !remoteserver.DiscoveryTestHookInstalled() {
		t.Fatal("discovery test hook is not installed: tests would bind the real UDP 7421")
	}
}
