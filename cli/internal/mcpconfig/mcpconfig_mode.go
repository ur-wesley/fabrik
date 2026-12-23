package mcpconfig

import (
	"net/url"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
)

// This file holds the transport decision behind host registration: the same
// per-host config shapes, written for a plain stdio server, for a `--connect`
// stdio proxy, or for the shared daemon's Streamable HTTP endpoint.

// RegisterMode selects the MCP transport written into host configs.
type RegisterMode int

const (
	// ModeStdio writes a local `fabrik mcp` stdio server everywhere: the
	// transport that always works.
	ModeStdio RegisterMode = iota
	// ModeConnect writes `fabrik mcp --connect`, which ensures the shared
	// daemon (spawning or replacing one) and proxies stdio to it, falling back
	// to the in-process server when connecting fails.
	ModeConnect
	// ModeHTTP writes the shared daemon's Streamable HTTP endpoint for hosts
	// that support remote servers, and --connect for stdio-only hosts.
	ModeHTTP
)

// registerSpec carries one transport decision through the per-host writers.
type registerSpec struct {
	daemon *mcpdaemon.DaemonInfo
	mode   RegisterMode
}

// stdioSpec is the always-works transport: a bare `fabrik mcp` command.
func stdioSpec() registerSpec { return registerSpec{mode: ModeStdio} }

// args is the stdio argument list for the spec's transport. A bare `fabrik mcp`
// already proxies to a daemon that appears later, so --connect is only written
// when the host must start the daemon itself.
func (s registerSpec) args() []any {
	if s.mode == ModeStdio {
		return []any{"mcp"}
	}
	return []any{"mcp", "--connect"}
}

// yamlArgs renders args() as the DeepSeek Cordis patch list.
func (s registerSpec) yamlArgs() string {
	if s.mode == ModeStdio {
		return "['mcp']"
	}
	return "['mcp', '--connect']"
}

// remote returns the daemon endpoint with repoRoot pinned as ?cwd= plus the
// bearer credential, reporting false when this host keeps a stdio server.
func (s registerSpec) remote(repoRoot string) (endpoint, authorization string, ok bool) {
	if s.mode != ModeHTTP || s.daemon == nil {
		return "", "", false
	}
	endpoint = daemonURLWithCwd(s.daemon.URL, repoRoot)
	token := strings.TrimSpace(s.daemon.Token)
	if endpoint == "" || token == "" {
		return "", "", false
	}
	return endpoint, "Bearer " + token, true
}

// daemonURLWithCwd pins the repository on the shared daemon endpoint, so the
// daemon resolves that repo's issues and memory without a scoped session.
func daemonURLWithCwd(rawURL, cwd string) string {
	endpoint := strings.TrimSpace(rawURL)
	if endpoint == "" {
		return ""
	}
	clean := strings.TrimSpace(cwd)
	if clean == "" {
		return endpoint
	}
	sep := "?"
	if strings.Contains(endpoint, "?") {
		sep = "&"
	}
	return endpoint + sep + "cwd=" + url.QueryEscape(clean)
}

// repoCursorEntry is the repo-local .cursor/mcp.json shape. It never carries
// a bearer credential: committable repo configs get the local stdio proxy so
// the shared daemon token never leaves the user's home directory.
func (s registerSpec) repoCursorEntry() map[string]any {
	return s.stdioEntry()
}

// t3CodeEntry is the repo-local .mcp.json shape for T3 Code (and Claude Code
// compatible discovery). Like .cursor/mcp.json, it is committable so it stays
// credential-free and uses the local stdio or --connect proxy.
func (s registerSpec) t3CodeEntry() map[string]any {
	return s.stdioEntry()
}

// cursorEntry is the Cursor mcpServers shape for the user-scoped ~/.cursor
// config: a remote server when the shared daemon can serve it, otherwise the
// local stdio command.
func (s registerSpec) cursorEntry(repoRoot string) map[string]any {
	if endpoint, authorization, ok := s.remote(repoRoot); ok {
		return map[string]any{
			"url":     endpoint,
			"headers": map[string]any{"Authorization": authorization},
		}
	}
	return s.stdioEntry()
}

// stdioEntry is the mcpServers shape for hosts that only launch stdio servers
// (Pi, Antigravity, Gemini CLI): the command plus the transport argument.
func (s registerSpec) stdioEntry() map[string]any {
	return map[string]any{
		"command": commandPath(),
		"args":    s.args(),
	}
}

// openCodeEntry is the OpenCode mcp.fabrik shape per
// https://opencode.ai/docs/mcp-servers/ (local server: type local, command
// array, enabled flag). opencode.json lives in the repository, so it always
// uses the stdio/--connect proxy and never stores a daemon bearer token.
// Cursor/Pi/Antigravity/Gemini CLI keep the mcpServers shape via cursorEntry;
// DeepSeek Harness uses its own Cordis patch row.
func (s registerSpec) openCodeEntry(_ string) map[string]any {
	return map[string]any{
		"type":    "local",
		"command": append([]any{commandPath()}, s.args()...),
		"enabled": true,
	}
}
