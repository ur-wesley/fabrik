//go:build !server && !headless

package chatgate

import (
	"path"
	"strings"
)

// rule is one allowlisted proxy entry. An exact path matches only itself; a
// prefix (ending in /) matches the prefix plus a non-empty remainder.
type rule struct {
	method string
	exact  string
	prefix string
}

// allowRules is the exact set of T3 routes a full chat UI needs, derived from
// the T3 fork web client and server:
//
//   - /.well-known/t3/environment: environment descriptor at boot.
//   - /api/auth/session GET: only auth route (the gate's bearer token does the
//     real authentication); no other /api/auth route, /oauth/* or /mcp.
//   - /api/projects, /api/projects/mutate: shared project list and mutations.
//   - /api/orchestration/shell + /api/orchestration/threads/*: shell and thread
//     snapshots/history/transcript over HTTP.
//   - /api/observability/v1/traces: browser trace export (204).
//   - /api/pull-requests/diff, /api/preview/open, /api/preview/tunnel,
//     /api/preview-stream/*: PR diff and preview browser stream/upload/download.
//   - /api/assets/*: signed asset URLs (images, media, file previews). The
//     signature is in the path; the T3 bearer token is still added.
//   - /api/attachments/upload/*: signed attachment upload target.
//   - /api/voice/*: composer dictation and read-aloud HTTP endpoints.
//   - /ws: orchestration RPC and streaming; /ws/voice: live speech socket.
var allowRules = []rule{
	{method: "GET", exact: "/.well-known/t3/environment"},
	{method: "GET", exact: "/api/auth/session"},
	{method: "GET", exact: "/api/projects"},
	{method: "POST", exact: "/api/projects/mutate"},
	{method: "GET", exact: "/api/orchestration/shell"},
	{method: "GET", prefix: "/api/orchestration/threads/"},
	{method: "POST", exact: "/api/observability/v1/traces"},
	{method: "POST", exact: "/api/pull-requests/diff"},
	{method: "POST", exact: "/api/preview/open"},
	{method: "GET", exact: "/api/preview/tunnel"},
	{method: "GET", prefix: "/api/preview-stream/"},
	{method: "POST", exact: "/api/preview-stream/upload"},
	{method: "GET", prefix: "/api/assets/"},
	{method: "HEAD", prefix: "/api/assets/"},
	{method: "POST", prefix: "/api/attachments/upload/"},
	{method: "GET", prefix: "/api/voice/"},
	{method: "POST", prefix: "/api/voice/"},
	{method: "GET", exact: "/ws"},
	{method: "GET", exact: "/ws/voice"},
}

// allowed reports whether method+cleaned path is in the proxy allowlist.
func allowed(method, p string) bool {
	for _, r := range allowRules {
		if r.method != method {
			continue
		}
		if r.exact != "" && p == r.exact {
			return true
		}
		if r.prefix != "" && strings.HasPrefix(p, r.prefix) && len(p) > len(r.prefix) {
			return true
		}
	}
	return false
}

// IsBackendPath reports whether p is in a T3 backend namespace that must never
// fall back to index.html (denied paths answer 404).
func IsBackendPath(p string) bool {
	for _, prefix := range []string{"/api", "/oauth", "/mcp", "/ws"} {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return true
		}
	}
	return false
}

// CleanRequestPath normalizes a request path and rejects traversal tricks.
// It returns (cleaned, ok). Trailing slashes are dropped except for "/".
func CleanRequestPath(raw string) (string, bool) {
	if raw == "" || !strings.HasPrefix(raw, "/") {
		return "", false
	}
	if strings.ContainsAny(raw, "\\\x00") {
		return "", false
	}
	p := raw
	if p != "/" {
		p = strings.TrimRight(p, "/")
		if p == "" {
			p = "/"
		}
	}
	if path.Clean(p) != p {
		return "", false
	}
	return p, true
}
