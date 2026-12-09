package server

import (
	"net/http"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
	"github.com/ur-wesley/fabrik/cli/internal/mcpsession"
)

// requestOverrides are the per-request session values a host may pass on the
// URL (?cwd=, ?tools=, ?trim2=) or as headers.
type requestOverrides struct {
	cwd   string
	tools string
	trim2 string
}

// configForRequest resolves the SessionConfig behind one HTTP request: a
// registered scoped session when its token is presented, otherwise the daemon's
// own environment plus the request's explicit overrides.
func (s *Server) configForRequest(r *http.Request) mcpsession.SessionConfig {
	overrides := overridesForRequest(r)
	if scoped, ok := s.session(requestSessionToken(r)); ok {
		return withOverrides(scoped, overrides, false)
	}
	return withOverrides(mcpsession.SessionConfigFromEnv(), overrides, true)
}

func requestSessionToken(r *http.Request) string {
	if token := strings.TrimSpace(r.Header.Get(mcpdaemon.SessionHeader)); token != "" {
		return token
	}
	return strings.TrimSpace(r.URL.Query().Get(mcpdaemon.SessionQueryParam))
}

func overridesForRequest(r *http.Request) requestOverrides {
	q := r.URL.Query()
	return requestOverrides{
		cwd:   firstNonEmpty(r.Header.Get(mcpdaemon.CwdHeader), q.Get("cwd")),
		tools: firstNonEmpty(r.Header.Get(mcpdaemon.ToolsHeader), q.Get("tools")),
		trim2: firstNonEmpty(r.Header.Get(mcpdaemon.Trim2Header), q.Get("trim2")),
	}
}

// withOverrides applies explicit request values. A stored session keeps its own
// values and only fills the gaps it left empty; the environment-derived config
// is overridden because the daemon's working directory is not the caller's
// repository.
func withOverrides(cfg mcpsession.SessionConfig, o requestOverrides, override bool) mcpsession.SessionConfig {
	if o.cwd != "" && (override || strings.TrimSpace(cfg.Cwd) == "") {
		cfg.Cwd = o.cwd
	}
	if o.tools != "" && (override || (strings.TrimSpace(cfg.RawTools) == "" && len(cfg.Tools) == 0)) {
		cfg.RawTools = o.tools
		cfg.Tools = nil
	}
	if o.trim2 != "" && (override || strings.TrimSpace(cfg.Trim2Mode) == "") {
		cfg.Trim2Mode = o.trim2
	}
	return cfg
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
