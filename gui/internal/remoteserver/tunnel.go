package remoteserver

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const (
	// maxTunnelsPerDevice caps concurrent /v1/tunnel streams a single device may hold.
	maxTunnelsPerDevice = 64
	// tunnelReadLimit is the largest WebSocket message a tunnel client may send.
	tunnelReadLimit = 1 << 20
	// tunnelCopyBuffer is the io.CopyBuffer chunk size in each direction.
	tunnelCopyBuffer  = 32 << 10
	tunnelDialTimeout = 5 * time.Second
)

// tunnel is one live /v1/tunnel proxy stream. It is registered with the server so RevokeDevice and Close can
// tear it down immediately, whether it is still connecting or already piping data.
type tunnel struct {
	devID string
	ip    string
	port  int

	mu     sync.Mutex
	closed bool
	ws     *websocket.Conn
	conn   net.Conn

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
}

func newTunnel(devID, ip string, port int) *tunnel {
	ctx, cancel := context.WithCancel(context.Background())
	return &tunnel{devID: devID, ip: ip, port: port, ctx: ctx, cancel: cancel, done: make(chan struct{})}
}

// attach records the upgraded WebSocket and the target connection. It reports false when the tunnel was torn
// down before the upgrade finished; the caller then closes both halves.
func (t *tunnel) attach(ws *websocket.Conn, conn net.Conn) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return false
	}
	t.ws = ws
	t.conn = conn
	return true
}

// terminate closes the tunnel once. It is safe to call before attach, during dialing, or while piping.
func (t *tunnel) terminate() {
	t.once.Do(func() {
		t.mu.Lock()
		t.closed = true
		ws, conn := t.ws, t.conn
		t.ws, t.conn = nil, nil
		t.mu.Unlock()
		t.cancel()
		close(t.done)
		if conn != nil {
			_ = conn.Close()
		}
		if ws != nil {
			_ = ws.CloseNow()
		}
	})
}

// reserveTunnel registers t and counts it in the shutdown wait group. It returns an HTTP status describing the
// refusal, or 0 on success. The per-device cap is checked under the server lock, so concurrent requests cannot
// exceed it.
func (s *Server) reserveTunnel(t *tunnel) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return http.StatusServiceUnavailable
	}
	set := s.tunnels[t.devID]
	if len(set) >= maxTunnelsPerDevice {
		return http.StatusTooManyRequests
	}
	if set == nil {
		set = make(map[*tunnel]struct{})
		s.tunnels[t.devID] = set
	}
	set[t] = struct{}{}
	s.wg.Add(1)
	return 0
}

// releaseTunnel unregisters t and releases its wait-group slot.
func (s *Server) releaseTunnel(t *tunnel) {
	s.mu.Lock()
	if set := s.tunnels[t.devID]; set != nil {
		if _, ok := set[t]; ok {
			delete(set, t)
			if len(set) == 0 {
				delete(s.tunnels, t.devID)
			}
		}
	}
	s.mu.Unlock()
	s.wg.Done()
}

// parseTunnelPort validates the port query parameter.
func parseTunnelPort(raw string) (int, error) {
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("invalid tunnel port %q", raw)
	}
	return port, nil
}

// handleTunnel proxies one loopback TCP port over the authenticated binary WebSocket. It dials the target
// before upgrading, so a refused connection is a plain 502 rather than a WebSocket close.
func (s *Server) handleTunnel(w http.ResponseWriter, r *http.Request) {
	ip := peerIP(r.RemoteAddr)
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	dev, ok := s.authenticate(r.Header.Get("Authorization"))
	if !ok {
		s.audit.Log("auth_fail", map[string]any{"ip": ip})
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}
	perms := dev.EffectivePermissions()
	if !s.cfg.PortForwardEnabled() || !perms.Has(CapPortForward) {
		s.audit.Log("tunnel_denied", map[string]any{"device_id": dev.ID, "ip": ip})
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return
	}

	q := r.URL.Query()
	port, err := parseTunnelPort(q.Get("port"))
	if err != nil || port == s.listenPort() {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	host := q.Get("host")
	if host == "" {
		host = "127.0.0.1"
	}
	// Strict SSRF barrier: only loopback targets are reachable through a tunnel.
	if host != "127.0.0.1" && host != "::1" {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	t := newTunnel(dev.ID, ip, port)
	if status := s.reserveTunnel(t); status != 0 {
		http.Error(w, http.StatusText(status), status)
		return
	}
	defer s.releaseTunnel(t)

	dialer := &net.Dialer{Timeout: tunnelDialTimeout}
	dctx, cancelDial := context.WithTimeout(t.ctx, tunnelDialTimeout)
	target, err := dialer.DialContext(dctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	cancelDial()
	if err != nil {
		http.Error(w, http.StatusText(http.StatusBadGateway), http.StatusBadGateway)
		return
	}

	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		// Accept has already written the HTTP error response.
		_ = target.Close()
		return
	}
	// Set the cap before NetConn, which disables the read limit, and again after it to enforce the 1 MiB
	// message limit.
	ws.SetReadLimit(tunnelReadLimit)
	wsConn := websocket.NetConn(t.ctx, ws, websocket.MessageBinary)
	ws.SetReadLimit(tunnelReadLimit)
	if !t.attach(ws, target) {
		_ = target.Close()
		_ = wsConn.Close()
		return
	}
	defer wsConn.Close()

	token := bearerFrom(r.Header.Get("Authorization"))
	go s.watchTunnelRevocation(t, token)

	s.audit.Log("tunnel_open", map[string]any{"device_id": dev.ID, "ip": ip, "port": port})
	errc := make(chan error, 2)
	go pipeTunnel(wsConn, target, errc)
	go pipeTunnel(target, wsConn, errc)
	<-errc
	t.terminate()
	<-errc
	s.audit.Log("tunnel_close", map[string]any{"device_id": dev.ID, "ip": ip, "port": port})
}

// pipeTunnel copies src to dst until one side ends, then reports the copy error.
func pipeTunnel(dst io.Writer, src io.Reader, errc chan<- error) {
	_, err := io.CopyBuffer(dst, src, make([]byte, tunnelCopyBuffer))
	errc <- err
}

// watchTunnelRevocation closes t when its device disappears from the store. It mirrors the connection
// revocation watcher: only a run of clean "not found" reads revokes.
func (s *Server) watchTunnelRevocation(t *tunnel, token string) {
	ticker := time.NewTicker(revokeCheckEvery)
	defer ticker.Stop()
	misses := 0
	for {
		select {
		case <-t.done:
			return
		case <-ticker.C:
		}
		_, found, err := s.devices.LookupFresh(token)
		if err != nil {
			misses = 0
			continue
		}
		if found {
			misses = 0
			continue
		}
		misses++
		if misses >= revokeMissesNeeded {
			t.terminate()
			return
		}
	}
}
