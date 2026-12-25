// Package gatecore holds the security pieces shared by Fabrik's loopback gates
// (the embedded Fabrik UI gate and the T3 chat gate): per-install login secret,
// persisted loopback port, login handler with rate limiting, sliding sessions,
// Host/Origin checks and HTML script injection.
package gatecore

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultSessionTTL  = 12 * time.Hour
	defaultLoginLimit  = 10
	defaultLoginWindow = time.Minute
	cookieValueMaxLen  = 256
)

// Config configures a loopback gate.
type Config struct {
	// Dir holds the per-install secret and persisted port files.
	Dir string
	// SecretFile and PortFile are file names inside Dir.
	SecretFile string
	PortFile   string
	// CookieName is the HttpOnly session cookie issued by the login handler.
	CookieName string
	// LoginPath is the gate's login endpoint, e.g. /embed/login.
	LoginPath string
	// NextDefault is the post-login redirect when no next query is given.
	NextDefault string
	// SessionTTL is the sliding session lifetime; zero uses 12 h.
	SessionTTL time.Duration
	// LoginFailureLimit and LoginFailureWindow bound failed logins per client
	// IP; zero values use 10 per minute.
	LoginFailureLimit  int
	LoginFailureWindow time.Duration
	// Sessions optionally supplies the session state (embedserver tests inspect
	// its fields directly); nil creates a fresh table.
	Sessions *SessionTable
}

// Gate owns the login secret, bound loopback listener, login handler and
// sliding sessions for one loopback origin.
type Gate struct {
	cfg        Config
	secret     string
	port       int
	ln         net.Listener
	table      *SessionTable
	loginLimit int
	loginWin   time.Duration

	mu       sync.Mutex
	failures map[string]*failWindow
}

type failWindow struct {
	count int
	start time.Time
}

// New loads or creates the secret and persisted port and binds 127.0.0.1 on
// that port. Callers serve HTTP on Listener() (or use an http.Server with it).
func New(cfg Config) (*Gate, error) {
	if strings.TrimSpace(cfg.Dir) == "" {
		return nil, errors.New("gate: Dir is required")
	}
	if cfg.SecretFile == "" {
		cfg.SecretFile = "gate.secret"
	}
	if cfg.PortFile == "" {
		cfg.PortFile = "gate.port"
	}
	if cfg.CookieName == "" {
		return nil, errors.New("gate: CookieName is required")
	}
	if cfg.LoginPath == "" {
		cfg.LoginPath = "/login"
	}
	if cfg.NextDefault == "" {
		cfg.NextDefault = "/"
	}
	if err := ensureDir(cfg.Dir); err != nil {
		return nil, err
	}
	secret, _, err := LoadOrCreateSecret(cfg.Dir, cfg.SecretFile)
	if err != nil {
		return nil, err
	}
	port, ln, err := ListenPersisted(cfg.Dir, cfg.PortFile)
	if err != nil {
		return nil, err
	}
	ttl := cfg.SessionTTL
	if ttl <= 0 {
		ttl = defaultSessionTTL
	}
	loginLimit := cfg.LoginFailureLimit
	if loginLimit <= 0 {
		loginLimit = defaultLoginLimit
	}
	loginWin := cfg.LoginFailureWindow
	if loginWin <= 0 {
		loginWin = defaultLoginWindow
	}
	table := cfg.Sessions
	if table == nil {
		table = NewSessionTable(ttl)
	}
	table.TTL = ttl
	if table.Mu == nil {
		table.Mu = new(sync.Mutex)
	}
	if table.Sessions == nil {
		table.Sessions = make(map[string]time.Time)
	}
	return &Gate{
		cfg:        cfg,
		secret:     secret,
		port:       port,
		ln:         ln,
		table:      table,
		loginLimit: loginLimit,
		loginWin:   loginWin,
		failures:   make(map[string]*failWindow),
	}, nil
}

func ensureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("gate: create dir: %w", err)
	}
	_ = os.Chmod(dir, 0o700)
	return nil
}

// Secret returns the per-install login secret. Never log it.
func (g *Gate) Secret() string { return g.secret }

// Port returns the persisted loopback port.
func (g *Gate) Port() int { return g.port }

// Addr returns the bound loopback address (127.0.0.1:port).
func (g *Gate) Addr() string { return g.ln.Addr().String() }

// Listener returns the bound loopback listener.
func (g *Gate) Listener() net.Listener { return g.ln }

// CloseListener closes the bound listener (used when construction fails later).
func (g *Gate) CloseListener() error {
	if g == nil || g.ln == nil {
		return nil
	}
	return g.ln.Close()
}

// Origin returns the gate's HTTP origin.
func (g *Gate) Origin() string { return "http://127.0.0.1:" + strconv.Itoa(g.port) }

// SessionTTL returns the resolved sliding session lifetime.
func (g *Gate) SessionTTL() time.Duration { return g.table.TTL }

// LoginURL returns the login URL carrying the per-install secret. Callers must
// never log it.
func (g *Gate) LoginURL() string {
	return LoginURL(g.port, g.secret, g.cfg.LoginPath, g.cfg.NextDefault)
}

// HostAllowed accepts only 127.0.0.1 or localhost on the gate's own port.
func (g *Gate) HostAllowed(hostport string) bool {
	host, portStr, err := net.SplitHostPort(hostport)
	if err != nil {
		return false
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port != g.port {
		return false
	}
	return host == "127.0.0.1" || strings.EqualFold(host, "localhost")
}

// OriginAllowed enforces: Origin must equal the gate's own origin; a missing
// Origin is accepted only when Sec-Fetch-Site is not cross-site/same-site.
func (g *Gate) OriginAllowed(r *http.Request) bool {
	vals := r.Header.Values("Origin")
	if len(vals) > 1 {
		return false
	}
	origin := ""
	if len(vals) == 1 {
		origin = strings.TrimSpace(vals[0])
	}
	if origin == "" {
		site := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")))
		return site != "cross-site" && site != "same-site"
	}
	return origin == "http://"+r.Host
}

// SessionKeyForRequest extracts the session key from the session cookie.
func (g *Gate) SessionKeyForRequest(r *http.Request) (string, bool) {
	c, err := r.Cookie(g.cfg.CookieName)
	if err != nil || c.Value == "" || len(c.Value) > cookieValueMaxLen {
		return "", false
	}
	return SessionKey(c.Value), true
}

// SessionValid accepts a live session and slides its expiry forward.
func (g *Gate) SessionValid(r *http.Request) bool {
	key, ok := g.SessionKeyForRequest(r)
	if !ok {
		return false
	}
	return g.table.ValidKey(key, time.Now())
}

// TouchSession extends a live session (WebSocket keep-alive).
func (g *Gate) TouchSession(key string) {
	g.table.TouchKey(key, time.Now())
}

// SessionKeepAliveInterval is how often an open WebSocket extends its session:
// frequent enough that it never lapses, capped at one minute.
func (g *Gate) SessionKeepAliveInterval() time.Duration {
	return max(min(g.table.TTL/4, time.Minute), 10*time.Millisecond)
}
