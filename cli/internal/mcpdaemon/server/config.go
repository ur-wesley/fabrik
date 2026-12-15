package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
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

// configForRequest resolves the SessionConfig behind one HTTP request from the
// immutable auth snapshot authed attached to the request context. A scoped
// session keeps its bound cwd/tools and ignores request overrides; unscoped
// requests get a validated, normalized cwd. Requests without auth context fail
// closed to an empty config.
func (s *Server) configForRequest(r *http.Request) mcpsession.SessionConfig {
	auth, ok := requestAuthFromContext(r.Context())
	if !ok {
		return mcpsession.SessionConfig{}
	}
	if auth.scoped {
		return auth.cfg
	}
	cfg := mcpsession.SessionConfigFromEnv()
	o := overridesForRequest(r)
	if o.cwd != "" {
		if clean, err := validateRequestCwd(o.cwd); err == nil {
			cfg.Cwd = clean
		}
	}
	if o.tools != "" {
		cfg.RawTools = o.tools
		cfg.Tools = nil
	}
	if o.trim2 != "" {
		cfg.Trim2Mode = o.trim2
	}
	return cfg
}

// validatedRequest rejects an unscoped daemon request carrying an invalid cwd
// before the MCP SDK handler runs. Scoped session requests use their bound
// cwd and ignore request overrides. Missing auth context fails closed.
func (s *Server) validatedRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, ok := requestAuthFromContext(r.Context())
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
			return
		}
		if !auth.scoped {
			raw := firstNonEmpty(r.Header.Get(mcpdaemon.CwdHeader), r.URL.Query().Get("cwd"))
			if raw != "" {
				if _, err := validateRequestCwd(raw); err != nil {
					writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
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

// validateRequestCwd validates and normalizes an unscoped daemon request cwd:
// absolute, existing directory, no control characters and no traversal segment.
func validateRequestCwd(raw string) (string, error) {
	path := strings.TrimSpace(raw)
	if path == "" {
		return "", nil
	}
	if err := validateBoundCwd(path); err != nil {
		return "", err
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("fabrik: cwd %q must be an absolute path", path)
	}
	clean := filepath.Clean(path)
	//nolint:gosec // G703: validateBoundCwd rejects traversal; unscoped cwd is caller-supplied.
	info, err := os.Stat(clean)
	if err != nil {
		return "", fmt.Errorf("fabrik: cwd %q: %w", path, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("fabrik: cwd %q is not a directory", path)
	}
	return clean, nil
}

// validateBoundCwd applies the path-shape checks that hold for both bound
// session configs and request-provided cwds, without requiring the path to
// exist (unit tests and callers may pin a soon-to-be-created repository).
func validateBoundCwd(raw string) error {
	path := strings.TrimSpace(raw)
	if path == "" {
		return nil
	}
	for _, r := range path {
		if r == 0 || r < 0x20 || r == 0x7f {
			return fmt.Errorf("fabrik: path %q contains control characters", path)
		}
	}
	if hasTraversalSegment(path) {
		return fmt.Errorf("fabrik: path %q contains a traversal segment", path)
	}
	return nil
}

func hasTraversalSegment(path string) bool {
	for _, seg := range strings.FieldsFunc(path, func(r rune) bool {
		return r == '/' || r == '\\'
	}) {
		if seg == ".." {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
