//go:build !server && !headless

package chatgate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/gatecore"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
)

const (
	// SecretFile and PortFile are this gate's own persisted files (distinct from
	// the embed gate's embed.secret / embed.port).
	SecretFile = "chatgate.secret"
	PortFile   = "chatgate.port"
	// SessionCookieName differs from fabrik_embed_session because cookies are
	// not separated by port on 127.0.0.1.
	SessionCookieName = "fabrik_chat_session"
	// LoginPath is the gate's secret login endpoint.
	LoginPath = "/chat/login"
	// ConfigScriptTag is injected first in <head> of every served HTML page.
	ConfigScriptTag = `<script src="/fabrik/config.js"></script>`
)

// Engine is the part of the T3 engine the chat gate needs.
type Engine interface {
	Status() t3engine.EngineStatus
	CurrentEndpoint() (t3engine.Endpoint, bool)
	EnsureRunning(ctx context.Context) (t3engine.Endpoint, error)
	IssueSessionToken(ctx context.Context, opts t3engine.SessionIssueOptions) (t3engine.IssuedSessionToken, error)
}

// Options configures the T3 chat gate.
type Options struct {
	// Dir holds chatgate.secret and chatgate.port.
	Dir string
	// WebDir resolves the configured T3 web build folder (env, then setting).
	WebDir func() string
	// ParentOrigins are Fabrik's own window origins allowed to frame the app.
	ParentOrigins []string
	// Engine finds/start T3 and issues the narrow chat session token.
	Engine Engine
	// SessionTTL is the sliding gate session lifetime (zero = 12 h).
	SessionTTL time.Duration
	// TokenTTL, TokenRenewBefore and RenewInterval tune the T3 token lifecycle.
	TokenTTL         time.Duration
	TokenRenewBefore time.Duration
	RenewInterval    time.Duration
	Now              func() time.Time
	// Transport overrides the upstream HTTP transport in tests.
	Transport http.RoundTripper
}

// Gate is the T3 chat loopback gate.
type Gate struct {
	opts          Options
	core          *gatecore.Gate
	srv           *http.Server
	tokens        *tokenManager
	transport     http.RoundTripper
	parentOrigins []string
	csp           string

	mu      sync.Mutex
	started bool
	closed  bool
}

// New loads/creates this gate's secret and port and binds 127.0.0.1. Call
// Start to serve.
func New(opts Options) (*Gate, error) {
	if strings.TrimSpace(opts.Dir) == "" {
		return nil, errors.New("chat gate: Dir is required")
	}
	if opts.Engine == nil {
		return nil, errors.New("chat gate: Engine is required")
	}
	origins, err := NormalizeOrigins(opts.ParentOrigins)
	if err != nil {
		return nil, err
	}
	core, err := gatecore.New(gatecore.Config{
		Dir:         opts.Dir,
		SecretFile:  SecretFile,
		PortFile:    PortFile,
		CookieName:  SessionCookieName,
		LoginPath:   LoginPath,
		NextDefault: "/",
		SessionTTL:  opts.SessionTTL,
	})
	if err != nil {
		return nil, err
	}
	csp := "frame-ancestors 'none'"
	if len(origins) > 0 {
		csp = "frame-ancestors " + strings.Join(origins, " ")
	}
	transport := opts.Transport
	if transport == nil {
		transport = &http.Transport{
			Proxy:                 nil,
			DisableCompression:    true,
			MaxIdleConns:          64,
			MaxIdleConnsPerHost:   32,
			IdleConnTimeout:       90 * time.Second,
			ResponseHeaderTimeout: 0,
		}
	}
	g := &Gate{
		opts:          opts,
		core:          core,
		tokens:        newTokenManager(opts.Engine, opts),
		transport:     transport,
		parentOrigins: origins,
		csp:           csp,
	}
	g.srv = &http.Server{
		Handler:           http.HandlerFunc(g.serveHTTP),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		// Streaming and WebSockets must never hit a fixed cutoff.
	}
	return g, nil
}

// Start serves the gate on its already-bound loopback listener.
func (g *Gate) Start() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return errors.New("chat gate: closed")
	}
	if g.started {
		return nil
	}
	g.started = true
	go func() {
		_ = g.srv.Serve(g.core.Listener())
	}()
	return nil
}

// Shutdown stops the gate and its token renewal loop.
func (g *Gate) Shutdown(ctx context.Context) error {
	if g == nil {
		return nil
	}
	g.tokens.stop()
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		return nil
	}
	started := g.started
	g.closed = true
	g.started = false
	g.mu.Unlock()
	if !started {
		return g.core.CloseListener()
	}
	return g.srv.Shutdown(ctx)
}

// Origin returns the gate's HTTP origin.
func (g *Gate) Origin() string { return g.core.Origin() }

// Port returns the persisted gate port.
func (g *Gate) Port() int { return g.core.Port() }

// LoginURL returns the one-time login URL carrying the secret. Callers must
// never log it.
func (g *Gate) LoginURL() string { return g.core.LoginURL() }

// ParentOrigins returns the validated parent origins.
func (g *Gate) ParentOrigins() []string { return append([]string(nil), g.parentOrigins...) }

// Prepare makes the frame loadable: checks the web build, starts the gate and
// T3, and makes sure a T3 chat session token can be issued.
func (g *Gate) Prepare(ctx context.Context) error {
	if _, err := InspectWebDir(g.webDir()); err != nil {
		return err
	}
	if err := g.Start(); err != nil {
		return err
	}
	if _, err := g.opts.Engine.EnsureRunning(ctx); err != nil {
		return fmt.Errorf("start T3: %w", err)
	}
	if _, err := g.tokens.get(ctx); err != nil {
		return fmt.Errorf("issue T3 chat session: %w", err)
	}
	return nil
}

func (g *Gate) webDir() string {
	if g.opts.WebDir == nil {
		return ""
	}
	return g.opts.WebDir()
}

func (g *Gate) serveHTTP(w http.ResponseWriter, r *http.Request) {
	clean, ok := CleanRequestPath(r.URL.Path)
	if !ok {
		gatecore.WritePlain(w, http.StatusBadRequest, "bad request path")
		return
	}
	if !g.core.HostAllowed(r.Host) {
		gatecore.WritePlain(w, http.StatusForbidden, "forbidden")
		return
	}
	if clean == LoginPath {
		g.core.ServeLogin(w, r)
		return
	}
	if !g.core.SessionValid(r) {
		gatecore.WritePlain(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !g.originAllowed(r) {
		gatecore.WritePlain(w, http.StatusForbidden, "forbidden")
		return
	}
	g.route(w, r, clean)
}

// route dispatches an authenticated request. Only allowlisted routes reach T3;
// other backend paths and WebSockets never fall back to the static app.
func (g *Gate) route(w http.ResponseWriter, r *http.Request, clean string) {
	isWS := gatecore.IsWebSocket(r)
	switch {
	case clean == "/fabrik/config.js":
		g.handleConfigJS(w, r)
	case allowed(r.Method, clean) && isWS:
		g.handleWS(w, r)
	case allowed(r.Method, clean):
		g.handleProxy(w, r)
	case isWS, IsBackendPath(clean), clean == "/.well-known/t3/environment":
		gatecore.WritePlain(w, http.StatusNotFound, "not found")
	default:
		g.handleStatic(w, r, clean)
	}
}

func (g *Gate) originAllowed(r *http.Request) bool {
	if gatecore.IsWebSocket(r) {
		return g.wsOriginAllowed(r)
	}
	return !gatecore.IsUnsafeMethod(r.Method) || g.core.OriginAllowed(r)
}

func (g *Gate) wsOriginAllowed(r *http.Request) bool {
	vals := r.Header.Values("Origin")
	if len(vals) != 1 {
		return false
	}
	origin := strings.TrimSpace(vals[0])
	if origin == "" {
		return false
	}
	return strings.EqualFold(origin, "http://"+r.Host)
}

func (g *Gate) handleConfigJS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		gatecore.WritePlain(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	originsJSON, err := json.Marshal(g.parentOrigins)
	if err != nil {
		gatecore.WritePlain(w, http.StatusInternalServerError, "internal error")
		return
	}
	body := "window.__T3_FABRIK_MODE__ = { v: 1, parentOrigins: " + string(originsJSON) + " };\n"
	h := w.Header()
	h.Set("Content-Type", "application/javascript; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Length", fmt.Sprint(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(body))
	}
}
