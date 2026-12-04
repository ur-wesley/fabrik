package main

import (
	"context"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

const (
	remoteEventBacklog = 5000
	remoteEventMaxAge  = 10 * time.Minute
)

// remoteServerOption adjusts a remote server's Deps before it is built. GUI hosts pass none, so their pair
// requests are answered by an Approver; a headless server passes one that logs codes to its console.
type remoteServerOption func(*remoteserver.Deps)

// startRemoteServer serves the remote API for core over TLS, state in dir.
// The server's broadcaster is added to fan so every engine event reaches
// remote clients. The returned cleanup removes the broadcaster and closes the
// server; it is safe to call more than once. The server closes itself when ctx
// is done.
func startRemoteServer(
	ctx context.Context,
	core *coreServices,
	fan *events.Multi,
	appVersion, dir string,
	approver remoteserver.Approver,
	cfg remoteserver.Config,
	opts ...remoteServerOption,
) (*remoteserver.Server, func(), error) {
	if err := validateSharedRoots(cfg.Roots); err != nil {
		return nil, nil, err
	}
	bc := remoteserver.NewBroadcaster(remoteEventBacklog, remoteEventMaxAge)
	removeFan := fan.Add(remoteEventSink(bc, cfg.Terminal, cfg.PortForwardEnabled()))

	resolver := newAccessResolver(core)
	// srvPtr bridges the dispatcher built before the server exists to the listener the server opens.
	// The getter returns 0 until Start binds the TCP port, so ServerInfoService never excludes a stale port.
	var srvPtr atomic.Pointer[remoteserver.Server]
	listenPort := func() int {
		s := srvPtr.Load()
		if s == nil {
			return 0
		}
		_, portStr, err := net.SplitHostPort(s.Addr())
		if err != nil {
			return 0
		}
		port, err := strconv.Atoi(portStr)
		if err != nil {
			return 0
		}
		return port
	}
	deps := remoteserver.Deps{
		Dispatcher:    remoteserver.NewDispatcher(buildRemoteServiceMap(core, appVersion, cfg, listenPort), remoteDeniedMethods),
		Broadcaster:   bc,
		PathArgs:      remotePathArgs,
		AppVersion:    appVersion,
		Access:        remoteAccess,
		Resolver:      resolver,
		ResultFilters: remoteResultFilters,
		EventScoper:   remoteEventScope(resolver),
		Approver:      approver,
	}
	for _, opt := range opts {
		opt(&deps)
	}
	srv, err := remoteserver.New(dir, cfg, deps)
	if err != nil {
		removeFan()
		return nil, nil, err
	}
	srvPtr.Store(srv)
	if err := srv.Start(ctx); err != nil {
		removeFan()
		_ = srv.Close()
		return nil, nil, err
	}

	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			removeFan()
			_ = srv.Close()
		})
	}
	return srv, cleanup, nil
}

// buildRemoteServiceMap returns the services a remote server dispatches. ServerInfoService is
// added here rather than in remoteServiceMap because only the remote server serves it. listenPort
// reports the server's bound port once Start runs; nil is safe for tests.
func buildRemoteServiceMap(
	core *coreServices,
	appVersion string,
	cfg remoteserver.Config,
	listenPort func() int,
) map[string]any {
	svcs := core.remoteServiceMap(cfg.Terminal)
	svcs["ServerInfoService"] = newServerInfoService(
		cfg.Roots, cfg.Terminal, cfg.PortForwardEnabled(), appVersion, listenPort,
	)
	return svcs
}

// remoteEventSink is the sink the remote broadcaster receives. Host-local events
// (launcher, desktop, gui, quickreach) are always dropped, and when Terminal is off,
// terminal events are dropped too so terminal output never reaches paired devices.
// When port forwarding is off, remote-ports-changed is dropped as well.
func remoteEventSink(bc *remoteserver.Broadcaster, terminal, portForward bool) events.Emitter {
	return remoteSinkFilter{next: bc, terminal: terminal, portForward: portForward}
}

type remoteSinkFilter struct {
	next        events.Emitter
	terminal    bool
	portForward bool
}

func (f remoteSinkFilter) Emit(name string, data any) {
	for _, p := range []string{"launcher:", "desktop:", "gui:", "quickreach:"} {
		if strings.HasPrefix(name, p) {
			return
		}
	}
	if !f.terminal && strings.HasPrefix(name, "terminal-") {
		return
	}
	if !f.portForward && name == remoteserver.RemotePortsChangedEvent {
		return
	}
	f.next.Emit(name, data)
}
