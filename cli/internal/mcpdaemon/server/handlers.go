package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
	"github.com/ur-wesley/fabrik/cli/internal/mcpsession"
)

// authed wraps a handler that requires the daemon bearer token.
func (s *Server) authed(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.authorized(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// authorized accepts the token as a bearer credential, the X-Fabrik-MCP-Token
// header, or a ?token= query parameter (needed by MCP clients that can only be
// configured with a URL).
func (s *Server) authorized(r *http.Request) bool {
	if s.token == "" {
		return false
	}
	if bearerToken(r.Header.Get("Authorization")) == s.token {
		return true
	}
	if r.Header.Get(mcpdaemon.TokenHeader) == s.token {
		return true
	}
	return r.URL.Query().Get("token") == s.token
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	if !s.authorized(r) {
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
	if !s.authorized(r) {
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
	if !s.authorized(r) {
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
	if !s.authorized(r) {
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
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.sessions[token]
	if !ok {
		return false
	}
	s.sessions[token] = mergeTurnConfig(current, patch)
	return true
}

// handleShutdown answers first, then tears the daemon down asynchronously so
// the caller is not racing the socket it is waiting on.
func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	if !s.authorized(r) {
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

func (s *Server) saveSession(token string, cfg mcpsession.SessionConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[token] = cfg
}

func (s *Server) session(token string) (mcpsession.SessionConfig, bool) {
	if token == "" {
		return mcpsession.SessionConfig{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, ok := s.sessions[token]
	return cfg, ok
}

func (s *Server) deleteSession(token string) bool {
	if token == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sessions[token]; !ok {
		return false
	}
	delete(s.sessions, token)
	return true
}

func (s *Server) sessionCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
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
