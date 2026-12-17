package canvasstore

import (
	"fmt"
	"strings"
)

const configKeyDefault = "default"

const (
	DecisionModelLocal        = "local"
	DecisionModelJev          = "jev"
	DecisionModelGemini       = "gemini-decision-2"
	DecisionModelGeminiLegacy = "gemini-decision-1"
)

// NormalizeDecisionModelKey trims whitespace and migrates the legacy
// gemini-decision-1 key (case-insensitive) to DecisionModelGemini.
func NormalizeDecisionModelKey(key string) string {
	k := strings.TrimSpace(key)
	if strings.EqualFold(k, DecisionModelGeminiLegacy) {
		return DecisionModelGemini
	}
	return k
}

const (
	defaultJevEndpoint    = "https://api.typesafe.ai/v1/systemone"
	defaultGeminiEndpoint = "https://generativelanguage.googleapis.com/v1beta/decisions"
)

// CanvasConfig is the full persisted Canvas sidecar configuration.
type CanvasConfig struct {
	Decision    DecisionConfig           `json:"decision"`
	RTK         RTKConfig                `json:"rtk"`
	ACP         ACPConfig                `json:"acp"`
	Compression CompressionConfig        `json:"compression"`
	Build       BuildOrchestrationConfig `json:"build"`
	Rubric      RubricConfig             `json:"rubric"`
	Classifier  LocalClassifierConfig    `json:"classifier"`
}

// RTKConfig controls bundled/managed rtk (Rust Token Killer) PATH injection and rewriting.
type RTKConfig struct {
	BinaryPath           string `json:"binary_path"`
	Enabled              bool   `json:"enabled"`
	AutoRewriteWorkflows bool   `json:"auto_rewrite_workflows"`
	UltraCompact         bool   `json:"ultra_compact"`
}

// CompressionConfig controls opt-in input (trim2) and output (Caveman) compression.
type CompressionConfig struct {
	InMode     string `json:"in_mode"`
	OutMode    string `json:"out_mode"`
	InEnabled  bool   `json:"in_enabled"`
	OutEnabled bool   `json:"out_enabled"`
}

// BuildOrchestrationConfig holds default build orchestrator and subagent settings.
type BuildOrchestrationConfig struct {
	SubagentModels map[string]string `json:"subagent_models,omitempty"`
	// SubagentPool lists ordered `"<id>[:<model>]"` targets a `subagent_run`
	// without an explicit target rotates over before falling back to the
	// parent provider.
	SubagentPool []string `json:"subagent_pool,omitempty"`
	// PreferCrossProvider skips pool entries whose driver equals the parent
	// provider, so delegated work lands on another provider. On by default.
	PreferCrossProvider bool     `json:"prefer_cross_provider"`
	DefaultOrchestrator string   `json:"default_orchestrator"`
	FastSubagentModel   string   `json:"fast_subagent_model,omitempty"`
	DefaultSubagents    []string `json:"default_subagents"`
	MaxRetries          int      `json:"max_retries"`
}

// ACPConfig holds agent provider defaults and per-provider overrides.
type ACPConfig struct {
	Providers         map[string]ACPProviderConfig      `json:"providers"`
	Instances         map[string]ProviderInstanceConfig `json:"instances,omitempty"`
	DefaultProvider   string                            `json:"default_provider"`
	DefaultAgent      string                            `json:"default_agent,omitempty"`
	DefaultAccessMode string                            `json:"default_access_mode,omitempty"`
	TimeoutSeconds    int                               `json:"timeout_seconds"`
	// FailoverChain lists provider targets ("<provider-or-instance>[:<model>]")
	// a failed chat turn retries on, in order, before the turn fails.
	FailoverChain []string `json:"failover_chain,omitempty"`
	// AutoFailover continues a failed turn on the next FailoverChain target
	// instead of pausing the queue. On by default.
	AutoFailover bool `json:"auto_failover"`
	// MaxAutoContinue caps consecutive automatic continuation turns without a
	// human message (circuit breaker). 0 means unlimited, so the key is
	// always persisted: omitempty would drop an explicit 0 and the legacy
	// preserve would rewrite it to the default on load.
	MaxAutoContinue int `json:"max_auto_continue"`
	// QuotaAlertsDisabled turns off quota warning/critical/auth notifications. Alerts are on by default.
	QuotaAlertsDisabled bool `json:"quota_alerts_disabled,omitempty"`
	// IdleCompaction controls when a long-lived chat session compacts its
	// context: off, on_return, or before_cache_expires. Defaults to on_return.
	IdleCompaction string `json:"idle_compaction,omitempty"`
	// BackgroundCompaction runs compaction without blocking the turn. On by default.
	BackgroundCompaction bool `json:"background_compaction"`
}

// ProviderInstanceConfig is one named provider instance (e.g. "claude:work").
// It mirrors canvasacp.ProviderInstanceConfig so the store stays free of a
// provider import; Instances is optional and Providers keeps working alone.
// Command, Output, PromptMode, Models and TimeoutSec configure the generic
// "exec" driver and, for Command, an explicit launch argv for "acp".
type ProviderInstanceConfig struct { //nolint:govet // fieldalignment: persisted row shape; order is documented.
	Env       map[string]string `json:"env,omitempty"`
	ExtraArgs []string          `json:"extra_args,omitempty"`
	Command   []string          `json:"command,omitempty"`
	Models    []string          `json:"models,omitempty"`
	// AccessArgs maps a session access mode to argv the exec driver appends
	// (see canvasacp.ProviderInstanceConfig.AccessArgs).
	AccessArgs   map[string][]string `json:"access_args,omitempty"`
	ID           string              `json:"id"`
	Driver       string              `json:"driver"`
	DisplayName  string              `json:"display_name,omitempty"`
	AccentColor  string              `json:"accent_color,omitempty"`
	BinaryPath   string              `json:"binary_path,omitempty"`
	DefaultModel string              `json:"default_model,omitempty"`
	Output       string              `json:"output,omitempty"`
	PromptMode   string              `json:"prompt_mode,omitempty"`
	TimeoutSec   int                 `json:"timeout_sec,omitempty"`
	Enabled      bool                `json:"enabled"`
}

// ACPProviderConfig is one ACP backend (opencode | cursor | antigravity | claude | acp).
type ACPProviderConfig struct {
	Env             map[string]string `json:"env"`
	BinaryPath      string            `json:"binary_path"`
	DefaultModel    string            `json:"default_model"`
	ThinkingLevel   string            `json:"thinking_level"`
	TitleModel      string            `json:"title_model"`
	ModelAccess     string            `json:"model_access,omitempty"`
	DisabledModels  []string          `json:"disabled_models,omitempty"`
	EnabledModels   []string          `json:"enabled_models,omitempty"`
	ExtraArgs       []string          `json:"extra_args"`
	Enabled         bool              `json:"enabled"`
	ThinkingEnabled bool              `json:"thinking_enabled"`
	TitleEnabled    bool              `json:"title_enabled"`
	// QuotaGuardMinPercent pauses queued jobs for this provider while a quota window
	// is below this percent left. 0 disables the guard; valid values are 1..50.
	QuotaGuardMinPercent int `json:"quota_guard_min_percent,omitempty"`
	// IdleCompaction overrides the global idle compaction policy. "" or
	// "default" inherits the global setting.
	IdleCompaction string `json:"idle_compaction,omitempty"`
	// AutoCompactWindow is the provider context-window budget (tokens) for auto
	// compaction. 0 uses the provider/model default.
	AutoCompactWindow int `json:"auto_compact_window,omitempty"`
}

// Quota guard bounds for ACPProviderConfig.QuotaGuardMinPercent.
const (
	QuotaGuardMinPercentMax = 50
)

// DefaultMaxAutoContinue caps consecutive automatic continuation turns without
// a human message (circuit breaker). 0 means unlimited.
const DefaultMaxAutoContinue = 3

// Idle compaction policies.
const (
	IdleCompactionOff                = "off"
	IdleCompactionOnReturn           = "on_return"
	IdleCompactionBeforeCacheExpires = "before_cache_expires"
	IdleCompactionDefault            = "default"
)

// NormalizeIdleCompaction canonicalizes an idle compaction policy. "" and
// "default" resolve to IdleCompactionOnReturn.
func NormalizeIdleCompaction(s string) (string, error) {
	k := strings.ToLower(strings.TrimSpace(s))
	switch k {
	case "", IdleCompactionDefault, IdleCompactionOnReturn:
		return IdleCompactionOnReturn, nil
	case IdleCompactionOff:
		return IdleCompactionOff, nil
	case IdleCompactionBeforeCacheExpires:
		return IdleCompactionBeforeCacheExpires, nil
	default:
		return "", fmt.Errorf(
			"fabrik: invalid idle compaction %q (want off|on_return|before_cache_expires)", s)
	}
}

// NormalizeOptionalIdleCompaction canonicalizes a provider idle compaction
// override. "" and "default" mean inherit the global setting and are preserved
// as "".
func NormalizeOptionalIdleCompaction(s string) (string, error) {
	k := strings.ToLower(strings.TrimSpace(s))
	if k == "" || k == IdleCompactionDefault {
		return "", nil
	}
	return NormalizeIdleCompaction(k)
}

// ResolveIdleCompaction returns the effective idle compaction policy for a
// provider: its explicit override, else the global policy, else on_return.
func ResolveIdleCompaction(cfg ACPConfig, provider string) string {
	p := strings.ToLower(strings.TrimSpace(provider))
	if v, ok := providerIdleCompactionOverride(cfg, p); ok {
		return v
	}
	if base, _, found := strings.Cut(p, ":"); found {
		if v, ok := providerIdleCompactionOverride(cfg, strings.TrimSpace(base)); ok {
			return v
		}
	}
	if v, err := NormalizeIdleCompaction(cfg.IdleCompaction); err == nil {
		return v
	}
	return IdleCompactionOnReturn
}

func providerIdleCompactionOverride(cfg ACPConfig, key string) (string, bool) {
	if key == "" {
		return "", false
	}
	pc, ok := cfg.Providers[key]
	if !ok {
		return "", false
	}
	v, err := NormalizeOptionalIdleCompaction(pc.IdleCompaction)
	if err != nil || v == "" {
		return "", false
	}
	return v, true
}

// QuotaGuardMin returns the effective guard threshold: 0 (off) for unset or
// non-positive values, clamped to QuotaGuardMinPercentMax otherwise.
func (p ACPProviderConfig) QuotaGuardMin() int {
	return clampQuotaGuardMin(p.QuotaGuardMinPercent)
}

func clampQuotaGuardMin(v int) int {
	switch {
	case v <= 0:
		return 0
	case v > QuotaGuardMinPercentMax:
		return QuotaGuardMinPercentMax
	default:
		return v
	}
}

// Thinking level canonical values.
const (
	ThinkingAuto    = "auto"
	ThinkingOff     = "off"
	ThinkingMinimal = "minimal"
	ThinkingLow     = "low"
	ThinkingMedium  = "medium"
	ThinkingHigh    = "high"
	ThinkingXHigh   = "xhigh"
	ThinkingMax     = "max"
)

// NormalizeThinkingLevel canonicalizes a provider thinking level.
// Accepts ""/"auto"/"default" -> "auto"; "off"/"none"/"disabled" -> "off";
// "minimal", "low", "medium", "high", "xhigh"/"extra-high"/"extra_high",
// "max" -> canonical value. Rejects anything else.
func NormalizeThinkingLevel(s string) (string, error) {
	k := strings.ToLower(strings.TrimSpace(s))
	switch k {
	case "", "auto", "default":
		return ThinkingAuto, nil
	case "off", "none", "disabled":
		return ThinkingOff, nil
	case ThinkingMinimal, ThinkingLow, ThinkingMedium, ThinkingHigh, ThinkingMax:
		return k, nil
	case "xhigh", "extra-high", "extra_high", "extra high":
		return ThinkingXHigh, nil
	default:
		return "", fmt.Errorf("fabrik: invalid thinking level %q (want auto|off|minimal|low|medium|high|xhigh|max)", s)
	}
}

// NormalizeOptionalThinkingLevel canonicalizes a session thinking override.
// "" means inherit the provider default and is preserved as "".
func NormalizeOptionalThinkingLevel(s string) (string, error) {
	if strings.TrimSpace(s) == "" {
		return "", nil
	}
	return NormalizeThinkingLevel(s)
}

// IsModelEnabled reports whether modelID may be used under this provider's
// allowlist/blocklist. Empty modelID is never enabled. Under
// ModelAccess=="allowlist" only EnabledModels pass (empty allowlist disables
// every model); otherwise everything passes except DisabledModels.
func (p ACPProviderConfig) IsModelEnabled(modelID string) bool {
	id := strings.ToLower(strings.TrimSpace(modelID))
	if id == "" {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(p.ModelAccess), "allowlist") {
		for _, m := range p.EnabledModels {
			if strings.ToLower(strings.TrimSpace(m)) == id {
				return true
			}
		}
		return false
	}
	for _, m := range p.DisabledModels {
		if strings.ToLower(strings.TrimSpace(m)) == id {
			return false
		}
	}
	return true
}

// DecisionConfig selects decision models and their API settings.
type DecisionConfig struct {
	Models              map[string]DecisionModelConfig `json:"models"`
	DefaultModel        string                         `json:"default_model"`
	AutoFallbackToLocal bool                           `json:"auto_fallback_to_local"`
}

// DecisionModelConfig is one decision evaluator (local, jev, gemini-decision-2).
type DecisionModelConfig struct {
	ModelID            string  `json:"model_id"`
	Endpoint           string  `json:"endpoint"`
	APIKeyEnv          string  `json:"api_key_env"`
	APIKey             string  `json:"api_key,omitempty"`
	NoulType1Threshold float64 `json:"noul_type1_threshold"`
	ConfidenceFloor    float64 `json:"confidence_floor"`
	TimeoutMS          int     `json:"timeout_ms"`
	Enabled            bool    `json:"enabled"`
}

// DecisionModelConfigPublic is returned to clients with secrets masked.
type DecisionModelConfigPublic struct {
	ModelID            string  `json:"model_id"`
	Endpoint           string  `json:"endpoint"`
	APIKeyEnv          string  `json:"api_key_env"`
	APIKeyPreview      string  `json:"api_key_preview,omitempty"`
	NoulType1Threshold float64 `json:"noul_type1_threshold"`
	ConfidenceFloor    float64 `json:"confidence_floor"`
	TimeoutMS          int     `json:"timeout_ms"`
	Enabled            bool    `json:"enabled"`
	APIKeySet          bool    `json:"api_key_set"`
}

// CanvasConfigPublic is CanvasConfig with API keys stripped for UI reads.
type CanvasConfigPublic struct {
	Decision    DecisionConfigPublic     `json:"decision"`
	RTK         RTKConfig                `json:"rtk"`
	ACP         ACPConfig                `json:"acp"`
	Compression CompressionConfig        `json:"compression"`
	Build       BuildOrchestrationConfig `json:"build"`
	Rubric      RubricConfig             `json:"rubric"`
	Classifier  LocalClassifierConfig    `json:"classifier"`
}

// DecisionConfigPublic masks stored API keys.
type DecisionConfigPublic struct {
	Models              map[string]DecisionModelConfigPublic `json:"models"`
	DefaultModel        string                               `json:"default_model"`
	AutoFallbackToLocal bool                                 `json:"auto_fallback_to_local"`
}

// LocalClassifierConfig tunes graph + heuristic D01 classification.
type LocalClassifierConfig struct {
	Type1Keywords                []string `json:"type1_keywords"`
	Type2Keywords                []string `json:"type2_keywords"`
	MigrationPathPatterns        []string `json:"migration_path_patterns"`
	FastPathConfidenceThreshold  int      `json:"fast_path_confidence_threshold"`
	GraphCommunitiesThreshold    int      `json:"graph_communities_threshold"`
	GraphImpactedThreshold       int      `json:"graph_impacted_threshold"`
	RequireWorkingBackwardsType1 bool     `json:"require_working_backwards_for_type1"`
}

// RubricCriterion is one weighted trade-off dimension.
type RubricCriterion struct {
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
}

// RubricConfig holds default matrix settings.
type RubricConfig struct {
	DefaultCriteria           []RubricCriterion `json:"default_criteria"`
	ScoreScaleMin             int               `json:"score_scale_min"`
	ScoreScaleMax             int               `json:"score_scale_max"`
	AutoScoreOptionsWithModel bool              `json:"auto_score_options_with_model"`
}

// SaveCanvasConfigInput carries optional secret merge flags from API callers.
type SaveCanvasConfigInput struct {
	ClearAPIKey   map[string]bool   `json:"-"`
	APIKeyUpdates map[string]string `json:"-"`
	Config        CanvasConfig
}

func defaultType1Keywords() []string {
	return []string{
		"schema", "migrat", "auth", "public api", "api-break", "api break",
		"breaking change", "breaking", "security", ".sql",
	}
}

func defaultType2Keywords() []string {
	return []string{
		"layout", "refactor", "css", "button", "color", "colour", "copy",
		"typo", "frontend", "style", "theme", "ui",
	}
}

func defaultMigrationPatterns() []string {
	return []string{"migrat", ".sql", "schema", "sqlmigrate", "store.go"}
}

func defaultRubricCriteria() []RubricCriterion {
	return []RubricCriterion{
		{Name: "Simplicity / KISS", Weight: 1},
		{Name: "Blast Radius & Coupling", Weight: 1},
		{Name: "Performance & Latency", Weight: 1},
		{Name: "Reversibility & Migration Cost", Weight: 1},
		{Name: "Testability & Verification", Weight: 1},
	}
}

func defaultProviderConfig(binaryPath string) ACPProviderConfig {
	return ACPProviderConfig{
		Enabled:         true,
		BinaryPath:      binaryPath,
		ThinkingEnabled: true,
		ThinkingLevel:   "auto",
		TitleEnabled:    true,
		ModelAccess:     "all",
		DisabledModels:  []string{},
		EnabledModels:   []string{},
		Env:             map[string]string{},
	}
}

// DefaultCanvasConfig returns factory defaults (not persisted).
func DefaultCanvasConfig() CanvasConfig {
	return CanvasConfig{
		ACP: ACPConfig{
			DefaultProvider:      ACPProviderOpenCode,
			DefaultAgent:         DefaultCanvasAgent,
			DefaultAccessMode:    AccessModeFull,
			TimeoutSeconds:       600,
			MaxAutoContinue:      DefaultMaxAutoContinue,
			AutoFailover:         true,
			IdleCompaction:       IdleCompactionOnReturn,
			BackgroundCompaction: true,
			Providers: map[string]ACPProviderConfig{
				ACPProviderOpenCode:    defaultProviderConfig("opencode"),
				ACPProviderCursor:      defaultProviderConfig("cursor-agent"),
				ACPProviderAntigravity: defaultProviderConfig("agy"),
				ACPProviderClaude:      defaultProviderConfig("claude"),
				ACPProviderACP: {
					Enabled:         false,
					BinaryPath:      "",
					DefaultModel:    "default",
					ThinkingEnabled: true,
					ThinkingLevel:   "auto",
					TitleEnabled:    true,
					ModelAccess:     "all",
					DisabledModels:  []string{},
					EnabledModels:   []string{},
					Env:             map[string]string{},
					ExtraArgs:       []string{},
				},
			},
		},
		Build: BuildOrchestrationConfig{
			DefaultOrchestrator: BuildAgentOrchestrator,
			DefaultSubagents:    []string{"explore", "builder", "tester", "reviewer"},
			FastSubagentModel:   "",
			SubagentModels:      map[string]string{},
			SubagentPool:        []string{},
			PreferCrossProvider: true,
			MaxRetries:          2,
		},
		Decision: DecisionConfig{
			DefaultModel:        DecisionModelLocal,
			AutoFallbackToLocal: true,
			Models: map[string]DecisionModelConfig{
				DecisionModelLocal: {Enabled: true},
				DecisionModelJev: { //nolint:gosec // G101: env var names for hosted decision API keys, not credentials.
					Enabled: true, ModelID: "jev-latest", Endpoint: defaultJevEndpoint,
					//nolint:gosec // G101: env var name for the hosted decision API key, not a credential.
					APIKeyEnv: "TYPESAFE_API_KEY", NoulType1Threshold: 0.65,
					ConfidenceFloor: 0.70, TimeoutMS: 15000,
				},
				DecisionModelGemini: { //nolint:gosec // G101: env var names for hosted decision API keys, not credentials.
					Enabled: true, ModelID: "gemini-decision-2", Endpoint: defaultGeminiEndpoint,
					//nolint:gosec // G101: env var name for the hosted decision API key, not a credential.
					APIKeyEnv: "GEMINI_API_KEY", NoulType1Threshold: 0.65,
					ConfidenceFloor: 0.70, TimeoutMS: 20000,
				},
			},
		},
		Classifier: LocalClassifierConfig{
			FastPathConfidenceThreshold:  70,
			RequireWorkingBackwardsType1: true,
			GraphCommunitiesThreshold:    3,
			GraphImpactedThreshold:       25,
			Type1Keywords:                defaultType1Keywords(),
			Type2Keywords:                defaultType2Keywords(),
			MigrationPathPatterns:        defaultMigrationPatterns(),
		},
		Rubric: RubricConfig{
			DefaultCriteria:           defaultRubricCriteria(),
			ScoreScaleMin:             1,
			ScoreScaleMax:             5,
			AutoScoreOptionsWithModel: true,
		},
		Compression: CompressionConfig{
			InEnabled:  false,
			InMode:     "smart_max",
			OutEnabled: false,
			OutMode:    "full",
		},
		RTK: RTKConfig{
			Enabled:              true,
			AutoRewriteWorkflows: true,
			UltraCompact:         false,
			BinaryPath:           "",
		},
	}
}
