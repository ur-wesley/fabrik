//go:build !headless

package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// The remote event stream must not carry terminal output while the Terminal setting is off.
func TestRemoteEventSinkDropsTerminalEventsWhenOff(t *testing.T) {
	bc := remoteserver.NewBroadcaster(100, time.Minute)
	sink := remoteEventSink(bc, false, true)
	sink.Emit("terminal-output", map[string]any{"data": "secret"})
	sink.Emit("terminal-state", map[string]any{"open": true})
	sink.Emit("issue-updated", map[string]any{"id": 1})
	if got := bc.LastSeq(); got != 1 {
		t.Fatalf("broadcaster saw %d events, want 1 (only issue-updated)", got)
	}
}

func TestRemoteEventSinkPassesTerminalEventsWhenOn(t *testing.T) {
	bc := remoteserver.NewBroadcaster(100, time.Minute)
	sink := remoteEventSink(bc, true, true)
	sink.Emit("terminal-output", map[string]any{"data": "x"})
	sink.Emit("terminal-state", map[string]any{"open": true})
	if got := bc.LastSeq(); got != 2 {
		t.Fatalf("broadcaster saw %d events, want 2", got)
	}
}

// The remote event stream must not carry the listening-port list while port forwarding is off.
func TestRemoteEventSinkDropsPortEventsWhenOff(t *testing.T) {
	bc := remoteserver.NewBroadcaster(100, time.Minute)
	sink := remoteEventSink(bc, true, false)
	sink.Emit(remoteserver.RemotePortsChangedEvent, map[string]any{"ports": []any{}})
	sink.Emit("issue-updated", map[string]any{"id": 1})
	if got := bc.LastSeq(); got != 1 {
		t.Fatalf("broadcaster saw %d events, want 1 (only issue-updated)", got)
	}
}

// startRemoteServer must refuse a shared folder that contains the Fabrik data dir.
func TestServerHostRefusesRootContainingDataDir(t *testing.T) {
	isolateEngineState(t)
	data, err := canvasapi.GlobalDir()
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fan := events.NewMulti()
	core := newCoreServices(ctx, events.NewHub(fan), "test")
	defer core.shutdown()

	cfg := remoteserver.Config{Addr: freeLoopbackAddr(t), Roots: []string{filepath.Dir(data)}}
	if _, _, err := startRemoteServer(ctx, core, fan, "test", filepath.Join(data, "server"), nil, cfg); err == nil {
		t.Fatal("startRemoteServer with a root containing the data dir = nil error, want refusal")
	}
}
