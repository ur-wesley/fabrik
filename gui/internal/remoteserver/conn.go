package remoteserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const (
	helloTimeout     = 10 * time.Second
	writeTimeout     = 10 * time.Second
	pingInterval     = 30 * time.Second
	pingTimeout      = 10 * time.Second
	revokeCheckEvery = 1 * time.Second
	// revokeMissesNeeded is how many consecutive clean "not found" checks
	// revoke a connection. One unreadable or missing read never revokes.
	revokeMissesNeeded = 2
	maxInFlightCalls   = 64
	revokeSelfMethod   = "$server.RevokeSelf"
	serverMethodPrefix = "$server."
)

// conn is one authenticated WebSocket session.
type conn struct {
	s     *Server
	ws    *websocket.Conn
	dev   Device
	token string
	ip    string
	// since is when the connection registered. Written under Server.mu.
	since time.Time

	ctx    context.Context
	cancel context.CancelFunc

	writeMu   sync.Mutex // serializes writes; coder/websocket allows one writer
	termOnce  sync.Once
	closeOnce sync.Once

	callsMu sync.Mutex
	calls   map[string]context.CancelFunc

	memo repoMemo
}

func newConn(s *Server, ws *websocket.Conn, dev Device, token, ip string) *conn {
	ctx, cancel := context.WithCancel(context.Background())
	return &conn{
		s:      s,
		ws:     ws,
		dev:    dev,
		token:  token,
		ip:     ip,
		ctx:    ctx,
		cancel: cancel,
		calls:  make(map[string]context.CancelFunc),
	}
}

// send marshals v as one text frame.
func (c *conn) send(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	return c.ws.Write(ctx, websocket.MessageText, b)
}

// closeWS runs the close handshake once.
func (c *conn) closeWS(code websocket.StatusCode, reason string) {
	c.closeOnce.Do(func() {
		_ = c.ws.Close(code, reason)
	})
}

// terminate cancels in-flight work and closes the socket. A non-empty reason is
// sent as a bye frame first. It is idempotent.
func (c *conn) terminate(reason string, code websocket.StatusCode) {
	c.terminateWithBye(Bye{Type: FrameBye, Reason: reason}, code)
}

// terminateWithBye sends bye first (when it carries a reason), then cancels
// in-flight work and closes the socket. It is idempotent.
func (c *conn) terminateWithBye(bye Bye, code websocket.StatusCode) {
	c.termOnce.Do(func() {
		if bye.Reason != "" {
			_ = c.send(bye)
		}
		c.cancel()
		c.closeWS(code, bye.Reason)
	})
}

// run serves the connection until it ends. The caller holds the handler slot.
func (c *conn) run() {
	if !c.s.register(c) {
		c.terminate(ByeShutdown, websocket.StatusGoingAway)
		return
	}

	var cancelSub func()
	defer func() {
		c.cancel()
		if cancelSub != nil {
			cancelSub()
		}
		c.closeWS(websocket.StatusNormalClosure, "")
		c.s.unregister(c)
	}()

	hctx, hcancel := context.WithTimeout(c.ctx, helloTimeout)
	data, err := c.readFrame(hctx)
	hcancel()
	if err != nil {
		return
	}
	var env envelope
	if err := json.Unmarshal(data, &env); err != nil || env.Type != FrameHello {
		c.closeWS(websocket.StatusPolicyViolation, "hello required")
		return
	}
	var hello Hello
	if err := json.Unmarshal(data, &hello); err != nil {
		c.closeWS(websocket.StatusPolicyViolation, "hello required")
		return
	}
	if hello.Protocol != ProtocolVersion || !CompatibleVersions(hello.AppVersion, c.s.deps.AppVersion) {
		c.terminateWithBye(Bye{Type: FrameBye, Reason: ByeVersionMismatch, AppVersion: c.s.deps.AppVersion}, websocket.StatusPolicyViolation)
		return
	}
	// Subscribe before the server hello is sent. An event emitted once the
	// client sees the hello must reach it, so the subscription has to exist
	// first. Replay (or resync) follows the hello, then live events.
	replay, live, resync, cancel := c.s.deps.Broadcaster.Subscribe(hello.SinceSeq)
	cancelSub = cancel
	if err := c.send(Hello{
		Type:       FrameHello,
		Protocol:   ProtocolVersion,
		AppVersion: c.s.deps.AppVersion,
		ServerID:   c.s.serverID,
		BootID:     c.s.bootID,
	}); err != nil {
		return
	}
	if resync {
		if err := c.send(Resync{Type: FrameResync, LastSeq: c.s.deps.Broadcaster.LastSeq()}); err != nil {
			return
		}
	}
	for _, ev := range replay {
		if !c.deliverable(ev) {
			continue
		}
		if err := c.send(EventFrame{Type: FrameEvent, Seq: ev.Seq, Name: ev.Name, Data: ev.Data}); err != nil {
			return
		}
	}
	go c.forward(live)

	go c.keepalive()
	go c.watchRevocation()

	for {
		data, err := c.readFrame(context.Background())
		if err != nil {
			return
		}
		var env envelope
		if err := json.Unmarshal(data, &env); err != nil {
			log.Printf("remoteserver: unreadable frame from device %s: %v", c.dev.ID, err)
			continue
		}

		switch env.Type {
		case FrameCall:
			var call Call
			if err := json.Unmarshal(data, &call); err != nil {
				continue
			}
			c.handleCall(call)
		case FrameCancel:
			var cancelFrame Cancel
			if err := json.Unmarshal(data, &cancelFrame); err != nil {
				continue
			}
			c.callsMu.Lock()
			if fn, ok := c.calls[cancelFrame.ID]; ok {
				fn()
			}
			c.callsMu.Unlock()
		case frameResume:
			// Resume is now part of hello. A later resume is a protocol error.
			c.terminate(ByeProtocolError, websocket.StatusPolicyViolation)
			return
		default:
			log.Printf("remoteserver: ignoring unknown frame type %q from device %s", env.Type, c.dev.ID)
		}
	}
}

func (c *conn) readFrame(ctx context.Context) ([]byte, error) {
	_, data, err := c.ws.Read(ctx)
	return data, err
}

// deliverable reports whether ev may be sent to this device. Permissions are read now, so a change applies to the
// next event. An event whose attribution fails is never sent. A global event is sent. An unattributable event
// is sent only to a full-access device. An attributable event needs a repo inside the shared folders and the
// device's projects.
func (c *conn) deliverable(ev Event) bool {
	dev, found, err := c.s.devices.Lookup(c.token)
	if err != nil || !found {
		return false
	}
	perms := dev.EffectivePermissions()
	// Terminal output needs the terminal capability, under the same server-wide ceiling authorize applies.
	if strings.HasPrefix(ev.Name, terminalEventPrefix) && !(c.s.cfg.Terminal && perms.Has(CapTerminal)) {
		return false
	}
	// Port-forward listings need the port-forward capability, under the same server-wide ceiling.
	if ev.Name == RemotePortsChangedEvent && !(c.s.cfg.PortForwardEnabled() && perms.Has(CapPortForward)) {
		return false
	}
	// Provider-auth output carries live OAuth URLs, device codes and pasted tokens for a machine-wide
	// login, so it needs the machine-setup capability.
	if strings.HasPrefix(ev.Name, providerAuthEventPrefix) && !perms.Has(CapMachineSetup) {
		return false
	}
	repo, global, err := c.s.scopeOf(ev)
	switch {
	case err != nil:
		return false
	case global:
		return true
	case repo == "":
		return isFullAccess(perms)
	default:
		return c.allowedRepo(perms, repo)
	}
}

// allowedRepo is repoAllowed with a per-connection memo. The memo is cleared when the device's effective
// permissions differ from the ones its answers were computed under, so a change applies at the next event.
func (c *conn) allowedRepo(perms Permissions, repo string) bool {
	now := c.s.now()
	m := &c.memo
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.allowed == nil || !samePermissions(m.perms, perms) {
		m.perms = perms
		m.allowed = make(map[string]memoEntry)
	}
	// An entry older than repoMemoTTL is recomputed, so a symlink retargeted outside a shared folder is seen.
	if e, seen := m.allowed[repo]; seen && now.Sub(e.at) < repoMemoTTL {
		return e.ok
	}
	ok := repoAllowed(c.s.guard, perms, repo)
	if _, seen := m.allowed[repo]; !seen && len(m.allowed) >= repoMemoCap {
		m.allowed = make(map[string]memoEntry)
	}
	m.allowed[repo] = memoEntry{ok: ok, at: now}
	return ok
}

// forward sends live events until the subscription ends. A closed channel
// during a live connection means the broadcaster dropped this slow subscriber,
// so the socket closes with try-again-later and the client resumes.
func (c *conn) forward(live <-chan Event) {
	for ev := range live {
		if !c.deliverable(ev) {
			continue
		}
		if err := c.send(EventFrame{Type: FrameEvent, Seq: ev.Seq, Name: ev.Name, Data: ev.Data}); err != nil {
			return
		}
	}
	if c.ctx.Err() == nil {
		c.terminate("", websocket.StatusTryAgainLater)
	}
}

// handleCall validates a call and starts it in its own goroutine.
func (c *conn) handleCall(call Call) {
	if call.Method == revokeSelfMethod {
		if err := c.s.RevokeDevice(c.dev.ID); err != nil && !errors.Is(err, ErrUnknownDevice) {
			c.reject(call.ID, err.Error())
		}
		return
	}
	if call.Method == PermissionsMethod {
		c.answerPermissions(call)
		return
	}
	if strings.HasPrefix(call.Method, serverMethodPrefix) {
		c.deny(call, fmt.Sprintf("%v: unknown method", ErrPermissionDenied))
		return
	}
	if !c.s.deps.Dispatcher.Has(call.Method) {
		c.deny(call, "unknown method")
		return
	}
	// Permissions are read on every call, so a change made in this process or by another one
	// (fabrik-server editing devices.json) applies to the next call without a reconnect.
	dev, found, err := c.s.devices.Lookup(c.token)
	switch {
	case err != nil:
		c.deny(call, fmt.Sprintf("%v: device unavailable", ErrPermissionDenied))
		return
	case !found:
		// The revocation watcher closes the connection; this call is refused meanwhile.
		c.deny(call, fmt.Sprintf("%v: device revoked", ErrPermissionDenied))
		return
	}
	perms := dev.EffectivePermissions()
	acc := c.s.deps.Access[call.Method]
	if err := authorize(perms, c.s.cfg, c.s.guard, acc, call.Args, c.s.deps.Resolver); err != nil {
		c.denyAudited(call, err.Error(), auditReason(err))
		return
	}
	if err := c.s.guard.CheckArgs(call.Method, call.Args, c.s.deps.PathArgs); err != nil {
		c.deny(call, err.Error())
		return
	}
	// A filtered result is bounded by its filter. A filtered method without one is never answered unfiltered.
	var filter ResultFilter
	var allow func(repo string) bool
	if acc.Scope == ScopeFiltered {
		filter = c.s.deps.ResultFilters[call.Method]
		if filter == nil {
			c.deny(call, fmt.Sprintf("%v: unfiltered result", ErrPermissionDenied))
			return
		}
		allow = func(repo string) bool { return repoAllowed(c.s.guard, perms, repo) }
	}

	// Carry the device's Git-write ceiling on the per-call context. Services that
	// start agent-led turns read it to cap host-side Git writes for this request
	// only; client arguments and shared state cannot widen it.
	ctx, cancel := context.WithCancel(WithRemoteGitWrite(c.ctx, perms.Has(CapGitWrite)))
	c.callsMu.Lock()
	if _, dup := c.calls[call.ID]; dup {
		c.callsMu.Unlock()
		cancel()
		c.reject(call.ID, "duplicate call id")
		return
	}
	if len(c.calls) >= maxInFlightCalls {
		c.callsMu.Unlock()
		cancel()
		c.reject(call.ID, "busy")
		return
	}
	c.calls[call.ID] = cancel
	c.callsMu.Unlock()

	go c.runCall(ctx, cancel, call, filter, allow)
}

// answerPermissions answers $server.Permissions with the device's effective permissions, read fresh from the
// device store like every call. The server-wide terminal ceiling is applied: with terminals off, the terminal
// capability is removed from the answer.
func (c *conn) answerPermissions(call Call) {
	dev, found, err := c.s.devices.Lookup(c.token)
	switch {
	case err != nil:
		c.deny(call, fmt.Sprintf("%v: device unavailable", ErrPermissionDenied))
		return
	case !found:
		c.deny(call, fmt.Sprintf("%v: device revoked", ErrPermissionDenied))
		return
	}
	perms := dev.EffectivePermissions()
	view := PermissionsView{
		Permissions: perms,
		Roots:       append([]string(nil), c.s.cfg.Roots...),
		Terminal:    c.s.cfg.Terminal && perms.Has(CapTerminal),
		PortForward: c.s.cfg.PortForwardEnabled() && perms.Has(CapPortForward),
		DeviceID:    dev.ID,
		DeviceName:  dev.Name,
	}
	stripped := false
	if !c.s.cfg.Terminal {
		view.Caps = slices.DeleteFunc(view.Caps, func(cp Capability) bool { return cp == CapTerminal })
		stripped = true
	}
	if !c.s.cfg.PortForwardEnabled() {
		view.Caps = slices.DeleteFunc(view.Caps, func(cp Capability) bool { return cp == CapPortForward })
		stripped = true
	}
	if stripped {
		// The preset is recomputed from the capabilities that remain, so a full device without a ceiling
		// capability is custom.
		capped, err := view.Permissions.Normalize()
		if err != nil {
			c.deny(call, fmt.Sprintf("%v: device unavailable", ErrPermissionDenied))
			return
		}
		view.Permissions = capped
	}
	raw, err := json.Marshal(view)
	if err != nil {
		c.reject(call.ID, err.Error())
		return
	}
	_ = c.send(Result{Type: FrameResult, ID: call.ID, OK: true, Value: raw})
}

// runCall dispatches a call and sends its result. A filter, when given, bounds the result first. A filter error
// rejects the call.
func (c *conn) runCall(ctx context.Context, cancel context.CancelFunc, call Call, filter ResultFilter, allow func(string) bool) {
	defer cancel()
	value, err := c.s.deps.Dispatcher.Call(ctx, call.Method, call.Args)
	if err == nil && filter != nil {
		value, err = applyResultFilter(filter, value, allow)
		if err != nil {
			err = fmt.Errorf("result of %s could not be filtered: %w", call.Method, err)
		}
	}

	c.callsMu.Lock()
	delete(c.calls, call.ID)
	c.callsMu.Unlock()

	if err != nil {
		c.reject(call.ID, err.Error())
		return
	}
	_ = c.send(Result{Type: FrameResult, ID: call.ID, OK: true, Value: value})
}

func (c *conn) reject(id, msg string) {
	_ = c.send(Result{Type: FrameResult, ID: id, OK: false, Error: msg})
}

// deny refuses a call, audits the refusal with the device, method and reason, and answers the client.
func (c *conn) deny(call Call, reason string) {
	c.denyAudited(call, reason, reason)
}

// denyAudited answers the client with msg and audits auditReason, which may name more than msg (for example a
// resolved host path that the client must not see).
func (c *conn) denyAudited(call Call, msg, auditReason string) {
	c.s.audit.Log("denied", map[string]any{
		"device_id": c.dev.ID,
		"method":    call.Method,
		"reason":    auditReason,
	})
	c.reject(call.ID, msg)
}

// keepalive pings every 30 s and drops the connection when a pong does not arrive in 10 s.
func (c *conn) keepalive() {
	t := time.NewTicker(pingInterval)
	defer t.Stop()
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-t.C:
		}
		pctx, cancel := context.WithTimeout(c.ctx, pingTimeout)
		err := c.ws.Ping(pctx)
		cancel()
		if err != nil {
			c.terminate("", websocket.StatusGoingAway)
			return
		}
	}
}

// watchRevocation checks devices.json once a second. It revokes only after
// revokeMissesNeeded consecutive clean "not found" results. A read error is
// logged once and breaks the streak, so an unreadable file never revokes.
func (c *conn) watchRevocation() {
	t := time.NewTicker(revokeCheckEvery)
	defer t.Stop()
	misses := 0
	warned := false
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-t.C:
		}
		_, found, err := c.s.devices.LookupFresh(c.token)
		if err != nil {
			misses = 0
			if !warned {
				log.Printf("remoteserver: cannot read devices.json, keeping device %s connected: %v", c.dev.ID, err)
				warned = true
			}
			continue
		}
		warned = false
		if found {
			misses = 0
			continue
		}
		misses++
		if misses >= revokeMissesNeeded {
			c.terminate(ByeRevoked, websocket.StatusPolicyViolation)
			return
		}
	}
}
