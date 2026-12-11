package canvasapi

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// poolTestConfig saves a default config carrying the given subagent pool.
func poolTestConfig(t *testing.T, pool []string) {
	t.Helper()
	cfg := canvasstore.DefaultCanvasConfig()
	cfg.Build.SubagentPool = pool
	saveSubagentTargetsConfig(t, cfg)
}

// TestSubagentRunNoTargetPicksCrossProviderPool: without an explicit target the
// run rotates over healthy pool entries on other providers (round-robin) and
// never stays on the parent provider.
func TestSubagentRunNoTargetPicksCrossProviderPool(t *testing.T) {
	setupSubagentTest(t)
	stubAgentLookPath(t, "vibe")
	t.Setenv("FABRIK_PARENT_PROVIDER", "claude")
	poolTestConfig(t, []string{"claude:sonnet", "opencode:x", "vibe"})
	resetSubagentPoolCursorForTest()
	t.Cleanup(resetSubagentPoolCursorForTest)

	var started []string
	run := func() SubagentRunOut {
		t.Helper()
		out, err := RunSubagent(context.Background(), SubagentRunInput{
			Agent: "explore", Prompt: "scan", RepoPath: t.TempDir(),
			OnEvent: func(ev canvasacp.PatchEvent) {
				if ev.Kind == canvasacp.EventKindActivity {
					started = append(started, ev.Title)
				}
			},
		})
		require.NoError(t, err)
		return out
	}

	first := run()
	assert.Equal(t, "opencode", first.Provider)
	assert.Equal(t, "x", first.Model)
	assert.Equal(t, "pool", first.Routed)

	second := run()
	assert.Equal(t, "vibe", second.Provider)
	assert.Equal(t, "pool", second.Routed)

	for _, out := range []SubagentRunOut{first, second, run()} {
		assert.NotEqual(t, "claude", out.Provider, "the pool never routes back to the parent provider")
		assert.Equal(t, "pool", out.Routed)
	}
	require.NotEmpty(t, started)
	for _, title := range started {
		assert.True(t, strings.HasSuffix(title, " (pool)"), "pool routing shows in chat, got %q", title)
	}
}

// TestSubagentPoolSkipsUnhealthy: a pool entry whose binary is missing is
// skipped in favor of the next healthy entry.
func TestSubagentPoolSkipsUnhealthy(t *testing.T) {
	setupSubagentTest(t)
	stubAgentLookPath(t, "vibe")
	t.Setenv("FABRIK_PARENT_PROVIDER", "claude")
	poolTestConfig(t, []string{"claude:sonnet", "opencode:x", "vibe"})
	resetSubagentPoolCursorForTest()
	t.Cleanup(resetSubagentPoolCursorForTest)

	prev := subagentBinaryInstalled
	subagentBinaryInstalled = func(bin string, _ canvasacp.Provider) (bool, string) {
		if strings.TrimSpace(bin) == "opencode" {
			return false, `binary "opencode" is not on PATH`
		}
		return true, ""
	}
	t.Cleanup(func() { subagentBinaryInstalled = prev })

	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", RepoPath: t.TempDir(),
	})
	require.NoError(t, err)
	assert.Equal(t, "vibe", out.Provider)
	assert.Equal(t, "pool", out.Routed)
}

// TestSubagentPoolEmptyFallsBackToParent: without a pool the parent provider
// keeps serving runs and nothing is marked as pool-routed.
func TestSubagentPoolEmptyFallsBackToParent(t *testing.T) {
	setupSubagentTest(t)
	t.Setenv("FABRIK_PARENT_PROVIDER", "claude")
	poolTestConfig(t, nil)
	resetSubagentPoolCursorForTest()
	t.Cleanup(resetSubagentPoolCursorForTest)

	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", RepoPath: t.TempDir(),
	})
	require.NoError(t, err)
	assert.Equal(t, "claude", out.Provider)
	assert.Empty(t, out.Routed)
}

// TestSubagentExplicitTargetBeatsPool: an explicit target or provider wins over
// the pool and is not marked as pool-routed.
func TestSubagentExplicitTargetBeatsPool(t *testing.T) {
	setupSubagentTest(t)
	stubAgentLookPath(t, "vibe")
	t.Setenv("FABRIK_PARENT_PROVIDER", "claude")
	poolTestConfig(t, []string{"opencode:x", "vibe"})
	resetSubagentPoolCursorForTest()
	t.Cleanup(resetSubagentPoolCursorForTest)

	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", RepoPath: t.TempDir(), Target: "vibe",
	})
	require.NoError(t, err)
	assert.Equal(t, "vibe", out.Provider)
	assert.Empty(t, out.Routed)

	out, err = RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", RepoPath: t.TempDir(), Provider: "claude",
	})
	require.NoError(t, err)
	assert.Equal(t, "claude", out.Provider)
	assert.Empty(t, out.Routed)
}
