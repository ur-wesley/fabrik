package canvasstore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// upsertConfigSQL rewrites the whole config document in tests.
const upsertConfigSQL = `INSERT INTO canvas_config (key, value_json, updated_at) VALUES (?, ?, ?) ` +
	`ON CONFLICT(key) DO UPDATE SET value_json=excluded.value_json, updated_at=excluded.updated_at`

// legacyClassifierJSON is the stored classifier/rubric tail shared by legacy documents.
const legacyClassifierJSON = `,"classifier":{"fast_path_confidence_threshold":70,` +
	`"require_working_backwards_for_type1":true,"graph_communities_threshold":3,` +
	`"graph_impacted_threshold":25,"type1_keywords":["a"],"type2_keywords":["b"],` +
	`"migration_path_patterns":["c"]},"rubric":{"default_criteria":[{"name":"x","weight":1}],` +
	`"score_scale_min":1,"score_scale_max":5,"auto_score_options_with_model":true}}`

// legacyNoProvidersJSON is a stored document with empty providers.
const legacyNoProvidersJSON = `{"acp":{"default_provider":"opencode","timeout_seconds":120,` +
	`"providers":{}},"decision":{"default_model":"local","auto_fallback_to_local":true,` +
	`"models":{}}` + legacyClassifierJSON

func TestDefaultCanvasConfigUsesGeminiDecision2(t *testing.T) {
	cfg := DefaultCanvasConfig()
	gm, ok := cfg.Decision.Models[DecisionModelGemini]
	require.True(t, ok)
	assert.Equal(t, "gemini-decision-2", DecisionModelGemini)
	assert.Equal(t, "gemini-decision-2", gm.ModelID)
	assert.Equal(t, defaultGeminiEndpoint, gm.Endpoint)
	assert.Equal(t, "GEMINI_API_KEY", gm.APIKeyEnv)
	assert.InDelta(t, 0.65, gm.NoulType1Threshold, 0.0001)
	assert.InDelta(t, 0.70, gm.ConfidenceFloor, 0.0001)
	assert.Equal(t, 20000, gm.TimeoutMS)
	assert.NotContains(t, cfg.Decision.Models, DecisionModelGeminiLegacy)
}

func TestNormalizeDecisionModelKey(t *testing.T) {
	assert.Equal(t, DecisionModelGemini, NormalizeDecisionModelKey("gemini-decision-1"))
	assert.Equal(t, DecisionModelGemini, NormalizeDecisionModelKey("  GEMINI-DECISION-1 "))
	assert.Equal(t, DecisionModelGemini, NormalizeDecisionModelKey("gemini-decision-2"))
	assert.Equal(t, "local", NormalizeDecisionModelKey(" local "))
	assert.Equal(t, "jev", NormalizeDecisionModelKey("jev"))
	assert.Equal(t, "", NormalizeDecisionModelKey("   "))
}

func TestGeminiDecisionLegacyConfigMigration(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	raw := `{"acp":{"default_provider":"opencode","timeout_seconds":120,"providers":{}},` +
		`"decision":{"default_model":"gemini-decision-1","auto_fallback_to_local":true,"models":{` +
		`"gemini-decision-1":{"model_id":"gemini-decision-1","endpoint":"https://example.test/decisions",` +
		`"api_key_env":"GEMINI_API_KEY","api_key":"legacy-secret","noul_type1_threshold":0.65,` +
		`"confidence_floor":0.7,"timeout_ms":12345,"enabled":false}}}` + legacyClassifierJSON
	db, err := ensureDB(ctx)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, upsertConfigSQL, configKeyDefault, raw, "2026-01-01T00:00:00Z")
	releaseDB(db)
	require.NoError(t, err)

	loaded, err := GetCanvasConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, DecisionModelGemini, loaded.Decision.DefaultModel, "default_model is rewritten to gemini-decision-2")
	_, hasLegacy := loaded.Decision.Models[DecisionModelGeminiLegacy]
	assert.False(t, hasLegacy, "legacy map key must be removed")
	gm, ok := loaded.Decision.Models[DecisionModelGemini]
	require.True(t, ok)
	assert.Equal(t, "gemini-decision-2", gm.ModelID, "old default model_id is upgraded")
	assert.Equal(t, "legacy-secret", gm.APIKey, "stored API key is preserved")
	assert.False(t, gm.Enabled, "enabled flag is preserved")
	assert.Equal(t, 12345, gm.TimeoutMS, "timeout is preserved")
	assert.Equal(t, "https://example.test/decisions", gm.Endpoint)

	saved, err := SaveCanvasConfig(ctx, SaveCanvasConfigInput{Config: loaded})
	require.NoError(t, err)
	assert.Equal(t, "legacy-secret", saved.Decision.Models[DecisionModelGemini].APIKey)

	reloaded, err := GetCanvasConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, "legacy-secret", reloaded.Decision.Models[DecisionModelGemini].APIKey)
	_, hasLegacy = reloaded.Decision.Models[DecisionModelGeminiLegacy]
	assert.False(t, hasLegacy, "migrated legacy key must not reappear")
}

func TestGeminiDecisionLegacyMigrationPreservesCustomModelID(t *testing.T) {
	def := DefaultCanvasConfig().Decision
	d := DecisionConfig{
		DefaultModel: "gemini-decision-1",
		Models: map[string]DecisionModelConfig{
			DecisionModelGeminiLegacy: {
				ModelID: "gemini-custom", APIKey: "custom-key", Enabled: true, TimeoutMS: 9000,
			},
		},
	}
	normalizeDecisionConfig(&d, def)
	assert.Equal(t, DecisionModelGemini, d.DefaultModel)
	assert.NotContains(t, d.Models, DecisionModelGeminiLegacy)
	gm := d.Models[DecisionModelGemini]
	assert.Equal(t, "gemini-custom", gm.ModelID)
	assert.Equal(t, "custom-key", gm.APIKey)
	assert.Equal(t, 9000, gm.TimeoutMS)
}

func TestGeminiDecisionBothKeysPreserveLegacyAPIKey(t *testing.T) {
	def := DefaultCanvasConfig().Decision
	d := DecisionConfig{
		DefaultModel: "gemini-decision-2",
		Models: map[string]DecisionModelConfig{
			DecisionModelGeminiLegacy: {APIKey: "legacy-key", ModelID: "gemini-decision-2"},
			DecisionModelGemini:       {ModelID: "gemini-decision-1"},
		},
	}
	normalizeDecisionConfig(&d, def)
	assert.NotContains(t, d.Models, DecisionModelGeminiLegacy)
	gm := d.Models[DecisionModelGemini]
	assert.Equal(t, "gemini-decision-2", gm.ModelID, "legacy default model_id is upgraded")
	assert.Equal(t, "legacy-key", gm.APIKey, "legacy API key is carried over when the new key is empty")
}

func TestSaveCanvasConfigLegacyKeyAPIKeyUpdateAndClear(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	cfg := DefaultCanvasConfig()

	updates := map[string]string{"gemini-decision-1": "new-key"}
	saved, err := SaveCanvasConfig(ctx, SaveCanvasConfigInput{
		Config:        cfg,
		APIKeyUpdates: updates,
	})
	require.NoError(t, err)
	assert.Equal(t, "new-key", saved.Decision.Models[DecisionModelGemini].APIKey)
	assert.Equal(t, map[string]string{"gemini-decision-1": "new-key"}, updates, "caller map is not mutated")

	clears := map[string]bool{"gemini-decision-1": true}
	saved, err = SaveCanvasConfig(ctx, SaveCanvasConfigInput{
		Config:      DefaultCanvasConfig(),
		ClearAPIKey: clears,
	})
	require.NoError(t, err)
	assert.Equal(t, "", saved.Decision.Models[DecisionModelGemini].APIKey)
	assert.Equal(t, map[string]bool{"gemini-decision-1": true}, clears, "caller map is not mutated")
}

func TestCanvasConfigRoundtripAndMasking(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	req := SaveCanvasConfigInput{
		Config: DefaultCanvasConfig(),
		APIKeyUpdates: map[string]string{
			DecisionModelJev: "test-secret-key-abcdefghij",
		},
	}
	saved, err := SaveCanvasConfig(ctx, req)
	require.NoError(t, err)
	pub := saved.ToPublic()
	jev, ok := pub.Decision.Models[DecisionModelJev]
	require.True(t, ok)
	assert.True(t, jev.APIKeySet)
	assert.NotContains(t, jev.APIKeyPreview, "test-secret")
	loaded, err := GetCanvasConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, "test-secret-key-abcdefghij", loaded.Decision.Models[DecisionModelJev].APIKey)
}

func TestResetCanvasConfig(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, err := SaveCanvasConfig(ctx, SaveCanvasConfigInput{
		Config:        DefaultCanvasConfig(),
		APIKeyUpdates: map[string]string{DecisionModelJev: "k"},
	})
	require.NoError(t, err)
	reset, err := ResetCanvasConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, "", reset.Decision.Models[DecisionModelJev].APIKey)
}

func TestAutoFailoverDefaultTrueWhenMissing(t *testing.T) {
	assert.True(t, DefaultCanvasConfig().ACP.AutoFailover, "factory default keeps failover on")

	useTempCanvas(t)
	ctx := context.Background()
	writeRaw := func(raw string) CanvasConfig {
		t.Helper()
		db, err := ensureDB(ctx)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, upsertConfigSQL, configKeyDefault, raw, "2026-01-01T00:00:00Z")
		releaseDB(db)
		require.NoError(t, err)
		loaded, err := GetCanvasConfig(ctx)
		require.NoError(t, err)
		return loaded
	}
	missing := `{"acp":{"default_provider":"opencode","timeout_seconds":120,"providers":{}}` +
		`,"decision":{"default_model":"local","auto_fallback_to_local":true,"models":{}}` + legacyClassifierJSON
	assert.True(t, writeRaw(missing).ACP.AutoFailover, "stored configs without the key load as true")

	explicitOff := `{"acp":{"default_provider":"opencode","timeout_seconds":120,"auto_failover":false,` +
		`"providers":{}},"decision":{"default_model":"local","auto_fallback_to_local":true,"models":{}}` + legacyClassifierJSON
	assert.False(t, writeRaw(explicitOff).ACP.AutoFailover, "explicit false is honored")

	// A saved chain round-trips through load + normalize.
	cfg := DefaultCanvasConfig()
	cfg.ACP.FailoverChain = []string{" claude ", "", "claude", "cursor:x"}
	saved, err := SaveCanvasConfig(ctx, SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
	assert.Equal(t, []string{"claude", "cursor:x"}, saved.ACP.FailoverChain)
	loaded, err := GetCanvasConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"claude", "cursor:x"}, loaded.ACP.FailoverChain)
	assert.True(t, loaded.ACP.AutoFailover)
}

func TestPreferCrossProviderDefaultTrueWhenMissing(t *testing.T) {
	assert.True(t, DefaultCanvasConfig().Build.PreferCrossProvider, "factory default prefers other providers")

	useTempCanvas(t)
	ctx := context.Background()
	writeRaw := func(raw string) CanvasConfig {
		t.Helper()
		db, err := ensureDB(ctx)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, upsertConfigSQL, configKeyDefault, raw, "2026-01-01T00:00:00Z")
		releaseDB(db)
		require.NoError(t, err)
		loaded, err := GetCanvasConfig(ctx)
		require.NoError(t, err)
		return loaded
	}
	withBuild := func(build string) string {
		return `{"acp":{"default_provider":"opencode","timeout_seconds":120,"providers":{}},"build":{` +
			build + `},"decision":{"default_model":"local","auto_fallback_to_local":true,"models":{}}` + legacyClassifierJSON
	}
	assert.True(t, writeRaw(withBuild(`"max_retries":2`)).Build.PreferCrossProvider,
		"stored configs without the key load as true")
	assert.False(t, writeRaw(withBuild(`"max_retries":2,"prefer_cross_provider":false`)).Build.PreferCrossProvider,
		"explicit false is honored")

	// A saved pool round-trips through load + normalize.
	cfg := DefaultCanvasConfig()
	cfg.Build.SubagentPool = []string{" claude:sonnet ", "", "opencode:x", "CLAUDE:sonnet"}
	cfg.Build.PreferCrossProvider = false
	saved, err := SaveCanvasConfig(ctx, SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
	assert.Equal(t, []string{"claude:sonnet", "opencode:x"}, saved.Build.SubagentPool)
	assert.False(t, saved.Build.PreferCrossProvider)
	loaded, err := GetCanvasConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"claude:sonnet", "opencode:x"}, loaded.Build.SubagentPool)
	assert.False(t, loaded.Build.PreferCrossProvider)
}

func TestDefaultCanvasConfigThinkingDefaults(t *testing.T) {
	cfg := DefaultCanvasConfig()
	for _, k := range []string{ACPProviderOpenCode, ACPProviderCursor, ACPProviderAntigravity, ACPProviderClaude} {
		pc := cfg.ACP.Providers[k]
		assert.True(t, pc.ThinkingEnabled)
		assert.Equal(t, "auto", pc.ThinkingLevel)
		assert.Equal(t, "all", pc.ModelAccess)
		assert.NotNil(t, pc.DisabledModels)
		assert.NotNil(t, pc.EnabledModels)
		assert.Empty(t, pc.DisabledModels)
		assert.Empty(t, pc.EnabledModels)
	}
	assert.Equal(t, "agy", cfg.ACP.Providers[ACPProviderAntigravity].BinaryPath)
	assert.Equal(t, "claude", cfg.ACP.Providers[ACPProviderClaude].BinaryPath)
}

func TestACPProviderConfigRoundtrip(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	cfg := DefaultCanvasConfig()
	op := cfg.ACP.Providers[ACPProviderOpenCode]
	op.ThinkingEnabled = false
	op.ThinkingLevel = "high"
	op.ModelAccess = "allowlist"
	op.EnabledModels = []string{"a/1", "b/2"}
	op.DisabledModels = []string{"c/3"}
	op.DefaultModel = "a/1"
	op.BinaryPath = "opencode-test"
	cfg.ACP.Providers[ACPProviderOpenCode] = op
	saved, err := SaveCanvasConfig(ctx, SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
	pc := saved.ACP.Providers[ACPProviderOpenCode]
	assert.False(t, pc.ThinkingEnabled)
	assert.Equal(t, "high", pc.ThinkingLevel)
	assert.Equal(t, "allowlist", pc.ModelAccess)
	assert.Equal(t, []string{"a/1", "b/2"}, pc.EnabledModels)
	loaded, err := GetCanvasConfig(ctx)
	require.NoError(t, err)
	pc2 := loaded.ACP.Providers[ACPProviderOpenCode]
	assert.False(t, pc2.ThinkingEnabled, "explicit false must be honored")
	assert.Equal(t, "high", pc2.ThinkingLevel)
	assert.Equal(t, "allowlist", pc2.ModelAccess)
}

func TestIsModelEnabledAllVsAllowlist(t *testing.T) {
	all := ACPProviderConfig{ModelAccess: "all", DisabledModels: []string{"X/Y "}}
	assert.True(t, all.IsModelEnabled("a/b"))
	assert.False(t, all.IsModelEnabled("x/y"))
	assert.False(t, all.IsModelEnabled("X/Y"))
	assert.False(t, all.IsModelEnabled("  "))
	assert.False(t, all.IsModelEnabled(""))

	allow := ACPProviderConfig{ModelAccess: "allowlist", EnabledModels: []string{"A/1", " b/2 "}}
	assert.True(t, allow.IsModelEnabled("a/1"))
	assert.True(t, allow.IsModelEnabled("B/2"))
	assert.False(t, allow.IsModelEnabled("c/3"))

	emptyAllow := ACPProviderConfig{ModelAccess: "allowlist", EnabledModels: []string{}}
	assert.False(t, emptyAllow.IsModelEnabled("anything"))
	assert.False(t, emptyAllow.IsModelEnabled("fake-default"))

	// Case-insensitive allowlist key variant.
	upper := ACPProviderConfig{ModelAccess: "ALLOWLIST", EnabledModels: []string{"m"}}
	assert.True(t, upper.IsModelEnabled("M"))
	assert.False(t, upper.IsModelEnabled("other"))
}

func TestNormalizeThinkingLevel(t *testing.T) {
	for in, want := range map[string]string{
		"": "auto", "auto": "auto", "default": "auto", "DEFAULT": "auto",
		"off": "off", "none": "off", "disabled": "off", "OFF": "off",
		"minimal": "minimal", "low": "low", "medium": "medium",
		"high": "high", "xhigh": "xhigh", "extra-high": "xhigh",
		"extra_high": "xhigh", "max": "max",
	} {
		got, err := NormalizeThinkingLevel(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}
	_, err := NormalizeThinkingLevel("bogus")
	require.Error(t, err)
	_, err = NormalizeThinkingLevel("ultra")
	require.Error(t, err)

	// Optional variant preserves "" for inherit.
	got, err := NormalizeOptionalThinkingLevel("")
	require.NoError(t, err)
	assert.Equal(t, "", got)
	got, err = NormalizeOptionalThinkingLevel("high")
	require.NoError(t, err)
	assert.Equal(t, "high", got)
	_, err = NormalizeOptionalThinkingLevel("bogus")
	require.Error(t, err)
}

func TestNormalizeCanvasConfigThinkingAndModels(t *testing.T) {
	cfg := DefaultCanvasConfig()
	op := cfg.ACP.Providers[ACPProviderOpenCode]
	op.ThinkingLevel = "EXTRA-HIGH"
	op.ModelAccess = "allowlist"
	op.DisabledModels = []string{" a ", "A", "", "b"}
	op.EnabledModels = nil
	cfg.ACP.Providers[ACPProviderOpenCode] = op
	normalizeCanvasConfig(&cfg)
	pc := cfg.ACP.Providers[ACPProviderOpenCode]
	assert.Equal(t, "xhigh", pc.ThinkingLevel)
	assert.Equal(t, "allowlist", pc.ModelAccess)
	assert.Equal(t, []string{"a", "b"}, pc.DisabledModels)
	assert.NotNil(t, pc.EnabledModels)
	// Invalid level falls back to auto; unknown access falls back to all.
	op2 := cfg.ACP.Providers[ACPProviderCursor]
	op2.ThinkingLevel = "bogus"
	op2.ModelAccess = "weird"
	cfg.ACP.Providers[ACPProviderCursor] = op2
	normalizeCanvasConfig(&cfg)
	assert.Equal(t, "auto", cfg.ACP.Providers[ACPProviderCursor].ThinkingLevel)
	assert.Equal(t, "all", cfg.ACP.Providers[ACPProviderCursor].ModelAccess)
}

func TestGetCanvasConfigLegacyThinkingEnabled(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	// Stored JSON without "thinking_enabled" must load as true (legacy default).
	raw := `{"acp":{"default_provider":"opencode","timeout_seconds":120,"providers":{` +
		`"opencode":{"enabled":true,"binary_path":"opencode","default_model":"",` +
		`"extra_args":[],"env":{}},"cursor":{"enabled":true,` +
		`"binary_path":"cursor-agent","thinking_enabled":false,"extra_args":[],"env":{}}}},` +
		`"decision":{"default_model":"local","auto_fallback_to_local":true,"models":{}}` +
		legacyClassifierJSON
	db, err := ensureDB(ctx)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, upsertConfigSQL, configKeyDefault, raw, "2026-01-01T00:00:00Z")
	releaseDB(db)
	require.NoError(t, err)
	loaded, err := GetCanvasConfig(ctx)
	require.NoError(t, err)
	assert.True(t, loaded.ACP.Providers[ACPProviderOpenCode].ThinkingEnabled, "legacy missing key preserves true")
	assert.False(t, loaded.ACP.Providers[ACPProviderCursor].ThinkingEnabled, "explicit false honored")
	assert.Equal(t, DefaultCanvasAgent, loaded.ACP.DefaultAgent)
	assert.Equal(t, AccessModeFull, loaded.ACP.DefaultAccessMode)
}

func TestNormalizeCanvasAgentAndAccessMode(t *testing.T) {
	cfg := DefaultCanvasConfig()
	assert.Equal(t, DefaultCanvasAgent, cfg.ACP.DefaultAgent)
	assert.Equal(t, AccessModeFull, cfg.ACP.DefaultAccessMode)

	for in, want := range map[string]string{
		"": "general", "  ": "general", "GENERAL": "general", "agent": "general", "AGENT": "general",
		"canvas": "canvas", "CANVAS": "canvas",
		"discuss": "discuss", "architect": "architect", "dispatch": "dispatch",
		"plan": "architect", "build": "build", "queue": "dispatch",
		"explore": "discuss", "reviewer": "discuss", "researcher": "discuss",
	} {
		got, err := NormalizeCanvasAgent(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}
	_, err := NormalizeCanvasAgent("bogus")
	require.Error(t, err)

	for in, want := range map[string]string{
		"": "full", "default": "full", "FULL": "full",
		"ask": "ask", "read-only": "read-only", "readonly": "read-only",
		"auto": "auto", " AUTO ": "auto",
	} {
		got, aerr := NormalizeAccessMode(in)
		require.NoError(t, aerr, in)
		assert.Equal(t, want, got, in)
	}
	_, err = NormalizeAccessMode("bogus")
	require.Error(t, err)

	opt, err := NormalizeOptionalAccessMode("")
	require.NoError(t, err)
	assert.Equal(t, "", opt)
	opt, err = NormalizeOptionalAccessMode("readonly")
	require.NoError(t, err)
	assert.Equal(t, AccessModeReadOnly, opt)
}

func TestNormalizeSubagentModelValueKeepsProviderPrefixCasing(t *testing.T) {
	got, err := NormalizeSubagentModels(map[string]string{
		"builder":  "OpenCode:opencode/Some-Model",
		"tester":   "CURSOR:Composer-High",
		"explore":  "anthropic/Claude-Sonnet",
		"reviewer": "FAST",
		"security": "Cursor:",
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		"builder":  "opencode:opencode/Some-Model",
		"tester":   "cursor:Composer-High",
		"explore":  "anthropic/Claude-Sonnet",
		"reviewer": "fast",
		"security": "Cursor:",
	}, got)
}

func TestBuildOrchestrationConfigDefaultsAndExplicitZero(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	def := DefaultCanvasConfig()
	assert.Equal(t, BuildAgentOrchestrator, def.Build.DefaultOrchestrator)
	assert.Equal(t, []string{"explore", "builder", "tester", "reviewer"}, def.Build.DefaultSubagents)
	assert.Equal(t, 2, def.Build.MaxRetries)

	// Legacy JSON without "build" gets Standard Wave defaults.
	raw := legacyNoProvidersJSON
	db, err := ensureDB(ctx)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, upsertConfigSQL, configKeyDefault, raw, "2026-01-01T00:00:00Z")
	releaseDB(db)
	require.NoError(t, err)

	loaded, err := GetCanvasConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, BuildAgentOrchestrator, loaded.Build.DefaultOrchestrator)
	assert.Equal(t, []string{"explore", "builder", "tester", "reviewer"}, loaded.Build.DefaultSubagents)
	assert.Equal(t, 2, loaded.Build.MaxRetries)

	// Explicit empty subagents and max_retries=0 must be preserved.
	custom := DefaultCanvasConfig()
	custom.Build.DefaultOrchestrator = BuildAgentBuild
	custom.Build.DefaultSubagents = []string{}
	custom.Build.FastSubagentModel = "fast-m"
	custom.Build.SubagentModels = map[string]string{
		"Explore":  "inherit",
		"builder":  "claude-sonnet-4-5",
		"bogus":    "ignored",
		"reviewer": "  ",
	}
	custom.Build.MaxRetries = 0
	saved, err := SaveCanvasConfig(ctx, SaveCanvasConfigInput{Config: custom})
	require.NoError(t, err)
	assert.Equal(t, BuildAgentBuild, saved.Build.DefaultOrchestrator)
	assert.Empty(t, saved.Build.DefaultSubagents)
	assert.Equal(t, map[string]string{"explore": "inherit", "builder": "claude-sonnet-4-5"}, saved.Build.SubagentModels)
	assert.Equal(t, 0, saved.Build.MaxRetries)

	reloaded, err := GetCanvasConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, BuildAgentBuild, reloaded.Build.DefaultOrchestrator)
	assert.NotNil(t, reloaded.Build.DefaultSubagents)
	assert.Empty(t, reloaded.Build.DefaultSubagents)
	assert.Equal(t, "fast-m", reloaded.Build.FastSubagentModel)
	assert.Equal(t, map[string]string{"explore": "inherit", "builder": "claude-sonnet-4-5"}, reloaded.Build.SubagentModels)
	assert.Equal(t, 0, reloaded.Build.MaxRetries)
}

func TestIdleCompactionConfigDefaultsAndNormalize(t *testing.T) {
	def := DefaultCanvasConfig()
	assert.Equal(t, IdleCompactionOnReturn, def.ACP.IdleCompaction)
	assert.True(t, def.ACP.BackgroundCompaction)

	for in, want := range map[string]string{
		"":                     IdleCompactionOnReturn,
		"default":              IdleCompactionOnReturn,
		"DEFAULT":              IdleCompactionOnReturn,
		"off":                  IdleCompactionOff,
		" ON_RETURN ":          IdleCompactionOnReturn,
		"before_cache_expires": IdleCompactionBeforeCacheExpires,
	} {
		got, err := NormalizeIdleCompaction(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}
	_, err := NormalizeIdleCompaction("bogus")
	require.Error(t, err)

	opt, err := NormalizeOptionalIdleCompaction("")
	require.NoError(t, err)
	assert.Equal(t, "", opt)
	opt, err = NormalizeOptionalIdleCompaction("default")
	require.NoError(t, err)
	assert.Equal(t, "", opt)
	opt, err = NormalizeOptionalIdleCompaction("off")
	require.NoError(t, err)
	assert.Equal(t, IdleCompactionOff, opt)
	opt, err = NormalizeOptionalIdleCompaction("before_cache_expires")
	require.NoError(t, err)
	assert.Equal(t, IdleCompactionBeforeCacheExpires, opt)
	_, err = NormalizeOptionalIdleCompaction("bogus")
	require.Error(t, err)

	cfg := DefaultCanvasConfig()
	cfg.ACP.IdleCompaction = IdleCompactionBeforeCacheExpires
	assert.Equal(t, IdleCompactionBeforeCacheExpires, ResolveIdleCompaction(cfg.ACP, ACPProviderOpenCode))
	op := cfg.ACP.Providers[ACPProviderOpenCode]
	op.IdleCompaction = IdleCompactionOff
	cfg.ACP.Providers[ACPProviderOpenCode] = op
	assert.Equal(t, IdleCompactionOff, ResolveIdleCompaction(cfg.ACP, ACPProviderOpenCode))
	assert.Equal(t, IdleCompactionBeforeCacheExpires, ResolveIdleCompaction(cfg.ACP, ACPProviderCursor))
}

func TestResolveIdleCompactionNamedProviderInstance(t *testing.T) {
	cfg := DefaultCanvasConfig()
	cfg.ACP.IdleCompaction = IdleCompactionBeforeCacheExpires
	claude := cfg.ACP.Providers[ACPProviderClaude]
	claude.IdleCompaction = IdleCompactionOff
	cfg.ACP.Providers[ACPProviderClaude] = claude

	// A named instance without its own override inherits its base provider.
	assert.Equal(t, IdleCompactionOff, ResolveIdleCompaction(cfg.ACP, "claude:work"))
	assert.Equal(t, IdleCompactionOff, ResolveIdleCompaction(cfg.ACP, " Claude:Work "))

	// An exact named instance override wins over the base provider.
	work := claude
	work.IdleCompaction = IdleCompactionOnReturn
	cfg.ACP.Providers["claude:work"] = work
	assert.Equal(t, IdleCompactionOnReturn, ResolveIdleCompaction(cfg.ACP, "claude:work"))

	// Unknown named instance still resolves the base provider override.
	assert.Equal(t, IdleCompactionOff, ResolveIdleCompaction(cfg.ACP, "claude:other"))
	// An explicit "default" override on the exact key inherits base too.
	defaulted := claude
	defaulted.IdleCompaction = "default"
	cfg.ACP.Providers["claude:default"] = defaulted
	assert.Equal(t, IdleCompactionOff, ResolveIdleCompaction(cfg.ACP, "claude:default"))

	// No base provider override falls back to the global policy.
	noBase := DefaultCanvasConfig()
	noBase.ACP.IdleCompaction = IdleCompactionBeforeCacheExpires
	assert.Equal(t, IdleCompactionBeforeCacheExpires, ResolveIdleCompaction(noBase.ACP, "claude:work"))
}

func TestBackgroundCompactionLegacyDefaultTrueWhenMissing(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	writeRaw := func(raw string) CanvasConfig {
		t.Helper()
		db, err := ensureDB(ctx)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, upsertConfigSQL, configKeyDefault, raw, "2026-01-01T00:00:00Z")
		releaseDB(db)
		require.NoError(t, err)
		loaded, err := GetCanvasConfig(ctx)
		require.NoError(t, err)
		return loaded
	}
	missing := `{"acp":{"default_provider":"opencode","timeout_seconds":120,"providers":{}}` +
		`,"decision":{"default_model":"local","auto_fallback_to_local":true,"models":{}}` + legacyClassifierJSON
	assert.True(t, writeRaw(missing).ACP.BackgroundCompaction, "stored configs without the key load as true")

	explicitOff := `{"acp":{"default_provider":"opencode","timeout_seconds":120,"background_compaction":false,` +
		`"providers":{}},"decision":{"default_model":"local","auto_fallback_to_local":true,"models":{}}` + legacyClassifierJSON
	assert.False(t, writeRaw(explicitOff).ACP.BackgroundCompaction, "explicit false is honored")

	cfg := DefaultCanvasConfig()
	cfg.ACP.BackgroundCompaction = false
	cfg.ACP.IdleCompaction = IdleCompactionOff
	op := cfg.ACP.Providers[ACPProviderOpenCode]
	op.IdleCompaction = IdleCompactionBeforeCacheExpires
	op.AutoCompactWindow = 90000
	cfg.ACP.Providers[ACPProviderOpenCode] = op
	saved, err := SaveCanvasConfig(ctx, SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
	assert.False(t, saved.ACP.BackgroundCompaction)
	assert.Equal(t, IdleCompactionOff, saved.ACP.IdleCompaction)
	loaded, err := GetCanvasConfig(ctx)
	require.NoError(t, err)
	assert.False(t, loaded.ACP.BackgroundCompaction)
	assert.Equal(t, IdleCompactionOff, loaded.ACP.IdleCompaction)
	pc := loaded.ACP.Providers[ACPProviderOpenCode]
	assert.Equal(t, IdleCompactionBeforeCacheExpires, pc.IdleCompaction)
	assert.Equal(t, 90000, pc.AutoCompactWindow)
}

func TestNormalizeCanvasConfigCompactionFields(t *testing.T) {
	cfg := DefaultCanvasConfig()
	cfg.ACP.IdleCompaction = "bogus"
	op := cfg.ACP.Providers[ACPProviderOpenCode]
	op.IdleCompaction = "bogus"
	op.AutoCompactWindow = -50
	cfg.ACP.Providers[ACPProviderOpenCode] = op
	normalizeCanvasConfig(&cfg)
	assert.Equal(t, IdleCompactionOnReturn, cfg.ACP.IdleCompaction)
	pc := cfg.ACP.Providers[ACPProviderOpenCode]
	assert.Equal(t, "", pc.IdleCompaction)
	assert.Equal(t, 0, pc.AutoCompactWindow)

	cfg.ACP.IdleCompaction = IdleCompactionBeforeCacheExpires
	op = cfg.ACP.Providers[ACPProviderOpenCode]
	op.IdleCompaction = "default"
	op.AutoCompactWindow = 12000
	cfg.ACP.Providers[ACPProviderOpenCode] = op
	normalizeCanvasConfig(&cfg)
	assert.Equal(t, IdleCompactionBeforeCacheExpires, cfg.ACP.IdleCompaction)
	assert.Equal(t, "", cfg.ACP.Providers[ACPProviderOpenCode].IdleCompaction)
	assert.Equal(t, 12000, cfg.ACP.Providers[ACPProviderOpenCode].AutoCompactWindow)
}

func writeRawCanvasConfig(t *testing.T, ctx context.Context, raw string) CanvasConfig {
	t.Helper()
	db, err := ensureDB(ctx)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, upsertConfigSQL, configKeyDefault, raw, "2026-01-01T00:00:00Z")
	releaseDB(db)
	require.NoError(t, err)
	loaded, err := GetCanvasConfig(ctx)
	require.NoError(t, err)
	return loaded
}

func TestRTKConfigLegacyDefaultsAndExplicitFalse(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	// Legacy JSON without "rtk" gets enabled + auto_rewrite_workflows defaults.
	raw := legacyNoProvidersJSON
	db, err := ensureDB(ctx)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, upsertConfigSQL, configKeyDefault, raw, "2026-01-01T00:00:00Z")
	releaseDB(db)
	require.NoError(t, err)

	loaded, err := GetCanvasConfig(ctx)
	require.NoError(t, err)
	assert.True(t, loaded.RTK.Enabled)
	assert.True(t, loaded.RTK.AutoRewriteWorkflows)
	assert.False(t, loaded.RTK.UltraCompact)

	// Explicit false must be preserved.
	loaded.RTK.Enabled = false
	loaded.RTK.AutoRewriteWorkflows = false
	loaded.RTK.UltraCompact = true
	loaded.RTK.BinaryPath = " /custom/rtk "
	saved, err := SaveCanvasConfig(ctx, SaveCanvasConfigInput{Config: loaded})
	require.NoError(t, err)
	assert.False(t, saved.RTK.Enabled)
	assert.False(t, saved.RTK.AutoRewriteWorkflows)
	assert.True(t, saved.RTK.UltraCompact)
	assert.Equal(t, "/custom/rtk", saved.RTK.BinaryPath)

	reloaded, err := GetCanvasConfig(ctx)
	require.NoError(t, err)
	assert.False(t, reloaded.RTK.Enabled)
	assert.False(t, reloaded.RTK.AutoRewriteWorkflows)
	assert.True(t, reloaded.RTK.UltraCompact)
	assert.Equal(t, "/custom/rtk", reloaded.RTK.BinaryPath)
}
