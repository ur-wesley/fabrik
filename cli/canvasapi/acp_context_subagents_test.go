package canvasapi

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// saveSubagentModelSettings persists the global Settings subagent models.
func saveSubagentModelSettings(t *testing.T, fast string, models map[string]string) {
	t.Helper()
	cfg := canvasstore.DefaultCanvasConfig()
	cfg.Build.FastSubagentModel = fast
	cfg.Build.SubagentModels = models
	_, err := canvasstore.SaveCanvasConfig(background(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
}

// TestHydrateHandleRefreshesGlobalSubagentModels: a Settings edit must reach
// the next turn of an already-cached session, replacing the values that handle
// captured when it was first hydrated.
func TestHydrateHandleRefreshesGlobalSubagentModels(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ctx := background()
	saveSubagentModelSettings(t, "claude:haiku", map[string]string{"builder": "cursor:composer-3"})

	sess, err := canvasstore.CreateACPSession(ctx, b.ID, "opencode", "fake-default", `{}`)
	require.NoError(t, err)

	stale := SessionHandle{
		FastModel:         "old-fast",
		HasFastModel:      true,
		SubagentModels:    map[string]string{"builder": "old:model"},
		HasSubagentModels: true,
	}
	got := hydrateHandle(ctx, sess, stale)
	assert.Equal(t, "claude:haiku", got.FastModel)
	assert.True(t, got.HasFastModel)
	assert.Equal(t, "cursor:composer-3", got.SubagentModels["builder"], "a Settings edit must replace a stale model")
	assert.True(t, got.HasSubagentModels)
	assert.Equal(t, "old-fast", stale.FastModel, "hydrate must not mutate the caller's handle")
	assert.Equal(t, "old:model", stale.SubagentModels["builder"], "the caller's model map must not be mutated")
}

// TestHydrateHandleClearsRemovedSubagentModels: a subagent model removed from
// Settings is gone on the next turn instead of lingering in the handle.
func TestHydrateHandleClearsRemovedSubagentModels(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ctx := background()
	saveSubagentModelSettings(t, "claude:haiku", map[string]string{"builder": "cursor:composer-3"})

	sess, err := canvasstore.CreateACPSession(ctx, b.ID, "opencode", "fake-default", `{}`)
	require.NoError(t, err)
	hydrated := hydrateHandle(ctx, sess, SessionHandle{})
	require.Equal(t, "cursor:composer-3", hydrated.SubagentModels["builder"])

	saveSubagentModelSettings(t, "claude:haiku", map[string]string{})
	got := hydrateHandle(ctx, sess, hydrated)
	assert.NotContains(t, got.SubagentModels, "builder")
	assert.Empty(t, got.SubagentModels)
}

// saveSubagentPoolSettings persists the global Settings subagent pool.
func saveSubagentPoolSettings(t *testing.T, pool []string, preferCrossProvider bool) {
	t.Helper()
	cfg := canvasstore.DefaultCanvasConfig()
	cfg.Build.SubagentPool = pool
	cfg.Build.PreferCrossProvider = preferCrossProvider
	_, err := canvasstore.SaveCanvasConfig(background(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
}

// TestHydrateHandleBlocksNativeWhenEffectivePoolNonEmpty guards Task 10
// (F7/F8): a configured cross-provider pool blocks the native subagent tools
// for the session, so all delegation goes through subagent_run.
func TestHydrateHandleBlocksNativeWhenEffectivePoolNonEmpty(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ctx := background()
	resetEffectivePoolCacheForTest()
	saveSubagentPoolSettings(t, []string{"cursor:composer-1"}, true)

	sess, err := canvasstore.CreateACPSession(ctx, b.ID, "opencode", "fake-default", `{}`)
	require.NoError(t, err)

	got := hydrateHandle(ctx, sess, SessionHandle{})
	assert.True(t, got.NativeSubagentsBlocked, "configured pool must block native subagent tools")
}

// TestHydrateHandleLeavesNativeWhenEffectivePoolEmpty keeps native subagent
// tools when no pool is configured and cross-provider auto-fill is off.
func TestHydrateHandleLeavesNativeWhenEffectivePoolEmpty(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ctx := background()
	resetEffectivePoolCacheForTest()
	saveSubagentPoolSettings(t, nil, false)

	sess, err := canvasstore.CreateACPSession(ctx, b.ID, "opencode", "fake-default", `{}`)
	require.NoError(t, err)

	got := hydrateHandle(ctx, sess, SessionHandle{})
	assert.False(t, got.NativeSubagentsBlocked, "empty pool must keep native subagent tools")
}

// TestHydrateHandleKeepsNativeWhenFabrikMCPDisabled never blocks native tools
// when the session switched the built-in Fabrik MCP off: without subagent_run
// there is no pool route, so blocking Task/Agent would strand delegation.
func TestHydrateHandleKeepsNativeWhenFabrikMCPDisabled(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ctx := background()
	resetEffectivePoolCacheForTest()
	saveSubagentPoolSettings(t, []string{"cursor:composer-1"}, true)

	sess, err := canvasstore.CreateACPSessionWithOptions(ctx, b.ID, "opencode", "fake-default", `{}`,
		canvasstore.CreateACPSessionOptions{ToolsConfigJSON: `{"mcp":{"fabrik":false}}`})
	require.NoError(t, err)

	got := hydrateHandle(ctx, sess, SessionHandle{})
	assert.False(t, got.NativeSubagentsBlocked, "disabled Fabrik MCP must keep native subagent tools")
}

// TestHydrateHandleEarlyPathFailOpen guards Task 10 review round 1: when the
// board/project lookup fails hydrateHandle returns before session tools are
// applied, so the Fabrik-MCP-disabled guard would read empty overrides and
// could strand delegation by setting the flag. The early path stays fail-open
// (flag off) instead.
func TestHydrateHandleEarlyPathFailOpen(t *testing.T) {
	_, _ = setupToolsTestBoard(t)
	ctx := background()
	resetEffectivePoolCacheForTest()
	saveSubagentPoolSettings(t, []string{"cursor:composer-1"}, true)

	missing := func(toolsJSON string) canvasstore.ACPSession {
		return canvasstore.ACPSession{
			ID:              "sess-missing-board",
			BoardID:         "board-does-not-exist",
			Provider:        "opencode",
			Model:           "fake-default",
			ToolsConfigJSON: toolsJSON,
		}
	}

	disabled := hydrateHandle(ctx, missing(`{"mcp":{"fabrik":false}}`), SessionHandle{})
	assert.False(t, disabled.NativeSubagentsBlocked,
		"early path with Fabrik MCP disabled must leave native subagent tools on")

	// Fail-open holds even when the Fabrik MCP stays enabled: without fresh
	// session tools the pool state is unknown, so never block.
	enabled := hydrateHandle(ctx, missing(`{}`), SessionHandle{})
	assert.False(t, enabled.NativeSubagentsBlocked,
		"early path must not block native subagent tools without session tools")
}

// TestHydrateHandleOverlaysSessionSubagentModels: the thread's own
// tools_config_json subagent models win over the global Settings map, and
// untouched subagents keep the global target.
func TestHydrateHandleOverlaysSessionSubagentModels(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ctx := background()
	saveSubagentModelSettings(t, "claude:haiku", map[string]string{
		"builder": "cursor:composer-3",
		"tester":  "claude:sonnet",
	})

	sess, err := canvasstore.CreateACPSessionWithOptions(ctx, b.ID, "opencode", "fake-default", `{}`,
		canvasstore.CreateACPSessionOptions{
			ToolsConfigJSON: `{"subagent_models":{"builder":"opencode:glm-5","reviewer":"fast"}}`,
		})
	require.NoError(t, err)

	got := hydrateHandle(ctx, sess, SessionHandle{})
	assert.Equal(t, "opencode:glm-5", got.SubagentModels["builder"], "the session override wins")
	assert.Equal(t, "claude:sonnet", got.SubagentModels["tester"], "untouched subagents keep the global target")
	assert.Equal(t, "fast", got.SubagentModels["reviewer"])
	assert.Equal(t, "claude:haiku", got.FastModel)
	assert.True(t, got.HasSubagentModels)
	assert.True(t, got.HasFastModel)
}
