// Package mcpdaemon is the client and control half of the shared, loopback-only
// Fabrik MCP daemon: the on-disk discovery record, the health probe, the
// lifecycle calls (ensure/stop), scoped session registration, and the stdio
// proxy an agent host uses while it speaks stdio.
//
// The HTTP server itself lives in the mcpdaemon/server subpackage, so this
// package stays importable from anywhere in the tree — Canvas ACP runtimes, IDE
// config registration, and the GUI façade all link it without pulling the tool
// server in.
//
// The daemon is a singleton per discovery path: an O_EXCL sidecar lock plus an
// atomically written <fabrik dir>/mcp-daemon.json record identify the live
// owner, a bearer token gates every endpoint, and an older daemon (by semver or
// issue-schema capability) is replaced instead of being refused.
package mcpdaemon

import (
	"errors"
	"time"
)

// ErrAlreadyRunning means a live, compatible daemon already owns the discovery
// path and the caller did not ask to replace it.
var ErrAlreadyRunning = errors.New("fabrik: mcp daemon already running")

const (
	// DefaultBindAddr binds an ephemeral loopback port.
	DefaultBindAddr = "127.0.0.1:0"
	// InfoFileName is the discovery file written inside the Fabrik directory.
	InfoFileName = "mcp-daemon.json"

	// InfoPathEnv overrides the discovery path (used for isolated daemons and
	// inherited by a spawned `fabrik mcp serve` child).
	InfoPathEnv = "FABRIK_MCP_DAEMON_JSON"

	// HealthPath answers the token-gated liveness probe.
	HealthPath = "/health"
	// SessionsPath mints and drops scoped sessions.
	SessionsPath = "/internal/sessions"
	// TurnPathSegment is the sub-path that re-binds one live scoped session to
	// the host turn that is about to run.
	TurnPathSegment = "turn"
	// ShutdownPath stops the daemon.
	ShutdownPath = "/internal/shutdown"
	// MCPPath serves Streamable HTTP.
	MCPPath = "/mcp"
	// SSEPath serves the legacy SSE stream; MessagePath is its POST endpoint.
	SSEPath     = "/sse"
	MessagePath = "/message"

	// SessionQueryParam / SessionHeader select a registered scoped session.
	SessionQueryParam = "session_token"
	SessionHeader     = "X-Fabrik-Session-Token"
	CwdHeader         = "X-Fabrik-Cwd"
	ToolsHeader       = "X-Fabrik-Tools"
	Trim2Header       = "X-Fabrik-Trim2"
	TokenHeader       = "X-Fabrik-MCP-Token" //nolint:gosec // G101: header name, not a credential.

	SessionIDHeader = "Mcp-Session-Id"

	// MaxInternalBody caps JSON bodies on the internal control endpoints.
	MaxInternalBody = 1 << 20
	// DefaultMaxSessions caps the number of live scoped sessions the daemon
	// keeps in memory; the oldest idle session is evicted when the cap is hit.
	DefaultMaxSessions = 256
	// DefaultSessionTTL bounds how long an idle scoped session stays alive.
	DefaultSessionTTL = 24 * time.Hour

	// ProbeTimeout bounds discovery/health probes so a dead owner is detected
	// quickly instead of hanging an agent host at start-up.
	ProbeTimeout = 500 * time.Millisecond
	// ShutdownWait bounds how long Stop waits for a daemon to go down.
	ShutdownWait = 3 * time.Second
	// StartupWait bounds how long EnsureRunning waits for a spawned daemon.
	StartupWait = 5 * time.Second
	// CloseGrace bounds the graceful drain before connections are dropped.
	CloseGrace = 2 * time.Second
)

// DaemonInfo is the on-disk mcp-daemon.json discovery record.
type DaemonInfo struct {
	BaseURL        string `json:"base_url"`
	URL            string `json:"url"`
	SSEURL         string `json:"sse_url,omitempty"`
	Token          string `json:"token"`
	Version        string `json:"version"`
	StartedAt      string `json:"started_at"`
	PID            int    `json:"pid"`
	SchemaVersion  int    `json:"schema_version,omitempty"`
	ChatTools      bool   `json:"chat_tools,omitempty"`
	ChatTurnPolicy bool   `json:"chat_turn_policy,omitempty"`
	// ChatActions marks a daemon that serves the action surface an agent
	// turn needs (git_inspect, git_commit, local_build, implement). The
	// earlier chat flags stayed true across a release that lacked those
	// tools, so they cannot prove an older live daemon can police an agent
	// turn on their own.
	ChatActions bool `json:"chat_actions,omitempty"`
	// ChatGitRemote marks a daemon that serves the narrow remote-Git chat
	// actions (git_fetch, git_pull, git_push). A runtime skips an older daemon
	// without it for an agent turn, because that daemon would not expose the
	// remote Git tools the turn may request.
	ChatGitRemote bool `json:"chat_git_remote,omitempty"`
	// ChatTurnRebind marks a daemon that can atomically re-bind a live scoped
	// session to a new host turn (POST /internal/sessions/{token}/turn). A
	// runtime that sees it may keep one stable MCP session per chat thread
	// and one warm provider server across turns; a daemon without it forces
	// the strict per-turn registration the older builds require.
	ChatTurnRebind bool `json:"chat_turn_rebind,omitempty"`
	// ChatRenderHTML marks a daemon that serves chat_render_html, the inline
	// page tool every chat turn exposes. A daemon built before it would strip
	// the tool from every provider's turn, so runtimes skip one without it.
	ChatRenderHTML bool `json:"chat_render_html,omitempty"`
}

// SessionTurnPath is the control endpoint that atomically re-binds one live
// scoped session to the host turn that is about to run. It lives under
// SessionsPath so the same bearer gate and token namespace apply.
func SessionTurnPath(sessionToken string) string {
	return SessionsPath + "/" + sessionToken + "/" + TurnPathSegment
}

// EnsureOptions configures EnsureRunning.
type EnsureOptions struct {
	// InfoPath is the discovery file path; empty means the Fabrik default.
	InfoPath string
	// BinPath is the fabrik binary to spawn; empty means os.Executable().
	BinPath string
	// BindAddr is forwarded to the spawned `fabrik mcp serve`.
	BindAddr string
}

// SessionRegisterResponse answers POST /internal/sessions.
type SessionRegisterResponse struct {
	SessionToken string `json:"session_token"`
	MCPURL       string `json:"mcp_url"`
	SSEURL       string `json:"sse_url"`
	// ExpiresAt is empty: scoped sessions are removed after their idle TTL
	// (mcpdaemon.DefaultSessionTTL, 24h) or when deleted / the daemon stops.
	ExpiresAt string `json:"expires_at"`
}
