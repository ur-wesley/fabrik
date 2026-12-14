package canvasacp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	execpkg "github.com/ur-wesley/fabrik/cli/internal/exec"
)

// warmPathRunner resolves the opencode binary without spawning anything, so a
// WarmupSession test never needs the real provider CLI.
type warmPathRunner struct {
	execpkg.Fake
}

func (*warmPathRunner) LookPath(string) (string, error) { return "opencode", nil }

// rebindTestHandle is one turn of the same chat thread: same host session, same
// repo, same board, only the per-turn policy and turn id move.
func rebindTestHandle(repo, turnID, policy string) SessionHandle {
	return SessionHandle{
		ID: "opencode-sess-1", Provider: ProviderOpenCode, BoardID: "board-1",
		Model: "anthropic/claude-sonnet-4", Agent: "canvas",
		HostSessionID: "sess-1", HostToken: "host-token", HostBoardID: "board-1",
		AccessMode: "full", RepoPath: repo, TurnPolicy: policy, HostTurnID: turnID,
	}
}

// TestConsecutiveTurnsReuseWarmServerAndRebindDaemonSession is the warm-pool
// contract: a regular -> restricted -> regular sequence keeps one materialized
// runtime, one OpenCode server key and one MCP daemon session, while every turn
// still lands on the restricted agent and deny-by-default permissions.
func TestConsecutiveTurnsReuseWarmServerAndRebindDaemonSession(t *testing.T) {
	daemon := startFakeDaemon(t)
	daemon.enableTurnRebind(t)
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	repo := t.TempDir()

	adapter := NewOpenCodeAdapter(nil)
	defer adapter.Close()

	handles := []SessionHandle{
		rebindTestHandle(repo, "turn-1", TurnPolicyRegular),
		rebindTestHandle(repo, "turn-2", TurnPolicyRead),
		rebindTestHandle(repo, "turn-3", TurnPolicyRegular),
	}

	ctx := context.Background()
	dirs := make([]string, len(handles))
	keys := make([]string, len(handles))
	for i, h := range handles {
		dir, _, warmShared, err := adapter.runtimeFor(ctx, h)
		require.NoError(t, err)
		require.True(t, warmShared, "turn %d must reuse the thread's daemon session", i+1)
		dirs[i] = dir
		// The server key is what the adapter caches its warm instance under.
		keys[i] = openCodeServerKey(h.RepoPath, dir)
	}

	assert.Equal(t, dirs[0], dirs[1], "a restricted turn keeps the warm cfgDir")
	assert.Equal(t, dirs[0], dirs[2], "the next regular turn keeps the warm cfgDir")
	assert.Equal(t, keys[0], keys[1], "a restricted turn keeps the warm server key")
	assert.Equal(t, keys[0], keys[2], "the next regular turn keeps the warm server key")

	// One daemon session for the thread, moved turn by turn instead of a fresh
	// registration (which is what forced the cold server).
	require.Equal(t, 1, daemon.sessionCount(), "the thread keeps one scoped daemon session")
	updates := daemon.turnUpdates()
	require.Len(t, updates, len(handles))
	for i, update := range updates {
		assert.Equal(t, "sess-1", update.SessionToken, "turn %d rebinds the same session", i+1)
		assert.Equal(t, handles[i].HostTurnID, update.Config.TurnID)
		assert.Equal(t, "sess-1", update.Config.SessionID)
		assert.Equal(t, "host-token", update.Config.HostToken)
		assert.Equal(t, "canvas", update.Config.ParentAgent)
	}
	assert.Equal(t, []string{"all", "chat", "all"},
		[]string{updates[0].Config.RawTools, updates[1].Config.RawTools, updates[2].Config.RawTools},
		"the restricted turn narrows the daemon tool surface on the same session")

	// A live server parked under the warm key is the instance the archived
	// turns resolve to, including the restricted one.
	warm := newOpenCodeServerClient("http://127.0.0.1:9", "")
	adapter.mu.Lock()
	adapter.servers[keys[0]] = warm
	adapter.mu.Unlock()
	srv, err := adapter.serverFor(ctx, dirs[1], handles[1].RepoPath, nil)
	require.NoError(t, err)
	assert.Same(t, warm, srv, "the restricted turn runs on the thread's warm server")

	// The restriction is still enforced per request on that shared server: the
	// provider agent and the session permission payload fail closed.
	assert.Equal(t, "canvas", resolveOpenCodeTurnAgent(handles[0]))
	assert.Equal(t, openCodeRestrictedAgent, resolveOpenCodeTurnAgent(handles[1]))
	assert.Equal(t, "canvas", resolveOpenCodeTurnAgent(handles[2]))
	restrictedPermission := openCodeSessionPermission(handles[1])
	require.NotNil(t, restrictedPermission)
	assert.Equal(t, "deny", restrictedPermission["*"])
	assert.Equal(t, "deny", restrictedPermission["bash"])
	assert.Contains(t, buildOpenCodePrompt(handles[1], "explain"), restrictedTurnGuard)

	// The warm server must survive a restricted turn; only a turn-pinned
	// restricted runtime is released.
	assert.False(t, releaseIsolatedTurnServer(handles[1], true),
		"a rebound restricted turn keeps the thread's warm server")
	assert.True(t, releaseIsolatedTurnServer(handles[1], false),
		"a turn-pinned restricted turn still releases its isolated server")
	assert.False(t, releaseIsolatedTurnServer(handles[0], true))
}

// TestWarmupSessionPrimesTheFirstTurn proves the session-aware warmup lands on
// the same warm server key the following turns reuse.
func TestWarmupSessionPrimesTheFirstTurn(t *testing.T) {
	daemon := startFakeDaemon(t)
	daemon.enableTurnRebind(t)
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	repo := t.TempDir()

	// Non-OSRunner adapters skip serve mode unless it is enabled explicitly.
	adapter := NewOpenCodeAdapter(&warmPathRunner{})
	adapter.useServe = true
	defer adapter.Close()

	stored := rebindTestHandle(repo, "turn-1", TurnPolicyRegular)
	ctx := context.Background()
	warmDir, _, warmShared, err := adapter.runtimeFor(ctx, stored)
	require.NoError(t, err)
	require.True(t, warmShared)

	// A server already parked under the warm key is reused by the warmup and by
	// the restricted turn that follows.
	warm := newOpenCodeServerClient("http://127.0.0.1:9", "")
	adapter.mu.Lock()
	adapter.servers[openCodeServerKey(stored.RepoPath, warmDir)] = warm
	adapter.mu.Unlock()
	require.NoError(t, adapter.WarmupSession(ctx, stored))

	restricted := rebindTestHandle(repo, "turn-2", TurnPolicyRead)
	nextDir, _, nextShared, err := adapter.runtimeFor(ctx, restricted)
	require.NoError(t, err)
	require.True(t, nextShared)
	assert.Equal(t, warmDir, nextDir, "the warmed runtime is the turn's runtime")

	srv, err := adapter.serverFor(ctx, nextDir, restricted.RepoPath, nil)
	require.NoError(t, err)
	assert.Same(t, warm, srv, "the first turn hits the warmed server")
}

// TestTurnRebindRequiresDaemonCapability keeps the fail-closed contract: a
// daemon that does not advertise ChatTurnRebind (or an isolated test/fake
// runtime) keeps every turn strictly pinned to its own cfgDir.
func TestTurnRebindRequiresDaemonCapability(t *testing.T) {
	daemon := startFakeDaemon(t)
	require.False(t, daemon.info.ChatTurnRebind, "the default fake daemon is the older build")
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	repo := t.TempDir()

	adapter := NewOpenCodeAdapter(nil)
	defer adapter.Close()

	first := rebindTestHandle(repo, "turn-1", TurnPolicyRead)
	second := rebindTestHandle(repo, "turn-2", TurnPolicyRead)

	ctx := context.Background()
	dir1, _, shared1, err := adapter.runtimeFor(ctx, first)
	require.NoError(t, err)
	dir2, _, shared2, err := adapter.runtimeFor(ctx, second)
	require.NoError(t, err)

	assert.False(t, shared1, "a daemon without the rebind capability stays turn-pinned")
	assert.False(t, shared2)
	assert.NotEqual(t, dir1, dir2, "consecutive restricted turns keep separate runtimes")
	assert.Empty(t, daemon.turnUpdates(), "the older daemon never receives a turn rebind")
	assert.Equal(t, 2, daemon.sessionCount(), "each turn registers its own scoped session")
}

// TestTurnRebindFailureFallsBackToTurnPinnedRuntime proves a daemon that
// advertises the capability but refuses the rebind (unknown session, restart,
// race) cannot leave a turn on a stale MCP binding.
func TestTurnRebindFailureFallsBackToTurnPinnedRuntime(t *testing.T) {
	daemon := startFakeDaemon(t)
	daemon.enableTurnRebind(t)
	daemon.rejectTurnRebinds()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	repo := t.TempDir()

	adapter := NewOpenCodeAdapter(nil)
	defer adapter.Close()

	first := rebindTestHandle(repo, "turn-1", TurnPolicyRead)
	second := rebindTestHandle(repo, "turn-2", TurnPolicyRegular)

	ctx := context.Background()
	dir1, _, shared1, err := adapter.runtimeFor(ctx, first)
	require.NoError(t, err)
	dir2, _, shared2, err := adapter.runtimeFor(ctx, second)
	require.NoError(t, err)

	assert.False(t, shared1, "a refused rebind keeps the turn-pinned runtime")
	assert.False(t, shared2)
	assert.NotEqual(t, dir1, dir2, "the fallback never shares the failed runtime")
	assert.Empty(t, daemon.turnUpdates(), "a refused rebind is not recorded as applied")
}
