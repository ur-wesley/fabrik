//go:build !headless

package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

const (
	shareEventName      = "share:state"
	shareSuggestTimeout = 2 * time.Second
	shareSuggestTTL     = 30 * time.Second
	errShareNoFolders   = "add at least one shared folder first"
	errShareOff         = "sharing is off"
	errShareEngineBusy  = "another Fabrik engine is running on this machine"
	errShareNoAddr      = "no Tailscale or LAN address found"
)

// defaultShareRetryDelays back off after a failed automatic start or restart:
// 15s, then 30s, then 60s, and stay at 60s.
var defaultShareRetryDelays = []time.Duration{15 * time.Second, 30 * time.Second, 60 * time.Second}

// shareHandle is the part of *remoteserver.Server that the share service uses.
// Tests substitute a fake through shareDeps.start.
type shareHandle interface {
	// Addr is the address the server listens on, with the port it actually got.
	Addr() string
	URL() string
	Fingerprint() string
	CreatePairCode() (string, time.Time, error)
	PairLink(code string) string
	Devices() []remoteserver.PublicDevice
	RevokeDevice(id string) error
	SetDevicePermissions(id string, p remoteserver.Permissions) (remoteserver.PublicDevice, error)
	DecidePairRequest(id string, allow bool, perms remoteserver.Permissions) error
	// DiscoveryActive reports whether the discovery responder is answering probes.
	DiscoveryActive() bool
	// SetDiscovery turns the discovery responder on or off without restarting the TCP server.
	SetDiscovery(on bool)
	// ConnectedDevices lists the devices with a live connection. OnConnectionsChanged sets the hook the
	// server runs after a connection registers or unregisters.
	ConnectedDevices() []remoteserver.ConnectedDevice
	OnConnectionsChanged(fn func())
}

// Host-local events for pair requests. They use the share: prefix, so they never reach remote devices.
const (
	sharePairRequestEvent = "share:pair-request"
	sharePairClosedEvent  = "share:pair-request-closed"
)

// pairRequestEvent is the share:pair-request payload: a device asks to pair and waits for a decision.
type pairRequestEvent struct {
	ID             string    `json:"id"`
	DeviceName     string    `json:"device_name"`
	DeviceID       string    `json:"device_id"`
	IP             string    `json:"ip"`
	Code           string    `json:"code"`
	ExpiresAt      time.Time `json:"expires_at"`
	ReplacesDevice string    `json:"replaces_device"`
}

// pairRequestClosedEvent is the share:pair-request-closed payload: the request with ID has ended.
type pairRequestClosedEvent struct {
	ID string `json:"id"`
}

// shareApprover implements remoteserver.Approver for the GUI host. It tells the UI about each pair request
// and brings the main window forward, even when the window is hidden in the tray.
type shareApprover struct {
	ui    events.Emitter
	focus func()
}

// PairRequested emits share:pair-request and focuses the main window.
func (a *shareApprover) PairRequested(req remoteserver.PairApprovalRequest) {
	a.ui.Emit(sharePairRequestEvent, pairRequestEvent{
		ID:             req.ID,
		DeviceName:     req.DeviceName,
		DeviceID:       req.DeviceID,
		IP:             req.IP,
		Code:           req.Code,
		ExpiresAt:      req.ExpiresAt,
		ReplacesDevice: req.ReplacesDevice,
	})
	if a.focus != nil {
		a.focus()
	}
}

// PairRequestClosed emits share:pair-request-closed for the request with id.
func (a *shareApprover) PairRequestClosed(id string) {
	a.ui.Emit(sharePairClosedEvent, pairRequestClosedEvent{ID: id})
}

// ShareState is the frontend view of "Share this machine".
type ShareState struct {
	Enabled        bool     `json:"enabled"`
	Running        bool     `json:"running"`
	Addr           string   `json:"addr"`
	URL            string   `json:"url"`
	Fingerprint    string   `json:"fingerprint"`
	Error          string   `json:"error"`
	Roots          []string `json:"roots"`
	Terminal       bool     `json:"terminal"`
	PortForward    bool     `json:"port_forward"`
	SuggestedAddrs []string `json:"suggested_addrs"`
	// Discovery is the saved choice "Let other machines find this one". DiscoveryActive is false when the
	// responder is off or its UDP port is in use.
	Discovery       bool `json:"discovery"`
	DiscoveryActive bool `json:"discovery_active"`
	// Connected lists the devices with a live connection. It is empty unless the server is running.
	Connected []remoteserver.ConnectedDevice `json:"connected"`
}

// PairCodeView is a freshly issued pair code and the link that carries it.
type PairCodeView struct {
	Link      string    `json:"link"`
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expires_at"`
}

// shareDeps are the inputs of a ShareService. A nil start uses startRemoteServer.
type shareDeps struct {
	ctx            context.Context
	core           *coreServices
	fan            *events.Multi
	appVersion     string
	dir            string
	ui             events.Emitter
	engineConflict func() *remoteserver.LockInfo
	start          func(cfg remoteserver.Config) (shareHandle, func(), error)
	suggest        func(ctx context.Context) []string
	retryDelays    []time.Duration
	// listProjects lists the canvas projects. Nil means canvasapi.ListProjects.
	listProjects func() ([]canvasapi.Project, error)
}

// ShareService runs this GUI as a remote host ("Share this machine"). The
// server it starts shares the same services and event hub as the GUI window.
//
// Lock order: mu guards the state fields and is held while start and stop run (in SetSharing,
// SetShareRoots, SetShareTerminal, shutdown and resumeOnce), so those changes are serialized. suggest,
// ui.Emit and the listeners never run with mu held. pubMu serializes connection-change publishes and is
// taken before mu, never while mu is held.
// live is an atomic mirror of "server running" so the window close hook never waits on mu.
type ShareService struct {
	ctx            context.Context
	dir            string
	ui             events.Emitter
	engineConflict func() *remoteserver.LockInfo
	start          func(cfg remoteserver.Config) (shareHandle, func(), error)
	suggest        func(ctx context.Context) []string
	retryDelays    []time.Duration
	listProjects   func() ([]canvasapi.Project, error)

	// live is true while handle is non-nil. Readable without mu.
	live atomic.Bool

	mu sync.Mutex
	// pubMu serializes every share:state emit: emitState reads the state under mu while holding pubMu,
	// so the last state emitted is always the newest.
	pubMu     sync.Mutex
	handle    shareHandle
	cleanup   func()
	addr      string // address the running server listens on, with its real port
	lastErr   string
	sug       []string // cached suggestions, refreshed by ensureSuggestions
	sugAt     time.Time
	listeners []func(ShareState)
	retryStop func() // non-nil while a retry loop is scheduled
	// closed is set by shutdown; nothing is emitted after it. Guarded by mu.
	closed bool
	// kick asks the publisher goroutine to emit after a connection change. It is buffered and sends never
	// block, so the server's hook can run with any lock held. worker is true once the publisher is started.
	kick       chan struct{}
	worker     bool
	workerQuit chan struct{}
	workerDone chan struct{}
	// focusWin brings the main window forward when a pair request arrives. Nil until the window exists.
	focusWin func()
}

// newShareService builds a ShareService. It has no side effects until a method is called.
func newShareService(deps shareDeps) *ShareService {
	s := &ShareService{
		ctx:            deps.ctx,
		dir:            deps.dir,
		ui:             deps.ui,
		engineConflict: deps.engineConflict,
		start:          deps.start,
		suggest:        deps.suggest,
		retryDelays:    deps.retryDelays,
		listProjects:   deps.listProjects,
	}
	if s.ctx == nil {
		s.ctx = context.Background()
	}
	s.kick = make(chan struct{}, 1)
	s.workerQuit = make(chan struct{})
	s.workerDone = make(chan struct{})
	if s.listProjects == nil {
		s.listProjects = canvasapi.ListProjects
	}
	if s.ui == nil {
		s.ui = events.Nop()
	}
	if s.suggest == nil {
		s.suggest = suggestedShareAddrs
	}
	if len(s.retryDelays) == 0 {
		s.retryDelays = defaultShareRetryDelays
	}
	if s.start == nil {
		approver := &shareApprover{ui: s.ui, focus: s.focusMainWindow}
		s.start = productionShareStart(s.ctx, deps.core, deps.fan, deps.appVersion, deps.dir, approver)
	}
	return s
}

// setFocusWindow sets the callback that brings the main window forward. It is set once the window exists.
func (s *ShareService) setFocusWindow(focus func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.focusWin = focus
}

// focusMainWindow runs the focus callback when one is set. It never takes mu while the callback runs.
func (s *ShareService) focusMainWindow() {
	s.mu.Lock()
	focus := s.focusWin
	s.mu.Unlock()
	if focus != nil {
		focus()
	}
}

// productionShareStart wraps startRemoteServer for the real GUI host.
func productionShareStart(
	ctx context.Context,
	core *coreServices,
	fan *events.Multi,
	appVersion, dir string,
	approver remoteserver.Approver,
) func(cfg remoteserver.Config) (shareHandle, func(), error) {
	return func(cfg remoteserver.Config) (shareHandle, func(), error) {
		srv, cleanup, err := startRemoteServer(ctx, core, fan, appVersion, dir, approver, cfg)
		if err != nil {
			return nil, nil, err
		}
		return srv, cleanup, nil
	}
}

// loadConfig reads the server config. When config.yaml does not exist yet there are no
// shared folders: the user must add one, so nothing is shared by default.
func (s *ShareService) loadConfig() (remoteserver.Config, error) {
	if s.dir == "" {
		return remoteserver.Config{}, errors.New("share: no server directory")
	}
	cfg, err := remoteserver.LoadConfig(s.dir)
	if err != nil {
		return cfg, err
	}
	if _, statErr := os.Stat(filepath.Join(s.dir, "config.yaml")); os.IsNotExist(statErr) {
		cfg.Roots = nil
	}
	return cfg, nil
}

// ensureSuggestions refreshes the cached address list when it is older than
// shareSuggestTTL. The slow lookup runs outside mu; only the store takes it.
func (s *ShareService) ensureSuggestions() {
	s.mu.Lock()
	fresh := !s.sugAt.IsZero() && time.Since(s.sugAt) < shareSuggestTTL
	s.mu.Unlock()
	if fresh {
		return
	}
	addrs := s.suggest(s.ctx)
	s.mu.Lock()
	s.sug = addrs
	s.sugAt = time.Now()
	s.mu.Unlock()
}

// buildStateLocked assembles the view from cfg and the running server. Caller holds mu.
func (s *ShareService) buildStateLocked(cfg remoteserver.Config) ShareState {
	st := ShareState{
		Enabled:        cfg.ShareEnabled,
		Running:        s.handle != nil,
		Addr:           s.addr,
		Error:          s.lastErr,
		Roots:          append([]string(nil), cfg.Roots...),
		Terminal:       cfg.Terminal,
		PortForward:    cfg.PortForwardEnabled(),
		SuggestedAddrs: append([]string(nil), s.sug...),
		Discovery:      cfg.DiscoveryEnabled(),
		Connected:      []remoteserver.ConnectedDevice{},
	}
	if s.handle != nil {
		st.URL = s.handle.URL()
		st.Fingerprint = s.handle.Fingerprint()
		st.DiscoveryActive = s.handle.DiscoveryActive()
		st.Connected = s.handle.ConnectedDevices()
	}
	return st
}

// publish sends st to the frontend and every listener. It runs without mu held and is called only by emitState.
func (s *ShareService) publish(st ShareState) {
	s.ui.Emit(shareEventName, st)
	s.mu.Lock()
	listeners := append([]func(ShareState){}, s.listeners...)
	s.mu.Unlock()
	for _, fn := range listeners {
		fn(st)
	}
}

// onChange adds a listener that receives every state change.
func (s *ShareService) onChange(fn func(ShareState)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listeners = append(s.listeners, fn)
}

// running reports whether the in-process server is up. It never takes mu, so
// the window close hook cannot wait behind a slow start or lookup.
func (s *ShareService) running() bool {
	return s.live.Load()
}

// stopLocked closes the running server, if any. Caller holds mu.
func (s *ShareService) stopLocked() {
	// Clear the hook first so a closing server cannot report disconnects for a handle that is going away.
	if s.handle != nil {
		s.handle.OnConnectionsChanged(nil)
	}
	if s.cleanup != nil {
		s.cleanup()
	}
	s.handle = nil
	s.cleanup = nil
	s.addr = ""
	s.live.Store(false)
}

// errShareClosed is what a start returns once shutdown has run: nothing starts after the app closes.
var errShareClosed = errors.New("sharing is shut down")

// startLocked starts a server on addr with cfg. addr may be a bare IP, which
// gets a random port; s.addr then holds the address the server really has.
// After shutdown it starts nothing. Caller holds mu.
func (s *ShareService) startLocked(addr string, cfg remoteserver.Config) error {
	if s.closed {
		return errShareClosed
	}
	cfg.Addr = addr
	h, cleanup, err := s.start(cfg)
	if err != nil {
		return err
	}
	s.handle = h
	s.cleanup = cleanup
	s.addr = h.Addr()
	s.live.Store(true)
	h.OnConnectionsChanged(s.connectionsChanged)
	s.startWorkerLocked()
	return nil
}

// startWorkerLocked starts the publisher goroutine once. Caller holds mu.
func (s *ShareService) startWorkerLocked() {
	if s.worker || s.closed {
		return
	}
	s.worker = true
	go s.publishLoop()
}

// publishLoop emits the state after each connection change until shutdown stops it.
func (s *ShareService) publishLoop() {
	defer close(s.workerDone)
	for {
		select {
		case <-s.kick:
			s.emitState(true)
		case <-s.workerQuit:
			return
		}
	}
}

// connectionsChanged is the server's hook, run when a device connects or disconnects. It only queues a
// publish: the server may call it while Close runs under mu, so it never takes a lock.
func (s *ShareService) connectionsChanged() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// emitState publishes the state as it is now. It takes pubMu, then mu to read the state, then emits with
// neither held, so states reach the frontend in the order they were read. Every share:state emit goes
// through here, and no caller holds mu while calling it. connectionsOnly is set by the connection publisher:
// it skips the emit when no server is running, so a late disconnect cannot report a stopped server. A
// failed config read skips the emit and keeps the last state the frontend has.
func (s *ShareService) emitState(connectionsOnly bool) {
	s.pubMu.Lock()
	defer s.pubMu.Unlock()
	s.mu.Lock()
	if s.closed || (connectionsOnly && s.handle == nil) {
		s.mu.Unlock()
		return
	}
	cfg, err := s.loadConfig()
	if err != nil {
		s.mu.Unlock()
		log.Printf("share: skip state publish, load config: %v", err)
		return
	}
	st := s.buildStateLocked(cfg)
	s.mu.Unlock()
	s.publish(st)
}

// sameListenAddr reports whether a server running on running already serves requested. A bare requested IP
// matches any port on that IP, so restarts reuse the chosen port. Caller holds mu.
func sameListenAddr(running, requested string) bool {
	rh, rp, _, err := remoteserver.ResolveListenAddr(running)
	if err != nil {
		return false
	}
	qh, qp, persist, err := remoteserver.ResolveListenAddr(requested)
	if err != nil {
		return false
	}
	return rh == qh && (persist || rp == qp)
}

// checkStartLocked refuses addr before anything is stopped or saved. Caller holds mu.
func (s *ShareService) checkStartLocked(addr string) error {
	if err := remoteserver.ValidateListenAddr(addr); err != nil {
		return err
	}
	if s.engineConflict != nil && s.engineConflict() != nil {
		return errors.New(errShareEngineBusy)
	}
	return nil
}

// bringUpLocked starts a server on addr and persists Addr and ShareEnabled=true. A bare-IP addr is saved
// as the "ip:port" the server got. On failure nothing is persisted. Caller holds mu.
func (s *ShareService) bringUpLocked(cfg remoteserver.Config, addr string) (remoteserver.Config, error) {
	if s.live.Load() && sameListenAddr(s.addr, addr) {
		cfg.ShareEnabled = true
		return cfg, nil
	}
	s.stopLocked()
	if err := s.startLocked(addr, cfg); err != nil {
		return cfg, err
	}
	cfg.Addr = addr
	if _, _, persist, err := remoteserver.ResolveListenAddr(addr); err == nil && persist {
		cfg.Addr = s.addr
	}
	cfg.ShareEnabled = true
	if err := remoteserver.SaveConfig(s.dir, cfg); err != nil {
		s.stopLocked()
		return cfg, fmt.Errorf("save share config: %w", err)
	}
	s.lastErr = ""
	return cfg, nil
}

// rejectLocked records a request refused before anything changed. Caller holds mu.
func (s *ShareService) rejectLocked(cfg remoteserver.Config, err error) (ShareState, error) {
	s.lastErr = err.Error()
	return s.buildStateLocked(cfg), err
}

// userFailLocked records a failed user-initiated start, persists
// ShareEnabled=false so the choice is not retried silently, and returns err.
// Caller holds mu.
func (s *ShareService) userFailLocked(cfg remoteserver.Config, err error) (ShareState, error) {
	s.lastErr = err.Error()
	cfg.ShareEnabled = false
	if saveErr := remoteserver.SaveConfig(s.dir, cfg); saveErr != nil {
		log.Printf("share: save config after failure: %v", saveErr)
	}
	return s.buildStateLocked(cfg), err
}

// scheduleRetryLocked starts the background retry loop unless one is running.
// Caller holds mu.
func (s *ShareService) scheduleRetryLocked() {
	if s.retryStop != nil {
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.retryStop = cancel
	go s.retryLoop(ctx)
}

// stopRetryLocked cancels the retry loop, if any. Caller holds mu.
func (s *ShareService) stopRetryLocked() {
	if s.retryStop != nil {
		s.retryStop()
		s.retryStop = nil
	}
}

// retryDelay is the wait before retry attempt (0-based); the last delay repeats.
func (s *ShareService) retryDelay(attempt int) time.Duration {
	if attempt >= len(s.retryDelays) {
		attempt = len(s.retryDelays) - 1
	}
	return s.retryDelays[attempt]
}

// retryLoop makes resume attempts until one succeeds, sharing is turned off, or ctx ends.
func (s *ShareService) retryLoop(ctx context.Context) {
	for attempt := 0; ; attempt++ {
		timer := time.NewTimer(s.retryDelay(attempt))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if ctx.Err() != nil || s.resumeOnce() {
			return
		}
	}
}

// resolveAutoAddr picks the address for an automatic start: cfgAddr when it is
// still one of this machine's addresses, else the first suggestion.
func (s *ShareService) resolveAutoAddr(cfgAddr string) (string, error) {
	if host, _, _, err := remoteserver.ResolveListenAddr(cfgAddr); err == nil && isLocalIP(host) &&
		remoteserver.ValidateListenAddr(cfgAddr) == nil {
		return cfgAddr, nil
	}
	s.mu.Lock()
	sug := append([]string(nil), s.sug...)
	s.mu.Unlock()
	if len(sug) == 0 {
		return "", errors.New(errShareNoAddr)
	}
	return sug[0], nil
}

// isLocalIP reports whether host is an address bound to one of this machine's interfaces.
func isLocalIP(host string) bool {
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
			return true
		}
	}
	return false
}

// sharedRootsFixHint tells the user where a shared-folder config error is fixed.
const sharedRootsFixHint = " — change the shared folders in Settings → This machine"

// sharedRootsErrText is the Error shown for a shared-folder config error.
func sharedRootsErrText(err error) string {
	return err.Error() + sharedRootsFixHint
}

// resumeOnce makes one automatic start attempt from the saved config. It
// reports true when no further attempts are needed: sharing is off, or it is
// running. A failure only sets Error; ShareEnabled stays as saved.
func (s *ShareService) resumeOnce() (done bool) {
	cfg, loadErr := s.loadConfig()
	s.ensureSuggestions()
	var addr string
	var resolveErr error
	if loadErr == nil && cfg.ShareEnabled {
		addr, resolveErr = s.resolveAutoAddr(cfg.Addr)
	}

	s.mu.Lock()
	switch {
	case s.closed:
		// Shutdown ran: no resume, and no further retries.
		s.stopRetryLocked()
		done = true
	case loadErr != nil:
		s.lastErr = loadErr.Error()
	case !cfg.ShareEnabled || s.live.Load():
		s.stopRetryLocked()
		done = true
	case resolveErr != nil:
		s.lastErr = resolveErr.Error()
	default:
		if err := s.checkStartLocked(addr); err != nil {
			s.lastErr = err.Error()
		} else if up, err := s.bringUpLocked(cfg, addr); err != nil {
			s.lastErr = err.Error()
			if errors.Is(err, errSharedRootsInvalid) {
				// The same folder list fails the same way, so retrying would only repeat the error.
				s.lastErr = sharedRootsErrText(err)
				s.stopRetryLocked()
				done = true
			}
		} else {
			cfg = up
			s.stopRetryLocked()
			done = true
		}
	}
	s.mu.Unlock()
	s.emitState(false)
	return done
}

// autoStart resumes sharing at launch when the saved config has ShareEnabled set.
// A failure (for example Tailscale not up yet) schedules background retries.
func (s *ShareService) autoStart() {
	if s.resumeOnce() {
		return
	}
	s.mu.Lock()
	s.scheduleRetryLocked()
	s.mu.Unlock()
}

// GetShareState returns the current sharing configuration and runtime state.
func (s *ShareService) GetShareState() ShareState {
	s.ensureSuggestions()
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := s.loadConfig()
	if err != nil {
		log.Printf("share: load config: %v", err)
	}
	return s.buildStateLocked(cfg)
}

// SetSharing is the user's choice. enabled=true starts on addr, or the first
// suggested address when addr is empty. enabled=false stops sharing and any retries.
func (s *ShareService) SetSharing(enabled bool, addr string) (ShareState, error) {
	s.ensureSuggestions()
	s.mu.Lock()
	st, err := s.setSharingLocked(enabled, addr)
	s.mu.Unlock()
	s.emitState(false)
	return st, err
}

func (s *ShareService) setSharingLocked(enabled bool, addr string) (ShareState, error) {
	cfg, err := s.loadConfig()
	if err != nil {
		return ShareState{}, err
	}
	if !enabled {
		s.stopRetryLocked()
		s.stopLocked()
		s.lastErr = ""
		cfg.ShareEnabled = false
		if saveErr := remoteserver.SaveConfig(s.dir, cfg); saveErr != nil {
			s.lastErr = saveErr.Error()
			return s.buildStateLocked(cfg), saveErr
		}
		return s.buildStateLocked(cfg), nil
	}

	// Refusals below leave the running server and the saved config untouched.
	if len(cfg.Roots) == 0 {
		return s.rejectLocked(cfg, errors.New(errShareNoFolders))
	}
	if addr == "" {
		if len(s.sug) == 0 {
			return s.rejectLocked(cfg, errors.New(errShareNoAddr))
		}
		addr = s.sug[0]
	}
	addr = remoteserver.KeepSavedPort(cfg.Addr, addr)
	if err := s.checkStartLocked(addr); err != nil {
		return s.rejectLocked(cfg, err)
	}

	s.stopRetryLocked()
	up, err := s.bringUpLocked(cfg, addr)
	if err != nil {
		return s.userFailLocked(cfg, err)
	}
	return s.buildStateLocked(up), nil
}

// SetShareRoots replaces the folders remote clients may use. A running server
// is restarted on the same address so the change applies.
func (s *ShareService) SetShareRoots(roots []string) (ShareState, error) {
	s.ensureSuggestions()
	s.mu.Lock()
	st, err := s.updateConfigLocked(func(cfg *remoteserver.Config) error {
		if err := validateShareRoots(roots); err != nil {
			return err
		}
		cfg.Roots = cleanShareRoots(roots)
		return nil
	})
	s.mu.Unlock()
	s.emitState(false)
	return st, err
}

// SetShareTerminal toggles the terminal service for remote clients. A running
// server is restarted so the change applies.
func (s *ShareService) SetShareTerminal(on bool) (ShareState, error) {
	s.ensureSuggestions()
	s.mu.Lock()
	st, err := s.updateConfigLocked(func(cfg *remoteserver.Config) error {
		cfg.Terminal = on
		return nil
	})
	s.mu.Unlock()
	s.emitState(false)
	return st, err
}

// SetSharePortForward toggles the port-forwarding service for remote clients. A running
// server is restarted so the change applies.
func (s *ShareService) SetSharePortForward(enabled bool) (ShareState, error) {
	s.ensureSuggestions()
	s.mu.Lock()
	st, err := s.updateConfigLocked(func(cfg *remoteserver.Config) error {
		on := enabled
		cfg.PortForward = &on
		return nil
	})
	s.mu.Unlock()
	s.emitState(false)
	return st, err
}

// SetShareDiscovery saves the "Let other machines find this one" choice. A running server gets the change on
// its responder only; the TCP server is not restarted.
func (s *ShareService) SetShareDiscovery(on bool) (ShareState, error) {
	s.ensureSuggestions()
	s.mu.Lock()
	st, err := s.setDiscoveryLocked(on)
	s.mu.Unlock()
	s.emitState(false)
	return st, err
}

// setDiscoveryLocked saves the choice and applies it to the running responder, if any. Caller holds mu.
func (s *ShareService) setDiscoveryLocked(on bool) (ShareState, error) {
	cfg, err := s.loadConfig()
	if err != nil {
		return ShareState{}, err
	}
	cfg.Discovery = &on
	if err := remoteserver.SaveConfig(s.dir, cfg); err != nil {
		return s.rejectLocked(cfg, fmt.Errorf("save share config: %w", err))
	}
	if s.handle != nil {
		s.handle.SetDiscovery(on)
	}
	s.lastErr = ""
	return s.buildStateLocked(cfg), nil
}

// updateConfigLocked applies mutate and saves. A running server is restarted;
// if the restart fails, sharing stays enabled and retries are scheduled.
// Caller holds mu.
func (s *ShareService) updateConfigLocked(mutate func(*remoteserver.Config) error) (ShareState, error) {
	cfg, err := s.loadConfig()
	if err != nil {
		return ShareState{}, err
	}
	if err := mutate(&cfg); err != nil {
		return s.rejectLocked(cfg, err)
	}
	if err := remoteserver.SaveConfig(s.dir, cfg); err != nil {
		return s.rejectLocked(cfg, fmt.Errorf("save share config: %w", err))
	}
	if s.live.Load() {
		addr := s.addr
		s.stopLocked()
		if err := s.startLocked(addr, cfg); err != nil {
			if errors.Is(err, errSharedRootsInvalid) {
				s.lastErr = sharedRootsErrText(err)
				return s.buildStateLocked(cfg), err
			}
			s.lastErr = err.Error()
			s.scheduleRetryLocked()
			return s.buildStateLocked(cfg), err
		}
	}
	s.lastErr = ""
	return s.buildStateLocked(cfg), nil
}

// cleanShareRoots returns the roots as cleaned paths.
func cleanShareRoots(roots []string) []string {
	out := make([]string, 0, len(roots))
	for _, r := range roots {
		out = append(out, filepath.Clean(r))
	}
	return out
}

// validateShareRoots requires at least one absolute path to an existing folder that does not
// expose Fabrik state or the home folder.
func validateShareRoots(roots []string) error {
	if len(roots) == 0 {
		return errors.New("at least one share folder is required")
	}
	for _, r := range roots {
		if !filepath.IsAbs(r) {
			return fmt.Errorf("share folder %q must be an absolute path", r)
		}
		info, err := os.Stat(r)
		if err != nil {
			return fmt.Errorf("share folder %q: %w", r, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("share folder %q is not a directory", r)
		}
	}
	return validateSharedRoots(roots)
}

// CreatePairCode issues a single-use pair code. It needs a running server.
func (s *ShareService) CreatePairCode() (PairCodeView, error) {
	s.mu.Lock()
	h := s.handle
	s.mu.Unlock()
	if h == nil {
		return PairCodeView{}, errors.New(errShareOff)
	}
	code, expires, err := h.CreatePairCode()
	if err != nil {
		return PairCodeView{}, err
	}
	return PairCodeView{Link: h.PairLink(code), Code: code, ExpiresAt: expires}, nil
}

// ListDevices lists paired devices, whether or not sharing is running.
func (s *ShareService) ListDevices() []remoteserver.PublicDevice {
	s.mu.Lock()
	h := s.handle
	s.mu.Unlock()
	if h != nil {
		return h.Devices()
	}
	store, err := remoteserver.OpenDeviceStore(s.dir)
	if err != nil {
		log.Printf("share: open devices: %v", err)
		return nil
	}
	return store.List()
}

// RevokeDevice revokes a paired device. A running server also closes its live sockets.
func (s *ShareService) RevokeDevice(id string) error {
	s.mu.Lock()
	h := s.handle
	s.mu.Unlock()
	if h != nil {
		return h.RevokeDevice(id)
	}
	store, err := remoteserver.OpenDeviceStore(s.dir)
	if err != nil {
		return err
	}
	return store.Revoke(id)
}

// SuggestedAddrs lists bind addresses this machine can share on: Tailscale
// first, then private LAN addresses of up interfaces. They are bare IPs; the
// server picks the port at first start.
func (s *ShareService) SuggestedAddrs() []string {
	s.ensureSuggestions()
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.sug...)
}

// EngineLockConflict reports the process holding the engine lock when this GUI
// could not take it, or nil.
func (s *ShareService) EngineLockConflict() *remoteserver.LockInfo {
	if s.engineConflict == nil {
		return nil
	}
	return s.engineConflict()
}

// shutdown stops the server and any retries without changing ShareEnabled,
// so sharing resumes on next launch.
func (s *ShareService) shutdown() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.stopRetryLocked()
	s.stopLocked()
	started := s.worker
	s.mu.Unlock()
	if started {
		close(s.workerQuit)
		<-s.workerDone
	}
}

// suggestedShareAddrs is the production address list used by SuggestedAddrs: the Tailscale IP, then the
// private LAN IPv4 addresses of up interfaces.
func suggestedShareAddrs(ctx context.Context) []string {
	tctx, cancel := context.WithTimeout(ctx, shareSuggestTimeout)
	tailscale, err := remoteserver.DetectTailscaleIP(tctx)
	cancel()
	if err != nil {
		tailscale = ""
	}
	return shareAddrsFrom(tailscale, localLANIPv4s())
}

// shareAddrsFrom builds the suggestion list from a Tailscale IP (may be empty) and LAN IPs. Only bare IP
// literals are kept, each once, in order: Tailscale first.
func shareAddrsFrom(tailscale string, lan []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, ip := range append([]string{tailscale}, lan...) {
		if net.ParseIP(ip) == nil || seen[ip] {
			continue
		}
		seen[ip] = true
		out = append(out, ip)
	}
	return out
}

// localLANIPv4s lists the allowed private IPv4 addresses of up, non-loopback interfaces.
func localLANIPv4s() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || !remoteserver.AllowedIP(ip4) {
				continue
			}
			out = append(out, ip4.String())
		}
	}
	return out
}

// DecidePairRequest allows or denies a pair request the host is asked about (share:pair-request). An allowed
// request gets perms. It needs a running server; the request ID names a request that is still pending.
func (s *ShareService) DecidePairRequest(id string, allow bool, perms remoteserver.Permissions) error {
	s.mu.Lock()
	h := s.handle
	s.mu.Unlock()
	if h == nil {
		return errors.New(errShareOff)
	}
	return h.DecidePairRequest(id, allow, perms)
}

// ShareProject is a canvas project whose repo lies inside a shared folder. The permission editor offers these
// as the projects a device may be limited to.
type ShareProject struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	RepoPath string `json:"repo_path"`
}

// SetDevicePermissions replaces the permissions of a paired device. While sharing runs, the change goes
// through the live server's own device store, so the device's next call or event sees it at once. While
// sharing is off, it writes devices.json directly. It returns the device as stored, normalized.
func (s *ShareService) SetDevicePermissions(id string, p remoteserver.Permissions) (remoteserver.PublicDevice, error) {
	s.mu.Lock()
	h := s.handle
	s.mu.Unlock()
	if h != nil {
		return h.SetDevicePermissions(id, p)
	}
	if s.dir == "" {
		return remoteserver.PublicDevice{}, errors.New("share: no server directory")
	}
	store, err := remoteserver.OpenDeviceStore(s.dir)
	if err != nil {
		return remoteserver.PublicDevice{}, err
	}
	return store.SetPermissions(id, p)
}

// ListShareProjects lists the canvas projects whose repo lies inside a shared folder, sorted by title. A project
// outside the shared folders is left out, because no device can reach it.
func (s *ShareService) ListShareProjects() []ShareProject {
	out := []ShareProject{}
	cfg, err := s.loadConfig()
	if err != nil {
		log.Printf("share: load config: %v", err)
		return out
	}
	projects, err := s.listProjects()
	if err != nil {
		log.Printf("share: list projects: %v", err)
		return out
	}
	for _, p := range projects {
		if p.RepoPath == nil || *p.RepoPath == "" || !remoteserver.RootsContain(cfg.Roots, *p.RepoPath) {
			continue
		}
		out = append(out, ShareProject{ID: p.ID, Title: p.Title, RepoPath: *p.RepoPath})
	}
	slices.SortStableFunc(out, func(a, b ShareProject) int {
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})
	return out
}
