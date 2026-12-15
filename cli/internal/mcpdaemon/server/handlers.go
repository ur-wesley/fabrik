package server

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
	"github.com/ur-wesley/fabrik/cli/internal/mcpsession"
)

// sessionEntry is one registered scoped session plus the timestamps used for
// idle expiration and LRU eviction.
type sessionEntry struct {
	createdAt time.Time
	lastUsed  time.Time
	cfg       mcpsession.SessionConfig
}

// adminOnly wraps an internal control handler that requires the daemon's
// global admin bearer token. Scoped session tokens are refused here so they can
// never mint, delete, rebind, or shut down sessions.
func (s *Server) adminOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.adminAuthorized(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// authed wraps an MCP handler. A request may authenticate with the daemon's
// admin token or with a live scoped session token; the latter only resolves
// that session's bound scope and never grants internal control access.
func (s *Server) authed(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.requestAuthorized(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// authorized is the daemon-admin token check, kept as a named helper for the
// handlers that also validate directly.
func (s *Server) authorized(r *http.Request) bool {
	return s.adminAuthorized(r)
}

// adminAuthorized accepts the daemon's global token as a bearer credential, the
// X-Fabrik-MCP-Token header, or a ?token= query parameter. Comparisons are
// constant-time.
func (s *Server) adminAuthorized(r *http.Request) bool {
	if s.token == "" {
		return false
	}
	if constantTimeEqual(bearerToken(r.Header.Get("Authorization")), s.token) {
		return true
	}
	if constantTimeEqual(strings.TrimSpace(r.Header.Get(mcpdaemon.TokenHeader)), s.token) {
		return true
	}
	return constantTimeEqual(strings.TrimSpace(r.URL.Query().Get("token")), s.token)
}

// requestAuthorized accepts either a live scoped session token (in the
// session header or query parameter) or the daemon-admin token. A presented
// but unknown/expired session token is refused even if an admin token is also
// present, so stale clients re-register instead of silently falling back.
func (s *Server) requestAuthorized(r *http.Request) bool {
	if tok := requestSessionToken(r); tok != "" {
		_, ok := s.session(tok)
		return ok
	}
	if tok := bearerToken(r.Header.Get("Authorization")); tok != "" && !constantTimeEqual(tok, s.token) {
		if _, ok := s.session(tok); ok {
			return true
		}
	}
	return s.adminAuthorized(r)
}

func constantTimeEqual(got, want string) bool {
	if got == "" || want == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	if !s.adminAuthorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"pid":            s.info.PID,
		"version":        s.info.Version,
		"schema_version": s.info.SchemaVersion,
		"sessions":       s.sessionCount(),
	})
}

// handleSessionRegister mints a scoped session token for one host: the posted
// SessionConfig is pinned to that token, so later requests carrying it resolve
// the same cwd, tools, and policy.
func (s *Server) handleSessionRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	if !s.adminAuthorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, mcpdaemon.MaxInternalBody))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "bad body"})
		return
	}
	var cfg mcpsession.SessionConfig
	if len(bytes.TrimSpace(body)) > 0 {
		if uerr := json.Unmarshal(body, &cfg); uerr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "bad session config"})
			return
		}
	}
	if err := validateBoundCwd(cfg.Cwd); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if err := validateBoundCwd(cfg.RepoPath); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	token, err := mcpdaemon.RandomToken()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "token"})
		return
	}
	s.saveSession(token, cfg)
	writeJSON(w, http.StatusOK, mcpdaemon.SessionRegisterResponse{
		SessionToken: token,
		MCPURL:       s.info.BaseURL + mcpdaemon.MCPPath + "?" + mcpdaemon.SessionQueryParam + "=" + token,
		SSEURL:       s.info.BaseURL + mcpdaemon.SSEPath + "?" + mcpdaemon.SessionQueryParam + "=" + token,
	})
}

func (s *Server) handleSessionDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	if !s.adminAuthorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
		return
	}
	token := strings.TrimPrefix(r.URL.Path, mcpdaemon.SessionsPath+"/")
	if !s.deleteSession(token) {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "unknown session"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleSessionRoute dispatches the scoped-session sub-paths:
// DELETE /internal/sessions/{token} drops a session and
// POST /internal/sessions/{token}/turn re-binds it to a new host turn.
func (s *Server) handleSessionRoute(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, mcpdaemon.SessionsPath+"/")
	token, action, _ := strings.Cut(rest, "/")
	switch action {
	case "":
		s.handleSessionDelete(w, r)
	case mcpdaemon.TurnPathSegment:
		s.handleSessionTurn(w, r, token)
	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "unknown session action"})
	}
}

// handleSessionTurn atomically re-binds one live scoped session to the host
// turn that is about to run. A warm provider server keeps its MCP URL and
// token across turns, so the daemon session itself must be moved forward: the
// posted config replaces the turn-scoped half (turn id, tool surface, access
// mode, parent agent, subagent policy) while the registration identity (cwd,
// repo, host session, board, host token, canvas/memory dirs) never changes.
func (s *Server) handleSessionTurn(w http.ResponseWriter, r *http.Request, token string) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	if !s.adminAuthorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, mcpdaemon.MaxInternalBody))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "bad body"})
		return
	}
	var cfg mcpsession.SessionConfig
	if len(bytes.TrimSpace(body)) > 0 {
		if uerr := json.Unmarshal(body, &cfg); uerr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "bad session config"})
			return
		}
	}
	if !s.rebindSessionTurn(token, cfg) {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "unknown session"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// mergeTurnConfig applies the turn-scoped half of patch onto a registered
// session and keeps every identity field from current. A turn patch can narrow
// or move the turn, never re-home the session onto another repo, host session
// or board.
func mergeTurnConfig(current, patch mcpsession.SessionConfig) mcpsession.SessionConfig {
	current.TurnID = patch.TurnID
	current.RawTools = patch.RawTools
	current.Tools = patch.Tools
	current.Trim2Mode = patch.Trim2Mode
	current.AccessMode = patch.AccessMode
	current.ParentProvider = patch.ParentProvider
	current.ParentAgent = patch.ParentAgent
	current.AllowedSubagents = patch.AllowedSubagents
	current.HasAllowedSubagents = patch.HasAllowedSubagents
	current.SubagentModels = patch.SubagentModels
	current.FastModel = patch.FastModel
	current.SubagentDepth = patch.SubagentDepth
	current.HasSubagentDepth = patch.HasSubagentDepth
	return current
}

// rebindSessionTurn moves one registered session to the posted turn under the
// server lock, so a concurrent MCP request sees either the old turn or the new
// one, never a half-applied pair.
func (s *Server) rebindSessionTurn(token string, patch mcpsession.SessionConfig) bool {
	token = strings.TrimSpace(token)
	if token == "" {
		return false
	}
	now := s.nowTime()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneSessionsLocked(now)
	key, entry, ok := s.lookupSessionLocked(token)
	if !ok {
		return false
	}
	entry.cfg = mergeTurnConfig(entry.cfg, patch)
	entry.lastUsed = now
	s.sessions[key] = entry
	return true
}

// handleShutdown answers first, then tears the daemon down asynchronously so
// the caller is not racing the socket it is waiting on.
func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	if !s.adminAuthorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	// The shutdown must outlive the request whose answer just went out, so it
	// cannot inherit r.Context(); Close bounds the drain itself.
	//nolint:contextcheck // shutdown deliberately detaches from the request context
	go func() {
		//nolint:errcheck // shutdown path: Close cleanup errors are not actionable.
		_ = s.Close()
	}()
}

func (s *Server) nowTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *Server) sessionTTLValue() time.Duration {
	if s.sessionTTL <= 0 {
		return mcpdaemon.DefaultSessionTTL
	}
	return s.sessionTTL
}

func (s *Server) maxSessionsValue() int {
	if s.maxSessions <= 0 {
		return mcpdaemon.DefaultMaxSessions
	}
	return s.maxSessions
}

// pruneSessionsLocked drops idle sessions past their TTL. The caller holds s.mu.
func (s *Server) pruneSessionsLocked(now time.Time) {
	ttl := s.sessionTTLValue()
	for tok, entry := range s.sessions {
		if now.Sub(entry.lastUsed) >= ttl {
			delete(s.sessions, tok)
		}
	}
	// Defensive bound in case the configured cap was lowered after sessions
	// were registered.
	max := s.maxSessionsValue()
	for len(s.sessions) > max {
		s.evictOldestLocked()
	}
}

// evictOldestLocked drops the least recently used session. The caller holds s.mu.
func (s *Server) evictOldestLocked() {
	var oldestKey string
	var oldest time.Time
	found := false
	for tok, entry := range s.sessions {
		if !found || entry.lastUsed.Before(oldest) {
			oldestKey, oldest, found = tok, entry.lastUsed, true
		}
	}
	if found {
		delete(s.sessions, oldestKey)
	}
}

// lookupSessionLocked finds a session using a constant-time token comparison.
// The caller holds s.mu.
func (s *Server) lookupSessionLocked(token string) (string, sessionEntry, bool) {
	if token == "" {
		return "", sessionEntry{}, false
	}
	for key, entry := range s.sessions {
		if constantTimeEqual(key, token) {
			return key, entry, true
		}
	}
	return "", sessionEntry{}, false
}

func (s *Server) saveSession(token string, cfg mcpsession.SessionConfig) {
	now := s.nowTime()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneSessionsLocked(now)
	if _, _, exists := s.lookupSessionLocked(token); !exists {
		max := s.maxSessionsValue()
		for len(s.sessions) >= max {
			s.evictOldestLocked()
		}
	}
	entry := sessionEntry{cfg: cfg, createdAt: now, lastUsed: now}
	if _, prev, ok := s.lookupSessionLocked(token); ok {
		entry.createdAt = prev.createdAt
	}
	s.sessions[token] = entry
}

func (s *Server) session(token string) (mcpsession.SessionConfig, bool) {
	if token == "" {
		return mcpsession.SessionConfig{}, false
	}
	now := s.nowTime()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneSessionsLocked(now)
	key, entry, ok := s.lookupSessionLocked(token)
	if !ok {
		return mcpsession.SessionConfig{}, false
	}
	entry.lastUsed = now
	s.sessions[key] = entry
	return entry.cfg, true
}

func (s *Server) deleteSession(token string) bool {
	if token == "" {
		return false
	}
	now := s.nowTime()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneSessionsLocked(now)
	key, _, ok := s.lookupSessionLocked(token)
	if !ok {
		return false
	}
	delete(s.sessions, key)
	return true
}

func (s *Server) sessionCount() int {
	now := s.nowTime()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneSessionsLocked(now)
	return len(s.sessions)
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
	if err := json.NewEncoder(w).Encode(v); err != nil {
		return
	}
}
