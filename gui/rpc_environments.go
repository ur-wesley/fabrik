//go:build !headless

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/desktop"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/remoteclient"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

const (
	envPairTimeout     = 30 * time.Second
	envRevokeTimeout   = 3 * time.Second
	envInvokeTimeout   = 10 * time.Minute
	envNameMaxRunes    = 64
	envLocalName       = "This machine"
	envStatusLocal     = "connected"
	envStatusOffline   = "offline"
	envStatusRevoked   = "revoked"
	envStatusConnect   = "connecting"
	envMissingCredsMsg = "missing credentials; forget and re-pair"
	envRevokeMethod    = "$server.RevokeSelf"
	envDeviceIDFile    = "device-id"
	envStatusEvent     = "env:status"
	envResyncEvent     = "env:resync"
	flowNotifyEvent    = "flow-notify"
)

// envConn is the part of remoteclient.Conn the service uses. Tests inject a fake.
type envConn interface {
	Invoke(ctx context.Context, method string, args []json.RawMessage) (json.RawMessage, error)
	Status() remoteclient.Status
	ServerVersion() string
	Close()
}

// environmentDeps holds every side effect the service needs. Production wires
// the real keychain, pairing and websocket client; tests inject fakes.
type environmentDeps struct {
	store      *remoteclient.EnvStore
	tokens     remoteclient.TokenStore
	dataDir    string
	appVersion string
	pair       func(ctx context.Context, link remoteclient.PairLink, deviceName, deviceID string) (string, string, error)
	// pairCode pairs with a pair code over a trust-on-first-use connection. It returns the fingerprint it saw.
	pairCode func(ctx context.Context, baseURL, code, deviceName, deviceID string) (remoteclient.PairResult, string, error)
	// startApproval opens a pair request that waits for the user's decision on the server.
	startApproval func(ctx context.Context, baseURL, deviceName, deviceID string) (pendingPair, error)
	dial          func(env remoteclient.Environment, token string, onEvent func(remoteserver.EventFrame), onStatus func(remoteclient.Status, string), onResync func()) envConn
	ui            events.Emitter
	notify        func(desktop.NotificationRequest)
	newID         func() string
	// now is the clock for pair request deadlines. Tests inject one; nil means time.Now.
	now func() time.Time
	// probe holds the discovery client's seams. Zero means production defaults.
	probe remoteclient.DiscoveryOptions
	// ownServerID returns this machine's server ID so discovery never lists it. Nil means none.
	ownServerID func() string
}

// pendingPair is a pair request waiting for approval. remoteclient.PendingApproval implements it. Tests inject a fake.
type pendingPair interface {
	ID() string
	Code() string
	Fingerprint() string
	// CodeLogged reports that the server logged a one-time pair code to its console instead of opening an
	// approval. Such a request has nothing to await.
	CodeLogged() bool
	Wait(ctx context.Context) (remoteclient.PairResult, error)
	// Close releases the request's connections and stops any wait. It is idempotent.
	Close()
}

// pairLifetime is how long an approval request may stay in the service before it is reclaimed. It matches the
// server's two-minute pair request lifetime.
const pairLifetime = 2 * time.Minute

// envPairRequest is one approval the UI started and has not yet awaited or cancelled.
type envPairRequest struct {
	pending   pendingPair
	ctx       context.Context
	cancel    context.CancelFunc
	serverURL string
	name      string
	deviceID  string
	// deadline is when an unclaimed request is reclaimed.
	deadline time.Time
	// claimed is set once AwaitPairRequest owns the wait. Guarded by EnvironmentService.pairMu.
	claimed bool
}

// PairRequestView is what the UI shows while a pair request waits for approval on the server. CodeLogged means
// the server has no approver and logged a one-time code to its console instead; the user then enters that code.
type PairRequestView struct {
	RequestID   string `json:"request_id"`
	Code        string `json:"code"`
	Fingerprint string `json:"fingerprint"`
	CodeLogged  bool   `json:"code_logged,omitempty"`
}

var (
	errUnknownPairRequest = errors.New("unknown pair request")
	errPairAwaited        = errors.New("pair request is already being awaited")
	errPairCanceled       = errors.New("pair_canceled")
	errServiceClosed      = errors.New("environment service is shut down")
)

// EnvironmentView is the frontend-facing description of one environment.
type EnvironmentView struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	URL           string `json:"url"`
	Fingerprint   string `json:"fingerprint"`
	Status        string `json:"status"`
	StatusDetail  string `json:"status_detail"`
	ServerVersion string `json:"server_version"`
	Active        bool   `json:"active"`
	Local         bool   `json:"local"`
}

type envState struct {
	status string
	detail string
}

// envGen identifies one dial of one environment. Callbacks carry the token of
// the dial that made them and are ignored once that dial is no longer current.
// The conn itself may not exist yet when an early callback fires, so the
// per-dial token is the identity that is compared.
// The field keeps the struct non-zero-size, so each allocation has a distinct address.
type envGen struct{ _ byte }

// EnvironmentService manages paired remote Fabrik servers and routes their
// events. Its exported methods are Wails RPC methods; lifecycle methods are unexported.
type EnvironmentService struct {
	deps environmentDeps
	// deepLinks is the fabrik:// link queue the frontend drains through DeepLinkReady. Nil in tests that do not use links.
	deepLinks *deepLinkQueue

	mu      sync.Mutex
	started bool
	conns   map[string]envConn
	gens    map[string]*envGen
	states  map[string]envState

	// teardownMu guards onTeardown, the hook that drops env-scoped resources when an environment is forgotten
	// or revoked.
	teardownMu sync.Mutex
	onTeardown func(string)

	pairMu sync.Mutex
	pairs  map[string]*envPairRequest
	// closed is set by shutdown. Guarded by pairMu.
	closed bool

	// discoverMu guards the discovery session, its safety timer and discoverDone.
	discoverMu    sync.Mutex
	discovery     *remoteclient.DiscoverySession
	discoverTimer *time.Timer
	discoverDone  bool
}

var errEnvLocal = errors.New("the local engine is not a remote environment")

// newEnvironmentService validates deps and returns a service. Call Start to
// dial stored environments.
func newEnvironmentService(deps environmentDeps) (*EnvironmentService, error) {
	if deps.store == nil || deps.tokens == nil || deps.dial == nil || deps.pair == nil ||
		deps.pairCode == nil || deps.startApproval == nil {
		return nil, errors.New("environment service needs store, tokens, dial, pair, pairCode and startApproval")
	}
	if deps.ui == nil {
		deps.ui = events.Nop()
	}
	if deps.notify == nil {
		deps.notify = func(desktop.NotificationRequest) {}
	}
	if deps.newID == nil {
		deps.newID = uuid.NewString
	}
	if deps.now == nil {
		deps.now = time.Now
	}
	return &EnvironmentService{
		deps:   deps,
		conns:  map[string]envConn{},
		gens:   map[string]*envGen{},
		states: map[string]envState{},
		pairs:  map[string]*envPairRequest{},
	}, nil
}

// setOnEnvTeardown registers a hook that drops environment-scoped resources (currently port forwards) when an
// environment is forgotten or the server reports it revoked.
func (s *EnvironmentService) setOnEnvTeardown(fn func(string)) {
	s.teardownMu.Lock()
	s.onTeardown = fn
	s.teardownMu.Unlock()
}

// teardownEnv informs the teardown hook that envID's resources must be dropped. It never blocks the caller on
// the hook's own work beyond the hook's execution.
func (s *EnvironmentService) teardownEnv(envID string) {
	s.teardownMu.Lock()
	fn := s.onTeardown
	s.teardownMu.Unlock()
	if fn != nil {
		fn(envID)
	}
}

// startApprovalProd adapts remoteclient.StartApproval to pendingPair without a typed nil on failure.
func startApprovalProd(ctx context.Context, baseURL, deviceName, deviceID string) (pendingPair, error) {
	p, err := remoteclient.StartApproval(ctx, baseURL, deviceName, deviceID)
	if err != nil {
		return nil, err
	}
	return p, nil
}

// productionOwnServerID reads this machine's server ID from the share directory. It is empty before sharing
// has ever started, in which case there is no local server to exclude.
func productionOwnServerID() string {
	return remoteserver.ReadServerID(appServerDir())
}

// newProductionEnvironmentService wires the real keychain, pairing and socket client.
func newProductionEnvironmentService(ui events.Emitter, notify func(desktop.NotificationRequest), appVersion string) (*EnvironmentService, error) {
	dir, err := canvasapi.GlobalDir()
	if err != nil {
		return nil, fmt.Errorf("global dir: %w", err)
	}
	store, err := remoteclient.OpenEnvStore(filepath.Join(dir, "environments.json"))
	if err != nil {
		return nil, err
	}
	return newEnvironmentService(environmentDeps{
		store:         store,
		tokens:        remoteclient.NewKeychainTokenStore(),
		dataDir:       dir,
		ownServerID:   productionOwnServerID,
		appVersion:    appVersion,
		pair:          remoteclient.Pair,
		pairCode:      remoteclient.PairWithCode,
		startApproval: startApprovalProd,
		dial: func(env remoteclient.Environment, token string, onEvent func(remoteserver.EventFrame), onStatus func(remoteclient.Status, string), onResync func()) envConn {
			return remoteclient.Dial(env, token, appVersion, onEvent, onStatus, onResync)
		},
		ui:     ui,
		notify: notify,
	})
}

// newAppEnvironmentService returns the production service. If the environment
// file cannot be read it logs and returns a disabled service: the local engine
// keeps working, and pairing fails with a save error.
func newAppEnvironmentService(ui events.Emitter, notify func(desktop.NotificationRequest), appVersion string) *EnvironmentService {
	notify = asyncBoundedNotify(notify)
	svc, err := newProductionEnvironmentService(ui, notify, appVersion)
	if err == nil {
		return svc
	}
	fmt.Fprintf(os.Stderr, "remote environments disabled: %v\n", err)
	svc, err = newEnvironmentService(environmentDeps{
		store:         &remoteclient.EnvStore{},
		dataDir:       globalDirOrEmpty(),
		ownServerID:   productionOwnServerID,
		tokens:        remoteclient.NewMemoryTokenStore(),
		appVersion:    appVersion,
		pair:          remoteclient.Pair,
		pairCode:      remoteclient.PairWithCode,
		startApproval: startApprovalProd,
		dial: func(env remoteclient.Environment, token string, onEvent func(remoteserver.EventFrame), onStatus func(remoteclient.Status, string), onResync func()) envConn {
			return remoteclient.Dial(env, token, appVersion, onEvent, onStatus, onResync)
		},
		ui:     ui,
		notify: notify,
	})
	if err != nil {
		panic(err) // unreachable: every required dependency is set above
	}
	return svc
}

// start dials every stored environment that has a device token. An environment
// without a token is shown as revoked until the user forgets and re-pairs it.
// A second call is a no-op.
func (s *EnvironmentService) start() {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.mu.Unlock()

	for _, env := range s.deps.store.List() {
		token, err := s.deps.tokens.Get(env.ID)
		switch {
		case err == nil:
			s.connect(env, token)
		case errors.Is(err, remoteclient.ErrTokenNotFound):
			s.setStatus(env.ID, envStatusRevoked, envMissingCredsMsg)
		default:
			s.setStatus(env.ID, envStatusOffline, "credentials unavailable: "+err.Error())
		}
	}
}

// discoverySafetyTimeout stops discovery when nothing has called StartDiscovery again. The settings pane
// calls it on every mount and refresh, so the timer only matters when the frontend goes away without stopping.
const discoverySafetyTimeout = 10 * time.Minute

// discoveredEvent carries the full list of discovered servers. It is host-local.
const discoveredEvent = "env:discovered"

// StartDiscovery probes the network for Fabrik servers and emits env:discovered when the list changes. It is
// idempotent; each call refreshes the safety timer.
func (s *EnvironmentService) StartDiscovery() error {
	s.discoverMu.Lock()
	defer s.discoverMu.Unlock()
	if s.discoverDone {
		return errServiceClosed
	}
	if s.discovery == nil {
		opts := s.deps.probe
		opts.IsPaired = s.isPairedServer
		opts.OwnServerID = s.deps.ownServerID
		opts.OnChange = func(list []remoteclient.DiscoveredServer) {
			s.deps.ui.Emit(discoveredEvent, list)
		}
		d := remoteclient.NewDiscoverySession(opts)
		if err := d.Start(context.Background()); err != nil {
			return err
		}
		s.discovery = d
	}
	if s.discoverTimer != nil {
		s.discoverTimer.Stop()
	}
	session := s.discovery
	s.discoverTimer = time.AfterFunc(discoverySafetyTimeout, func() { s.expireDiscovery(session) })
	return nil
}

// StopDiscovery ends the probe and forgets the discovered servers. It is safe to call when not running.
func (s *EnvironmentService) StopDiscovery() {
	s.discoverMu.Lock()
	defer s.discoverMu.Unlock()
	s.stopDiscoveryLocked()
}

// Discovered returns the servers that answered the last probes, sorted by name.
func (s *EnvironmentService) Discovered() []remoteclient.DiscoveredServer {
	s.discoverMu.Lock()
	session := s.discovery
	s.discoverMu.Unlock()
	if session == nil {
		return []remoteclient.DiscoveredServer{}
	}
	return session.Snapshot()
}

// DiscoveryTailscaleMissing reports whether the last probe found no tailscale command, so the UI can say that
// only LAN servers are shown.
func (s *EnvironmentService) DiscoveryTailscaleMissing() bool {
	s.discoverMu.Lock()
	session := s.discovery
	s.discoverMu.Unlock()
	return session != nil && session.TailscaleMissing()
}

// stopDiscoveryLocked stops the session and its timer. Caller holds discoverMu.
func (s *EnvironmentService) stopDiscoveryLocked() {
	if s.discoverTimer != nil {
		s.discoverTimer.Stop()
		s.discoverTimer = nil
	}
	if s.discovery != nil {
		s.discovery.Stop()
		s.discovery = nil
	}
}

// expireDiscovery is the safety timer's stop. It only stops the session that armed the timer, so a late fire
// cannot stop a session started after it.
func (s *EnvironmentService) expireDiscovery(session *remoteclient.DiscoverySession) {
	s.discoverMu.Lock()
	defer s.discoverMu.Unlock()
	if s.discovery == session {
		s.stopDiscoveryLocked()
	}
}

// isPairedServer reports whether a saved environment was paired with the server serverID.
func (s *EnvironmentService) isPairedServer(serverID string) bool {
	for _, env := range s.deps.store.List() {
		if env.ServerID == serverID {
			return true
		}
	}
	return false
}

// shutdown closes every live connection and ignores later callbacks from them.
func (s *EnvironmentService) shutdown() {
	s.discoverMu.Lock()
	s.discoverDone = true
	s.stopDiscoveryLocked()
	s.discoverMu.Unlock()

	s.mu.Lock()
	conns := s.conns
	s.conns = map[string]envConn{}
	s.gens = map[string]*envGen{}
	s.mu.Unlock()
	for _, c := range conns {
		c.Close()
	}

	s.pairMu.Lock()
	s.closed = true
	pairs := s.pairs
	s.pairs = map[string]*envPairRequest{}
	s.pairMu.Unlock()
	for _, req := range pairs {
		req.release()
	}
}

// List returns the local engine first, then every stored environment.
func (s *EnvironmentService) List() []EnvironmentView {
	out := []EnvironmentView{s.localView()}
	for _, env := range s.deps.store.List() {
		out = append(out, s.view(env))
	}
	return out
}

// Status returns one environment's view.
func (s *EnvironmentService) Status(id string) (EnvironmentView, error) {
	if id == remoteclient.LocalEnvID {
		return s.localView(), nil
	}
	env, ok := s.deps.store.Get(id)
	if !ok {
		return EnvironmentView{}, remoteclient.ErrEnvNotFound
	}
	return s.view(env), nil
}

// PairLinkView describes a fabrik://pair link for the add form, before anything is paired. Code is the pair code
// the link carries; it is never logged.
type PairLinkView struct {
	Host             string `json:"host"`
	Fingerprint      string `json:"fingerprint"`
	FingerprintShort string `json:"fingerprint_short"`
	Code             string `json:"code"`
}

// errInvalidPairLink is the only error ParsePairLink returns. It never echoes the input.
var errInvalidPairLink = errors.New("invalid pair link")

// ParsePairLink validates a fabrik://pair link and describes it. It pairs with nothing.
func (s *EnvironmentService) ParsePairLink(raw string) (PairLinkView, error) {
	link, err := remoteclient.ParsePairLink(raw)
	if err != nil {
		// The parser's messages can echo the input, and the input carries the pair code. Return a fixed message.
		return PairLinkView{}, errInvalidPairLink
	}
	return PairLinkView{
		Host:             strings.TrimPrefix(link.URL, "wss://"),
		Fingerprint:      link.Fingerprint,
		FingerprintShort: shortPairFingerprint(link.Fingerprint),
		Code:             link.Code,
	}, nil
}

// shortPairFingerprint keeps the head and tail of a hex fingerprint, the same shape the settings rows use.
func shortPairFingerprint(fp string) string {
	if len(fp) <= 20 {
		return fp
	}
	return fp[:11] + "…" + fp[len(fp)-6:]
}

// DeepLinkReady is called by the frontend once on startup. It returns the fabrik:// links that arrived before the
// frontend was listening and clears them.
func (s *EnvironmentService) DeepLinkReady() []string {
	if s.deepLinks == nil {
		return []string{}
	}
	return s.deepLinks.takeReady()
}

// Add pairs with a server using a fabrik://pair link and stores the result. On
// any failure after pairing, nothing is left behind.
func (s *EnvironmentService) Add(pairLink string, name string) (EnvironmentView, error) {
	link, err := remoteclient.ParsePairLink(pairLink)
	if err != nil {
		return EnvironmentView{}, err
	}
	deviceID, err := s.deviceID()
	if err != nil {
		return EnvironmentView{}, err
	}
	host, _ := os.Hostname()

	ctx, cancel := context.WithTimeout(context.Background(), envPairTimeout)
	defer cancel()
	token, serverID, err := s.deps.pair(ctx, link, host, deviceID)
	if err != nil {
		return EnvironmentView{}, err
	}
	return s.storePaired(link.URL, link.Fingerprint, name, deviceID, token, serverID)
}

// storePaired saves a freshly paired environment with its token and dials it. If any step fails, nothing is
// left behind.
func (s *EnvironmentService) storePaired(serverURL, fingerprint, name, deviceID, token, serverID string) (EnvironmentView, error) {
	id := s.deps.newID()
	env := remoteclient.Environment{
		ID:          id,
		Name:        displayName(name, serverURL),
		URL:         serverURL,
		Fingerprint: fingerprint,
		DeviceID:    deviceID,
		ServerID:    serverID,
		AddedAt:     time.Now().UTC(),
	}
	rollback := func(cause error) (EnvironmentView, error) {
		_ = s.deps.tokens.Delete(id)
		_ = s.deps.store.Delete(id)
		s.mu.Lock()
		delete(s.states, id)
		s.mu.Unlock()
		return EnvironmentView{}, cause
	}
	if err := s.deps.store.Put(env); err != nil {
		return rollback(err)
	}
	if err := s.deps.tokens.Set(id, token); err != nil {
		return rollback(err)
	}
	s.connect(env, token)
	return s.view(env), nil
}

// AddWithCode pairs with the server at baseURL ("host:port" or "https://host:port") using a pair code, and
// stores the result. The server's fingerprint is learned on first contact and pinned from then on.
func (s *EnvironmentService) AddWithCode(baseURL, code, name string) (EnvironmentView, error) {
	base, err := remoteclient.NormalizeServerURL(baseURL)
	if err != nil {
		return EnvironmentView{}, err
	}
	deviceID, err := s.deviceID()
	if err != nil {
		return EnvironmentView{}, err
	}
	host, _ := os.Hostname()

	ctx, cancel := context.WithTimeout(context.Background(), envPairTimeout)
	defer cancel()
	res, fingerprint, err := s.deps.pairCode(ctx, base, code, host, deviceID)
	if err != nil {
		return EnvironmentView{}, err
	}
	return s.storePaired(wssURL(base), fingerprint, name, deviceID, res.Token, res.ServerID)
}

// StartPairRequest opens an approval request on the server at baseURL. The user compares the returned Code with
// the code on the server's screen; AwaitPairRequest then waits for the server's decision. On a headless server
// that has no approver, the server logs a one-time code to its console and returns CodeLogged with no request to
// await: that is a normal success, not an error.
func (s *EnvironmentService) StartPairRequest(baseURL, name string) (PairRequestView, error) {
	base, err := remoteclient.NormalizeServerURL(baseURL)
	if err != nil {
		return PairRequestView{}, err
	}
	deviceID, err := s.deviceID()
	if err != nil {
		return PairRequestView{}, err
	}
	host, _ := os.Hostname()

	ctx, cancel := context.WithTimeout(context.Background(), envPairTimeout)
	defer cancel()
	pending, err := s.deps.startApproval(ctx, base, host, deviceID)
	if err != nil {
		return PairRequestView{}, err
	}
	if pending.CodeLogged() {
		// Nothing to poll or store: the code is on the server's console. Close now so no connections linger.
		fingerprint := pending.Fingerprint()
		pending.Close()
		return PairRequestView{Fingerprint: fingerprint, CodeLogged: true}, nil
	}

	waitCtx, cancelWait := context.WithCancel(context.Background())
	req := &envPairRequest{
		pending:   pending,
		ctx:       waitCtx,
		cancel:    cancelWait,
		serverURL: wssURL(base),
		name:      name,
		deviceID:  deviceID,
		deadline:  s.deps.now().Add(pairLifetime),
	}
	s.pairMu.Lock()
	if s.closed {
		s.pairMu.Unlock()
		req.cancel()
		pending.Close()
		return PairRequestView{}, errServiceClosed
	}
	s.sweepPairsLocked(s.deps.now())
	s.pairs[pending.ID()] = req
	s.pairMu.Unlock()
	return PairRequestView{RequestID: pending.ID(), Code: pending.Code(), Fingerprint: pending.Fingerprint()}, nil
}

// AwaitPairRequest blocks until the server approves or denies the request, then stores and connects the
// environment exactly as Add does. Errors are "approval_denied", "approval_expired", "approval_unavailable" or
// "pair_canceled" (after CancelPairRequest). Each request can be awaited once. A console-logged request is never
// stored, so awaiting one reports an unknown pair request.
func (s *EnvironmentService) AwaitPairRequest(requestID string) (EnvironmentView, error) {
	s.pairMu.Lock()
	s.sweepPairsLocked(s.deps.now())
	req, ok := s.pairs[requestID]
	if ok && req.claimed {
		s.pairMu.Unlock()
		return EnvironmentView{}, errPairAwaited
	}
	if ok {
		req.claimed = true
	}
	s.pairMu.Unlock()
	if !ok {
		return EnvironmentView{}, errUnknownPairRequest
	}
	defer s.forgetPair(requestID, req)

	res, err := req.pending.Wait(req.ctx)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return EnvironmentView{}, errPairCanceled
		}
		return EnvironmentView{}, err
	}
	return s.storePaired(req.serverURL, req.pending.Fingerprint(), req.name, req.deviceID, res.Token, res.ServerID)
}

// CancelPairRequest stops waiting for a pair request and forgets it. Unknown IDs are ignored.
func (s *EnvironmentService) CancelPairRequest(requestID string) error {
	s.pairMu.Lock()
	s.sweepPairsLocked(s.deps.now())
	req, ok := s.pairs[requestID]
	delete(s.pairs, requestID)
	s.pairMu.Unlock()
	if ok {
		req.release()
	}
	return nil
}

// forgetPair drops req once its wait has ended, and releases it.
func (s *EnvironmentService) forgetPair(requestID string, req *envPairRequest) {
	s.pairMu.Lock()
	if s.pairs[requestID] == req {
		delete(s.pairs, requestID)
	}
	s.pairMu.Unlock()
	req.release()
}

// release cancels a request's wait and closes its connections.
func (r *envPairRequest) release() {
	r.cancel()
	r.pending.Close()
}

// sweepPairsLocked reclaims unclaimed requests whose deadline has passed, closing their connections. A claimed
// request is left to its own wait, which ends at the server's deadline. Caller holds pairMu.
func (s *EnvironmentService) sweepPairsLocked(now time.Time) {
	for id, req := range s.pairs {
		if !req.claimed && now.After(req.deadline) {
			delete(s.pairs, id)
			req.release()
		}
	}
}

// wssURL turns a normalized https://host:port base URL into the wss:// form environments store.
func wssURL(base string) string {
	return "wss://" + strings.TrimPrefix(base, "https://")
}

// Rename changes an environment's display name.
func (s *EnvironmentService) Rename(id string, name string) error {
	if id == remoteclient.LocalEnvID {
		return errEnvLocal
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return errors.New("environment name is required")
	}
	env, ok := s.deps.store.Get(id)
	if !ok {
		return remoteclient.ErrEnvNotFound
	}
	env.Name = clampName(trimmed)
	return s.deps.store.Put(env)
}

// Forget revokes this device on the server when connected, then drops the
// connection, token and stored environment. Best-effort on the server side.
func (s *EnvironmentService) Forget(id string) error {
	if id == remoteclient.LocalEnvID {
		return errEnvLocal
	}
	if _, ok := s.deps.store.Get(id); !ok {
		return remoteclient.ErrEnvNotFound
	}

	// Drop the current dial first so late callbacks from it are ignored.
	s.mu.Lock()
	conn := s.conns[id]
	delete(s.conns, id)
	delete(s.gens, id)
	s.mu.Unlock()

	if conn != nil {
		if conn.Status() == remoteclient.StatusConnected {
			ctx, cancel := context.WithTimeout(context.Background(), envRevokeTimeout)
			_, _ = conn.Invoke(ctx, envRevokeMethod, nil)
			cancel()
		}
		conn.Close()
	}

	tokenErr := s.deps.tokens.Delete(id)
	storeErr := s.deps.store.Delete(id)

	s.mu.Lock()
	delete(s.states, id)
	s.mu.Unlock()

	s.teardownEnv(id)
	return errors.Join(tokenErr, storeErr)
}

// SetActive chooses the environment the frontend shows.
func (s *EnvironmentService) SetActive(id string) error {
	return s.deps.store.SetActive(id)
}

// Active returns the active environment ID, or "local".
func (s *EnvironmentService) Active() string {
	return s.deps.store.Active()
}

// credentials resolves the stored environment and its device token inside Go. The token never crosses the
// webview boundary.
func (s *EnvironmentService) credentials(envID string) (remoteclient.Environment, string, error) {
	if envID == remoteclient.LocalEnvID {
		return remoteclient.Environment{}, "", errEnvLocal
	}
	env, ok := s.deps.store.Get(envID)
	if !ok {
		return remoteclient.Environment{}, "", remoteclient.ErrEnvNotFound
	}
	token, err := s.deps.tokens.Get(envID)
	if err != nil {
		if errors.Is(err, remoteclient.ErrTokenNotFound) {
			return remoteclient.Environment{}, "", errors.New(envMissingCredsMsg)
		}
		return remoteclient.Environment{}, "", fmt.Errorf("read device token: %w", err)
	}
	return env, token, nil
}

// Invoke calls a method on a remote environment and returns the raw JSON result.
// argsJSON must be a JSON array; empty or "null" means no arguments.
func (s *EnvironmentService) Invoke(envID, method, argsJSON string) (string, error) {
	if envID == remoteclient.LocalEnvID {
		return "", errEnvLocal
	}
	if _, ok := s.deps.store.Get(envID); !ok {
		return "", remoteclient.ErrEnvNotFound
	}
	args, err := parseInvokeArgs(argsJSON)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	conn := s.conns[envID]
	s.mu.Unlock()
	if conn == nil {
		return "", remoteclient.ErrNotConnected
	}

	ctx, cancel := context.WithTimeout(context.Background(), envInvokeTimeout)
	defer cancel()
	res, err := conn.Invoke(ctx, method, args)
	if err != nil {
		return "", err
	}
	if len(res) == 0 {
		return "null", nil
	}
	return string(res), nil
}

// connect dials env and records the connection. Callbacks are wired to route
// events, status and resync for this environment.
// A re-dial replaces any previous conn for the same environment, which is closed.
func (s *EnvironmentService) connect(env remoteclient.Environment, token string) {
	id := env.ID
	gen := &envGen{}
	s.mu.Lock()
	old := s.conns[id]
	delete(s.conns, id)
	s.gens[id] = gen
	s.states[id] = envState{status: envStatusConnect}
	s.mu.Unlock()
	if old != nil {
		old.Close()
	}

	conn := s.deps.dial(env, token,
		func(frame remoteserver.EventFrame) { s.handleRemoteEvent(id, gen, frame) },
		func(st remoteclient.Status, detail string) {
			if s.live(id, gen) {
				s.setStatus(id, string(st), detail)
				if st == remoteclient.StatusRevoked {
					s.teardownEnv(id)
				}
			}
		},
		func() { s.handleResync(id, gen) },
	)

	s.mu.Lock()
	if s.gens[id] != gen {
		// Forgotten, shut down or re-dialed while dialing: this conn is stale.
		s.mu.Unlock()
		conn.Close()
		return
	}
	s.conns[id] = conn
	s.mu.Unlock()
}

// live reports whether gen is still the current dial for an environment that
// is still stored.
func (s *EnvironmentService) live(id string, gen *envGen) bool {
	s.mu.Lock()
	current := s.gens[id] == gen
	s.mu.Unlock()
	if !current {
		return false
	}
	_, ok := s.deps.store.Get(id)
	return ok
}

// handleRemoteEvent routes one remote frame. flow-notify from any environment
// becomes an OS notification. Only the active environment's events reach the UI.
func (s *EnvironmentService) handleRemoteEvent(envID string, gen *envGen, frame remoteserver.EventFrame) {
	if !s.live(envID, gen) {
		return
	}
	if frame.Name == flowNotifyEvent {
		s.notifyRemoteFlow(envID, frame.Data)
	}
	if s.deps.store.Active() == envID {
		s.deps.ui.Emit(frame.Name, frame.Data)
	}
}

// remoteNotifySem bounds concurrent async OS notifications from remote flow events
// so slow Windows toast fallbacks cannot stall remoteclient's callbackQueue dispatcher.
//
//nolint:gochecknoglobals // bounded semaphore for best-effort desktop notifications.
var remoteNotifySem = make(chan struct{}, 4)

func asyncBoundedNotify(fn func(desktop.NotificationRequest)) func(desktop.NotificationRequest) {
	if fn == nil {
		return nil
	}
	return func(req desktop.NotificationRequest) {
		select {
		case remoteNotifySem <- struct{}{}:
			go func() {
				defer func() { <-remoteNotifySem }()
				fn(req)
			}()
		default:
			// Drop excess notification bursts instead of stalling remote event delivery.
		}
	}
}

func (s *EnvironmentService) notifyRemoteFlow(envID string, raw json.RawMessage) {
	var p flowNotifyPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return
	}
	id := "env-" + envID
	if key := flowKey(p); key != "" {
		id += "-" + key
	} else {
		// No run or node: a unique suffix keeps notifications from replacing each other.
		id += "-" + uuid.NewString()[:8]
	}
	s.deps.notify(desktop.NotificationRequest{
		ID:       id,
		Title:    p.Title,
		Subtitle: s.envName(envID) + " · Flows",
		Body:     p.Message,
		Screen:   "flows",
		Source:   "flow",
		Silent:   p.Level != "error",
	})
}

func (s *EnvironmentService) handleResync(envID string, gen *envGen) {
	if !s.live(envID, gen) {
		return
	}
	if s.deps.store.Active() == envID {
		s.deps.ui.Emit(envResyncEvent, map[string]any{"id": envID})
	}
}

// setStatus records a status for a stored environment and tells the UI.
func (s *EnvironmentService) setStatus(id, status, detail string) {
	if _, ok := s.deps.store.Get(id); !ok {
		return
	}
	s.mu.Lock()
	s.states[id] = envState{status: status, detail: detail}
	s.mu.Unlock()
	s.deps.ui.Emit(envStatusEvent, map[string]any{"id": id, "status": status, "detail": detail})
}

func (s *EnvironmentService) envName(id string) string {
	if env, ok := s.deps.store.Get(id); ok {
		return env.Name
	}
	return id
}

func (s *EnvironmentService) localView() EnvironmentView {
	return EnvironmentView{
		ID:     remoteclient.LocalEnvID,
		Name:   envLocalName,
		Status: envStatusLocal,
		Active: s.deps.store.Active() == remoteclient.LocalEnvID,
		Local:  true,
	}
}

func (s *EnvironmentService) view(env remoteclient.Environment) EnvironmentView {
	s.mu.Lock()
	state, hasState := s.states[env.ID]
	conn := s.conns[env.ID]
	s.mu.Unlock()

	status := state.status
	if !hasState || status == "" {
		status = envStatusOffline
	}
	v := EnvironmentView{
		ID:           env.ID,
		Name:         env.Name,
		URL:          env.URL,
		Fingerprint:  env.Fingerprint,
		Status:       status,
		StatusDetail: state.detail,
		Active:       s.deps.store.Active() == env.ID,
	}
	if conn != nil {
		v.ServerVersion = conn.ServerVersion()
	}
	return v
}

// flowNotifyPayload is the data of a remote or local flow-notify event.
type flowNotifyPayload struct {
	Title    string `json:"title"`
	Message  string `json:"message"`
	Level    string `json:"level"`
	RunID    string `json:"run_id"`
	NodeID   string `json:"node_id"`
	RepoPath string `json:"repo_path"`
}

func flowKey(p flowNotifyPayload) string {
	if p.RunID != "" {
		return p.RunID
	}
	return p.NodeID
}

// envRouter decides which engine events reach the frontend. While a remote
// environment is active, local engine events are hidden except desktop-only
// ones. Local flow-notify becomes an OS notification in that case.
type envRouter struct {
	active func() string
	ui     events.Emitter
	notify func(desktop.NotificationRequest)
}

// Emit implements events.Emitter for the local engine's event stream.
func (r *envRouter) Emit(name string, data any) {
	active := r.active()
	if active == remoteclient.LocalEnvID || localOnlyEvent(name) {
		r.ui.Emit(name, data)
	}
	if name != flowNotifyEvent || active == remoteclient.LocalEnvID || r.notify == nil {
		return
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return
	}
	var p flowNotifyPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return
	}
	r.notify(desktop.NotificationRequest{
		ID:       "flow-" + p.RunID + "-" + p.NodeID,
		Title:    p.Title,
		Subtitle: envLocalName + " · Flows",
		Body:     p.Message,
		ThreadID: p.RunID,
		Screen:   "flows",
		Source:   "flow",
		RepoPath: p.RepoPath,
		RunID:    p.RunID,
		Silent:   p.Level != "error",
	})
}

var localOnlyPrefixes = []string{"desktop:", "launcher:", "quickreach:", "env:", "share:", "gui:", "deeplink:"}

var localOnlyNames = map[string]bool{
	"rtk-status-changed":          true,
	"fabrik-notification-clicked": true,
}

// localOnlyEvent reports whether an engine event is desktop-only and must
// reach the frontend even while a remote environment is active.
func localOnlyEvent(name string) bool {
	if localOnlyNames[name] {
		return true
	}
	for _, p := range localOnlyPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// ensureDeviceID returns the persistent device UUID, creating it (0600) once.
// errNoDataDir is what pairing returns when the service has no app data directory. Pairing then refuses rather
// than writing the device id somewhere relative to the working directory.
var errNoDataDir = errors.New("pairing is unavailable: the app data directory is not set")

// deviceID returns this machine's device id, created in the app data directory on first use.
func (s *EnvironmentService) deviceID() (string, error) {
	if s.deps.dataDir == "" {
		return "", errNoDataDir
	}
	return ensureDeviceID(s.deps.dataDir)
}

// globalDirOrEmpty is the app data directory, or empty when it cannot be found.
func globalDirOrEmpty() string {
	dir, err := canvasapi.GlobalDir()
	if err != nil {
		return ""
	}
	return dir
}

func ensureDeviceID(dir string) (string, error) {
	path := filepath.Join(dir, envDeviceIDFile)
	raw, err := os.ReadFile(path)
	if err == nil {
		if id := strings.TrimSpace(string(raw)); id != "" {
			return id, nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("read device id: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create data dir: %w", err)
	}
	id := uuid.NewString()
	if err := os.WriteFile(path, []byte(id+"\n"), 0o600); err != nil {
		return "", fmt.Errorf("write device id: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return "", fmt.Errorf("chmod device id: %w", err)
	}
	return id, nil
}

// displayName uses the trimmed name, or the URL host when empty, capped at 64
// runes. It falls back to "Remote" when both are empty.
func displayName(name, rawURL string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		if u, err := url.Parse(rawURL); err == nil {
			trimmed = u.Hostname()
		}
	}
	if trimmed = clampName(trimmed); trimmed == "" {
		return "Remote"
	}
	return trimmed
}

func clampName(name string) string {
	runes := []rune(strings.TrimSpace(name))
	if len(runes) > envNameMaxRunes {
		runes = runes[:envNameMaxRunes]
	}
	return strings.TrimSpace(string(runes))
}

// parseInvokeArgs decodes a JSON array of arguments. Empty or "null" means none.
func parseInvokeArgs(argsJSON string) ([]json.RawMessage, error) {
	trimmed := strings.TrimSpace(argsJSON)
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var args []json.RawMessage
	if err := json.Unmarshal([]byte(trimmed), &args); err != nil {
		return nil, fmt.Errorf("args must be a JSON array: %w", err)
	}
	return args, nil
}
