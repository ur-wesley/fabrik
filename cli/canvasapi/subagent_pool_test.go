package canvasapi

import (
	"context"
	"errors"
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

	var started []canvasacp.PatchEvent
	run := func() SubagentRunOut {
		t.Helper()
		started = nil
		out, err := RunSubagent(context.Background(), SubagentRunInput{
			Agent: "explore", Prompt: "scan", RepoPath: t.TempDir(),
			OnEvent: func(ev canvasacp.PatchEvent) {
				if ev.Kind == canvasacp.EventKindActivity {
					started = append(started, ev)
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
	require.Len(t, started, 1, "one start activity per run")
	assert.Equal(t, "opencode · x (pool)", started[0].Title)
	assert.Equal(t, "routed from claude to opencode:x (pool: cross-provider)", started[0].Detail)

	second := run()
	assert.Equal(t, "vibe", second.Provider)
	assert.Equal(t, "pool", second.Routed)
	require.Len(t, started, 1, "one start activity per run")
	assert.Equal(t, "vibe · "+DefaultVibeModel+" (pool)", started[0].Title)
	assert.Equal(t, "routed from claude to vibe (pool: cross-provider)", started[0].Detail)

	for _, out := range []SubagentRunOut{first, second, run()} {
		assert.NotEqual(t, "claude", out.Provider, "the pool never routes back to the parent provider")
		assert.Equal(t, "pool", out.Routed)
	}
	require.NotEmpty(t, started)
	for _, ev := range started {
		assert.True(t, strings.HasSuffix(ev.Title, " (pool)"), "pool routing shows in chat, got %q", ev.Title)
		assert.True(t, strings.HasPrefix(ev.Detail, "routed from claude to "),
			"pool routing names old target, new target and reason, got %q", ev.Detail)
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

	var started []canvasacp.PatchEvent
	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", RepoPath: t.TempDir(),
		OnEvent: func(ev canvasacp.PatchEvent) {
			if ev.Kind == canvasacp.EventKindActivity {
				started = append(started, ev)
			}
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "vibe", out.Provider)
	assert.Equal(t, "pool", out.Routed)
	require.Len(t, started, 1, "one start activity per run")
	assert.Equal(t, "vibe · "+DefaultVibeModel+" (pool)", started[0].Title)
	assert.Equal(t, "routed from claude to vibe (pool: cross-provider)", started[0].Detail)
}

// TestSubagentPoolEmptyAutoFillsOtherProviders: with no configured pool the run
// auto-fills from the other healthy providers instead of staying on the
// parent, so "use subagents" spreads across providers by default.
func TestSubagentPoolEmptyAutoFillsOtherProviders(t *testing.T) {
	setupSubagentTest(t)
	t.Setenv("FABRIK_PARENT_PROVIDER", "claude")
	poolTestConfig(t, nil)
	resetSubagentPoolCursorForTest()
	t.Cleanup(resetSubagentPoolCursorForTest)

	var started []canvasacp.PatchEvent
	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", RepoPath: t.TempDir(),
		OnEvent: func(ev canvasacp.PatchEvent) {
			if ev.Kind == canvasacp.EventKindActivity {
				started = append(started, ev)
			}
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "opencode", out.Provider, "the empty pool auto-fills from healthy providers in SubagentTargets order")
	assert.Equal(t, "pool", out.Routed)
	require.Len(t, started, 1, "one start activity per run")
	assert.Equal(t, "opencode · "+out.Model+" (pool)", started[0].Title)
	assert.Equal(t, "routed from claude to opencode (pool: cross-provider)", started[0].Detail)
}

// TestSubagentPoolEmptyNoOtherProvidersFallsBackToParent: with no configured
// pool and nothing else healthy the parent keeps serving the run unmarked.
func TestSubagentPoolEmptyNoOtherProvidersFallsBackToParent(t *testing.T) {
	setupSubagentTest(t)
	t.Setenv("FABRIK_PARENT_PROVIDER", "claude")
	poolTestConfig(t, nil)
	resetSubagentPoolCursorForTest()
	t.Cleanup(resetSubagentPoolCursorForTest)

	prev := subagentBinaryInstalled
	subagentBinaryInstalled = func(string, canvasacp.Provider) (bool, string) {
		return false, "simulated outage"
	}
	t.Cleanup(func() { subagentBinaryInstalled = prev })

	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", RepoPath: t.TempDir(),
	})
	require.NoError(t, err)
	assert.Equal(t, "claude", out.Provider)
	assert.Empty(t, out.Routed)
}

// TestSubagentPoolEmptyPreferFalseFallsBackToParent: with PreferCrossProvider
// off an empty pool means the parent serves the run, even while other
// providers are healthy.
func TestSubagentPoolEmptyPreferFalseFallsBackToParent(t *testing.T) {
	setupSubagentTest(t)
	t.Setenv("FABRIK_PARENT_PROVIDER", "claude")
	cfg := canvasstore.DefaultCanvasConfig()
	cfg.Build.SubagentPool = nil
	cfg.Build.PreferCrossProvider = false
	saveSubagentTargetsConfig(t, cfg)
	resetSubagentPoolCursorForTest()
	t.Cleanup(resetSubagentPoolCursorForTest)

	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", RepoPath: t.TempDir(),
	})
	require.NoError(t, err)
	assert.Equal(t, "claude", out.Provider)
	assert.Empty(t, out.Routed)
}

// TestSubagentPoolResolveErrorTriesNext: when a picked pool entry fails to
// resolve (health flapping between pick and resolve) the runner tries the next
// pool entry instead of falling back to the parent.
func TestSubagentPoolResolveErrorTriesNext(t *testing.T) {
	setupSubagentTest(t)
	stubAgentLookPath(t, "vibe")
	t.Setenv("FABRIK_PARENT_PROVIDER", "claude")
	poolTestConfig(t, []string{"opencode:x", "vibe"})
	resetSubagentPoolCursorForTest()
	t.Cleanup(resetSubagentPoolCursorForTest)

	calls := 0
	prev := subagentBinaryInstalled
	subagentBinaryInstalled = func(string, canvasacp.Provider) (bool, string) {
		calls++
		if calls == 2 {
			// The pick saw a healthy entry (call 1); the resolve right after
			// sees it fail, so the runner must move on to the next entry.
			return false, "simulated flap"
		}
		return true, ""
	}
	t.Cleanup(func() { subagentBinaryInstalled = prev })

	var events []canvasacp.PatchEvent
	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", RepoPath: t.TempDir(),
		OnEvent: func(ev canvasacp.PatchEvent) { events = append(events, ev) },
	})
	require.NoError(t, err)
	assert.Equal(t, "vibe", out.Provider, "the failed entry is skipped for the next pool entry")
	assert.Equal(t, "pool", out.Routed)
	for _, ev := range events {
		assert.NotEqual(t, "Subagent pool unavailable", ev.Title,
			"a resolved entry means no pool-unavailable event")
	}
}

// TestSubagentPoolAllResolveFailuresEmitsUnavailable: when no pool entry
// resolves the run falls back to the parent AND emits a pool-unavailable
// activity event naming every entry's reason.
func TestSubagentPoolAllResolveFailuresEmitsUnavailable(t *testing.T) {
	setupSubagentTest(t)
	stubAgentLookPath(t, "vibe")
	t.Setenv("FABRIK_PARENT_PROVIDER", "claude")
	poolTestConfig(t, []string{"opencode:x"})
	resetSubagentPoolCursorForTest()
	t.Cleanup(resetSubagentPoolCursorForTest)

	calls := 0
	prev := subagentBinaryInstalled
	subagentBinaryInstalled = func(string, canvasacp.Provider) (bool, string) {
		calls++
		if calls == 1 {
			return true, "" // the pick sees a healthy entry
		}
		return false, "simulated outage" // every resolve fails
	}
	t.Cleanup(func() { subagentBinaryInstalled = prev })

	var events []canvasacp.PatchEvent
	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", RepoPath: t.TempDir(),
		OnEvent: func(ev canvasacp.PatchEvent) { events = append(events, ev) },
	})
	require.NoError(t, err)
	assert.Equal(t, "claude", out.Provider, "an exhausted pool falls back to the parent")
	assert.Empty(t, out.Routed)
	var unavailable *canvasacp.PatchEvent
	for i, ev := range events {
		if ev.Title == "Subagent pool unavailable" {
			unavailable = &events[i]
		}
	}
	require.NotNil(t, unavailable, "pool exhaustion emits a pool-unavailable activity event, got %+v", events)
	assert.Contains(t, unavailable.Detail, "opencode:x", "the event names the failed entry")
	assert.Contains(t, unavailable.Detail, "running on claude", "the event names the fallback")
}

// TestSubagentPoolRetriesNextOnRateLimit: a pool-routed run whose stream fails
// with a failoverable error before any reply text retries on the next healthy
// pool target and emits a visible "retrying on" activity event.
func TestSubagentPoolRetriesNextOnRateLimit(t *testing.T) {
	setupSubagentTest(t)
	stubAgentLookPath(t, "vibe")
	t.Setenv("FABRIK_PARENT_PROVIDER", "claude")
	poolTestConfig(t, []string{"opencode:x", "vibe"})
	resetSubagentPoolCursorForTest()
	t.Cleanup(resetSubagentPoolCursorForTest)

	calls := 0
	prev := subagentStreamReply
	subagentStreamReply = func(
		ctx context.Context,
		interactive canvasacp.InteractiveProvider,
		handle canvasacp.SessionHandle,
		ch <-chan canvasacp.PatchEvent,
		onEvent func(canvasacp.PatchEvent),
		forward subagentPromptForwarder,
	) (string, int, int, error) {
		calls++
		for range ch {
		}
		if calls == 1 {
			return "", 0, 0, errors.New("429 Too Many Requests: rate_limit exceeded")
		}
		return prev(ctx, interactive, handle, ch, onEvent, forward)
	}
	t.Cleanup(func() { subagentStreamReply = prev })

	var activities []canvasacp.PatchEvent
	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", RepoPath: t.TempDir(),
		OnEvent: func(ev canvasacp.PatchEvent) {
			if ev.Kind == canvasacp.EventKindActivity {
				activities = append(activities, ev)
			}
		},
	})
	require.NoError(t, err)
	assert.Equal(t, 2, calls, "the failed target runs once, then the next pool target")
	assert.Equal(t, "vibe", out.Provider, "the run retries on the next healthy pool target")
	assert.Equal(t, "pool", out.Routed)

	var retry *canvasacp.PatchEvent
	for i, ev := range activities {
		if strings.Contains(ev.Title, "retrying on") {
			retry = &activities[i]
		}
	}
	require.NotNil(t, retry, "the retry is visible in chat, got %+v", activities)
	assert.Equal(t, "Subagent retrying on vibe", retry.Title)
	assert.Equal(t, "opencode:x failed (rate_limited); retrying on vibe", retry.Detail)
}

// TestSubagentExplicitTargetNoReroute: a run on a user-named target never
// reroutes itself. It returns the typed error plus healthy pool targets as
// suggestions, excluding the failed one.
func TestSubagentExplicitTargetNoReroute(t *testing.T) {
	setupSubagentTest(t)
	stubAgentLookPath(t, "vibe")
	t.Setenv("FABRIK_PARENT_PROVIDER", "claude")
	poolTestConfig(t, []string{"opencode:x", "vibe"})
	resetSubagentPoolCursorForTest()
	t.Cleanup(resetSubagentPoolCursorForTest)

	calls := 0
	prev := subagentStreamReply
	subagentStreamReply = func(
		ctx context.Context,
		interactive canvasacp.InteractiveProvider,
		handle canvasacp.SessionHandle,
		ch <-chan canvasacp.PatchEvent,
		onEvent func(canvasacp.PatchEvent),
		forward subagentPromptForwarder,
	) (string, int, int, error) {
		calls++
		for range ch {
		}
		return "", 0, 0, errors.New("429 Too Many Requests: rate_limit exceeded")
	}
	t.Cleanup(func() { subagentStreamReply = prev })

	var activities []canvasacp.PatchEvent
	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", RepoPath: t.TempDir(), Target: "vibe",
		OnEvent: func(ev canvasacp.PatchEvent) {
			if ev.Kind == canvasacp.EventKindActivity {
				activities = append(activities, ev)
			}
		},
	})
	require.Error(t, err)
	assert.Equal(t, 1, calls, "a user-named target runs exactly once")
	assert.Equal(t, "vibe", out.Provider, "the failed target stays named")
	assert.Empty(t, out.Routed)
	assert.Equal(t, SubagentErrorUnhealthy, out.ErrorCode)
	var serr *SubagentError
	require.True(t, errors.As(err, &serr), "the runner returns a typed error")
	assert.Equal(t, SubagentErrorUnhealthy, serr.Code)
	assert.Equal(t, []string{"opencode:x"}, serr.Suggestions, "suggestions name healthy pool targets without the failed one")
	assert.Equal(t, serr.Suggestions, out.Suggestions)
	for _, ev := range activities {
		assert.NotContains(t, ev.Title, "retrying on", "a user-named target never reroutes")
	}
}

// TestSubagentTargetsUnhealthyWhenNotLoggedIn: a target whose provider reports
// not-logged-in is unhealthy with reason "not logged in", while targets with
// unknown auth state fail open to healthy.
func TestSubagentTargetsUnhealthyWhenNotLoggedIn(t *testing.T) {
	setupSubagentTest(t)
	stubAgentLookPath(t, "vibe")

	prev := subagentProviderAuthStatuses
	subagentProviderAuthStatuses = func(context.Context) ([]ProviderAuthStatus, bool) {
		return []ProviderAuthStatus{
			{Provider: "opencode", Authenticated: false, Installed: true, Enabled: true},
		}, true
	}
	t.Cleanup(func() { subagentProviderAuthStatuses = prev })

	byID := make(map[string]SubagentTarget)
	for _, tgt := range SubagentTargets(context.Background()) {
		byID[tgt.ID] = tgt
	}

	oc, ok := byID["opencode"]
	require.True(t, ok, "opencode is listed")
	assert.False(t, oc.Healthy)
	assert.Equal(t, "not logged in", oc.Reason)

	vibe, ok := byID["vibe"]
	require.True(t, ok, "vibe is listed")
	assert.True(t, vibe.Healthy, "unknown auth state fails open to healthy")
	assert.Empty(t, vibe.Reason)
}

// TestSubagentPoolStartErrorRetriesNext: a pool-routed run whose child session
// fails to start retries on the next healthy pool target.
func TestSubagentPoolStartErrorRetriesNext(t *testing.T) {
	setupSubagentTest(t)
	stubAgentLookPath(t, "vibe")
	t.Setenv("FABRIK_PARENT_PROVIDER", "claude")
	poolTestConfig(t, []string{"opencode:x", "vibe"})
	resetSubagentPoolCursorForTest()
	t.Cleanup(resetSubagentPoolCursorForTest)

	calls := 0
	prev := subagentStartSession
	subagentStartSession = func(
		ctx context.Context,
		in subagentSessionStart,
	) (canvasacp.SessionHandle, canvasacp.ACPProvider, error) {
		calls++
		if calls == 1 {
			return canvasacp.SessionHandle{}, nil, errors.New("connection refused")
		}
		return prev(ctx, in)
	}
	t.Cleanup(func() { subagentStartSession = prev })

	var activities []canvasacp.PatchEvent
	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "explore", Prompt: "scan", RepoPath: t.TempDir(),
		OnEvent: func(ev canvasacp.PatchEvent) {
			if ev.Kind == canvasacp.EventKindActivity {
				activities = append(activities, ev)
			}
		},
	})
	require.NoError(t, err)
	assert.Equal(t, 2, calls)
	assert.Equal(t, "vibe", out.Provider)
	assert.Equal(t, "pool", out.Routed)

	var retry *canvasacp.PatchEvent
	for i, ev := range activities {
		if strings.Contains(ev.Title, "retrying on") {
			retry = &activities[i]
		}
	}
	require.NotNil(t, retry, "the start failure retries visibly, got %+v", activities)
	assert.Equal(t, "Subagent retrying on vibe", retry.Title)
	assert.Equal(t, "opencode:x failed (provider_unavailable); retrying on vibe", retry.Detail)
}

// TestSubagentTargetsQuotaCriticalWhenExhausted: a target whose quota window is
// exhausted is unhealthy with reason "quota critical", and the pool skips it.
func TestSubagentTargetsQuotaCriticalWhenExhausted(t *testing.T) {
	setupSubagentTest(t)
	stubAgentLookPath(t, "vibe")

	prev := subagentQuotaSnapshot
	subagentQuotaSnapshot = func(context.Context) []QuotaProvider {
		return []QuotaProvider{{
			ID: "cursor", Name: "Cursor", Supported: true,
			Windows: []QuotaWindow{{Label: "Included usage", PercentLeft: 3, WindowSeconds: 3600}},
		}}
	}
	t.Cleanup(func() { subagentQuotaSnapshot = prev })

	byID := make(map[string]SubagentTarget)
	for _, tgt := range SubagentTargets(context.Background()) {
		byID[tgt.ID] = tgt
	}

	cursor, ok := byID["cursor"]
	require.True(t, ok, "cursor is listed")
	assert.False(t, cursor.Healthy)
	assert.Equal(t, "quota critical", cursor.Reason)

	oc, ok := byID["opencode"]
	require.True(t, ok, "opencode is listed")
	assert.True(t, oc.Healthy, "targets without critical quota stay healthy")
	assert.Empty(t, oc.Reason)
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
