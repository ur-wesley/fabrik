package remoteserver

import (
	"testing"

	"github.com/coder/websocket"
)

// TestProviderAuthEventsNeedMachineSetup: provider-auth output and state carry a live OAuth URL, a device code and
// a pasted token for a machine-wide login, so a view-only device must not receive them. A device that has the
// machine-setup capability does.
func TestProviderAuthEventsNeedMachineSetup(t *testing.T) {
	ts, repos := startFilterServer(t, nil)
	view := ts.connect(ts.pairScoped("Viewer", "dev-auth-view", scopedWithCaps(t, nil, repos[0])))
	setup := ts.connect(ts.pairScoped("Setup", "dev-auth-setup", scopedWithCaps(t, []Capability{CapMachineSetup}, repos[0])))
	for _, c := range []*websocket.Conn{view, setup} {
		send(t, c, callFrame(t, "sync", "List.Listing"))
		awaitResult(t, c, "sync")
	}

	ts.bc.Emit("provider-auth-output", map[string]string{"session_id": "provider-auth-1", "data": "https://login.example/oauth?code=secret"})
	ts.bc.Emit("provider-auth-state", map[string]string{"session_id": "provider-auth-1", "status": "running"})
	ts.bc.Emit("global.marker", map[string]int{"n": 1})

	var ev EventFrame
	expectType(t, view, "event", &ev)
	if ev.Name != "global.marker" {
		t.Fatalf("view device got %q, want the provider-auth events withheld", ev.Name)
	}
	for _, want := range []string{"provider-auth-output", "provider-auth-state"} {
		expectType(t, setup, "event", &ev)
		if ev.Name != want {
			t.Fatalf("machine-setup device got %q, want %q", ev.Name, want)
		}
	}
}
