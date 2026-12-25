package remoteserver

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const (
	maxPairBodyBytes  = 64 << 10
	maxFrameBytes     = 32 << 20
	readHeaderTimeout = 10 * time.Second
	// idleTimeout closes idle keep-alive connections. It does not affect
	// hijacked WebSockets, which have their own ping and hello timers.
	idleTimeout      = 60 * time.Second
	pairReadTimeout  = 10 * time.Second
	shutdownTimeout  = 5 * time.Second
	serverIDFileName = "server-id"
)

// Deps are the services a Server exposes. Dispatcher and Broadcaster are required.
type Deps struct {
	Dispatcher  *Dispatcher
	Broadcaster *Broadcaster
	PathArgs    PathArgs
	AppVersion  string
	// Access classifies every remote method. A method missing from it is denied.
	Access AccessTable
	// Resolver maps resource ids to their owning repo. Required.
	Resolver Resolver
	// ResultFilters bounds every ScopeFiltered method's result. A filtered method with no filter is denied.
	ResultFilters map[string]ResultFilter
	// EventScoper attributes events to projects. Nil leaves every event unattributable.
	EventScoper EventScoper
	// Clock returns the current time for the per-connection repo memo. Nil means time.Now.
	Clock func() time.Time
	// Approver is told about pair requests that wait for the user's decision. Nil disables approval:
	// POST /v1/pair/request answers 501 approval_unavailable. It is set at New, so the approver must exist
	// before the server does; it may hold a pointer to the server and call DecidePairRequest later.
	Approver Approver
	// ConsolePair, when set on a headless server (Approver == nil), is called when a client posts
	// /v1/pair/request. The server generates a single-use pair code using ConsolePairPreset (defaulting to
	// work) and passes it to ConsolePair so the operator can read it from server/container logs. The code is
	// never returned over HTTP and never written to audit.log.
	ConsolePair       func(req ConsolePairNotice)
	ConsolePairPreset string // optional: "full", "work", or "view"; empty => defaultPairPermissions()
	// HeadlessPairWithCode makes POST /v1/pair/request issue a linked fbk- pair
	// code and 6-digit PAKE short code (using ConsolePairPreset, default work)
	// bound to the device ID, hand them to Approver with the SAS, and answer
	// with short_code_available and code_logged true. It has no effect without
	// an Approver (the ConsolePair path applies instead).
	HeadlessPairWithCode bool
	// EnableControlIPC starts a loopback-only HTTP control server on
	// 127.0.0.1:0 and writes <dir>/control.json (0600) with its address and
	// bearer secret, so a CLI or container operator can list and decide pair
	// requests locally.
	EnableControlIPC bool
}

// now is the server's clock.
func (s *Server) now() time.Time {
	if s.deps.Clock != nil {
		return s.deps.Clock()
	}
	return time.Now()
}

// scopeOf returns the attribution of ev. The scoper runs once per event: every subscriber and every replay
// shares the cached result.
func (s *Server) scopeOf(ev Event) (repo string, global bool, err error) {
	if s.deps.EventScoper == nil {
		return "", false, nil
	}
	sc := ev.scope
	if sc == nil {
		sc = &eventScope{}
	}
	sc.scopeOnce.Do(func() {
		sc.repo, sc.global, sc.err = s.deps.EventScoper(ev.Name, ev.Data)
	})
	return sc.repo, sc.global, sc.err
}

// pairRequest is the body of POST /v1/pair. Proof is CodeProof(code, fingerprint). A raw code field is refused.
type pairRequest struct {
	Code       *string `json:"code"`
	Proof      string  `json:"proof"`
	DeviceName string  `json:"device_name"`
	DeviceID   string  `json:"device_id"`
}

// pairResponse is the 200 body of POST /v1/pair. Token is shown once.
type pairResponse struct {
	Token    string       `json:"token"`
	Device   PublicDevice `json:"device"`
	ServerID string       `json:"server_id"`
}

// Server serves the remote API over TLS: pairing over HTTP POST and calls over
// a WebSocket. Create it with New and start it with Start.
type Server struct {
	dir         string
	cfg         Config
	deps        Deps
	tlsConf     *tls.Config
	fingerprint string
	serverID    string
	bootID      string
	devices     *DeviceStore
	pairs       *PairCodes
	approvals   approvalState
	pake        pakeState
	audit       *Audit
	guard       *PathGuard

	// wg counts live WebSocket handlers so Close can wait for their cleanup.
	wg sync.WaitGroup

	mu       sync.Mutex
	started  bool
	closed   bool
	listener net.Listener
	httpSrv  *http.Server
	stop     chan struct{}

	// Local control IPC (Deps.EnableControlIPC). Nil/empty while disabled.
	controlSrv    *http.Server
	controlLn     net.Listener
	controlSecret string
	controlAddr   string

	// conns indexes live connections by device ID for revocation.
	conns map[string]map[*conn]struct{}
	// tunnels indexes live port-forward tunnels by device ID for revocation and Close.
	tunnels map[string]map[*tunnel]struct{}

	// portWatcher polls listening TCP ports while an authorized client is connected. Nil before start.
	portWatcher *PortWatcher

	// discovery holds the running discovery responders (IPv4, and IPv6 when available). discoveryActive is
	// true while the IPv4 responder runs. discoveryReply builds this server's reply once its TCP listener is up.
	discovery       []*Responder
	discoveryActive bool
	discoveryReply  func() DiscoveryReply

	// onConnsChanged runs after a connection registers or unregisters. Nil when nothing listens.
	onConnsChanged func()
}

// New opens the certificate, server ID, device store, pair codes, audit log and
// path guard in dir. It does not listen; call Start for that.
func New(dir string, cfg Config, deps Deps) (*Server, error) {
	if deps.Dispatcher == nil {
		return nil, errors.New("remoteserver: dispatcher is required")
	}
	if deps.Broadcaster == nil {
		return nil, errors.New("remoteserver: broadcaster is required")
	}
	if deps.Access == nil {
		return nil, errors.New("remoteserver: access table is required")
	}
	if deps.Resolver == nil {
		return nil, errors.New("remoteserver: resolver is required")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create server dir: %w", err)
	}
	if cfg.AdvertiseAddr != "" {
		if err := ValidateListenAddr(cfg.AdvertiseAddr); err != nil {
			return nil, fmt.Errorf("advertise address: %w", err)
		}
	}

	var hosts []string
	if host, _, _, err := ResolveListenAddr(cfg.Addr); err == nil {
		hosts = append(hosts, host)
	}
	if cfg.AdvertiseAddr != "" {
		if host, _, _, err := ResolveListenAddr(cfg.AdvertiseAddr); err == nil {
			hosts = append(hosts, host)
		}
	}
	cert, fp, err := LoadOrCreateCert(dir, hosts)
	if err != nil {
		return nil, fmt.Errorf("load certificate: %w", err)
	}
	serverID, err := loadOrCreateServerID(dir)
	if err != nil {
		return nil, err
	}
	bootID, err := newBootID()
	if err != nil {
		return nil, err
	}
	devices, err := OpenDeviceStore(dir)
	if err != nil {
		return nil, fmt.Errorf("open devices: %w", err)
	}
	guard, err := NewPathGuard(cfg.Roots)
	if err != nil {
		return nil, fmt.Errorf("path guard: %w", err)
	}
	audit, err := OpenAudit(dir)
	if err != nil {
		return nil, fmt.Errorf("open audit log: %w", err)
	}
	pairs := OpenPairCodes(dir)
	pairs.SetAudit(audit)

	return &Server{
		dir:         dir,
		cfg:         cfg,
		deps:        deps,
		tlsConf:     ServerTLSConfig(cert),
		fingerprint: fp,
		serverID:    serverID,
		bootID:      bootID,
		devices:     devices,
		pairs:       pairs,
		approvals:   approvalState{pending: make(map[string]*pairApproval), denied: make(map[string]time.Time)},
		pake:        pakeState{sessions: make(map[string]*pakeSession)},
		audit:       audit,
		guard:       guard,
		stop:        make(chan struct{}),
		conns:       make(map[string]map[*conn]struct{}),
		tunnels:     make(map[string]map[*tunnel]struct{}),
	}, nil
}

// Start validates cfg.Addr and begins serving in the background. It returns
// once the listener is open. A bare-IP address binds a random free port; Addr
// then reports it, and the caller saves it. Peers outside the allowlist are
// dropped before the TLS handshake. If ctx is done, the server closes.
func (s *Server) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkNotStartedLocked(); err != nil {
		return err
	}
	if err := ValidateListenAddr(s.cfg.Addr); err != nil {
		return err
	}
	host, port, _, err := ResolveListenAddr(s.cfg.Addr)
	if err != nil {
		return err
	}
	addr := net.JoinHostPort(host, port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if port != "0" {
			return fmt.Errorf("listen %s: port %s is unavailable (another program may use it): %w", addr, port, err)
		}
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	return s.serveLocked(ctx, ln)
}

// Serve serves the remote API on ln in the background and returns once it is
// running. Unlike Start, it does not call net.Listen, so the caller can bind
// port 0 and keep the listener open with no release-and-rebind window. ln must
// be a TCP listener on an allowed IP. Serve takes ownership of ln and closes it
// on error. Addr and URL report ln's address.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkNotStartedLocked(); err != nil {
		_ = ln.Close()
		return err
	}
	return s.serveLocked(ctx, ln)
}

// checkNotStartedLocked reports why the server cannot start. Caller holds mu.
func (s *Server) checkNotStartedLocked() error {
	if s.closed {
		return errors.New("remoteserver: server is closed")
	}
	if s.started {
		return errors.New("remoteserver: server already started")
	}
	return nil
}

// serveLocked wraps ln with the peer filter and starts serving TLS on it. It
// closes ln on error. Caller holds mu.
func (s *Server) serveLocked(ctx context.Context, ln net.Listener) error {
	tcp, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		_ = ln.Close()
		return errors.New("remoteserver: listener is not a TCP listener")
	}
	if !AllowedIP(tcp.IP) {
		_ = ln.Close()
		return errors.New(errBindPolicy)
	}
	filtered := newFilterListener(ln, AllowedPeer, func(addr string) {
		s.audit.Log("peer_refused", map[string]any{"ip": peerIP(addr)})
	})
	if s.deps.EnableControlIPC {
		if err := s.startControlLocked(); err != nil {
			_ = filtered.Close()
			return err
		}
	}
	srv := &http.Server{
		Handler:           s.routes(),
		TLSConfig:         s.tlsConf,
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
	}
	s.listener = filtered
	s.httpSrv = srv
	s.started = true
	s.discoveryReply = s.discoveryReplyFor(tcp)
	s.startDiscoveryLocked()
	s.portWatcher = startPortWatcher(s)

	go func() {
		_ = srv.Serve(tls.NewListener(filtered, s.tlsConf))
	}()
	go func() {
		select {
		case <-ctx.Done():
			_ = s.Close()
		case <-s.stop:
		}
	}()
	return nil
}

// routes maps /v1/pair, /v1/pair/request, /v1/pair/request/{id} and /v1/ws. Every other path is a 404.
func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/pair", s.handlePair)
	mux.HandleFunc("/v1/pair/request", s.handlePairRequest)
	mux.HandleFunc("/v1/pair/request/", s.handlePairPoll)
	mux.HandleFunc("/v1/pair/pake/start", s.handlePakeStart)
	mux.HandleFunc("/v1/pair/pake/finish", s.handlePakeFinish)
	mux.HandleFunc("/v1/ws", s.handleWS)
	mux.HandleFunc("/v1/tunnel", s.handleTunnel)
	return mux
}

func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	ip := peerIP(r.RemoteAddr)
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	setPairReadDeadline(w)
	r.Body = http.MaxBytesReader(w, r.Body, maxPairBodyBytes)
	var req pairRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		status := http.StatusBadRequest
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			status = http.StatusRequestEntityTooLarge
		}
		s.audit.Log("pair_fail", map[string]any{"ip": ip, "status": status})
		http.Error(w, http.StatusText(status), status)
		return
	}

	if req.Code != nil {
		s.audit.Log("pair_fail", map[string]any{"ip": ip, "status": http.StatusBadRequest})
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": rawCodeRefusal})
		return
	}
	token, dev, err := s.pairs.RedeemProof(req.Proof, req.DeviceName, req.DeviceID, ip, s.fingerprint, s.now(), s.devices)
	if err != nil {
		status := pairErrorStatus(err)
		if status == http.StatusInternalServerError {
			log.Printf("remoteserver: pair: %v", err)
		}
		s.audit.Log("pair_fail", map[string]any{"ip": ip, "status": status})
		http.Error(w, http.StatusText(status), status)
		return
	}

	s.audit.Log("pair_ok", map[string]any{"ip": ip, "device_id": dev.ID})
	s.cancelPendingApprovalForDevice(dev.ID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(pairResponse{
		Token:    token,
		Device:   publicDevice(dev),
		ServerID: s.serverID,
	})
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	ip := peerIP(r.RemoteAddr)
	dev, ok := s.authenticate(r.Header.Get("Authorization"))
	if !ok {
		s.audit.Log("auth_fail", map[string]any{"ip": ip})
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}
	if !s.beginConn() {
		http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
		return
	}
	defer s.wg.Done()

	s.devices.Touch(dev.ID, ip, time.Now())
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		// Accept has already written the HTTP error response.
		return
	}
	ws.SetReadLimit(maxFrameBytes)

	s.audit.Log("connect", map[string]any{"device_id": dev.ID, "ip": ip})
	c := newConn(s, ws, dev, bearerFrom(r.Header.Get("Authorization")), ip)
	c.run()
	s.audit.Log("disconnect", map[string]any{"device_id": dev.ID, "ip": ip})
}

// authenticate returns the device that owns the bearer token in header.
func (s *Server) authenticate(header string) (Device, bool) {
	token := bearerFrom(header)
	if token == "" {
		return Device{}, false
	}
	return s.devices.Verify(token)
}

// beginConn registers a WebSocket handler with the shutdown wait group. It
// returns false once Close has started. Each true return must be paired with wg.Done.
func (s *Server) beginConn() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.wg.Add(1)
	return true
}

// register indexes c by device so RevokeDevice can reach it. It returns false
// if the server is closing.
func (s *Server) register(c *conn) bool {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return false
	}
	id := c.dev.ID
	set := s.conns[id]
	if set == nil {
		set = make(map[*conn]struct{})
		s.conns[id] = set
	}
	c.since = s.now()
	set[c] = struct{}{}
	hook := s.onConnsChanged
	s.mu.Unlock()
	if hook != nil {
		hook()
	}
	return true
}

func (s *Server) unregister(c *conn) {
	s.mu.Lock()
	id := c.dev.ID
	if set := s.conns[id]; set != nil {
		delete(set, c)
		if len(set) == 0 {
			delete(s.conns, id)
		}
	}
	hook := s.onConnsChanged
	s.mu.Unlock()
	if hook != nil {
		hook()
	}
}

// ConnectedDevice is a paired device with at least one live connection. A device with several connections
// appears once: Since is its earliest connection, and IP and Name come from its most recent one.
type ConnectedDevice struct {
	DeviceID string    `json:"device_id"`
	Name     string    `json:"name"`
	IP       string    `json:"ip"`
	Since    time.Time `json:"since"`
}

// ConnectedDevices lists the devices with live connections, sorted by name. It is never nil.
func (s *Server) ConnectedDevices() []ConnectedDevice {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ConnectedDevice, 0, len(s.conns))
	for id, set := range s.conns {
		entry := ConnectedDevice{DeviceID: id}
		var newest time.Time
		first := true
		for c := range set {
			if first || c.since.Before(entry.Since) {
				entry.Since = c.since
			}
			if first || c.since.After(newest) {
				newest = c.since
				entry.IP = c.ip
				entry.Name = c.dev.Name
			}
			first = false
		}
		out = append(out, entry)
	}
	slices.SortFunc(out, func(a, b ConnectedDevice) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.DeviceID, b.DeviceID)
	})
	return out
}

// OnConnectionsChanged sets fn to run after a connection registers or unregisters. fn runs on the goroutine
// that made the change with no server lock held. It must not block on anything Close may hold. If connections
// are already live when fn is set, it runs once in the background so the listener starts from the current state.
func (s *Server) OnConnectionsChanged(fn func()) {
	s.mu.Lock()
	s.onConnsChanged = fn
	live := 0
	for _, set := range s.conns {
		live += len(set)
	}
	s.mu.Unlock()
	if fn != nil && live > 0 {
		go fn()
	}
}

// Addr returns the actual listener address, or "" before Start.
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}

// AdvertiseAddr returns the address clients should use: cfg.AdvertiseAddr when set, otherwise the listener
// address. A bare advertised IP reuses the bound TCP port, so a container can advertise its Tailscale/LAN host
// while binding an internal address.
func (s *Server) AdvertiseAddr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.advertiseAddrLocked()
}

// advertiseAddrLocked is AdvertiseAddr with s.mu held.
func (s *Server) advertiseAddrLocked() string {
	bound := ""
	if s.listener != nil {
		bound = s.listener.Addr().String()
	}
	return resolveAdvertiseAddr(s.cfg.AdvertiseAddr, bound)
}

// resolveAdvertiseAddr returns adv with a bare-IP (or port 0) address replaced by the bound port.
func resolveAdvertiseAddr(adv, bound string) string {
	if adv == "" {
		return bound
	}
	host, port, persist, err := ResolveListenAddr(adv)
	if err != nil {
		return adv
	}
	if !persist && port != "0" {
		return net.JoinHostPort(host, port)
	}
	_, boundPort, err := net.SplitHostPort(bound)
	if err != nil || boundPort == "" {
		return adv
	}
	return net.JoinHostPort(host, boundPort)
}

// listenPort returns the bound TCP port, or 0 before Start.
func (s *Server) listenPort() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return 0
	}
	if tcp, ok := s.listener.Addr().(*net.TCPAddr); ok {
		return tcp.Port
	}
	return 0
}

// URL is the WebSocket base URL clients connect to, "wss://host:port".
func (s *Server) URL() string {
	return "wss://" + s.AdvertiseAddr()
}

// Fingerprint is the lowercase hex SHA-256 of the server certificate.
func (s *Server) Fingerprint() string {
	return s.fingerprint
}

// PairLink builds the fabrik://pair link that a client opens to pair.
func (s *Server) PairLink(code string) string {
	return BuildPairLink(s.URL(), s.Fingerprint(), code)
}

// BuildPairLink formats the fabrik://pair link for a server at wssURL with the
// given certificate fingerprint and pair code.
func BuildPairLink(wssURL, fingerprint, code string) string {
	return fmt.Sprintf("fabrik://pair?u=%s&fp=%s&c=%s",
		url.QueryEscape(wssURL), fingerprint, url.QueryEscape(code))
}

// CreatePairCode issues a single-use pair code valid for ten minutes. The device
// it pairs gets the work preset.
func (s *Server) CreatePairCode() (string, time.Time, error) {
	return s.pairs.Create(time.Now(), defaultPairPermissions())
}

// Devices lists the paired devices without token material.
func (s *Server) Devices() []PublicDevice {
	return s.devices.List()
}

// SetDevicePermissions replaces the permissions of the device with the given ID. p is normalized first, and
// a live connection of that device applies the change to its next event or call.
func (s *Server) SetDevicePermissions(id string, p Permissions) (PublicDevice, error) {
	return s.devices.SetPermissions(id, p)
}

// RevokeDevice removes a device and closes its live sockets and tunnels with bye revoked.
func (s *Server) RevokeDevice(id string) error {
	if err := s.devices.Revoke(id); err != nil {
		return err
	}
	s.mu.Lock()
	live := make([]*conn, 0, len(s.conns[id]))
	for c := range s.conns[id] {
		live = append(live, c)
	}
	tunnels := make([]*tunnel, 0, len(s.tunnels[id]))
	for t := range s.tunnels[id] {
		tunnels = append(tunnels, t)
	}
	s.mu.Unlock()
	for _, t := range tunnels {
		t.terminate()
	}
	for _, c := range live {
		go c.terminate(ByeRevoked, websocket.StatusPolicyViolation)
	}
	return nil
}

// Close sends bye shutdown to every connection, stops the HTTP server and closes
// the audit log. It is idempotent.
func (s *Server) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	close(s.stop)
	s.stopDiscoveryLocked()
	watcher := s.portWatcher
	s.portWatcher = nil
	httpSrv := s.httpSrv
	controlSrv := s.controlSrv
	controlLn := s.controlLn
	controlSecret := s.controlSecret
	s.controlSrv = nil
	s.controlLn = nil
	s.controlSecret = ""
	live := make([]*conn, 0)
	for _, set := range s.conns {
		for c := range set {
			live = append(live, c)
		}
	}
	tunnels := make([]*tunnel, 0)
	for _, set := range s.tunnels {
		for t := range set {
			tunnels = append(tunnels, t)
		}
	}
	s.mu.Unlock()

	if watcher != nil {
		watcher.stop()
	}
	for _, t := range tunnels {
		t.terminate()
	}

	var firstErr error
	for _, srv := range []*http.Server{httpSrv, controlSrv} {
		if err := shutdownHTTP(srv); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if controlLn != nil {
		_ = controlLn.Close()
	}
	if controlSecret != "" {
		removeControlFile(filepath.Join(s.dir, controlFileName), controlSecret)
	}

	var wg sync.WaitGroup
	for _, c := range live {
		wg.Add(1)
		go func(c *conn) {
			defer wg.Done()
			c.terminate(ByeShutdown, websocket.StatusGoingAway)
		}(c)
	}
	wg.Wait()

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(shutdownTimeout):
	}

	if err := s.audit.Close(); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}

// shutdownHTTP lets running requests finish within shutdownTimeout and then cuts off what is left. Reaching the
// limit is not an error: net/http also waits for connections that never sent a request. A nil srv is a no-op.
func shutdownHTTP(srv *http.Server) error {
	if srv == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	err := srv.Shutdown(ctx)
	if err == nil {
		return nil
	}
	closeErr := srv.Close()
	if errors.Is(err, context.DeadlineExceeded) {
		return closeErr
	}
	return err
}

// filterListener drops connections whose peer is refused by allow before they
// reach TLS or HTTP. refused is told each dropped peer's address.
type filterListener struct {
	net.Listener
	allow   func(remoteAddr string) bool
	refused func(remoteAddr string)
}

func newFilterListener(inner net.Listener, allow func(string) bool, refused func(string)) net.Listener {
	return &filterListener{Listener: inner, allow: allow, refused: refused}
}

// Accept returns the next allowed connection. Refused connections are closed
// and skipped without returning an error.
func (l *filterListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		addr := c.RemoteAddr().String()
		if l.allow(addr) {
			return c, nil
		}
		if l.refused != nil {
			l.refused(addr)
		}
		_ = c.Close()
	}
}

// loadOrCreateServerID returns the persistent 16-byte server ID in dir/server-id,
// creating it on first use.
func loadOrCreateServerID(dir string) (string, error) {
	path := filepath.Join(dir, serverIDFileName)
	raw, err := os.ReadFile(path)
	if err == nil {
		if id := strings.TrimSpace(string(raw)); isServerID(id) {
			return id, nil
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("read server id: %w", err)
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate server id: %w", err)
	}
	id := hex.EncodeToString(buf)
	if err := writeFileAtomic(path, []byte(id+"\n"), 0o600); err != nil {
		return "", fmt.Errorf("write server id: %w", err)
	}
	return id, nil
}

// newBootID returns a random 16-byte hex ID that is fresh for every Server instance.
func newBootID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate boot id: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

func isServerID(s string) bool {
	if len(s) != 32 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// bearerFrom returns the token from an "Authorization: Bearer <token>" header, or "".
func bearerFrom(header string) string {
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return ""
	}
	return strings.TrimSpace(header[len(prefix):])
}

// peerIP returns the host part of a "host:port" address.
func peerIP(remote string) string {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		return remote
	}
	return host
}

func publicDevice(d Device) PublicDevice {
	return publicDeviceView(d)
}

func pairErrorStatus(err error) int {
	switch {
	case errors.Is(err, ErrPairRateLimited):
		return http.StatusTooManyRequests
	case errors.Is(err, ErrPairInvalid):
		return http.StatusForbidden
	default:
		return http.StatusInternalServerError
	}
}
