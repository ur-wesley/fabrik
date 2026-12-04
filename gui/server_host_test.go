package main

import (
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// isolateEngineState points all engine state at a temp dir and releases the
// canvas DB before the temp dir is removed.
func isolateEngineState(t *testing.T) {
	t.Helper()
	t.Setenv("FABRIK_DATA_DIR", t.TempDir())
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	t.Cleanup(canvasapi.ResetForTest)
}

func freeLoopbackAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().(*net.TCPAddr)
	_ = ln.Close()
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(addr.Port))
}

func TestServerHostStartsRemoteServer(t *testing.T) {
	isolateEngineState(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	fan := events.NewMulti()
	hub := events.NewHub(fan)
	core := newCoreServices(ctx, hub, "test")
	defer core.shutdown()

	dir := filepath.Join(t.TempDir(), "server")
	cfg := remoteserver.Config{
		Addr:  freeLoopbackAddr(t),
		Roots: []string{t.TempDir()},
	}
	srv, cleanup, err := startRemoteServer(ctx, core, fan, "test", dir, nil, cfg)
	if err != nil {
		t.Fatalf("startRemoteServer: %v", err)
	}
	if srv.URL() == "wss://" || srv.URL() == "" {
		t.Fatalf("URL = %q, want a bound address", srv.URL())
	}
	if len(srv.Fingerprint()) != 64 {
		t.Fatalf("fingerprint = %q, want 64 hex chars", srv.Fingerprint())
	}

	// Emitting through the fan-out must reach the broadcaster without panicking.
	fan.Emit("test-event", map[string]any{"ok": true})

	cleanup()
	cleanup() // idempotent
}

func TestServerHostRejectsUnspecifiedAddr(t *testing.T) {
	isolateEngineState(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	fan := events.NewMulti()
	core := newCoreServices(ctx, events.NewHub(fan), "test")
	defer core.shutdown()

	cfg := remoteserver.Config{Addr: "0.0.0.0:7420"}
	if _, _, err := startRemoteServer(ctx, core, fan, "test", t.TempDir(), nil, cfg); err == nil {
		t.Fatal("expected unspecified address to be refused")
	}
}

func TestServerHostDispatchesServerInfo(t *testing.T) {
	isolateEngineState(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	fan := events.NewMulti()
	hub := events.NewHub(fan)
	core := newCoreServices(ctx, hub, "test")
	defer core.shutdown()

	root := t.TempDir()
	cfg := remoteserver.Config{Addr: freeLoopbackAddr(t), Roots: []string{root}, Terminal: false}
	_, cleanup, err := startRemoteServer(ctx, core, fan, "test", filepath.Join(t.TempDir(), "server"), nil, cfg)
	if err != nil {
		t.Fatalf("startRemoteServer: %v", err)
	}
	defer cleanup()

	svcs := buildRemoteServiceMap(core, "test", cfg, nil)
	if _, ok := svcs["TerminalService"]; ok {
		t.Fatal("TerminalService must be omitted when cfg.Terminal is false")
	}
	d := remoteserver.NewDispatcher(svcs, remoteDeniedMethods)
	raw, err := d.Call(ctx, "ServerInfoService.Info", nil)
	if err != nil {
		t.Fatalf("Call ServerInfoService.Info: %v", err)
	}
	var info ServerInfo
	if err := json.Unmarshal(raw, &info); err != nil {
		t.Fatalf("decode ServerInfo %s: %v", raw, err)
	}
	if info.AppVersion != "test" || len(info.Roots) != 1 || info.Roots[0] != root {
		t.Fatalf("ServerInfo = %+v, want app_version test and roots [%s]", info, root)
	}
}
