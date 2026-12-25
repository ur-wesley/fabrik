package embedserver

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/gatecore"
)

const (
	innerHeaderCap = 512
	innerTokenCap  = 1024
)

// Options configures the loopback gate.
type Options struct {
	// Dir is the server dir: holds the per-install secret and persisted port.
	Dir string
	// Upstream is the inner Wails listener host:port on 127.0.0.1.
	Upstream string
	// InnerHeader and InnerToken are the per-process random header name/value
	// added to every request forwarded to the inner Wails listener.
	InnerHeader string
	InnerToken  string
	// LoginFailureLimit and LoginFailureWindow bound failed login attempts per
	// client IP. Zero values use the defaults (10 per minute).
	LoginFailureLimit  int
	LoginFailureWindow time.Duration
	// SessionTTL is the sliding session lifetime: every valid request and every
	// open events WebSocket extends it. Zero uses the default (12 h).
	SessionTTL time.Duration
}

// Server is the public loopback gate for the embedded Fabrik UI.
type Server struct {
	dir         string
	secret      string
	port        int
	innerHeader string
	innerToken  string
	ttl         time.Duration

	ln      net.Listener
	srv     *http.Server
	hub     *EventHub
	proxy   *httputil.ReverseProxy
	started atomic.Bool
	gate    *gatecore.Gate

	// mu and sessions alias the gate's session table so tests can inspect and
	// age sessions directly.
	mu       *sync.Mutex
	sessions map[string]time.Time
}

// New loads or creates the secret and persisted port, binds 127.0.0.1 on that
// port, and prepares the gate. Call Start to serve.
func New(opts Options) (*Server, error) {
	if strings.TrimSpace(opts.Dir) == "" {
		return nil, errors.New("embed server: Dir is required")
	}
	if strings.TrimSpace(opts.Upstream) == "" {
		return nil, errors.New("embed server: Upstream is required")
	}
	if len(opts.InnerHeader) == 0 || len(opts.InnerHeader) > innerHeaderCap || len(opts.InnerToken) == 0 || len(opts.InnerToken) > innerTokenCap {
		return nil, errors.New("embed server: InnerHeader and InnerToken are required")
	}
	table := gatecore.NewSessionTable(0)
	gate, err := gatecore.New(gatecore.Config{
		Dir:                opts.Dir,
		SecretFile:         SecretFile,
		PortFile:           PortFile,
		CookieName:         SessionCookieName,
		LoginPath:          "/embed/login",
		NextDefault:        "/",
		SessionTTL:         opts.SessionTTL,
		LoginFailureLimit:  opts.LoginFailureLimit,
		LoginFailureWindow: opts.LoginFailureWindow,
		Sessions:           table,
	})
	if err != nil {
		// Keep the embed server's historical error prefix.
		return nil, fmt.Errorf("embed server: %s", strings.TrimPrefix(err.Error(), "gate: "))
	}
	target, err := url.Parse("http://" + opts.Upstream)
	if err != nil || target.Host == "" {
		_ = gate.CloseListener()
		return nil, fmt.Errorf("embed server: invalid upstream %q", opts.Upstream)
	}

	s := &Server{
		dir:         opts.Dir,
		secret:      gate.Secret(),
		port:        gate.Port(),
		innerHeader: opts.InnerHeader,
		innerToken:  opts.InnerToken,
		ttl:         gate.SessionTTL(),
		ln:          gate.Listener(),
		hub:         newEventHub(),
		gate:        gate,
		mu:          table.Mu,
		sessions:    table.Sessions,
	}

	s.proxy = &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			// Preserve the browser-visible Host so the inner Wails origin check
			// sees the same origin the gate accepted.
			pr.Out.Host = pr.In.Host
			pr.Out.Header.Del(opts.InnerHeader)
			pr.Out.Header.Set(opts.InnerHeader, opts.InnerToken)
			if p := pr.In.URL.Path; p == "/" || p == "/index.html" {
				// Ask for identity so the index can be rewritten in place.
				pr.Out.Header.Set("Accept-Encoding", "identity")
			}
		},
		ModifyResponse: rewriteIndex,
		FlushInterval:  -1,
		Transport: &http.Transport{
			Proxy:                 nil,
			DisableCompression:    true,
			MaxIdleConns:          32,
			IdleConnTimeout:       90 * time.Second,
			ResponseHeaderTimeout: 0,
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			gatecore.WritePlain(w, http.StatusBadGateway, "bad gateway")
		},
	}
	s.srv = &http.Server{
		Handler:           http.HandlerFunc(s.serveHTTP),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		// ReadTimeout and WriteTimeout stay zero: streaming and long binding
		// calls must never hit a fixed cutoff.
	}
	return s, nil
}

// Start serves the gate on its already-bound loopback listener.
func (s *Server) Start() error {
	s.started.Store(true)
	go func() {
		_ = s.srv.Serve(s.ln)
	}()
	return nil
}

// Shutdown stops accepting connections, closes event WebSockets and drains.
func (s *Server) Shutdown(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.hub.Close()
	if !s.started.Load() {
		return s.gate.CloseListener()
	}
	return s.srv.Shutdown(ctx)
}

// Addr returns the loopback listener address (127.0.0.1:port).
func (s *Server) Addr() string { return s.ln.Addr().String() }

// Port returns the persisted gate port.
func (s *Server) Port() int { return s.port }

// Origin returns the gate's HTTP origin.
func (s *Server) Origin() string { return "http://127.0.0.1:" + strconv.Itoa(s.port) }

// LoginURL returns the one-time login URL carrying the per-install secret.
// Callers must never log it.
func (s *Server) LoginURL() string { return s.gate.LoginURL() }

// Events returns the event hub the backend emitter must be routed to.
func (s *Server) Events() *EventHub { return s.hub }

// SessionTTL reports the (sliding) in-memory session lifetime.
func (s *Server) SessionTTL() time.Duration { return s.ttl }

func (s *Server) serveHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", "frame-ancestors 'self' t3code:")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")

	if !s.gate.HostAllowed(r.Host) {
		gatecore.WritePlain(w, http.StatusForbidden, "forbidden")
		return
	}
	if r.URL.Path == "/embed/login" {
		s.gate.ServeLogin(w, r)
		return
	}
	if !s.gate.SessionValid(r) {
		gatecore.WritePlain(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	needsOrigin := gatecore.IsUnsafeMethod(r.Method) || gatecore.IsWebSocket(r)
	if needsOrigin && !s.gate.OriginAllowed(r) {
		gatecore.WritePlain(w, http.StatusForbidden, "forbidden")
		return
	}
	switch r.URL.Path {
	case "/embed/config.js":
		serveScript(w, r, ConfigJS)
	case "/wails/custom.js":
		serveScript(w, r, customJS)
	case "/wails/events":
		s.handleEventsWS(w, r)
	default:
		s.proxy.ServeHTTP(w, r)
	}
}

// customJS connects the page to the gate's event WebSocket.
//
//go:embed custom.js
var customJS string

func serveScript(w http.ResponseWriter, r *http.Request, body string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		gatecore.WritePlain(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, body)
	}
}
