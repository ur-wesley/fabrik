package remoteclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

const (
	// tunnelReadLimit is the largest WebSocket message a tunnel peer may send.
	tunnelReadLimit = 1 << 20
	// tunnelCopyBuffer is the io.CopyBuffer chunk size in each direction.
	tunnelCopyBuffer = 32 << 10
	// tunnelDialTimeout bounds one tunnel WebSocket upgrade.
	tunnelDialTimeout = 10 * time.Second
	// tunnelLoopback is the IPv4 loopback a forward targets and reports to the UI.
	tunnelLoopback = "127.0.0.1"
	// tunnelLoopbackV6 is the IPv6 loopback: many dev servers (Vite, Next, Node 17+) listen on it only.
	tunnelLoopbackV6 = "::1"
	// tunnelLoopbackAuto asks the remote server to probe both loopback families.
	tunnelLoopbackAuto = "auto"
)

// ErrForwardNotFound is returned when no forward exists for an environment and remote port.
var ErrForwardNotFound = errors.New("port forward not found")

// ErrTunnelHost is returned for a remote host that is not loopback.
var ErrTunnelHost = errors.New("tunnel host must be auto, 127.0.0.1 or ::1")

// tunnelHostParam maps a requested remote host onto the tunnel's host query parameter. An empty host and "auto"
// both mean "probe both loopback families", which is sent as no parameter at all: a server that predates auto
// then keeps its 127.0.0.1 default instead of refusing an unknown value.
func tunnelHostParam(remoteHost string) (string, error) {
	switch remoteHost {
	case "", tunnelLoopbackAuto:
		return "", nil
	case tunnelLoopback, tunnelLoopbackV6:
		return remoteHost, nil
	default:
		return "", ErrTunnelHost
	}
}

// closeWriteHalf shuts down conn's write side when it has one, leaving its read side open. It reports whether the
// half-close applied; a WebSocket net.Conn has no half-close.
func closeWriteHalf(conn net.Conn) bool {
	cw, ok := conn.(interface{ CloseWrite() error })
	return ok && cw.CloseWrite() == nil
}

// TunnelDialFunc opens one tunnel stream to a remote loopback port. Tests inject a fake.
type TunnelDialFunc func(ctx context.Context, env Environment, token string, remotePort int, remoteHost string) (net.Conn, error)

// ForwardedPort is one remote port forwarded to a loopback listener on this machine.
type ForwardedPort struct {
	EnvID       string    `json:"env_id"`
	RemotePort  int       `json:"remote_port"`
	RemoteHost  string    `json:"remote_host"`
	LocalPort   int       `json:"local_port"`
	LocalURL    string    `json:"local_url"`
	Label       string    `json:"label,omitempty"`
	Auto        bool      `json:"auto,omitempty"`
	ActiveConns int       `json:"active_conns"`
	LastError   string    `json:"last_error,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// DialTunnel opens one authenticated binary WebSocket to env's /v1/tunnel endpoint and adapts it to a net.Conn.
// The tunnel is pinned to the environment certificate and can only target loopback on the remote host.
func DialTunnel(ctx context.Context, env Environment, token string, remotePort int, remoteHost string) (net.Conn, error) {
	if remotePort < 1 || remotePort > 65535 {
		return nil, fmt.Errorf("tunnel port %d out of range", remotePort)
	}
	host, err := tunnelHostParam(remoteHost)
	if err != nil {
		return nil, err
	}

	base, err := url.Parse(env.URL)
	if err != nil {
		return nil, fmt.Errorf("tunnel url: %w", err)
	}
	u := *base
	u.Path = "/v1/tunnel"
	q := u.Query()
	q.Set("port", strconv.Itoa(remotePort))
	if host == "" {
		q.Del("host")
	} else {
		q.Set("host", host)
	}
	u.RawQuery = q.Encode()

	tr := &http.Transport{
		TLSClientConfig: remoteserver.PinnedClientTLSConfig(env.Fingerprint),
		DialContext:     baseDialContext,
	}
	dctx, cancel := context.WithTimeout(ctx, tunnelDialTimeout)
	defer cancel()
	ws, resp, err := websocket.Dial(dctx, u.String(), &websocket.DialOptions{
		HTTPClient: &http.Client{Transport: tr},
		HTTPHeader: http.Header{"Authorization": []string{"Bearer " + token}},
	})
	if err != nil {
		tr.CloseIdleConnections()
		if resp != nil {
			return nil, fmt.Errorf("tunnel port %d: %s", remotePort, http.StatusText(resp.StatusCode))
		}
		return nil, fmt.Errorf("tunnel: %w", err)
	}

	ws.SetReadLimit(tunnelReadLimit)
	conn := websocket.NetConn(ctx, ws, websocket.MessageBinary)
	// NetConn disables the read limit; set it again after adapting.
	ws.SetReadLimit(tunnelReadLimit)
	return &tunnelConn{Conn: conn, transport: tr}, nil
}

// tunnelConn closes its WebSocket net.Conn and then releases the per-tunnel transport's idle connections.
type tunnelConn struct {
	net.Conn
	transport *http.Transport
	once      sync.Once
	err       error
}

func (c *tunnelConn) Close() error {
	c.once.Do(func() {
		c.err = c.Conn.Close()
		c.transport.CloseIdleConnections()
	})
	return c.err
}

// portForward is one live forward: a loopback listener plus its bridged connections.
type portForward struct {
	env        Environment
	token      string
	remotePort int
	// remoteHost is the loopback host reported to the UI.
	remoteHost string
	// dialHost is the host query sent with each tunnel. It is empty, which asks the server to probe both
	// loopback families, so a service that listens on ::1 only is reached too.
	dialHost string

	ln     net.Listener
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu        sync.Mutex
	label     string
	auto      bool
	createdAt time.Time
	conns     map[net.Conn]struct{}
	active    int
	lastError string
	stopped   bool
}

// snapshot copies the public state of the forward.
func (f *portForward) snapshot() ForwardedPort {
	f.mu.Lock()
	defer f.mu.Unlock()
	port := f.ln.Addr().(*net.TCPAddr).Port
	return ForwardedPort{
		EnvID:       f.env.ID,
		RemotePort:  f.remotePort,
		RemoteHost:  f.remoteHost,
		LocalPort:   port,
		LocalURL:    fmt.Sprintf("http://127.0.0.1:%d", port),
		Label:       f.label,
		Auto:        f.auto,
		ActiveConns: f.active,
		LastError:   f.lastError,
		CreatedAt:   f.createdAt,
	}
}

// close stops the listener and every bridged connection, then waits for the forward's goroutines.
func (f *portForward) close() {
	f.mu.Lock()
	if f.stopped {
		f.mu.Unlock()
		return
	}
	f.stopped = true
	conns := make([]net.Conn, 0, len(f.conns))
	for c := range f.conns {
		conns = append(conns, c)
	}
	f.conns = nil
	f.mu.Unlock()

	f.cancel()
	if f.ln != nil {
		_ = f.ln.Close()
	}
	for _, c := range conns {
		_ = c.Close()
	}
	f.wg.Wait()
}

// serve accepts local connections until the listener closes.
func (f *portForward) serve(m *PortForwardManager) {
	defer f.wg.Done()
	for {
		local, err := f.ln.Accept()
		if err != nil {
			return
		}
		f.mu.Lock()
		if f.stopped {
			f.mu.Unlock()
			_ = local.Close()
			return
		}
		f.wg.Add(1)
		f.mu.Unlock()
		go func() {
			defer f.wg.Done()
			f.bridge(m, local)
		}()
	}
}

// bridge dials one tunnel for a local connection and pipes both directions until either side ends.
func (f *portForward) bridge(m *PortForwardManager, local net.Conn) {
	if !f.track(local) {
		_ = local.Close()
		return
	}
	remote, err := m.dialTunnel(f.ctx, f.env, f.token, f.remotePort, f.dialHost)
	if err != nil {
		f.untrack(local)
		_ = local.Close()
		f.setLastError(err.Error(), m)
		return
	}
	if !f.track(remote) {
		f.untrack(local)
		_ = local.Close()
		_ = remote.Close()
		return
	}
	f.opened(m)
	defer func() {
		_ = local.Close()
		_ = remote.Close()
		f.untrack(local)
		f.untrack(remote)
		f.closed(m)
	}()

	upload := make(chan error, 1)
	download := make(chan error, 1)
	go func() {
		buf := make([]byte, tunnelCopyBuffer)
		_, err := io.CopyBuffer(remote, local, buf)
		upload <- err
	}()
	go func() {
		buf := make([]byte, tunnelCopyBuffer)
		_, err := io.CopyBuffer(local, remote, buf)
		download <- err
	}()

	select {
	case err := <-upload:
		if err == nil {
			// The local client half-closed its write side. Keep the reverse copy running so a delayed or
			// half-closed response still arrives whole.
			closeWriteHalf(remote)
			select {
			case <-download:
			case <-f.ctx.Done():
			}
			return
		}
		_ = local.Close()
		_ = remote.Close()
		<-download
	case <-download:
		_ = local.Close()
		_ = remote.Close()
		<-upload
	}
}

// track records a connection for prompt shutdown. It reports false once the forward has stopped.
func (f *portForward) track(c net.Conn) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stopped {
		return false
	}
	if f.conns == nil {
		f.conns = map[net.Conn]struct{}{}
	}
	f.conns[c] = struct{}{}
	return true
}

// untrack drops a connection from the shutdown set.
func (f *portForward) untrack(c net.Conn) {
	f.mu.Lock()
	delete(f.conns, c)
	f.mu.Unlock()
}

// opened clears the last dial error and counts a live bridged connection.
func (f *portForward) opened(m *PortForwardManager) {
	f.mu.Lock()
	f.lastError = ""
	f.active++
	f.mu.Unlock()
	m.fireChange(f.env.ID)
}

// closed counts one bridged connection out.
func (f *portForward) closed(m *PortForwardManager) {
	f.mu.Lock()
	if f.active > 0 {
		f.active--
	}
	f.mu.Unlock()
	m.fireChange(f.env.ID)
}

// setLastError records a failed tunnel dial and reports a change once.
func (f *portForward) setLastError(msg string, m *PortForwardManager) {
	f.mu.Lock()
	changed := f.lastError != msg
	f.lastError = msg
	f.mu.Unlock()
	if changed {
		m.fireChange(f.env.ID)
	}
}

// PortForwardManager owns every active port forward. Its zero value is not usable; call NewPortForwardManager.
type PortForwardManager struct {
	dialTunnel TunnelDialFunc
	onChange   func(envID string)
	now        func() time.Time

	mu       sync.Mutex
	forwards map[string]map[int]*portForward
	closed   bool
}

// NewPortForwardManager returns a manager. A nil dialTunnel uses DialTunnel; a nil onChange is ignored.
func NewPortForwardManager(dialTunnel TunnelDialFunc, onChange func(envID string)) *PortForwardManager {
	if dialTunnel == nil {
		dialTunnel = DialTunnel
	}
	if onChange == nil {
		onChange = func(string) {}
	}
	return &PortForwardManager{
		dialTunnel: dialTunnel,
		onChange:   onChange,
		now:        time.Now,
		forwards:   map[string]map[int]*portForward{},
	}
}

// Start forwards env's remote loopback port to a local loopback listener. A zero preferredLocalPort tries the
// remote port number first and falls back to an OS-assigned port. Starting the same (env, remotePort) twice is
// idempotent and may update the label.
func (m *PortForwardManager) Start(env Environment, token string, remotePort, preferredLocalPort int, label string, auto bool) (ForwardedPort, error) {
	if remotePort < 1 || remotePort > 65535 {
		return ForwardedPort{}, fmt.Errorf("remote port %d out of range", remotePort)
	}
	if preferredLocalPort < 0 || preferredLocalPort > 65535 {
		return ForwardedPort{}, fmt.Errorf("local port %d out of range", preferredLocalPort)
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return ForwardedPort{}, errors.New("port forward manager is closed")
	}
	if existing := m.forwards[env.ID][remotePort]; existing != nil {
		existing.mu.Lock()
		labelChanged := label != "" && existing.label != label
		if labelChanged {
			existing.label = label
		}
		existing.mu.Unlock()
		snap := existing.snapshot()
		m.mu.Unlock()
		if labelChanged {
			m.fireChange(env.ID)
		}
		return snap, nil
	}

	ln, _, err := bindLoopback(preferredLocalPort, remotePort)
	if err != nil {
		m.mu.Unlock()
		return ForwardedPort{}, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	f := &portForward{
		env:        env,
		token:      token,
		remotePort: remotePort,
		remoteHost: tunnelLoopback,
		dialHost:   tunnelLoopbackAuto,
		ln:         ln,
		ctx:        ctx,
		cancel:     cancel,
		label:      label,
		auto:       auto,
		createdAt:  m.now().UTC(),
		conns:      map[net.Conn]struct{}{},
	}
	if m.forwards[env.ID] == nil {
		m.forwards[env.ID] = map[int]*portForward{}
	}
	m.forwards[env.ID][remotePort] = f
	f.wg.Add(1)
	go f.serve(m)
	m.mu.Unlock()

	m.fireChange(env.ID)
	return f.snapshot(), nil
}

// Stop tears down one forward. Unknown forwards are a no-op.
func (m *PortForwardManager) Stop(envID string, remotePort int) error {
	m.mu.Lock()
	set := m.forwards[envID]
	f := set[remotePort]
	if f != nil {
		delete(set, remotePort)
		if len(set) == 0 {
			delete(m.forwards, envID)
		}
	}
	m.mu.Unlock()
	if f == nil {
		return nil
	}
	f.close()
	m.fireChange(envID)
	return nil
}

// StopEnv tears down every forward for one environment.
func (m *PortForwardManager) StopEnv(envID string) {
	m.mu.Lock()
	set := m.forwards[envID]
	delete(m.forwards, envID)
	m.mu.Unlock()
	if len(set) == 0 {
		return
	}
	for _, f := range set {
		f.close()
	}
	m.fireChange(envID)
}

// List returns copies of envID's forwards sorted by remote port. It is never nil.
func (m *PortForwardManager) List(envID string) []ForwardedPort {
	m.mu.Lock()
	set := m.forwards[envID]
	forwards := make([]*portForward, 0, len(set))
	for _, f := range set {
		forwards = append(forwards, f)
	}
	m.mu.Unlock()

	out := make([]ForwardedPort, 0, len(forwards))
	for _, f := range forwards {
		out = append(out, f.snapshot())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RemotePort < out[j].RemotePort })
	return out
}

// Close stops every forward. It is idempotent.
func (m *PortForwardManager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	all := m.forwards
	m.forwards = map[string]map[int]*portForward{}
	m.mu.Unlock()

	for envID, set := range all {
		for _, f := range set {
			f.close()
		}
		m.fireChange(envID)
	}
}

// fireChange tells the owner that envID's forwards changed.
func (m *PortForwardManager) fireChange(envID string) {
	if m.onChange != nil {
		m.onChange(envID)
	}
}

// bindLoopback binds the requested loopback port. A zero preferred port tries the remote port number and then
// falls back to an OS-assigned port when that number is busy.
func bindLoopback(preferred, remote int) (net.Listener, int, error) {
	if preferred > 0 {
		addr := net.JoinHostPort(tunnelLoopback, strconv.Itoa(preferred))
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			return nil, 0, fmt.Errorf("local port %d unavailable: %w", preferred, err)
		}
		return ln, preferred, nil
	}
	if ln, err := net.Listen("tcp", net.JoinHostPort(tunnelLoopback, strconv.Itoa(remote))); err == nil {
		return ln, remote, nil
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(tunnelLoopback, "0"))
	if err != nil {
		return nil, 0, fmt.Errorf("bind local port: %w", err)
	}
	return ln, ln.Addr().(*net.TCPAddr).Port, nil
}
