package remoteclient

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// TestResyncCallbackRunsWithLiveSocket: a boot-ID change queues onResync, and a resync handler reloads state, which
// means it calls Invoke. The socket and the connected status must be published before that callback is queued:
// with the old order the handler ran while the previous session was already torn down, so it saw a disconnected
// client and every call failed with ErrNotConnected even though the new connection was live.
//
// Both callbacks run on one dispatcher goroutine, so their order is the client's publication order and the
// assertion below is deterministic rather than a race.
func TestResyncCallbackRunsWithLiveSocket(t *testing.T) {
	fastBackoff(t, 20*time.Millisecond, 100*time.Millisecond)
	dir, root := t.TempDir(), t.TempDir()
	ln := listenLoopback(t)
	addr := ln.Addr().String()
	bc1 := remoteserver.NewBroadcaster(5000, 10*time.Minute)
	srv := serveOn(t, dir, root, ln, bc1, "2.1.0")
	env, token := pairEnv(t, srv, "dev-resync-invoke")

	statuses := make(chan Status, 100)
	resyncConnected := make(chan bool, 10)
	resyncErrs := make(chan error, 10)
	// connected mirrors the last reported status, so a resync sees "false" while the client is reconnecting.
	var connected atomic.Bool
	var self atomic.Pointer[Conn]

	onStatus := func(s Status, _ string) {
		connected.Store(s == StatusConnected)
		statuses <- s
	}
	onResync := func() {
		resyncConnected <- connected.Load()
		c := self.Load()
		if c == nil {
			resyncErrs <- errors.New("resync ran before the client handle was stored")
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := c.Invoke(ctx, "Fake.Echo", []json.RawMessage{json.RawMessage(`"echo"`)})
		resyncErrs <- err
	}

	c := Dial(env, token, "2.1.0", func(remoteserver.EventFrame) {}, onStatus, onResync)
	t.Cleanup(c.Close)
	self.Store(c)

	awaitStatus(t, statuses, StatusConnected)

	// A restart changes the server's boot ID, so the client reports the resync itself.
	_ = srv.Close()
	awaitStatus(t, statuses, StatusReconnecting)
	rebindAndServe(t, dir, root, addr, remoteserver.NewBroadcaster(5000, 10*time.Minute), "2.1.0")

	select {
	case sawConnected := <-resyncConnected:
		if !sawConnected {
			t.Fatal("onResync ran before StatusConnected was reported: the resync handler sees a disconnected client")
		}
	case <-time.After(15 * time.Second):
		t.Fatal("timed out waiting for the resync callback")
	}
	select {
	case err := <-resyncErrs:
		if err != nil {
			t.Fatalf("Invoke inside onResync failed: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("timed out waiting for the resync Invoke")
	}
	awaitStatus(t, statuses, StatusConnected)
}

// awaitStatus waits for one status, ignoring the other statuses that a reconnect passes through.
func awaitStatus(t *testing.T, statuses <-chan Status, want Status) {
	t.Helper()
	deadline := time.After(15 * time.Second)
	for {
		select {
		case got := <-statuses:
			if got == want {
				return
			}
		case <-deadline:
			t.Fatalf("timed out waiting for status %q", want)
		}
	}
}
