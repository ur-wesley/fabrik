package remoteclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// An Invoke made from inside an event callback must complete: callbacks run on
// the dispatcher, not on the goroutine that reads results.
func TestInvokeFromEventCallbackDoesNotDeadlock(t *testing.T) {
	r := newRig(t)
	env, token := pairEnv(t, r.srv, "dev-callback")

	var self atomic.Pointer[Conn]
	errs := make(chan error, 1)
	outs := make(chan string, 1)
	rec := newRecorder()
	onEvent := func(ev remoteserver.EventFrame) {
		if ev.Name != "trigger" {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		out, err := self.Load().Invoke(ctx, "Fake.Echo", []json.RawMessage{json.RawMessage(`"nested"`)})
		errs <- err
		outs <- string(out)
	}
	c := Dial(env, token, "2.1.0", onEvent, rec.onStatus, rec.onResync)
	self.Store(c)
	t.Cleanup(c.Close)
	waitStatus(t, rec, StatusConnected)

	r.bc.Emit("trigger", map[string]int{"n": 1})
	select {
	case err := <-errs:
		if err != nil {
			t.Fatalf("nested Invoke: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("nested Invoke from a callback never returned")
	}
	if out := <-outs; out != `"nested"` {
		t.Fatalf("nested Invoke result = %s", out)
	}
}

// planRetry doubles the wait up to reconnectMax, and starts again from
// reconnectMin only after a connection has stayed up for stableAfter.
func TestPlanRetryBacksOffAndResetsOnlyAfterStableUptime(t *testing.T) {
	fastBackoff(t, 10*time.Millisecond, 80*time.Millisecond)

	// A server that accepts and immediately drops: uptime is always zero.
	delay := reconnectMin
	var waits []time.Duration
	for i := 0; i < 5; i++ {
		var wait time.Duration
		wait, delay = planRetry(delay, 0, stableAfter)
		waits = append(waits, wait)
	}
	want := []time.Duration{10, 20, 40, 80, 80}
	for i := range want {
		want[i] *= time.Millisecond
		if waits[i] != want[i] {
			t.Fatalf("waits = %v, want %v", waits, want)
		}
	}

	// A connection that stayed up for the stable window restarts the schedule.
	if wait, _ := planRetry(80*time.Millisecond, stableAfter, stableAfter); wait != 10*time.Millisecond {
		t.Fatalf("wait after stable uptime = %v, want reconnectMin", wait)
	}
	// Just under the window does not reset.
	if wait, _ := planRetry(80*time.Millisecond, stableAfter-time.Millisecond, stableAfter); wait != 80*time.Millisecond {
		t.Fatalf("wait after short uptime = %v, want 80ms", wait)
	}
}

// bye shutdown means the server is restarting, so it is reconnecting even on
// the first connection attempt, when a plain failure would be offline.
func TestByeShutdownIsReconnectingEvenBeforeFirstConnect(t *testing.T) {
	bye := byeError(remoteserver.ByeShutdown)
	if got := retryStatusFor(bye, false); got != StatusReconnecting {
		t.Fatalf("bye shutdown before first connect = %q, want reconnecting", got)
	}
	if got := retryStatusFor(fmt.Errorf("dial refused"), false); got != StatusOffline {
		t.Fatalf("plain failure before first connect = %q, want offline", got)
	}
	if got := retryStatusFor(fmt.Errorf("dial refused"), true); got != StatusReconnecting {
		t.Fatalf("plain failure after connect = %q, want reconnecting", got)
	}
}

// A cancelled Invoke must return promptly even while another write holds the
// write lock; the wait for the lock honours the caller's context.
func TestInvokeCancelledWhileWriteLockHeldReturnsPromptly(t *testing.T) {
	r := newRig(t)
	env, token := pairEnv(t, r.srv, "dev-writelock")
	rec := newRecorder()
	c := newClient(t, env, token, "2.1.0", rec)
	waitStatus(t, rec, StatusConnected)

	c.writeSem <- struct{}{} // another writer holds the lock
	defer func() { <-c.writeSem }()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.Invoke(ctx, "Fake.Echo", []json.RawMessage{json.RawMessage(`"x"`)})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Invoke err = %v, want deadline exceeded", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("cancelled Invoke took %v while the write lock was held", elapsed)
	}
}

// A restarted server whose ring no longer covers our position sends a resync
// frame. The BootID change already reported that resync, so the frame must not
// report it a second time.
func TestBootIDChangeCallsResyncOnce(t *testing.T) {
	fastBackoff(t, 20*time.Millisecond, 100*time.Millisecond)
	dir, root := t.TempDir(), t.TempDir()
	ln := listenLoopback(t)
	addr := ln.Addr().String()
	bc1 := remoteserver.NewBroadcaster(3, 10*time.Minute)
	srv := serveOn(t, dir, root, ln, bc1, "2.1.0")
	env, token := pairEnv(t, srv, "dev-boot-once")
	rec := newRecorder()
	c := newClient(t, env, token, "2.1.0", rec)
	waitStatus(t, rec, StatusConnected)

	bc1.Emit("job.updated", 1)
	bc1.Emit("job.updated", 2)
	waitEvent(t, rec)
	waitEvent(t, rec)

	_ = srv.Close()
	waitStatus(t, rec, StatusReconnecting)

	// The new server has already emitted past our position, so its ring can
	// no longer replay what we missed and it must send resync.
	bc2 := remoteserver.NewBroadcaster(3, 10*time.Minute)
	for i := 1; i <= 10; i++ {
		bc2.Emit("job.updated", i)
	}
	rebindAndServe(t, dir, root, addr, bc2, "2.1.0")
	waitStatus(t, rec, StatusConnected)
	waitResync(t, rec)

	select {
	case <-rec.resyncs:
		t.Fatal("onResync called twice for one server restart")
	case <-time.After(300 * time.Millisecond):
	}
	if c.LastSeq() != 10 {
		t.Fatalf("LastSeq after restart = %d, want 10", c.LastSeq())
	}
}
