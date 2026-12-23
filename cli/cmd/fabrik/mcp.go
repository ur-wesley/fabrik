package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/internal/apps"
	"github.com/ur-wesley/fabrik/cli/internal/clierr"
	"github.com/ur-wesley/fabrik/cli/internal/mcpconfig"
	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
	mcpdaemonserver "github.com/ur-wesley/fabrik/cli/internal/mcpdaemon/server"
	"github.com/ur-wesley/fabrik/cli/internal/mcpserver"
	"github.com/ur-wesley/fabrik/cli/internal/version"
)

func newMCPCmd() *cobra.Command {
	var connect bool
	var standalone bool
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Stdio MCP server, or a proxy to the shared MCP daemon",
		Long: `Serve Fabrik's MCP tools over stdio.

With no flag this runs the in-process stdio server, except when a compatible
shared daemon is already running and no isolated FABRIK_MEMORY_DIR is set, in
which case stdio is proxied to that daemon. --connect ensures the daemon exists
(spawning a detached one and replacing an older version) and always proxies;
--standalone never looks at the daemon. If connecting fails, stdio falls back to
the in-process server so an agent host never breaks.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runMCP(cmd, connect, standalone)
		},
	}
	cmd.Flags().BoolVar(&connect, "connect", false,
		"ensure the shared MCP daemon is running (spawn/replace) and proxy stdio to it")
	cmd.Flags().BoolVar(&standalone, "standalone", false,
		"force the in-process stdio server and ignore any running daemon")
	cmd.AddCommand(newMCPServeCmd(), newMCPStatusCmd(), newMCPStopCmd(), newMCPRegisterCmd())
	return cmd
}

// runMCP picks the transport for a bare `fabrik mcp` invocation.
func runMCP(cmd *cobra.Command, connect, standalone bool) error {
	if standalone {
		return mcpserver.Run(cmd.Context())
	}
	if connect {
		return connectMCPDaemon(cmd)
	}
	info, ok := mcpdaemon.ReadInfo("")
	if shouldProxyToDaemon(info, ok) {
		perr := proxyMCPStdio(cmd, info)
		if perr == nil {
			return nil
		}
		writeErr(cmd, "fabrik mcp: daemon proxy failed (%v); using standalone stdio\n", perr)
	}
	return mcpserver.Run(cmd.Context())
}

// shouldProxyToDaemon reports whether a bare `fabrik mcp` should reuse a
// running daemon. Zero-surprise default: an isolated store (FABRIK_MEMORY_DIR)
// or a missing/older daemon keeps the local stdio server, so
// `echo ... | fabrik mcp` and isolated tests behave exactly as before.
func shouldProxyToDaemon(info mcpdaemon.DaemonInfo, running bool) bool {
	if !running || os.Getenv("FABRIK_MEMORY_DIR") != "" {
		return false
	}
	return !mcpdaemon.NeedsUpgrade(info, version.Get(), mcpdaemon.SchemaVersion())
}

// connectMCPDaemon ensures a current daemon and proxies stdio to it, falling
// back to the in-process server on any failure.
func connectMCPDaemon(cmd *cobra.Command) error {
	info, err := mcpdaemon.EnsureRunning(cmd.Context(), mcpdaemon.EnsureOptions{})
	if err == nil {
		err = proxyMCPStdio(cmd, info)
	}
	if err == nil {
		return nil
	}
	writeErr(cmd, "fabrik mcp: daemon connect failed (%v); using standalone stdio\n", err)
	return mcpserver.Run(cmd.Context())
}

func proxyMCPStdio(cmd *cobra.Command, info mcpdaemon.DaemonInfo) error {
	return mcpdaemon.ConnectStdioProxy(
		cmd.Context(), info, mcpserver.SessionConfigFromEnv(), cmd.InOrStdin(), cmd.OutOrStdout(),
	)
}

func newMCPServeCmd() *cobra.Command {
	var addr string
	var replace bool
	var jsonOnly bool
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the shared loopback MCP daemon (Streamable HTTP /mcp + SSE /sse)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			srv, err := mcpdaemonserver.NewServer(mcpdaemonserver.Options{BindAddr: addr, Replace: replace})
			if err != nil {
				return err
			}
			info := srv.Info()
			if jsonOnly {
				raw, merr := json.Marshal(info)
				if merr != nil {
					closeQuiet(srv)
					return merr
				}
				writeOutLn(cmd, string(raw))
			} else {
				writeErr(cmd, "fabrik mcp serve: %s (pid %d, version %s)\n", info.BaseURL, info.PID, info.Version)
			}
			return keepDaemonRunning(cmd, srv)
		},
	}
	cmd.Flags().StringVar(&addr, "addr", mcpdaemon.DefaultBindAddr, "loopback bind address")
	cmd.Flags().BoolVar(&replace, "replace", false, "replace a live daemon even when it is current")
	cmd.Flags().BoolVar(&jsonOnly, "json", false, "print the discovery record as one JSON line")
	return cmd
}

// keepDaemonRunning blocks until a signal, context cancellation, or the server
// stops.
func keepDaemonRunning(cmd *cobra.Command, srv *mcpdaemonserver.Server) error {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve() }()
	select {
	case <-sigCh:
		closeQuiet(srv)
		return nil
	case <-cmd.Context().Done():
		closeQuiet(srv)
		return nil
	case err := <-errCh:
		closeQuiet(srv)
		return err
	}
}

// mcpDaemonStatus is the machine-readable `fabrik mcp status --json` shape.
type mcpDaemonStatus struct {
	URL           string `json:"url,omitempty"`
	SSEURL        string `json:"sse_url,omitempty"`
	Version       string `json:"version,omitempty"`
	PID           int    `json:"pid,omitempty"`
	SchemaVersion int    `json:"schema_version,omitempty"`
	Running       bool   `json:"running"`
}

func newMCPStatusCmd() *cobra.Command {
	var jsonOnly bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Report whether the shared MCP daemon is running",
		RunE: func(cmd *cobra.Command, _ []string) error {
			info, ok := mcpdaemon.ReadInfo("")
			if jsonOnly {
				writeJSONBestEffort(cmd.OutOrStdout(), mcpStatus(info, ok))
				return nil
			}
			if !ok {
				writeOutLn(cmd, "running: false")
				return nil
			}
			writeOutLn(cmd, "running: true")
			writeOutLn(cmd, fmt.Sprintf("pid: %d", info.PID))
			writeOutLn(cmd, "url: "+info.URL)
			writeOutLn(cmd, "sse_url: "+info.SSEURL)
			writeOutLn(cmd, "version: "+info.Version)
			writeOutLn(cmd, fmt.Sprintf("schema_version: %d", info.SchemaVersion))
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOnly, "json", false, "machine-readable output")
	return cmd
}

func mcpStatus(info mcpdaemon.DaemonInfo, running bool) mcpDaemonStatus {
	status := mcpDaemonStatus{Running: running}
	if !running {
		return status
	}
	status.PID = info.PID
	status.URL = info.URL
	status.SSEURL = info.SSEURL
	status.Version = info.Version
	status.SchemaVersion = info.SchemaVersion
	return status
}

func newMCPStopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop the shared MCP daemon",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if _, ok := mcpdaemon.ReadInfo(""); !ok {
				writeOutLn(cmd, "no daemon running")
				return nil
			}
			if err := mcpdaemon.Stop(cmd.Context(), ""); err != nil {
				return err
			}
			writeOutLn(cmd, "stopped")
			return nil
		},
	}
}

// MCP transports `fabrik mcp register` can write into host configs.
const (
	registerTransportAuto    = "auto"
	registerTransportHTTP    = "http"
	registerTransportConnect = "connect"
	registerTransportStdio   = "stdio"

	// registerDaemonTimeout bounds the daemon spawn/upgrade a registration run
	// may trigger, so a broken binary never hangs the command.
	registerDaemonTimeout = 10 * time.Second
)

// defaultRegisterApps are the hosts configured when neither --app nor --all is
// given: the two hosts that carry a Fabrik MCP entry in the repo today.
//
//nolint:gochecknoglobals // default selection, intentionally package-level and read-only.
var defaultRegisterApps = []string{apps.Cursor, apps.OpenCode}

func newMCPRegisterCmd() *cobra.Command {
	var appFlags []string
	var transport string
	var repoPath string
	var allApps bool
	cmd := &cobra.Command{
		Use:   "register",
		Short: "Write Fabrik MCP server configs for IDEs and agent harnesses",
		Long: `Write the Fabrik MCP server into the selected host configs.

--transport=auto (the default) ensures the shared loopback daemon and writes its
Streamable HTTP endpoint for hosts that support remote servers, falling back to a
--connect stdio server for the rest. --connect ensures the daemon and proxies
stdio to it, and --stdio writes a plain in-process stdio server. Every transport
degrades to a working stdio server, so a host never loses the Fabrik tools.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runMCPRegister(cmd, appFlags, transport, repoPath, allApps)
		},
	}
	cmd.Flags().StringArrayVar(&appFlags, "app", nil,
		"app to configure (repeatable or comma-separated): cursor,opencode,pi,antigravity,gemini,deepseek,t3code")
	cmd.Flags().StringVar(&transport, "transport", registerTransportAuto, "transport: auto, http, connect, or stdio")
	cmd.Flags().StringVar(&repoPath, "repo", "", "repository root for project configs (default: current directory)")
	cmd.Flags().BoolVar(&allApps, "all", false, "configure every supported app")
	return cmd
}

// runMCPRegister resolves the apps, the transport, and the repo, then writes
// every selected host config.
func runMCPRegister(cmd *cobra.Command, appArgs []string, transport, repoPath string, allApps bool) error {
	selected, err := resolveRegisterApps(appArgs, allApps)
	if err != nil {
		return err
	}
	repo := strings.TrimSpace(repoPath)
	if repo == "" {
		wd, werr := os.Getwd()
		if werr != nil {
			return werr
		}
		repo = wd
	}
	mode, daemon, err := resolveRegisterTransport(cmd, transport)
	if err != nil {
		return err
	}
	if rerr := mcpconfig.RegisterWithMode(selected, repo, mode, daemon); rerr != nil {
		return rerr
	}
	writeOutLn(cmd, fmt.Sprintf("registered fabrik mcp (%s) for %s in %s",
		registerModeName(mode), strings.Join(selected, ","), repo))
	if daemon != nil {
		writeOutLn(cmd, "daemon: "+daemon.URL)
	}
	return nil
}

// resolveRegisterApps maps --app/--all onto a validated app list.
func resolveRegisterApps(appArgs []string, allApps bool) ([]string, error) {
	if allApps {
		return append([]string(nil), apps.All...), nil
	}
	if len(appArgs) == 0 {
		return append([]string(nil), defaultRegisterApps...), nil
	}
	selected, err := apps.Normalize(appArgs)
	if err != nil {
		return nil, err
	}
	if len(selected) == 0 {
		return nil, clierr.Usage("fabrik: select at least one app to register")
	}
	return selected, nil
}

// resolveRegisterTransport picks the transport, ensuring the shared daemon for
// the HTTP transports. An unavailable daemon only fails an explicit
// --transport=http; auto degrades to a --connect stdio server.
func resolveRegisterTransport(
	cmd *cobra.Command, transport string,
) (mcpconfig.RegisterMode, *mcpdaemon.DaemonInfo, error) {
	switch strings.ToLower(strings.TrimSpace(transport)) {
	case "", registerTransportAuto:
		info, err := ensureRegisterDaemon(cmd)
		if err != nil {
			writeErr(cmd, "fabrik mcp register: shared daemon unavailable (%v); using --connect stdio\n", err)
			return mcpconfig.ModeConnect, nil, nil
		}
		return mcpconfig.ModeHTTP, &info, nil
	case registerTransportHTTP:
		info, err := ensureRegisterDaemon(cmd)
		if err != nil {
			return mcpconfig.ModeStdio, nil, err
		}
		return mcpconfig.ModeHTTP, &info, nil
	case registerTransportConnect:
		return mcpconfig.ModeConnect, nil, nil
	case registerTransportStdio:
		return mcpconfig.ModeStdio, nil, nil
	default:
		return mcpconfig.ModeStdio, nil,
			clierr.Usage("fabrik: unknown transport: " + transport + " (use auto, http, connect, or stdio)")
	}
}

// ensureRegisterDaemon returns a healthy shared daemon, spawning a detached
// `fabrik mcp serve` when none is running.
func ensureRegisterDaemon(cmd *cobra.Command) (mcpdaemon.DaemonInfo, error) {
	ctx, cancel := context.WithTimeout(cmd.Context(), registerDaemonTimeout)
	defer cancel()
	return mcpdaemon.EnsureRunning(ctx, mcpdaemon.EnsureOptions{})
}

// registerModeName renders a mode for the human-readable result line.
func registerModeName(mode mcpconfig.RegisterMode) string {
	switch mode {
	case mcpconfig.ModeHTTP:
		return registerTransportHTTP
	case mcpconfig.ModeConnect:
		return registerTransportConnect
	case mcpconfig.ModeStdio:
		return registerTransportStdio
	default:
		return registerTransportStdio
	}
}
