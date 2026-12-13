package canvasapi

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/connectors"
)

func setupToolsTestBoard(t *testing.T) (string, Board) {
	t.Helper()
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	t.Setenv("USERPROFILE", fakeHome)
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	clearMCPProbeCache()
	canvasstore.ResetSharedPoolForTest()
	repo := t.TempDir()
	// Seed a workspace skill and a workspace MCP config using a real existing executable.
	exe, err := os.Executable()
	require.NoError(t, err)
	skillDir := filepath.Join(repo, ".agents", "skills", "custom-ws")
	require.NoError(t, os.MkdirAll(skillDir, 0o755))
	skillMD := []byte("---\nname: custom-ws\ndescription: Workspace skill\n---\nAlways check tests.")
	require.NoError(t, os.WriteFile(filepath.Join(skillDir, "SKILL.md"), skillMD, 0o644))
	mcpPayload, err := json.Marshal(map[string]any{
		"mcpServers": map[string]any{
			"global-mcp": map[string]any{"command": exe, "args": []string{"--version"}},
		},
	})
	require.NoError(t, err)
	cursorDir := filepath.Join(fakeHome, ".cursor")
	require.NoError(t, os.MkdirAll(cursorDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(cursorDir, "mcp.json"), mcpPayload, 0o644))

	repoPayload, err := json.Marshal(map[string]any{
		"mcpServers": map[string]any{
			"repo-mcp": map[string]any{"command": exe, "args": []string{"--version"}},
		},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".mcp.json"), repoPayload, 0o644))

	proj, err := CreateProject("ToolsProj", repo)
	require.NoError(t, err)
	b, err := CreateBoard(proj.ID, "ToolsBoard")
	require.NoError(t, err)
	return repo, b
}

func TestGetAndSetChatSessionToolsDefaultsAndOverrides(t *testing.T) {
	repo, b := setupToolsTestBoard(t)

	// Draft defaults: workspace skill enabled, fabrik + repo-mcp enabled, non-workspace embedded skill disabled.
	draftState, err := GetChatSessionTools("", repo)
	require.NoError(t, err)
	assert.False(t, draftState.HasOverrides)

	bySkill := map[string]ChatSkillStatus{}
	for _, s := range draftState.Skills {
		bySkill[s.ID] = s
	}
	require.Contains(t, bySkill, "custom-ws")
	assert.Equal(t, "workspace", bySkill["custom-ws"].Scope)
	assert.True(t, bySkill["custom-ws"].DefaultEnabled)
	assert.True(t, bySkill["custom-ws"].Enabled)
	assert.False(t, bySkill["custom-ws"].Overridden)

	require.Contains(t, bySkill, "tdd")
	assert.False(t, bySkill["tdd"].DefaultEnabled)
	assert.False(t, bySkill["tdd"].Enabled)

	byMCP := map[string]ChatMCPStatus{}
	for _, m := range draftState.MCP {
		byMCP[m.Name] = m
	}
	require.Contains(t, byMCP, "fabrik")
	assert.True(t, byMCP["fabrik"].Enabled)
	require.Contains(t, byMCP, "global-mcp")
	assert.True(t, byMCP["global-mcp"].Enabled)
	assert.Equal(t, "ready", byMCP["global-mcp"].ProbeState)
	assert.False(t, byMCP["global-mcp"].RepoLocal)
	require.Contains(t, byMCP, "repo-mcp")
	assert.False(t, byMCP["repo-mcp"].Enabled)
	assert.False(t, byMCP["repo-mcp"].Available)
	assert.True(t, byMCP["repo-mcp"].RepoLocal)
	assert.Equal(t, "untrusted", byMCP["repo-mcp"].ProbeState)

	// Start session with overrides and toggle via SetChatTools.
	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{
		ToolsConfigJSON: `{"skills":{"tdd":true,"custom-ws":false},"mcp":{"global-mcp":false,"repo-mcp":true}}`,
	})
	require.NoError(t, err)

	activeState, err := GetChatSessionTools(sess.ID, "")
	require.NoError(t, err)
	assert.True(t, activeState.HasOverrides)

	bySkill = map[string]ChatSkillStatus{}
	for _, s := range activeState.Skills {
		bySkill[s.ID] = s
	}
	assert.True(t, bySkill["tdd"].Enabled)
	assert.True(t, bySkill["tdd"].Overridden)
	assert.False(t, bySkill["custom-ws"].Enabled)
	assert.True(t, bySkill["custom-ws"].Overridden)

	byMCP = map[string]ChatMCPStatus{}
	for _, m := range activeState.MCP {
		byMCP[m.Name] = m
	}
	assert.False(t, byMCP["global-mcp"].Enabled)
	assert.True(t, byMCP["global-mcp"].Overridden)
	assert.True(t, byMCP["repo-mcp"].Enabled)
	assert.True(t, byMCP["repo-mcp"].Available)
	assert.True(t, byMCP["repo-mcp"].Overridden)

	// Resetting overrides via SetChatTools updates persisted state and cached handle.
	updated, err := SetChatTools(sess.ID, "", `{}`)
	require.NoError(t, err)
	assert.Equal(t, `{}`, updated.ToolsConfigJSON)

	resetState, err := GetChatSessionTools(sess.ID, "")
	require.NoError(t, err)
	assert.False(t, resetState.HasOverrides)
}

func TestComputeChatTurnUsageAndPersist(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	usage := computeChatTurnUsage("hello", "world", []PatchEvent{
		{
			Kind:             canvasacp.EventKindActivity,
			Status:           "finish",
			TokensIn:         1500,
			TokensOut:        100,
			ContextTokens:    1500,
			ReasoningTokens:  20,
			CacheReadTokens:  500,
			CacheWriteTokens: 100,
			CostUSD:          0.01,
		},
		{
			Kind:             canvasacp.EventKindActivity,
			Status:           "finish",
			TokensIn:         2200,
			TokensOut:        150,
			ContextTokens:    2200,
			ReasoningTokens:  30,
			CacheReadTokens:  1200,
			CacheWriteTokens: 0,
			CostUSD:          0.02,
		},
	})
	assert.Equal(t, 3700, usage.TokensIn)
	assert.Equal(t, 250, usage.TokensOut)
	assert.Equal(t, 50, usage.ReasoningTokens)
	assert.Equal(t, 1700, usage.CacheReadTokens)
	assert.Equal(t, 100, usage.CacheWriteTokens)
	assert.InDelta(t, 0.03, usage.CostUSD, 1e-9)
	assert.Equal(t, 2200, usage.LastContextTokens)
	assert.Equal(t, 1000, usage.LastInputTokens)
	assert.Equal(t, 120, usage.LastOutputTokens)
	assert.Equal(t, 30, usage.LastReasoning)
	assert.Equal(t, 1200, usage.LastCacheRead)

	persisted, err := canvasstore.RecordACPSessionUsage(background(), sess.ID, usage)
	require.NoError(t, err)
	assert.Equal(t, 2200, persisted.LastContextTokens)
	assert.Equal(t, 3700, persisted.TokensIn)
	assert.InDelta(t, 0.03, persisted.CostUSD, 1e-9)
}

func TestChatToolsStableOrderAcrossToggles(t *testing.T) {
	repo, b := setupToolsTestBoard(t)
	exe, err := os.Executable()
	require.NoError(t, err)
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	mcpPayload, err := json.Marshal(map[string]any{
		"mcpServers": map[string]any{
			"zeta-mcp":  map[string]any{"command": exe, "args": []string{"--version"}},
			"alpha-mcp": map[string]any{"command": exe, "args": []string{"--version"}},
			"mu-mcp":    map[string]any{"command": exe, "args": []string{"--version"}},
		},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(home, ".cursor", "mcp.json"), mcpPayload, 0o644))
	require.NoError(t, os.Remove(filepath.Join(repo, ".mcp.json")))

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	expectedOrder := []string{"fabrik", "alpha-mcp", "mu-mcp", "zeta-mcp"}
	namesOf := func(st ChatSessionToolsState) []string {
		out := make([]string, len(st.MCP))
		for i, m := range st.MCP {
			out[i] = m.Name
		}
		return out
	}

	initial, err := GetChatSessionTools(sess.ID, repo)
	require.NoError(t, err)
	assert.Equal(t, expectedOrder, namesOf(initial))

	_, err = SetChatTools(sess.ID, repo, `{"mcp":{"mu-mcp":false,"fabrik":false}}`)
	require.NoError(t, err)
	afterDisable, err := GetChatSessionTools(sess.ID, repo)
	require.NoError(t, err)
	assert.Equal(t, expectedOrder, namesOf(afterDisable))

	_, err = SetChatTools(sess.ID, repo, `{"mcp":{"alpha-mcp":false,"mu-mcp":true}}`)
	require.NoError(t, err)
	afterReenable, err := GetChatSessionTools(sess.ID, repo)
	require.NoError(t, err)
	assert.Equal(t, expectedOrder, namesOf(afterReenable))
}

func TestChatToolsUnavailableMCPCannotBeEnabled(t *testing.T) {
	repo, b := setupToolsTestBoard(t)
	exe, err := os.Executable()
	require.NoError(t, err)
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	mcpPayload, err := json.Marshal(map[string]any{
		"mcpServers": map[string]any{
			"working-mcp": map[string]any{"command": exe, "args": []string{"--version"}},
			"missing-mcp": map[string]any{"command": "definitely-missing-fabrik-mcp-bin"},
			"failing-mcp": map[string]any{"url": "https://mcp.invalid.local/mcp"},
		},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(home, ".cursor", "mcp.json"), mcpPayload, 0o644))
	require.NoError(t, os.Remove(filepath.Join(repo, ".mcp.json")))

	origProber := mcpHealthProber
	mcpHealthProber = func(ctx context.Context, srv connectors.DiscoveredServer) error {
		if strings.EqualFold(srv.Name, "failing-mcp") {
			return errors.New("dial tcp: connection refused")
		}
		return origProber(ctx, srv)
	}
	t.Cleanup(func() {
		mcpHealthProber = origProber
		clearMCPProbeCache()
	})
	clearMCPProbeCache()

	// Even if persisted overrides request missing/failing MCP servers enabled, they stay disabled.
	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{
		ToolsConfigJSON: `{"mcp":{"missing-mcp":true,"failing-mcp":true}}`,
	})
	require.NoError(t, err)

	st, err := GetChatSessionTools(sess.ID, repo)
	require.NoError(t, err)

	byMCP := map[string]ChatMCPStatus{}
	for _, m := range st.MCP {
		byMCP[m.Name] = m
	}

	assert.True(t, byMCP["working-mcp"].Available)
	assert.True(t, byMCP["working-mcp"].DefaultEnabled)
	assert.True(t, byMCP["working-mcp"].Enabled)
	assert.Empty(t, byMCP["working-mcp"].Error)

	assert.False(t, byMCP["missing-mcp"].Available)
	assert.False(t, byMCP["missing-mcp"].DefaultEnabled)
	assert.False(t, byMCP["missing-mcp"].Enabled)
	assert.Contains(t, byMCP["missing-mcp"].Error, "command not found")

	assert.False(t, byMCP["failing-mcp"].Available)
	assert.False(t, byMCP["failing-mcp"].DefaultEnabled)
	assert.False(t, byMCP["failing-mcp"].Enabled)
	assert.Contains(t, byMCP["failing-mcp"].Error, "connection refused")

	// Runtime handle also forces unavailable MCP servers disabled.
	handle := applySessionToolsToHandle(t.Context(), SessionHandle{}, repo, sess.ToolsConfigJSON)
	assert.Equal(t, false, handle.MCPOverrides["missing-mcp"])
	assert.Equal(t, false, handle.MCPOverrides["failing-mcp"])
	for _, srv := range handle.MCPServers {
		if srv.Name == "missing-mcp" || srv.Name == "failing-mcp" {
			assert.False(t, srv.Enabled)
		}
		if srv.Name == "working-mcp" {
			assert.True(t, srv.Enabled)
		}
	}
}

func TestEvictMCPProbeCacheTargetsOneServer(t *testing.T) {
	clearMCPProbeCache()
	origProber := mcpHealthProber
	t.Cleanup(func() {
		mcpHealthProber = origProber
		clearMCPProbeCache()
	})

	failing := true
	mcpHealthProber = func(ctx context.Context, srv connectors.DiscoveredServer) error {
		if failing {
			return errors.New("dial tcp: connection refused")
		}
		return nil
	}
	foo := connectors.DiscoveredServer{Name: "foo", URL: "https://foo.invalid.local/mcp"}
	bar := connectors.DiscoveredServer{Name: "bar", URL: "https://bar.invalid.local/mcp"}
	ctx := context.Background()
	require.False(t, probeMCPWithCache(ctx, foo).Available)
	require.False(t, probeMCPWithCache(ctx, bar).Available)

	failing = false
	require.False(t, probeMCPWithCache(ctx, foo).Available, "failure should stay cached before eviction")

	evictMCPProbeCache(" Foo ")
	require.True(t, probeMCPWithCache(ctx, foo).Available, "foo should re-probe after eviction")
	require.False(t, probeMCPWithCache(ctx, bar).Available, "bar should remain cached")
}

func TestChatToolsSkipsAutoDialForRepoLocalAndDisabledServersAndPrefersEnabledDedupe(t *testing.T) {
	repo, b := setupToolsTestBoard(t)
	exe, err := os.Executable()
	require.NoError(t, err)
	home, err := os.UserHomeDir()
	require.NoError(t, err)

	// Cursor has a disabled copy of "shared-mcp"; Claude has an enabled copy.
	require.NoError(t, os.WriteFile(filepath.Join(home, ".cursor", "mcp.json"), []byte(`{
		"mcpServers": {
			"shared-mcp": {"command": "`+strings.ReplaceAll(exe, `\`, `\\`)+`", "disabled": true},
			"off-mcp": {"command": "`+strings.ReplaceAll(exe, `\`, `\\`)+`", "disabled": true}
		}
	}`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{
		"mcpServers": {
			"shared-mcp": {"command": "`+strings.ReplaceAll(exe, `\`, `\\`)+`"}
		}
	}`), 0o644))
	// Broken OpenCode config should surface as DiscoveryWarnings without dropping others.
	ocDir := filepath.Join(home, ".config", "opencode")
	require.NoError(t, os.MkdirAll(ocDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(ocDir, "opencode.json"), []byte(`{bad json`), 0o644))

	origProber := mcpHealthProber
	var probedMu sync.Mutex
	var probed []string
	mcpHealthProber = func(ctx context.Context, srv connectors.DiscoveredServer) error {
		probedMu.Lock()
		probed = append(probed, srv.Name)
		probedMu.Unlock()
		return nil
	}
	snapshotProbed := func() []string {
		probedMu.Lock()
		defer probedMu.Unlock()
		return append([]string(nil), probed...)
	}
	t.Cleanup(func() {
		mcpHealthProber = origProber
		clearMCPProbeCache()
	})
	clearMCPProbeCache()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	st, err := GetChatSessionTools(sess.ID, repo)
	require.NoError(t, err)
	assert.NotEmpty(t, st.DiscoveryWarnings)
	probedNow := snapshotProbed()
	assert.NotContains(t, probedNow, "repo-mcp", "repo-local server must not be auto-probed")
	assert.NotContains(t, probedNow, "off-mcp", "disabled server must not be auto-probed")
	assert.Contains(t, probedNow, "shared-mcp", "enabled copy of shared-mcp should win dedupe and probe")

	byMCP := map[string]ChatMCPStatus{}
	for _, m := range st.MCP {
		byMCP[m.Name] = m
	}
	assert.Equal(t, "claude", byMCP["shared-mcp"].Source)
	assert.True(t, byMCP["shared-mcp"].Enabled)
	assert.Equal(t, "ready", byMCP["shared-mcp"].ProbeState)

	assert.Equal(t, "disabled", byMCP["off-mcp"].ProbeState)
	assert.True(t, byMCP["off-mcp"].Available)
	assert.False(t, byMCP["off-mcp"].Enabled)

	assert.Equal(t, "untrusted", byMCP["repo-mcp"].ProbeState)
	assert.False(t, byMCP["repo-mcp"].Available)
	assert.True(t, byMCP["repo-mcp"].RepoLocal)

	// Explicitly rechecking repo-mcp probes it and makes it available (though still default-disabled).
	rechecked, err := RecheckChatSessionMCP(sess.ID, repo, "repo-mcp")
	require.NoError(t, err)
	assert.Contains(t, snapshotProbed(), "repo-mcp")
	for _, m := range rechecked.MCP {
		if m.Name == "repo-mcp" {
			assert.True(t, m.Available)
			assert.Equal(t, "ready", m.ProbeState)
			assert.False(t, m.DefaultEnabled)
		}
	}
}

func TestApplySessionToolsToHandleSkipsLiveProbeOnColdCache(t *testing.T) {
	repo, _ := setupToolsTestBoard(t)
	clearMCPProbeCache()
	origProber := mcpHealthProber
	probeCalls := 0
	mcpHealthProber = func(ctx context.Context, srv connectors.DiscoveredServer) error {
		probeCalls++
		return errors.New("should not be called on send path")
	}
	t.Cleanup(func() {
		mcpHealthProber = origProber
		clearMCPProbeCache()
	})

	handle := applySessionToolsToHandle(t.Context(), SessionHandle{}, repo, `{}`)
	assert.Zero(t, probeCalls, "send hot path must not run blocking live MCP probes")
	var names []string
	for _, srv := range handle.MCPServers {
		names = append(names, srv.Name)
		if srv.Name == "global-mcp" {
			assert.True(t, srv.Enabled)
		}
		if srv.Name == "repo-mcp" {
			assert.False(t, srv.Enabled)
		}
	}
	assert.Contains(t, names, "global-mcp")
}

func TestChatToolsFiltersBuiltinFabrikMCPDuplicates(t *testing.T) {
	repo, _ := setupToolsTestBoard(t)
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	exe, err := os.Executable()
	require.NoError(t, err)

	// Antigravity plugin `fabrik` ships its own `fabrik mcp` entry, discovered as `fabrik_fabrik`.
	pluginDir := filepath.Join(home, ".gemini", "config", "plugins", "fabrik")
	require.NoError(t, os.MkdirAll(pluginDir, 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(pluginDir, "mcp_config.json"),
		[]byte(`{"mcpServers":{"fabrik":{"command":"fabrik","args":["mcp"]}}}`),
		0o644,
	))

	// Cursor user config defines the same `fabrik mcp` binary under a custom name.
	cursorPayload, err := json.Marshal(map[string]any{
		"mcpServers": map[string]any{
			"global-mcp":    map[string]any{"command": exe, "args": []string{"--version"}},
			"my-fabrik-dup": map[string]any{"command": "/usr/local/bin/fabrik", "args": []string{"mcp"}},
		},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(home, ".cursor", "mcp.json"), cursorPayload, 0o644))

	st, err := GetChatSessionTools("", repo)
	require.NoError(t, err)
	byMCP := map[string]ChatMCPStatus{}
	for _, m := range st.MCP {
		byMCP[m.Name] = m
		assert.False(t, strings.EqualFold("fabrik_fabrik", m.Name), "duplicate %q must be filtered", m.Name)
		assert.False(t, strings.EqualFold("my-fabrik-dup", m.Name), "duplicate %q must be filtered", m.Name)
	}
	require.Contains(t, byMCP, "fabrik")
	assert.True(t, byMCP["fabrik"].Enabled)
	assert.NotContains(t, byMCP, "fabrik_fabrik")
	assert.NotContains(t, byMCP, "my-fabrik-dup")

	handle := applySessionToolsToHandle(t.Context(), SessionHandle{}, repo, `{}`)
	for _, srv := range handle.MCPServers {
		assert.False(t, strings.EqualFold("fabrik_fabrik", srv.Name), "duplicate %q must be filtered", srv.Name)
		assert.False(t, strings.EqualFold("my-fabrik-dup", srv.Name), "duplicate %q must be filtered", srv.Name)
	}
	for k := range handle.MCPOverrides {
		assert.False(t, strings.EqualFold("fabrik_fabrik", k), "duplicate override %q must be filtered", k)
		assert.False(t, strings.EqualFold("my-fabrik-dup", k), "duplicate override %q must be filtered", k)
	}
}

func TestChatToolsStaleFabrikFabrikOverrideHeals(t *testing.T) {
	repo, b := setupToolsTestBoard(t)
	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{
		ToolsConfigJSON: `{"mcp":{"fabrik_fabrik":false}}`,
	})
	require.NoError(t, err)

	st, err := GetChatSessionTools(sess.ID, repo)
	require.NoError(t, err)
	byMCP := map[string]ChatMCPStatus{}
	for _, m := range st.MCP {
		byMCP[m.Name] = m
	}
	assert.NotContains(t, byMCP, "fabrik_fabrik")
	require.Contains(t, byMCP, "fabrik")
	assert.True(t, byMCP["fabrik"].Enabled)

	handle := applySessionToolsToHandle(t.Context(), SessionHandle{}, repo, sess.ToolsConfigJSON)
	for k := range handle.MCPOverrides {
		assert.False(t, strings.EqualFold("fabrik_fabrik", k), "duplicate override %q must be filtered", k)
	}
	if ov, ok := handle.MCPOverrides["fabrik"]; ok {
		assert.True(t, ov, "stale fabrik_fabrik override must not disable built-in fabrik")
	}
}

func TestChatToolsTransientFabrikProbeFailureDoesNotLockOut(t *testing.T) {
	repo, _ := setupToolsTestBoard(t)
	clearMCPProbeCache()
	origProber := mcpHealthProber
	mcpHealthProber = func(ctx context.Context, srv connectors.DiscoveredServer) error {
		if strings.EqualFold(strings.TrimSpace(srv.Name), "fabrik") {
			return errors.New("transient dial failure")
		}
		return origProber(ctx, srv)
	}
	t.Cleanup(func() {
		mcpHealthProber = origProber
		clearMCPProbeCache()
	})
	// Seed the fast-path cache with the transient fabrik failure.
	fabTarget := buildMCPProbeTargets(repo, nil)[0]
	require.True(t, strings.EqualFold(fabTarget.Name, "fabrik"))
	require.False(t, probeMCPWithCache(context.Background(), fabTarget).Available)

	transient := applySessionToolsToHandle(t.Context(), SessionHandle{}, repo, `{}`)
	_, hasFabOv := transient.MCPOverrides["fabrik"]
	assert.False(t, hasFabOv, "transient fabrik probe failure must not force mcpOverrides[fabrik]=false")

	disabled := applySessionToolsToHandle(t.Context(), SessionHandle{}, repo, `{"mcp":{"fabrik":false}}`)
	assert.Equal(t, false, disabled.MCPOverrides["fabrik"])

	st, err := GetChatSessionTools("", repo)
	require.NoError(t, err)
	byMCP := map[string]ChatMCPStatus{}
	for _, m := range st.MCP {
		byMCP[m.Name] = m
	}
	require.Contains(t, byMCP, "fabrik")
	assert.False(t, byMCP["fabrik"].Available)
	assert.False(t, byMCP["fabrik"].Enabled)
}

func TestChatToolsSubagentModelsRoundTripAndHandleRefresh(t *testing.T) {
	repo, b := setupToolsTestBoard(t)
	ctx := background()

	cfg := canvasstore.DefaultCanvasConfig()
	cfg.Build.FastSubagentModel = "claude:haiku"
	cfg.Build.SubagentModels = map[string]string{"tester": "claude:sonnet"}
	_, err := canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	// A per-session override is sanitized on read: unknown keys and empty
	// values never reach the cached handle.
	updated, err := SetChatTools(sess.ID, repo,
		`{"subagent_models":{"builder":"cursor:composer-3","explore":"","nope":"x"}}`)
	require.NoError(t, err)
	parsed := parseChatToolsConfig(updated.ToolsConfigJSON)
	assert.Equal(t, map[string]string{"builder": "cursor:composer-3"}, parsed.SubagentModels)

	state, err := GetChatSessionTools(sess.ID, repo)
	require.NoError(t, err)
	assert.True(t, state.HasOverrides, "a subagent model override must raise has_overrides")

	entry, ok := defaultChatStore.get(sess.ID)
	require.True(t, ok)
	assert.True(t, entry.handle.HasSubagentModels)
	assert.True(t, entry.handle.HasFastModel)
	assert.Equal(t, "claude:haiku", entry.handle.FastModel)
	assert.Equal(t, "claude:sonnet", entry.handle.SubagentModels["tester"], "global Settings entries survive")
	assert.Equal(t, "cursor:composer-3", entry.handle.SubagentModels["builder"], "the session override wins")

	// Clearing the overrides drops the session layer but keeps the globals.
	_, err = SetChatTools(sess.ID, repo, `{}`)
	require.NoError(t, err)
	entry, ok = defaultChatStore.get(sess.ID)
	require.True(t, ok)
	assert.Equal(t, "claude:sonnet", entry.handle.SubagentModels["tester"])
	assert.NotContains(t, entry.handle.SubagentModels, "builder")

	state, err = GetChatSessionTools(sess.ID, repo)
	require.NoError(t, err)
	assert.False(t, state.HasOverrides)
}

func TestMergeSessionSubagentModelsNormalizes(t *testing.T) {
	global := map[string]string{"builder": "cursor:composer-3"}
	got := mergeSessionSubagentModels(global, map[string]string{
		" Builder ": "opencode:glm-5",
		"tester":    "",
		"":          "claude:sonnet",
	})
	assert.Equal(t, map[string]string{"builder": "opencode:glm-5"}, got)
	assert.Equal(t, "cursor:composer-3", global["builder"], "the global map is never mutated")

	empty := mergeSessionSubagentModels(nil, nil)
	require.NotNil(t, empty)
	assert.Empty(t, empty)
}

// TestChatSessionToolCatalogDoesNotProbeLive: the picker/catalog path reports
// configured vs verified without starting connector processes or health probes;
// only an explicit refresh or the send path performs a live check.
func TestChatSessionToolCatalogDoesNotProbeLive(t *testing.T) {
	repo, b := setupToolsTestBoard(t)
	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	clearMCPProbeCache()
	origProber := mcpHealthProber
	var probedMu sync.Mutex
	probeCalls := 0
	mcpHealthProber = func(ctx context.Context, srv connectors.DiscoveredServer) error {
		probedMu.Lock()
		probeCalls++
		probedMu.Unlock()
		return errors.New("catalog must not probe")
	}
	t.Cleanup(func() {
		mcpHealthProber = origProber
		clearMCPProbeCache()
	})

	state, err := ChatSessionToolCatalog(sess.ID, repo)
	require.NoError(t, err)
	probedMu.Lock()
	gotCalls := probeCalls
	probedMu.Unlock()
	assert.Zero(t, gotCalls, "catalog must not run live MCP probes")

	byMCP := map[string]ChatMCPStatus{}
	for _, m := range state.MCP {
		byMCP[m.Name] = m
	}
	require.Contains(t, byMCP, "global-mcp")
	assert.Equal(t, "configured", byMCP["global-mcp"].ProbeState)
	assert.True(t, byMCP["global-mcp"].Available)
	assert.Equal(t, "untrusted", byMCP["repo-mcp"].ProbeState)
	assert.False(t, byMCP["repo-mcp"].Available)

	// The explicit discovery path still performs the live check.
	_, err = GetChatSessionTools(sess.ID, repo)
	require.NoError(t, err)
	probedMu.Lock()
	defer probedMu.Unlock()
	assert.Positive(t, probeCalls, "GetChatSessionTools verifies live availability")
}
