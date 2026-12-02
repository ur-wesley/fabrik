package remoteserver

import (
	"os"
	"testing"
)

// TestMain routes discovery to a loopback socket so no test binds the real UDP 7421.
func TestMain(m *testing.M) {
	InstallDiscoveryTestHook()
	os.Exit(m.Run())
}

// TestDiscoveryTestHookGuard fails if a future TestMain forgets the hook.
func TestDiscoveryTestHookGuard(t *testing.T) {
	if !DiscoveryTestHookInstalled() {
		t.Fatal("discovery test hook is not installed: tests would bind the real UDP 7421")
	}
}
