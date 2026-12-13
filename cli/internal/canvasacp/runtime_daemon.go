package canvasacp

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
	"github.com/ur-wesley/fabrik/cli/internal/mcpsession"
	"github.com/ur-wesley/fabrik/cli/internal/store"
	"github.com/ur-wesley/fabrik/cli/internal/trimproxy"
)

// This file holds the shared-daemon half of the Canvas MCP wiring: every host
// config the runtime materializes talks to the loopback mcpdaemon over
// Streamable HTTP when one is running, and falls back to the always-working
// stdio server when it is not.

// canvasDaemonTimeout bounds the daemon work a single Canvas session may do:
// spawning a missing daemon and registering one scoped session both stay inside
// this budget, so a slow or missing binary never delays an agent start.
const canvasDaemonTimeout = 2 * time.Second

// canvasMCPSession is one registered scoped daemon session: the Streamable
// HTTP endpoint an agent host talks to plus the daemon bearer token it must
// present on every request.
type canvasMCPSession struct {
	MCPURL string
	Token  string
}

// resolveCanvasMCPSession is the package-level seam for MCP daemon
// registration. Tests replace it to pin a fake session or force the stdio
// fallback without a live daemon.
//
//nolint:gochecknoglobals // test seam for canvas MCP daemon registration
var resolveCanvasMCPSession = registerCanvasMCPSession

// registerCanvasMCPSession returns the daemon session for profile, reporting
// false whenever the daemon is unavailable so callers keep the stdio fallback.
func registerCanvasMCPSession(repoPath string, profile RuntimeProfile) (canvasMCPSession, bool) {
	mcpURL, token, ok := tryRegisterDaemonSession(repoPath, profile)
	if !ok {
		return canvasMCPSession{}, false
	}
	return canvasMCPSession{MCPURL: mcpURL, Token: token}, true
}

// tryRegisterDaemonSession pins profile as a scoped session on the shared
// daemon. Every failure path — isolated test/fake mode, no daemon, a slow
// daemon, a refused registration — returns ok=false so the caller falls back to
// the stdio server that always works.
func tryRegisterDaemonSession(repoPath string, profile RuntimeProfile) (mcpURL, bearerToken string, ok bool) {
	if canvasMCPSessionIsolated() {
		return "", "", false
	}
	info, running := mcpdaemon.ReadInfo("")
	if !running {
		if os.Getenv(FabrikMCPAutoDaemonEnv) != "1" {
			return "", "", false
		}
		ensured, err := ensureCanvasMCPDaemon(repoPath)
		if err != nil {
			return "", "", false
		}
		info = ensured
	}
	if strings.TrimSpace(info.Token) == "" {
		return "", "", false
	}
	if profile.turnPolicy() == TurnPolicyAgent && (!info.ChatTools || !info.ChatTurnPolicy || !info.ChatActions) {
		// An agent-policy turn needs the daemon's deferred discovery surface,
		// its per-turn policy to gate each requested action, and the action
		// tools themselves (git_inspect, git_commit, local_build,
		// implement). The older chat flags stayed true across a release that
		// had none of those tools, so ChatActions is the only flag that
		// proves this daemon can serve the turn. Without it keep the bundled
		// stdio server that matches this build.
		return "", "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), canvasDaemonTimeout)
	defer cancel()
	reg, err := mcpdaemon.RegisterSession(ctx, info, sessionConfigForCanvas(repoPath, profile))
	if err != nil || strings.TrimSpace(reg.MCPURL) == "" {
		return "", "", false
	}
	return reg.MCPURL, info.Token, true
}

// ensureCanvasMCPDaemon spawns the shared daemon for the fabrik CLI resolved for
// repoPath, bounded by canvasDaemonTimeout.
func ensureCanvasMCPDaemon(repoPath string) (mcpdaemon.DaemonInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), canvasDaemonTimeout)
	defer cancel()
	return mcpdaemon.EnsureRunning(ctx, mcpdaemon.EnsureOptions{BinPath: resolveFabrikMCPBin(repoPath)})
}

// canvasMCPSessionIsolated reports whether this process must never talk to the
// shared daemon. Unit tests and the fake canvas provider keep every MCP entry
// stdio-based, so their assertions stay deterministic; a test that wants a real
// daemon un-isolates itself by pinning FABRIK_MCP_DAEMON_JSON to its own
// discovery file.
func canvasMCPSessionIsolated() bool {
	if strings.TrimSpace(os.Getenv("FABRIK_MCP_DAEMON_JSON")) != "" {
		return false
	}
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		return true
	}
	return testing.Testing()
}

// sessionConfigForCanvas builds the daemon-side session config for one Canvas
// agent session: everything the handlers would otherwise read from the
// process globals (cwd, tool set, host IPC session, provider/subagent policy,
// trim2 routing) pinned to this session.
func sessionConfigForCanvas(repoPath string, profile RuntimeProfile) mcpsession.SessionConfig {
	repo := strings.TrimSpace(repoPath)
	cfg := mcpsession.SessionConfig{
		Cwd:                 repo,
		RepoPath:            repo,
		RawTools:            profile.toolSpec(),
		IsMCPAgent:          true,
		HostToken:           strings.TrimSpace(profile.HostToken),
		BoardID:             strings.TrimSpace(profile.BoardID),
		SessionID:           strings.TrimSpace(profile.SessionID),
		TurnID:              strings.TrimSpace(profile.TurnID),
		ParentProvider:      strings.TrimSpace(profile.ParentProvider),
		ParentAgent:         strings.TrimSpace(profile.ParentAgent),
		AccessMode:          strings.TrimSpace(profile.AccessMode),
		AllowedSubagents:    normalizeProfileSubagents(profile.AllowedSubagents),
		HasAllowedSubagents: profile.HasAllowedSubagents,
		SubagentModels:      profile.SubagentModels,
		FastModel:           strings.TrimSpace(profile.FastModel),
		SubagentDepth:       profile.SubagentDepth,
		HasSubagentDepth:    profile.SubagentDepth > 0,
	}
	if st := trimproxy.DefaultManager.Status(); st.InEnabled {
		cfg.Trim2Mode = st.InMode
	}
	if canvasDir, err := store.CanvasDir(); err == nil {
		cfg.CanvasDir = strings.TrimSpace(canvasDir)
	}
	return cfg
}
