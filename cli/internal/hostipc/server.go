package hostipc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
)

// HostDescriptor is the on-disk <canvasDir>/host.json record.
type HostDescriptor struct { //nolint:govet // fieldalignment: keep documented record order.
	PID       int    `json:"pid"`
	URL       string `json:"url"`
	SecretHex string `json:"secret_hex"`
	CanvasDir string `json:"canvas_dir"`
	StartedAt string `json:"started_at"`
	HostKind  string `json:"kind,omitempty"`
	ExePath   string `json:"exe_path,omitempty"`
}

// HandlerFunc handles an authenticated POST endpoint.
// sessionID/boardID come from the verified bearer token; admin is true for
// host-admin tokens (non-session internal calls).
type HandlerFunc func(sessionID, boardID string, admin bool, body []byte) (status int, resp any)

// StreamHandlerFunc handles an authenticated admin streaming POST endpoint.
// Implementations write directly to w and flush as needed.
type StreamHandlerFunc func(w http.ResponseWriter, r *http.Request, body []byte)

// ServerOptions carries optional metadata written into the host descriptor.
type ServerOptions struct {
	HostKind string
	ExePath  string
}

// Handlers carries the injectable endpoint implementations.
type Handlers struct {
	QueueDispatch  HandlerFunc
	Delegate       HandlerFunc
	Worktree       HandlerFunc
	Ship           HandlerFunc
	NotifyChanges  HandlerFunc
	SubagentEvent  HandlerFunc
	SubagentPrompt HandlerFunc
	CLIChatOpen    HandlerFunc
	CLIChatList    HandlerFunc
	CLIChatStatus  HandlerFunc
	CLIChatCancel  HandlerFunc
	CLIChatLogs    HandlerFunc
	CLIChatModels  HandlerFunc
	CLIChatStream  StreamHandlerFunc
	CLIGUIWindow   HandlerFunc
}

// Server is the loopback host control-plane server.
type Server struct { //nolint:govet // fieldalignment: injectable seams grouped for readability.
	secret   []byte
	desc     HostDescriptor
	descPath string
	listener net.Listener
	http     *http.Server
}

// NewServer starts a loopback HTTP server on 127.0.0.1:0 with a fresh random
// 32-byte secret and writes <canvasDir>/host.json atomically (0600).
func NewServer(canvasDir string, h *Handlers) (*Server, error) {
	return NewServerWithOptions(canvasDir, ServerOptions{}, h)
}

// NewServerWithOptions is NewServer with optional host metadata written into
// the descriptor (kind "gui" or "server", executable path).
func NewServerWithOptions(canvasDir string, opts ServerOptions, h *Handlers) (*Server, error) {
	dir := strings.TrimSpace(canvasDir)
	if dir == "" {
		return nil, errors.New("hostipc: canvas dir is required")
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	if h == nil {
		h = &Handlers{}
	}
	s := &Server{
		secret:   secret,
		descPath: filepath.Join(dir, "host.json"),
		listener: ln,
	}
	s.desc = HostDescriptor{
		PID:       os.Getpid(),
		URL:       "http://" + ln.Addr().String(),
		SecretHex: hex.EncodeToString(secret),
		CanvasDir: dir,
		StartedAt: time.Now().UTC().Format(time.RFC3339Nano),
		HostKind:  opts.HostKind,
		ExePath:   opts.ExePath,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/health", s.serveHealth)
	mux.HandleFunc("/v1/queue/dispatch", s.authed(h.QueueDispatch))
	mux.HandleFunc("/v1/delegate", s.authed(h.Delegate))
	mux.HandleFunc("/v1/worktree", s.authed(h.Worktree))
	mux.HandleFunc("/v1/ship", s.authed(h.Ship))
	mux.HandleFunc("/v1/notify/changes", s.authed(h.NotifyChanges))
	mux.HandleFunc("/v1/subagent/event", s.authed(h.SubagentEvent))
	mux.HandleFunc("/v1/subagent/prompt", s.authed(h.SubagentPrompt))
	mux.HandleFunc("/v1/cli/chat/open", s.adminOnly(h.CLIChatOpen))
	mux.HandleFunc("/v1/cli/chat/list", s.adminOnly(h.CLIChatList))
	mux.HandleFunc("/v1/cli/chat/status", s.adminOnly(h.CLIChatStatus))
	mux.HandleFunc("/v1/cli/chat/cancel", s.adminOnly(h.CLIChatCancel))
	mux.HandleFunc("/v1/cli/chat/logs", s.adminOnly(h.CLIChatLogs))
	mux.HandleFunc("/v1/cli/chat/models", s.adminOnly(h.CLIChatModels))
	mux.HandleFunc("/v1/cli/chat/stream", s.adminOnlyStream(h.CLIChatStream))
	mux.HandleFunc("/v1/cli/gui/window", s.adminOnly(h.CLIGUIWindow))
	s.http = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	if err := writeDescriptorAtomic(s.descPath, s.desc); err != nil {
		_ = ln.Close() //nolint:errcheck // closing the listener on the startup failure path.
		return nil, err
	}
	go func() {
		// Serve returns ErrServerClosed on Close(); a loopback host has nowhere to report it.
		_ = s.http.Serve(ln) //nolint:errcheck // serve loop errors only end the loop.
	}()
	return s, nil
}

// Secret returns the host secret (for minting tokens in-process).
func (s *Server) Secret() []byte { return s.secret }

// URL returns the server base URL.
func (s *Server) URL() string { return s.desc.URL }

// MintSession mints a scoped bearer token for (sessionID, boardID).
func (s *Server) MintSession(sessionID, boardID string) string {
	return MintSessionToken(s.secret, sessionID, boardID)
}

// MintAdmin mints a host-admin token for non-session internal calls.
func (s *Server) MintAdmin() string { return MintAdminToken(s.secret) }

// Close shuts the server down and removes host.json — but only when the
// on-disk record still points at this server's own pid AND url (E2: a stale
// file from a crashed host is never deleted from under a new host).
func (s *Server) Close() error {
	// Shutdown is best-effort: the process is going away either way.
	_ = s.http.Close()     //nolint:errcheck // best-effort shutdown.
	_ = s.listener.Close() //nolint:errcheck // best-effort shutdown.
	raw, err := os.ReadFile(filepath.Clean(s.descPath))
	if err != nil {
		// A missing or unreadable record means another host already owns cleanup.
		return nil //nolint:nilerr // best-effort close: nothing to remove.
	}
	var cur HostDescriptor
	if err := json.Unmarshal(raw, &cur); err != nil {
		// A corrupt record is left for the next host to overwrite.
		return nil //nolint:nilerr // best-effort close: nothing to remove.
	}
	if cur.PID != s.desc.PID || cur.URL != s.desc.URL {
		return nil
	}
	_ = os.Remove(s.descPath) //nolint:errcheck // best-effort record cleanup.
	return nil
}

func (s *Server) serveHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "pid": s.desc.PID, "canvas_dir": s.desc.CanvasDir,
		"kind": s.desc.HostKind, "exe_path": s.desc.ExePath,
	})
}

// adminOnly requires a valid host-admin bearer token on a POST endpoint.
func (s *Server) adminOnly(fn HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
			return
		}
		token := bearerToken(r.Header.Get("Authorization"))
		if !VerifyAdminToken(s.secret, token) {
			if _, _, ok := VerifySessionToken(s.secret, token); ok {
				writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "forbidden: admin token required"})
				return
			}
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "bad body"})
			return
		}
		if fn == nil {
			writeJSON(w, http.StatusNotImplemented, map[string]any{"ok": false, "error": "not implemented"})
			return
		}
		status, resp := fn("", "", true, body)
		if status <= 0 {
			status = http.StatusOK
		}
		writeJSON(w, status, resp)
	}
}

// adminOnlyStream requires a valid host-admin bearer token on a POST
// streaming endpoint; the handler writes directly to w.
func (s *Server) adminOnlyStream(fn StreamHandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
			return
		}
		token := bearerToken(r.Header.Get("Authorization"))
		if !VerifyAdminToken(s.secret, token) {
			if _, _, ok := VerifySessionToken(s.secret, token); ok {
				writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "forbidden: admin token required"})
				return
			}
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "bad body"})
			return
		}
		if fn == nil {
			writeJSON(w, http.StatusNotImplemented, map[string]any{"ok": false, "error": "not implemented"})
			return
		}
		fn(w, r, body)
	}
}

func (s *Server) authed(fn HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
			return
		}
		token := bearerToken(r.Header.Get("Authorization"))
		var sessionID, boardID string
		var admin bool
		if sid, bid, ok := VerifySessionToken(s.secret, token); ok {
			sessionID, boardID = sid, bid
		} else if VerifyAdminToken(s.secret, token) {
			admin = true
		} else {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "bad body"})
			return
		}
		if fn == nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
			return
		}
		status, resp := fn(sessionID, boardID, admin, body)
		if status <= 0 {
			status = http.StatusOK
		}
		writeJSON(w, status, resp)
	}
}

func bearerToken(header string) string {
	if strings.HasPrefix(strings.ToLower(header), "bearer ") {
		return strings.TrimSpace(header[len("bearer "):])
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) //nolint:errcheck // headers are already sent.
}

func writeDescriptorAtomic(path string, desc HostDescriptor) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, fileutil.DirPerm); err != nil {
		return err
	}
	raw, err := json.Marshal(desc)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".host-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName) //nolint:errcheck // best-effort temp cleanup.
		}
	}()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close() //nolint:errcheck // the write error is what gets reported.
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmpName, filepath.Clean(path)); err != nil {
		return err
	}
	cleanup = false
	return nil
}
