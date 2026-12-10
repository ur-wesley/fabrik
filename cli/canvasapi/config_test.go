package canvasapi

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestDiscoverACPEnabledFlags(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	cfg := canvasstore.DefaultCanvasConfig()
	cur := cfg.ACP.Providers[canvasstore.ACPProviderCursor]
	cur.Enabled = false
	cfg.ACP.Providers[canvasstore.ACPProviderCursor] = cur
	_, err := canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
	out := DiscoverACP()
	var cursor *ACPDiscovery
	for i := range out {
		if out[i].Provider == canvasstore.ACPProviderCursor {
			cursor = &out[i]
			break
		}
	}
	require.NotNil(t, cursor)
	assert.False(t, cursor.Enabled)
}

func TestStartChatRejectsDisabledProvider(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	cfg := canvasstore.DefaultCanvasConfig()
	op := cfg.ACP.Providers[canvasstore.ACPProviderOpenCode]
	op.Enabled = false
	cfg.ACP.Providers[canvasstore.ACPProviderOpenCode] = op
	_, err := canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
	_, err = StartChat("board-x", "opencode", "m", "{}")
	assert.Error(t, err)
}

func useFakeCanvas(t *testing.T) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	canvasstore.ResetSharedPoolForTest()
	ResetForTest()
	t.Cleanup(ResetForTest)
}

func TestDiscoverACPExposesAvailableModels(t *testing.T) {
	useFakeCanvas(t)
	cfg := canvasstore.DefaultCanvasConfig()
	_, err := canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
	out := DiscoverACP()
	require.Len(t, out, 5)
	for _, d := range out {
		assert.NotEmpty(t, d.Provider)
		assert.NotNil(t, d.AvailableModels, "AvailableModels must be non-nil")
		assert.GreaterOrEqual(t, d.TotalModelsCount, len(d.AvailableModels))
		assert.GreaterOrEqual(t, len(d.AvailableModels), 1)
		assert.Equal(t, len(d.AvailableModels), d.TotalModelsCount)
		assert.True(t, d.ThinkingEnabled)
		assert.Equal(t, "auto", d.ThinkingLevel)
	}
	// Disabled provider still exposes catalog but ModelsCount is 0.
	cfg2 := canvasstore.DefaultCanvasConfig()
	cur := cfg2.ACP.Providers[canvasstore.ACPProviderCursor]
	cur.Enabled = false
	cfg2.ACP.Providers[canvasstore.ACPProviderCursor] = cur
	_, err = canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg2})
	require.NoError(t, err)
	out = DiscoverACP()
	for _, d := range out {
		assert.NotNil(t, d.AvailableModels)
		if d.Provider == "cursor" {
			assert.False(t, d.Enabled)
			assert.Equal(t, 0, d.ModelsCount)
			assert.GreaterOrEqual(t, d.TotalModelsCount, 1)
		}
	}
}

func TestListModelsFiltersDisabled(t *testing.T) {
	useFakeCanvas(t)
	cfg := canvasstore.DefaultCanvasConfig()
	op := cfg.ACP.Providers[canvasstore.ACPProviderOpenCode]
	op.DisabledModels = []string{"fake-reasoner"}
	cfg.ACP.Providers[canvasstore.ACPProviderOpenCode] = op
	_, err := canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
	models, err := ListModels(t.Context(), "opencode")
	require.NoError(t, err)
	require.NotNil(t, models)
	for _, m := range models {
		assert.NotEqual(t, "fake-reasoner", m.ID)
	}
	assert.Len(t, models, 1)
	assert.Equal(t, "fake-default", models[0].ID)

	// Empty allowlist disables every model -> empty (not nil, no error).
	cfg2 := canvasstore.DefaultCanvasConfig()
	op2 := cfg2.ACP.Providers[canvasstore.ACPProviderOpenCode]
	op2.ModelAccess = "allowlist"
	op2.EnabledModels = []string{}
	cfg2.ACP.Providers[canvasstore.ACPProviderOpenCode] = op2
	_, err = canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg2})
	require.NoError(t, err)
	models, err = ListModels(t.Context(), "opencode")
	require.NoError(t, err)
	require.NotNil(t, models)
	assert.Empty(t, models)
}

func TestStartChatDefaultAndDisabledModel(t *testing.T) {
	useFakeCanvas(t)
	cfg := canvasstore.DefaultCanvasConfig()
	op := cfg.ACP.Providers[canvasstore.ACPProviderOpenCode]
	op.DefaultModel = "fake-reasoner"
	op.DisabledModels = []string{"fake-default"}
	cfg.ACP.Providers[canvasstore.ACPProviderOpenCode] = op
	_, err := canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
	proj, err := CreateProject("p", "")
	require.NoError(t, err)
	board, err := CreateBoard(proj.ID, "b")
	require.NoError(t, err)
	// Empty model uses default.
	sess, err := StartChat(board.ID, "opencode", "", `[]`)
	require.NoError(t, err)
	assert.Equal(t, "fake-reasoner", sess.Model)
	// Disabled model rejected even under fake.
	_, err = StartChat(board.ID, "opencode", "fake-default", `[]`)
	require.Error(t, err)
	// No default + empty -> first enabled.
	cfg3 := canvasstore.DefaultCanvasConfig()
	op3 := cfg3.ACP.Providers[canvasstore.ACPProviderOpenCode]
	op3.DefaultModel = ""
	op3.DisabledModels = []string{"fake-default"}
	cfg3.ACP.Providers[canvasstore.ACPProviderOpenCode] = op3
	_, err = canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg3})
	require.NoError(t, err)
	sess2, err := StartChat(board.ID, "opencode", "", `[]`)
	require.NoError(t, err)
	assert.Equal(t, "fake-reasoner", sess2.Model)
}

func TestSetChatThinking(t *testing.T) {
	useFakeCanvas(t)
	_, err := canvasstore.SaveCanvasConfig(
		t.Context(), canvasstore.SaveCanvasConfigInput{Config: canvasstore.DefaultCanvasConfig()},
	)
	require.NoError(t, err)
	proj, err := CreateProject("p", "")
	require.NoError(t, err)
	board, err := CreateBoard(proj.ID, "b")
	require.NoError(t, err)
	sess, err := StartChat(board.ID, "opencode", "fake-default", `[]`)
	require.NoError(t, err)
	updated, err := SetChatThinking(sess.ID, "high")
	require.NoError(t, err)
	assert.Equal(t, "high", updated.ThinkingLevel)
	got, err := GetACPSession(sess.ID)
	require.NoError(t, err)
	assert.Equal(t, "high", got.ThinkingLevel)
	entry, ok := defaultChatStore.get(sess.ID)
	require.True(t, ok)
	assert.Equal(t, "high", entry.handle.ThinkingLevel)
	// "" inherits default.
	updated, err = SetChatThinking(sess.ID, "")
	require.NoError(t, err)
	assert.Equal(t, "", updated.ThinkingLevel)
	_, err = SetChatThinking(sess.ID, "bogus")
	require.Error(t, err)
	_, err = SetChatThinking("missing", "high")
	require.Error(t, err)
}

func TestArchiveChat(t *testing.T) {
	useFakeCanvas(t)
	_, err := canvasstore.SaveCanvasConfig(
		t.Context(), canvasstore.SaveCanvasConfigInput{Config: canvasstore.DefaultCanvasConfig()},
	)
	require.NoError(t, err)
	proj, err := CreateProject("p", "")
	require.NoError(t, err)
	board, err := CreateBoard(proj.ID, "b")
	require.NoError(t, err)
	sess, err := StartChat(board.ID, "opencode", "fake-default", `[]`)
	require.NoError(t, err)
	assert.Equal(t, "", sess.ArchivedAt)

	archived, err := ArchiveChat(sess.ID, true)
	require.NoError(t, err)
	assert.NotEmpty(t, archived.ArchivedAt)

	got, err := GetACPSession(sess.ID)
	require.NoError(t, err)
	assert.NotEmpty(t, got.ArchivedAt)

	restored, err := ArchiveChat(sess.ID, false)
	require.NoError(t, err)
	assert.Equal(t, "", restored.ArchivedAt)

	got, err = GetACPSession(sess.ID)
	require.NoError(t, err)
	assert.Equal(t, "", got.ArchivedAt)

	_, err = ArchiveChat("missing", true)
	require.Error(t, err)

	_, err = ArchiveChat("   ", true)
	require.Error(t, err)
}

func TestRenameChat(t *testing.T) {
	useFakeCanvas(t)
	_, err := canvasstore.SaveCanvasConfig(
		t.Context(), canvasstore.SaveCanvasConfigInput{Config: canvasstore.DefaultCanvasConfig()},
	)
	require.NoError(t, err)
	proj, err := CreateProject("p", "")
	require.NoError(t, err)
	board, err := CreateBoard(proj.ID, "b")
	require.NoError(t, err)
	sess, err := StartChat(board.ID, "opencode", "fake-default", `[]`)
	require.NoError(t, err)
	assert.Equal(t, "", sess.Title)

	renamed, err := RenameChat(sess.ID, "  hello  ")
	require.NoError(t, err)
	assert.Equal(t, "hello", renamed.Title)

	got, err := GetACPSession(sess.ID)
	require.NoError(t, err)
	assert.Equal(t, "hello", got.Title)

	cleared, err := RenameChat(sess.ID, "")
	require.NoError(t, err)
	assert.Equal(t, "", cleared.Title)

	_, err = RenameChat("missing", "x")
	require.Error(t, err)

	_, err = RenameChat("   ", "x")
	require.Error(t, err)
}

func TestStartChatWithOptionsAndSetChatAccessMode(t *testing.T) {
	useFakeCanvas(t)
	cfg := canvasstore.DefaultCanvasConfig()
	cfg.ACP.DefaultAgent = "architect"
	cfg.ACP.DefaultAccessMode = "ask"
	_, err := canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
	proj, err := CreateProject("p", t.TempDir())
	require.NoError(t, err)
	board, err := CreateBoard(proj.ID, "b")
	require.NoError(t, err)

	// Empty options inherit global defaults.
	inherited, err := StartChatWithOptions(board.ID, "opencode", "fake-default", `[]`, StartChatOptions{})
	require.NoError(t, err)
	assert.Equal(t, "architect", inherited.Agent)
	assert.Equal(t, "ask", inherited.AccessMode)

	// Explicit options override defaults in one call.
	sess, err := StartChatWithOptions(board.ID, "opencode", "fake-default", `[]`, StartChatOptions{
		Agent:         "dispatch",
		ThinkingLevel: "high",
		AccessMode:    "full",
	})
	require.NoError(t, err)
	assert.Equal(t, "dispatch", sess.Agent)
	assert.Equal(t, "high", sess.ThinkingLevel)
	assert.Equal(t, "full", sess.AccessMode)

	// SetChatAccessMode persists and refreshes live handle.
	upd, err := SetChatAccessMode(sess.ID, "read-only")
	require.NoError(t, err)
	assert.Equal(t, "read-only", upd.AccessMode)
	entry, ok := defaultChatStore.get(sess.ID)
	require.True(t, ok)
	assert.Equal(t, "read-only", entry.handle.AccessMode)

	// Empty access mode inherits global default ("ask") on live handle.
	upd, err = SetChatAccessMode(sess.ID, "")
	require.NoError(t, err)
	assert.Equal(t, "", upd.AccessMode)
	entry, _ = defaultChatStore.get(sess.ID)
	assert.Equal(t, "ask", entry.handle.AccessMode)

	_, err = SetChatAccessMode(sess.ID, "bogus")
	require.Error(t, err)
	_, err = SetChatAccessMode("missing", "full")
	require.Error(t, err)
}

func TestListModelsSeedsAllowlistOnce(t *testing.T) {
	useFakeCanvas(t)
	_, err := canvasstore.SaveCanvasConfig(t.Context(),
		canvasstore.SaveCanvasConfigInput{Config: canvasstore.DefaultCanvasConfig()})
	require.NoError(t, err)

	models, err := ListModels(t.Context(), "opencode")
	require.NoError(t, err)
	require.Len(t, models, 1)
	assert.Equal(t, "fake-default", models[0].ID)

	cfg, err := canvasstore.GetCanvasConfig(t.Context())
	require.NoError(t, err)
	op := cfg.ACP.Providers[canvasstore.ACPProviderOpenCode]
	assert.Equal(t, "allowlist", op.ModelAccess)
	assert.Equal(t, []string{"fake-default"}, op.EnabledModels)
	seeded, err := canvasstore.ModelAccessSeeded(t.Context(), canvasstore.ACPProviderOpenCode)
	require.NoError(t, err)
	assert.True(t, seeded)
}

func TestListModelsSeedUsesDefaultModel(t *testing.T) {
	useFakeCanvas(t)
	cfg := canvasstore.DefaultCanvasConfig()
	op := cfg.ACP.Providers[canvasstore.ACPProviderOpenCode]
	op.DefaultModel = "  FAKE-REASONER "
	cfg.ACP.Providers[canvasstore.ACPProviderOpenCode] = op
	_, err := canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	models, err := ListModels(t.Context(), "opencode")
	require.NoError(t, err)
	require.Len(t, models, 1)
	assert.Equal(t, "fake-reasoner", models[0].ID)
}

func TestListModelsSeedDoesNotRerunAfterEnableAll(t *testing.T) {
	useFakeCanvas(t)
	_, err := canvasstore.SaveCanvasConfig(t.Context(),
		canvasstore.SaveCanvasConfigInput{Config: canvasstore.DefaultCanvasConfig()})
	require.NoError(t, err)
	models, err := ListModels(t.Context(), "opencode")
	require.NoError(t, err)
	require.Len(t, models, 1)

	// Settings "Enable all" sets access to all with empty lists.
	cfg, err := canvasstore.GetCanvasConfig(t.Context())
	require.NoError(t, err)
	op := cfg.ACP.Providers[canvasstore.ACPProviderOpenCode]
	op.ModelAccess = "all"
	op.EnabledModels = []string{}
	op.DisabledModels = []string{}
	cfg.ACP.Providers[canvasstore.ACPProviderOpenCode] = op
	_, err = canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	models, err = ListModels(t.Context(), "opencode")
	require.NoError(t, err)
	assert.Len(t, models, 2)

	cfg, err = canvasstore.GetCanvasConfig(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "all", cfg.ACP.Providers[canvasstore.ACPProviderOpenCode].ModelAccess)
}

func TestListModelsSeedSkipsCuratedDisabledModels(t *testing.T) {
	useFakeCanvas(t)
	cfg := canvasstore.DefaultCanvasConfig()
	op := cfg.ACP.Providers[canvasstore.ACPProviderOpenCode]
	op.DisabledModels = []string{"fake-reasoner"}
	cfg.ACP.Providers[canvasstore.ACPProviderOpenCode] = op
	_, err := canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	models, err := ListModels(t.Context(), "opencode")
	require.NoError(t, err)
	require.Len(t, models, 1)
	assert.Equal(t, "fake-default", models[0].ID)

	cfg, err = canvasstore.GetCanvasConfig(t.Context())
	require.NoError(t, err)
	got := cfg.ACP.Providers[canvasstore.ACPProviderOpenCode]
	assert.Equal(t, "all", got.ModelAccess)
	assert.Equal(t, []string{"fake-reasoner"}, got.DisabledModels)
	seeded, err := canvasstore.ModelAccessSeeded(t.Context(), canvasstore.ACPProviderOpenCode)
	require.NoError(t, err)
	assert.True(t, seeded)
}

func TestResetCanvasConfigClearsModelAccessSeed(t *testing.T) {
	useFakeCanvas(t)
	_, err := canvasstore.SaveCanvasConfig(t.Context(),
		canvasstore.SaveCanvasConfigInput{Config: canvasstore.DefaultCanvasConfig()})
	require.NoError(t, err)
	models, err := ListModels(t.Context(), "opencode")
	require.NoError(t, err)
	require.Len(t, models, 1)

	_, err = canvasstore.ResetCanvasConfig(t.Context())
	require.NoError(t, err)
	seeded, err := canvasstore.ModelAccessSeeded(t.Context(), canvasstore.ACPProviderOpenCode)
	require.NoError(t, err)
	assert.False(t, seeded)

	// After reset the defaults apply again, so the next call seeds again.
	models, err = ListModels(t.Context(), "opencode")
	require.NoError(t, err)
	require.Len(t, models, 1)
	cfg, err := canvasstore.GetCanvasConfig(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "allowlist", cfg.ACP.Providers[canvasstore.ACPProviderOpenCode].ModelAccess)
}

// Settings "Enable all" must survive the next ListModels call, even for a
// provider that never had a model list probed before the save.
func TestSaveCanvasConfigKeepsEnableAllForUnseededProvider(t *testing.T) {
	useFakeCanvas(t)
	cfg := canvasstore.DefaultCanvasConfig()
	cur := cfg.ACP.Providers[canvasstore.ACPProviderCursor]
	cur.ModelAccess = "all"
	cur.EnabledModels = []string{}
	cur.DisabledModels = []string{}
	cfg.ACP.Providers[canvasstore.ACPProviderCursor] = cur
	_, err := SaveCanvasConfig(SaveCanvasConfigRequest{Config: cfg})
	require.NoError(t, err)

	seeded, err := canvasstore.ModelAccessSeeded(t.Context(), canvasstore.ACPProviderCursor)
	require.NoError(t, err)
	assert.True(t, seeded, "a config save must mark every provider as seeded")

	models, err := ListModels(t.Context(), "cursor")
	require.NoError(t, err)
	assert.Len(t, models, len(canvasacp.DefaultFakeModels))

	got, err := canvasstore.GetCanvasConfig(t.Context())
	require.NoError(t, err)
	pc := got.ACP.Providers[canvasstore.ACPProviderCursor]
	assert.Equal(t, "all", pc.ModelAccess)
	assert.Empty(t, pc.EnabledModels)
	assert.Empty(t, pc.DisabledModels)
}

// stubListModelsProbe replaces the provider probe for one test.
func stubListModelsProbe(
	t *testing.T,
	probe func(context.Context, canvasacp.Provider, canvasstore.ACPProviderConfig) ([]ModelInfo, error),
) {
	t.Helper()
	previous := listModelsProbe
	listModelsProbe = probe
	t.Cleanup(func() { listModelsProbe = previous })
}

func TestListModelsKeepsProbeModelsOnProbeError(t *testing.T) {
	useFakeCanvas(t)
	_, err := SaveCanvasConfig(SaveCanvasConfigRequest{Config: canvasstore.DefaultCanvasConfig()})
	require.NoError(t, err)
	cached := []ModelInfo{
		{ID: "stale-a", Label: "Stale A"},
		{ID: "stale-b", Label: "Stale B"},
	}
	stubListModelsProbe(t, func(
		context.Context, canvasacp.Provider, canvasstore.ACPProviderConfig,
	) ([]ModelInfo, error) {
		return cached, errors.New("probe timed out")
	})

	models, err := ListModels(t.Context(), "opencode")
	require.NoError(t, err, "a probe failure with models behind it must not fail the picker")
	assert.Equal(t, []string{"stale-a", "stale-b"}, modelIDs(models))
}

func TestListModelsFallsBackToStaticCatalogWhenProbeIsEmpty(t *testing.T) {
	useFakeCanvas(t)
	_, err := SaveCanvasConfig(SaveCanvasConfigRequest{Config: canvasstore.DefaultCanvasConfig()})
	require.NoError(t, err)
	stubListModelsProbe(t, func(
		context.Context, canvasacp.Provider, canvasstore.ACPProviderConfig,
	) ([]ModelInfo, error) {
		return nil, nil
	})

	models, err := ListModels(t.Context(), "opencode")
	require.NoError(t, err)
	assert.Equal(t, modelIDs(canvasacp.DefaultOpenCodeModels), modelIDs(models))
}

func TestListModelsDeduplicatesModelIDs(t *testing.T) {
	useFakeCanvas(t)
	_, err := SaveCanvasConfig(SaveCanvasConfigRequest{Config: canvasstore.DefaultCanvasConfig()})
	require.NoError(t, err)
	stubListModelsProbe(t, func(
		context.Context, canvasacp.Provider, canvasstore.ACPProviderConfig,
	) ([]ModelInfo, error) {
		return []ModelInfo{
			{ID: "model-a", Label: "Model A"},
			{ID: "MODEL-A"},
			{ID: " model-a "},
			{ID: "model-b", Label: "Model B"},
			{ID: "model-c"},
			{ID: ""},
		}, nil
	})

	models, err := ListModels(t.Context(), "opencode")
	require.NoError(t, err)
	assert.Equal(t, []string{"model-a", "model-b", "model-c"}, modelIDs(models))
	assert.Equal(t, "Model A", models[0].Label)
	assert.Equal(t, "Model B", models[1].Label)
	assert.Equal(t, "model-c", models[2].Label, "a model without a label falls back to its id")
}

func modelIDs(models []ModelInfo) []string {
	out := make([]string, 0, len(models))
	for _, m := range models {
		out = append(out, m.ID)
	}
	return out
}
