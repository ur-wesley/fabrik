// Package server runs the shared, loopback-only Fabrik MCP daemon: one process
// that serves every agent host over Streamable HTTP (/mcp) and SSE (/sse)
// instead of each host starting its own stdio server.
//
// It lives below internal/mcpdaemon because it needs the Fabrik tool registry
// (internal/mcpserver), while the daemon's client and control surface must stay
// importable from the rest of the tree.
package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/connectors"
	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
	"github.com/ur-wesley/fabrik/cli/internal/mcpserver"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
	"github.com/ur-wesley/fabrik/cli/internal/version"
)

// Options configures one daemon instance.
type Options struct {
	// BindAddr is the loopback address to bind; empty means mcpdaemon.DefaultBindAddr.
	BindAddr string
	// InfoPath is the discovery file path; empty means the Fabrik default.
	InfoPath string
	// Replace stops a live compatible daemon instead of returning
	// mcpdaemon.ErrAlreadyRunning.
	Replace bool
}

// Server is one live daemon: a loopback listener, the published discovery
// record, and the mutex-guarded map of scoped MCP sessions it serves.
//
// The field order is the pointer-byte optimum govet's fieldalignment asks for;
// the blank lines keep the original grouping readable.
type Server struct {
	// Outcome of the two long-running paths, read once each has finished.
	closeErr error
	serveErr error

	ln        net.Listener
	serveDone chan struct{}
	http      *http.Server
	sessions  map[string]sessionEntry
	lockFile  *os.File
	now       func() time.Time

	token    string
	lockPath string
	infoPath string
	info     mcpdaemon.DaemonInfo

	sessionTTL  time.Duration
	maxSessions int
	closeOnce   sync.Once
	mu          sync.Mutex
}

// NewServer binds a loopback-only listener, claims the discovery path, and
// starts serving immediately: /mcp (Streamable HTTP), /sse + /message (SSE),
// /health, and the token-gated /internal control endpoints.
//
// A live daemon at the same discovery path is stopped first when opts.Replace
// is set or when it is older than this binary (see mcpdaemon.NeedsUpgrade);
// otherwise NewServer returns mcpdaemon.ErrAlreadyRunning.
func NewServer(opts Options) (*Server, error) {
	infoPath, err := mcpdaemon.ResolveInfoPath(opts.InfoPath)
	if err != nil {
		return nil, err
	}
	bindAddr := strings.TrimSpace(opts.BindAddr)
	if bindAddr == "" {
		bindAddr = mcpdaemon.DefaultBindAddr
	}
	host, port, err := net.SplitHostPort(bindAddr)
	if err != nil {
		return nil, err
	}
	if !mcpdaemon.IsLoopbackHost(host) {
		return nil, errors.New("fabrik mcp: remote bind refused (use 127.0.0.1)")
	}
	if herr := handOver(opts, infoPath); herr != nil {
		return nil, herr
	}

	lockFile, err := mcpdaemon.ClaimLock(infoPath)
	if err != nil {
		return nil, err
	}
	lockPath := mcpdaemon.LockPathFor(infoPath)
	releaseOnErr := func() { mcpdaemon.ReleaseLock(lockFile, lockPath) }

	ln, err := bindLoopback(host, port)
	if err != nil {
		releaseOnErr()
		return nil, err
	}
	token, err := mcpdaemon.RandomToken()
	if err != nil {
		mcpdaemon.CloseFile(ln)
		releaseOnErr()
		return nil, err
	}

	// One process now serves many hosts: share the SQLite pools instead of
	// opening a connection per tool call.
	memory.EnableSharedPool(true)
	canvasstore.EnableSharedPool(true)

	s := &Server{
		ln:          ln,
		token:       token,
		infoPath:    infoPath,
		lockPath:    lockPath,
		lockFile:    lockFile,
		sessions:    map[string]sessionEntry{},
		serveDone:   make(chan struct{}),
		now:         time.Now,
		sessionTTL:  mcpdaemon.DefaultSessionTTL,
		maxSessions: mcpdaemon.DefaultMaxSessions,
		info:        newDaemonInfo(ln, token),
	}
	s.http = &http.Server{Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second}
	if werr := mcpdaemon.WriteInfo(infoPath, s.info); werr != nil {
		mcpdaemon.CloseFile(ln)
		releaseOnErr()
		return nil, werr
	}
	go s.serveLoop()
	return s, nil
}

// handOver stops a live daemon when replacement was requested or when it is
// older than this binary, and refuses to start over a compatible one.
func handOver(opts Options, infoPath string) error {
	info, ok := mcpdaemon.ReadInfo(infoPath)
	if !ok {
		return nil
	}
	if !opts.Replace && !mcpdaemon.NeedsUpgrade(info, version.Get(), mcpdaemon.SchemaVersion()) {
		return mcpdaemon.ErrAlreadyRunning
	}
	//nolint:contextcheck // hand-over runs before a caller context exists; Stop bounds itself.
	if err := mcpdaemon.Stop(context.Background(), infoPath); err != nil {
		return err
	}
	return nil
}

func newDaemonInfo(ln net.Listener, token string) mcpdaemon.DaemonInfo {
	base := "http://" + ln.Addr().String()
	return mcpdaemon.DaemonInfo{
		PID:            os.Getpid(),
		BaseURL:        base,
		URL:            base + mcpdaemon.MCPPath,
		SSEURL:         base + mcpdaemon.SSEPath,
		Token:          token,
		Version:        version.Get(),
		SchemaVersion:  mcpdaemon.SchemaVersion(),
		ChatTools:      true,
		ChatTurnPolicy: true,
		ChatActions:    true,
		ChatGitRemote:  true,
		ChatTurnRebind: true,
		ChatRenderHTML: true,
		StartedAt:      time.Now().UTC().Format(time.RFC3339Nano),
	}
}

// bindLoopback listens on a loopback address and rejects a listener that ends
// up on anything else.
func bindLoopback(host, port string) (net.Listener, error) {
	lc := net.ListenConfig{}
	ln, err := lc.Listen(context.Background(), "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return nil, err
	}
	tcpAddr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		mcpdaemon.CloseFile(ln)
		return nil, errors.New("fabrik mcp: unexpected listener address")
	}
	if !tcpAddr.IP.IsLoopback() {
		mcpdaemon.CloseFile(ln)
		return nil, errors.New("fabrik mcp: remote bind refused")
	}
	return ln, nil
}

// Info returns the published discovery record.
func (s *Server) Info() mcpdaemon.DaemonInfo { return s.info }

// Serve blocks until the daemon stops and reports why it stopped.
func (s *Server) Serve() error {
	<-s.serveDone
	if s.serveErr != nil && !errors.Is(s.serveErr, http.ErrServerClosed) {
		return s.serveErr
	}
	return nil
}

func (s *Server) serveLoop() {
	err := s.http.Serve(s.ln)
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		s.serveErr = err
	}
	close(s.serveDone)
}

// Close drains the listener, releases pooled connector sessions, and removes
// this daemon's own discovery file and lock. It is idempotent.
//
// A graceful drain that runs out of CloseGrace is not a failure: the connections
// that ignored the grace period are dropped and the daemon is stopped either way,
// so Close only reports the case where dropping them actually failed.
func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		// Refuse new keep-alives first. A probe or control client that parked an
		// idle socket would otherwise keep the drain counting down until the grace
		// period expired.
		s.http.SetKeepAlivesEnabled(false)
		ctx, cancel := context.WithTimeout(context.Background(), mcpdaemon.CloseGrace)
		defer cancel()
		if err := s.http.Shutdown(ctx); err != nil {
			// Long-lived SSE streams and Streamable HTTP sessions ignore the grace
			// period; drop them.
			closeErr := s.http.Close()
			if closeErr != nil && !errors.Is(closeErr, http.ErrServerClosed) {
				s.closeErr = closeErr
			}
		}
		connectors.ClosePooledSessions()
		s.mu.Lock()
		s.sessions = map[string]sessionEntry{}
		s.mu.Unlock()
		mcpdaemon.RemoveOwnInfo(s.infoPath, s.info.Token)
		mcpdaemon.ReleaseLock(s.lockFile, s.lockPath)
	})
	return s.closeErr
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	// Internal control endpoints are daemon-admin only: a scoped session token
	// can drive /mcp but must never mint, delete, rebind, or shut down sessions.
	mux.Handle(mcpdaemon.HealthPath, s.adminOnly(http.HandlerFunc(s.handleHealth)))
	mux.Handle(mcpdaemon.SessionsPath, s.adminOnly(http.HandlerFunc(s.handleSessionRegister)))
	mux.Handle(mcpdaemon.SessionsPath+"/", s.adminOnly(http.HandlerFunc(s.handleSessionRoute)))
	mux.Handle(mcpdaemon.ShutdownPath, s.adminOnly(http.HandlerFunc(s.handleShutdown)))

	streamable := mcp.NewStreamableHTTPHandler(s.serverForRequest, nil)
	mux.Handle(mcpdaemon.MCPPath, s.authed(s.validatedRequest(streamable)))

	// The SSE handler answers both the hanging GET (/sse) and the POSTs to the
	// endpoint it advertises; /message stays mounted for legacy clients that
	// post there instead.
	sse := mcp.NewSSEHandler(s.serverForRequest, nil)
	mux.Handle(mcpdaemon.SSEPath, s.authed(s.validatedRequest(sse)))
	mux.Handle(mcpdaemon.MessagePath, s.authed(s.validatedRequest(sse)))
	return mux
}

// serverForRequest builds a fresh MCP server for one request's session config.
//
// Building per request is deliberate: it keeps every host's cwd/tools/policy
// isolated without mutating process globals, and the SDK only asks for a server
// when it opens a new session.
func (s *Server) serverForRequest(r *http.Request) *mcp.Server {
	return mcpserver.NewServerWithConfig(s.configForRequest(r))
}
