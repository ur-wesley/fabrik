package canvasacp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
// present on every request. SessionToken identifies the scoped session itself,
// so a turn can rebind it instead of registering a new one.
type canvasMCPSession struct {
	MCPURL       string
	Token        string
	SessionToken string
}

// resolveCanvasMCPSession is the package-level seam for MCP daemon
// registration. Tests replace it to pin a fake session or force the stdio
// fallback without a live daemon.
//
//nolint:gochecknoglobals // test seam for canvas MCP daemon registration
var resolveCanvasMCPSession = registerCanvasMCPSession

// daemonSessionCacheKey identifies one scoped daemon session a rebind profile
// reuses for the whole thread: the daemon instance, the repository, the host
// session and the turn-independent profile.
type daemonSessionCacheKey struct {
	daemon  string
	repo    string
	scope   string
	profile string
}

// canvasDaemonSessions caches the stable daemon session of a rebind profile, so
// every materialization of the same thread writes the same MCP URL and token
// and every turn moves that one session forward.
//
//nolint:gochecknoglobals // process-local cache of live scoped daemon sessions
var canvasDaemonSessions sync.Map // daemonSessionCacheKey -> canvasMCPSession

// registerCanvasMCPSession returns the daemon session for profile, reporting
// false whenever the daemon is unavailable so callers keep the stdio fallback.
func registerCanvasMCPSession(repoPath string, profile RuntimeProfile) (canvasMCPSession, bool) {
	info, ok := liveCanvasDaemon(repoPath)
	if !ok {
		return canvasMCPSession{}, false
	}
	if !canvasDaemonServesTurn(info, profile.turnPolicy()) {
		return canvasMCPSession{}, false
	}
	return canvasDaemonSession(repoPath, profile, info)
}

// liveCanvasDaemon returns a healthy shared daemon, spawning one only when the
// session opted in through FABRIK_MCP_AUTO_DAEMON.
//
//nolint:contextcheck // discovery entry points are ctx-less; the daemon bounds its own probe/startup window.
func liveCanvasDaemon(repoPath string) (mcpdaemon.DaemonInfo, bool) {
	if canvasMCPSessionIsolated() {
		return mcpdaemon.DaemonInfo{}, false
	}
	info, running := mcpdaemon.ReadInfo("")
	if running {
		if strings.TrimSpace(info.Token) == "" {
			return mcpdaemon.DaemonInfo{}, false
		}
		return info, true
	}
	if os.Getenv(FabrikMCPAutoDaemonEnv) != "1" {
		return mcpdaemon.DaemonInfo{}, false
	}
	ensured, err := ensureCanvasMCPDaemon(repoPath)
	if err != nil || strings.TrimSpace(ensured.Token) == "" {
		return mcpdaemon.DaemonInfo{}, false
	}
	return ensured, true
}

// canvasDaemonServesTurn reports whether info can police a turn with policy.
// An agent-policy turn needs the deferred discovery surface, its per-turn
// policy to gate each requested action, the action tools themselves
// (git_inspect, git_commit, local_build, implement) and the narrow remote-Git
// actions (git_fetch, git_pull, git_push) — an older daemon that kept the chat
// flags but never served those tools cannot prove it can.
//
// Every turn also needs chat_render_html: a daemon that predates it would hide
// the inline page tool from the agent, whatever the provider.
func canvasDaemonServesTurn(info mcpdaemon.DaemonInfo, policy string) bool {
	if !info.ChatRenderHTML {
		return false
	}
	if policy != TurnPolicyAgent {
		return true
	}
	return info.ChatTools && info.ChatTurnPolicy && info.ChatActions && info.ChatGitRemote
}

// canvasDaemonSession registers profile on info, or returns the cached session
// when the profile keeps one stable registration for the whole thread. Only a
// DaemonTurnRebind profile is cached: a turn-pinned profile must keep minting a
// fresh registration per turn exactly as before.
//
//nolint:contextcheck // registration is ctx-less on purpose: it bounds its own daemon budget.
func canvasDaemonSession(
	repoPath string, profile RuntimeProfile, info mcpdaemon.DaemonInfo,
) (canvasMCPSession, bool) {
	key, cacheable := canvasSessionCacheKey(repoPath, profile, info)
	if cacheable {
		if cached, ok := canvasDaemonSessions.Load(key); ok {
			if session, ok := cached.(canvasMCPSession); ok {
				return session, true
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), canvasDaemonTimeout)
	defer cancel()
	reg, err := mcpdaemon.RegisterSession(ctx, info, sessionConfigForCanvas(repoPath, profile))
	if err != nil || strings.TrimSpace(reg.MCPURL) == "" {
		return canvasMCPSession{}, false
	}
	session := canvasMCPSession{
		MCPURL:       reg.MCPURL,
		Token:        info.Token,
		SessionToken: reg.SessionToken,
	}
	if cacheable {
		canvasDaemonSessions.Store(key, session)
	}
	return session, true
}

// canvasSessionCacheKey builds the cache key for a stable daemon session and
// reports whether this profile may cache at all.
func canvasSessionCacheKey(
	repoPath string, profile RuntimeProfile, info mcpdaemon.DaemonInfo,
) (daemonSessionCacheKey, bool) {
	if !profile.DaemonTurnRebind {
		return daemonSessionCacheKey{}, false
	}
	return daemonSessionCacheKey{
		daemon:  info.BaseURL + "\x00" + info.Token,
		repo:    filepath.Clean(strings.TrimSpace(repoPath)),
		scope:   strings.TrimSpace(profile.SessionID),
		profile: profileKey(profile),
	}, true
}

// rebindDaemonSessionTurn makes the stable daemon session of a rebind profile
// current for the turn the profile carries. It reports false whenever the
// rebind cannot be guaranteed, so the caller falls back to the strictly
// turn-pinned runtime instead of serving a turn on a stale MCP binding.
func rebindDaemonSessionTurn(
	ctx context.Context, repoPath string, turnProfile RuntimeProfile,
	session canvasMCPSession, info mcpdaemon.DaemonInfo,
) bool {
	if strings.TrimSpace(session.SessionToken) == "" {
		return false
	}
	if !canvasDaemonServesTurn(info, turnProfile.turnPolicy()) {
		return false
	}
	if err := mcpdaemon.UpdateSessionTurn(
		ctx, info, session.SessionToken, sessionConfigForCanvas(repoPath, turnProfile),
	); err != nil {
		return false
	}
	return true
}

// daemonTurnRebindInfo reports a live shared daemon that advertises the
// per-turn rebind capability. An isolated or older daemon fails closed here.
func daemonTurnRebindInfo(repoPath string) (mcpdaemon.DaemonInfo, bool) {
	info, ok := liveCanvasDaemon(repoPath)
	if !ok || !info.ChatTurnRebind {
		return mcpdaemon.DaemonInfo{}, false
	}
	return info, true
}

// profileTurnRebindEligible reports whether a profile may keep one MCP session
// and one provider server across turns. Only a host-bound chat turn has a live
// daemon session to move; anything else keeps the per-turn registration.
func profileTurnRebindEligible(profile RuntimeProfile) bool {
	if strings.TrimSpace(profile.SessionID) == "" {
		return false
	}
	return profile.restricted() || profile.interactive()
}

// tryRegisterDaemonSession pins profile as a scoped session on the shared
// daemon. Every failure path — isolated test/fake mode, no daemon, a slow
// daemon, a refused registration — returns ok=false so the caller falls back to
// the stdio server that always works.
func tryRegisterDaemonSession(repoPath string, profile RuntimeProfile) (mcpURL, bearerToken string, ok bool) {
	session, ok := registerCanvasMCPSession(repoPath, profile)
	if !ok {
		return "", "", false
	}
	return session.MCPURL, session.Token, true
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
