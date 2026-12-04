package main

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

const (
	remoteEventBacklog = 5000
	remoteEventMaxAge  = 10 * time.Minute
)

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
) (*remoteserver.Server, func(), error) {
	if err := validateSharedRoots(cfg.Roots); err != nil {
		return nil, nil, err
	}
	bc := remoteserver.NewBroadcaster(remoteEventBacklog, remoteEventMaxAge)
	removeFan := fan.Add(remoteEventSink(bc, cfg.Terminal))

	resolver := newAccessResolver(core)
	srv, err := remoteserver.New(dir, cfg, remoteserver.Deps{
		Dispatcher:    remoteserver.NewDispatcher(buildRemoteServiceMap(core, appVersion, cfg), remoteDeniedMethods),
		Broadcaster:   bc,
		PathArgs:      remotePathArgs,
		AppVersion:    appVersion,
		Access:        remoteAccess,
		Resolver:      resolver,
		ResultFilters: remoteResultFilters,
		EventScoper:   remoteEventScope(resolver),
		Approver:      approver,
	})
	if err != nil {
		removeFan()
		return nil, nil, err
	}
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
// added here rather than in remoteServiceMap because only the remote server serves it.
func buildRemoteServiceMap(core *coreServices, appVersion string, cfg remoteserver.Config) map[string]any {
	svcs := core.remoteServiceMap(cfg.Terminal)
	svcs["ServerInfoService"] = newServerInfoService(cfg.Roots, cfg.Terminal, appVersion)
	return svcs
}

// remoteEventSink is the sink the remote broadcaster receives. Host-local events
// (launcher, desktop, gui, quickreach) are always dropped, and when Terminal is off,
// terminal events are dropped too so terminal output never reaches paired devices.
func remoteEventSink(bc *remoteserver.Broadcaster, terminal bool) events.Emitter {
	return remoteSinkFilter{next: bc, terminal: terminal}
}

type remoteSinkFilter struct {
	next     events.Emitter
	terminal bool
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
	f.next.Emit(name, data)
}
