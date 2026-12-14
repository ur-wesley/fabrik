package canvasapi

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func setupChatDefaultsTest(t *testing.T) {
	t.Helper()
	useFakeCanvas(t)
	stubAgentLookPath(t)
}

func saveChatDefaultsConfig(t *testing.T, mutate func(cfg *canvasstore.CanvasConfig)) {
	t.Helper()
	cfg := canvasstore.DefaultCanvasConfig()
	mutate(&cfg)
	_, err := canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
}

func setProviderConfig(
	cfg *canvasstore.CanvasConfig,
	id string,
	mutate func(pc *canvasstore.ACPProviderConfig),
) {
	pc := cfg.ACP.Providers[id]
	mutate(&pc)
	cfg.ACP.Providers[id] = pc
}

func TestResolveChatProviderModelDefaults(t *testing.T) {
	setupChatDefaultsTest(t)
	saveChatDefaultsConfig(t, func(cfg *canvasstore.CanvasConfig) {
		cfg.ACP.DefaultProvider = "opencode"
		setProviderConfig(cfg, canvasstore.ACPProviderOpenCode, func(pc *canvasstore.ACPProviderConfig) {
			pc.Enabled = true
			pc.DefaultModel = "fake-default"
			pc.ModelAccess = "allowlist"
			pc.EnabledModels = []string{"fake-default", "fake-reasoner"}
		})
	})

	provider, model, err := ResolveChatProviderModel(t.Context(), "", "")
	require.NoError(t, err)
	assert.Equal(t, "opencode", provider)
	assert.Equal(t, "fake-default", model)

	// No configured default model: first enabled model wins.
	saveChatDefaultsConfig(t, func(cfg *canvasstore.CanvasConfig) {
		cfg.ACP.DefaultProvider = "opencode"
		setProviderConfig(cfg, canvasstore.ACPProviderOpenCode, func(pc *canvasstore.ACPProviderConfig) {
			pc.Enabled = true
			pc.DefaultModel = ""
			pc.ModelAccess = "allowlist"
			pc.EnabledModels = []string{"fake-reasoner"}
		})
	})
	provider, model, err = ResolveChatProviderModel(t.Context(), "", "")
	require.NoError(t, err)
	assert.Equal(t, "opencode", provider)
	assert.Equal(t, "fake-reasoner", model)
}

func TestResolveChatProviderModelFallsBackWhenDefaultDisabled(t *testing.T) {
	setupChatDefaultsTest(t)
	saveChatDefaultsConfig(t, func(cfg *canvasstore.CanvasConfig) {
		cfg.ACP.DefaultProvider = "claude"
		setProviderConfig(cfg, canvasstore.ACPProviderClaude, func(pc *canvasstore.ACPProviderConfig) {
			pc.Enabled = false
		})
		for _, id := range []string{
			canvasstore.ACPProviderCursor,
			canvasstore.ACPProviderAntigravity,
			canvasstore.ACPProviderACP,
		} {
			setProviderConfig(cfg, id, func(pc *canvasstore.ACPProviderConfig) {
				pc.Enabled = false
			})
		}
		setProviderConfig(cfg, canvasstore.ACPProviderOpenCode, func(pc *canvasstore.ACPProviderConfig) {
			pc.Enabled = true
			pc.DefaultModel = "fake-default"
			pc.ModelAccess = "allowlist"
			pc.EnabledModels = []string{"fake-default"}
		})
	})

	provider, model, err := ResolveChatProviderModel(t.Context(), "", "")
	require.NoError(t, err)
	assert.Equal(t, "opencode", provider)
	assert.Equal(t, "fake-default", model)

	// An explicit disabled provider still fails closed.
	_, _, err = ResolveChatProviderModel(t.Context(), "claude", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "disabled")
}

func TestResolveChatProviderModelNoEnabledProvider(t *testing.T) {
	setupChatDefaultsTest(t)
	saveChatDefaultsConfig(t, func(cfg *canvasstore.CanvasConfig) {
		for _, id := range []string{
			canvasstore.ACPProviderOpenCode,
			canvasstore.ACPProviderCursor,
			canvasstore.ACPProviderAntigravity,
			canvasstore.ACPProviderClaude,
			canvasstore.ACPProviderACP,
		} {
			setProviderConfig(cfg, id, func(pc *canvasstore.ACPProviderConfig) {
				pc.Enabled = false
			})
		}
	})
	_, _, err := ResolveChatProviderModel(t.Context(), "", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no enabled ACP provider")
}

func TestResolveChatProviderModelShorthandAndSlashPassthrough(t *testing.T) {
	setupChatDefaultsTest(t)
	saveChatDefaultsConfig(t, func(cfg *canvasstore.CanvasConfig) {
		cfg.ACP.DefaultProvider = "opencode"
		setProviderConfig(cfg, canvasstore.ACPProviderOpenCode, func(pc *canvasstore.ACPProviderConfig) {
			pc.Enabled = true
			pc.ModelAccess = "allowlist"
			pc.EnabledModels = []string{"fake-default", "opencode-go/deepseek-v4.1-flash#high"}
		})
		setProviderConfig(cfg, canvasstore.ACPProviderClaude, func(pc *canvasstore.ACPProviderConfig) {
			pc.Enabled = true
			pc.ModelAccess = "allowlist"
			pc.EnabledModels = []string{"sonnet"}
		})
		cfg.ACP.Instances = map[string]canvasstore.ProviderInstanceConfig{
			"work": {
				ID: "work", Driver: "exec", Command: []string{"work"},
				Models: []string{"m1", "M2"}, Enabled: true,
			},
		}
	})

	// provider:model shorthand splits on the first colon.
	provider, model, err := ResolveChatProviderModel(t.Context(), "", "claude:sonnet")
	require.NoError(t, err)
	assert.Equal(t, "claude", provider)
	assert.Equal(t, "sonnet", model)

	// The shorthand also resolves agent instances and canonicalizes the model.
	provider, model, err = ResolveChatProviderModel(t.Context(), "", "work:m2")
	require.NoError(t, err)
	assert.Equal(t, "work", provider)
	assert.Equal(t, "M2", model)

	// A slash in the model id is never treated as a provider separator.
	const openCodeModel = "opencode-go/deepseek-v4.1-flash#high"
	provider, model, err = ResolveChatProviderModel(t.Context(), "", openCodeModel)
	require.NoError(t, err)
	assert.Equal(t, "opencode", provider)
	assert.Equal(t, openCodeModel, model)

	// Colon-containing model with an unknown prefix is not split.
	saveChatDefaultsConfig(t, func(cfg *canvasstore.CanvasConfig) {
		cfg.ACP.DefaultProvider = "opencode"
		setProviderConfig(cfg, canvasstore.ACPProviderOpenCode, func(pc *canvasstore.ACPProviderConfig) {
			pc.Enabled = true
			pc.ModelAccess = "all"
			pc.DisabledModels = []string{"fake-default"}
		})
	})
	provider, model, err = ResolveChatProviderModel(t.Context(), "", "notaprovider:value")
	require.NoError(t, err)
	assert.Equal(t, "opencode", provider)
	assert.Equal(t, "notaprovider:value", model)
}

func TestResolveChatProviderModelValidatesExplicitModel(t *testing.T) {
	setupChatDefaultsTest(t)
	saveChatDefaultsConfig(t, func(cfg *canvasstore.CanvasConfig) {
		cfg.ACP.DefaultProvider = "opencode"
		setProviderConfig(cfg, canvasstore.ACPProviderOpenCode, func(pc *canvasstore.ACPProviderConfig) {
			pc.Enabled = true
			pc.ModelAccess = "allowlist"
			pc.EnabledModels = []string{"fake-default"}
		})
		cfg.ACP.Instances = map[string]canvasstore.ProviderInstanceConfig{
			"work": {
				ID: "work", Driver: "exec", Command: []string{"work"},
				Models: []string{"m1"}, Enabled: true,
			},
		}
	})

	provider, model, err := ResolveChatProviderModel(t.Context(), "opencode", "fake-default")
	require.NoError(t, err)
	assert.Equal(t, "opencode", provider)
	assert.Equal(t, "fake-default", model)

	_, _, err = ResolveChatProviderModel(t.Context(), "opencode", "fake-reasoner")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "fabrik chat models")

	_, _, err = ResolveChatProviderModel(t.Context(), "work", "not-declared")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "fabrik chat models")

	// Explicit model for an instance with no model list passes through.
	saveChatDefaultsConfig(t, func(cfg *canvasstore.CanvasConfig) {
		cfg.ACP.Instances = map[string]canvasstore.ProviderInstanceConfig{
			"free": {
				ID: "free", Driver: "exec", Command: []string{"free"}, Enabled: true,
			},
		}
	})
	provider, model, err = ResolveChatProviderModel(t.Context(), "free", "any-model")
	require.NoError(t, err)
	assert.Equal(t, "free", provider)
	assert.Equal(t, "any-model", model)
}

func TestListCLIChatCatalog(t *testing.T) {
	setupChatDefaultsTest(t)
	saveChatDefaultsConfig(t, func(cfg *canvasstore.CanvasConfig) {
		cfg.ACP.DefaultProvider = "opencode"
		setProviderConfig(cfg, canvasstore.ACPProviderOpenCode, func(pc *canvasstore.ACPProviderConfig) {
			pc.Enabled = true
			pc.DefaultModel = "fake-default"
			pc.ModelAccess = "allowlist"
			pc.EnabledModels = []string{"fake-default"}
		})
		for _, id := range []string{
			canvasstore.ACPProviderCursor,
			canvasstore.ACPProviderAntigravity,
			canvasstore.ACPProviderClaude,
			canvasstore.ACPProviderACP,
		} {
			setProviderConfig(cfg, id, func(pc *canvasstore.ACPProviderConfig) {
				pc.Enabled = false
			})
		}
	})

	catalog, err := ListCLIChatCatalog(t.Context(), "")
	require.NoError(t, err)
	assert.Equal(t, "opencode", catalog.DefaultProvider)
	assert.Equal(t, "fake-default", catalog.DefaultModel)
	require.Len(t, catalog.Providers, 5)

	var openCode *CLIChatProviderOption
	for i := range catalog.Providers {
		if catalog.Providers[i].ID == "opencode" {
			openCode = &catalog.Providers[i]
		}
		assert.NotNil(t, catalog.Providers[i].Models, "models must be a non-nil slice for %s", catalog.Providers[i].ID)
	}
	require.NotNil(t, openCode)
	assert.Equal(t, "OpenCode", openCode.Name)
	assert.True(t, openCode.Enabled)
	assert.True(t, openCode.IsDefault)
	assert.Equal(t, "fake-default", openCode.DefaultModel)
	require.Len(t, openCode.Models, 1)
	assert.Equal(t, "fake-default", openCode.Models[0].ID)
	assert.Equal(t, "Fake Default", openCode.Models[0].Name)

	filtered, err := ListCLIChatCatalog(t.Context(), " OPENCODE ")
	require.NoError(t, err)
	require.Len(t, filtered.Providers, 1)
	assert.Equal(t, "opencode", filtered.Providers[0].ID)
	assert.Equal(t, "opencode", filtered.DefaultProvider)

	none, err := ListCLIChatCatalog(t.Context(), "does-not-exist")
	require.NoError(t, err)
	assert.Empty(t, none.Providers)
}
