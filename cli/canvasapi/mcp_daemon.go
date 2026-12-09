package canvasapi

import (
	"context"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
)

// MCPDaemonInfo is the public view of the shared loopback MCP daemon's
// discovery record. The bearer token is deliberately not exposed: the GUI only
// needs status and endpoints, and every authenticated host gets its own scoped
// session instead of the daemon token.
type MCPDaemonInfo struct {
	PID           int    `json:"pid"`
	BaseURL       string `json:"base_url"`
	URL           string `json:"url"`
	SSEURL        string `json:"sse_url"`
	Version       string `json:"version"`
	SchemaVersion int    `json:"schema_version"`
}

// EnsureMCPDaemon returns a healthy, up-to-date daemon, spawning a detached
// `fabrik mcp serve` when none is running and replacing an older one. An empty
// binPath means the running fabrik binary.
func EnsureMCPDaemon(ctx context.Context, binPath string) (MCPDaemonInfo, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	info, err := mcpdaemon.EnsureRunning(ctx, mcpdaemon.EnsureOptions{
		BinPath: strings.TrimSpace(binPath),
	})
	if err != nil {
		return MCPDaemonInfo{}, err
	}
	return publicMCPDaemonInfo(info), nil
}

// ReadMCPDaemon reports the shared daemon that is running right now without
// spawning one, so a host start-up never blocks on a dead or missing daemon.
func ReadMCPDaemon() (MCPDaemonInfo, bool) {
	info, ok := mcpdaemon.ReadInfo("")
	if !ok {
		return MCPDaemonInfo{}, false
	}
	return publicMCPDaemonInfo(info), true
}

// publicMCPDaemonInfo narrows the internal discovery record to its public
// status fields.
func publicMCPDaemonInfo(info mcpdaemon.DaemonInfo) MCPDaemonInfo {
	return MCPDaemonInfo{
		PID:           info.PID,
		BaseURL:       info.BaseURL,
		URL:           info.URL,
		SSEURL:        info.SSEURL,
		Version:       info.Version,
		SchemaVersion: info.SchemaVersion,
	}
}
