package canvasstore

import (
	"fmt"
	"strings"
)

const configKeyDefault = "default"

const (
	DecisionModelLocal  = "local"
	DecisionModelJev    = "jev"
	DecisionModelGemini = "gemini-decision-1"
)

const (
	defaultJevEndpoint    = "https://api.typesafe.ai/v1/systemone"
	defaultGeminiEndpoint = "https://generativelanguage.googleapis.com/v1beta/decisions"
)

// CanvasConfig is the full persisted Canvas sidecar configuration.
type CanvasConfig struct {
	ACP        ACPConfig                `json:"acp"`
	Build      BuildOrchestrationConfig `json:"build"`
	Decision   DecisionConfig           `json:"decision"`
	Classifier LocalClassifierConfig    `json:"classifier"`
	Rubric     RubricConfig             `json:"rubric"`
}

// BuildOrchestrationConfig holds default build orchestrator and subagent settings.
type BuildOrchestrationConfig struct {
	DefaultOrchestrator string            `json:"default_orchestrator"`
	DefaultSubagents    []string          `json:"default_subagents"`
	FastSubagentModel   string            `json:"fast_subagent_model,omitempty"`
	SubagentModels      map[string]string `json:"subagent_models,omitempty"`
	MaxRetries          int               `json:"max_retries"`
}

// ACPConfig holds agent provider defaults and per-provider overrides.
type ACPConfig struct {
	DefaultProvider   string                       `json:"default_provider"`
	DefaultAgent      string                       `json:"default_agent,omitempty"`
	DefaultAccessMode string                       `json:"default_access_mode,omitempty"`
	TimeoutSeconds    int                          `json:"timeout_seconds"`
	Providers         map[string]ACPProviderConfig `json:"providers"`
}

// ACPProviderConfig is one ACP backend (opencode | cursor | antigravity | claude).
type ACPProviderConfig struct {
	Enabled         bool              `json:"enabled"`
	BinaryPath      string            `json:"binary_path"`
	DefaultModel    string            `json:"default_model"`
	ThinkingEnabled bool              `json:"thinking_enabled"`
	ThinkingLevel   string            `json:"thinking_level"`
	TitleEnabled    bool              `json:"title_enabled"`
	TitleModel      string            `json:"title_model"`
	ModelAccess     string            `json:"model_access,omitempty"`
	DisabledModels  []string          `json:"disabled_models,omitempty"`
	EnabledModels   []string          `json:"enabled_models,omitempty"`
	ExtraArgs       []string          `json:"extra_args"`
	Env             map[string]string `json:"env"`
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
	DefaultModel        string                        `json:"default_model"`
	AutoFallbackToLocal bool                          `json:"auto_fallback_to_local"`
	Models              map[string]DecisionModelConfig `json:"models"`
}

// DecisionModelConfig is one decision evaluator (local, jev, gemini-decision-1).
type DecisionModelConfig struct {
	Enabled           bool    `json:"enabled"`
	ModelID           string  `json:"model_id"`
	Endpoint          string  `json:"endpoint"`
	APIKeyEnv         string  `json:"api_key_env"`
	APIKey            string  `json:"api_key,omitempty"`
	NoulType1Threshold float64 `json:"noul_type1_threshold"`
	ConfidenceFloor   float64 `json:"confidence_floor"`
	TimeoutMS         int     `json:"timeout_ms"`
}

// DecisionModelConfigPublic is returned to clients with secrets masked.
type DecisionModelConfigPublic struct {
	Enabled            bool    `json:"enabled"`
	ModelID            string  `json:"model_id"`
	Endpoint           string  `json:"endpoint"`
	APIKeyEnv          string  `json:"api_key_env"`
	APIKeySet          bool    `json:"api_key_set"`
	APIKeyPreview      string  `json:"api_key_preview,omitempty"`
	NoulType1Threshold float64 `json:"noul_type1_threshold"`
	ConfidenceFloor    float64 `json:"confidence_floor"`
	TimeoutMS          int     `json:"timeout_ms"`
}

// CanvasConfigPublic is CanvasConfig with API keys stripped for UI reads.
type CanvasConfigPublic struct {
	ACP        ACPConfig                `json:"acp"`
	Build      BuildOrchestrationConfig `json:"build"`
	Decision   DecisionConfigPublic     `json:"decision"`
	Classifier LocalClassifierConfig    `json:"classifier"`
	Rubric     RubricConfig             `json:"rubric"`
}

// DecisionConfigPublic masks stored API keys.
type DecisionConfigPublic struct {
	DefaultModel        string                            `json:"default_model"`
	AutoFallbackToLocal bool                              `json:"auto_fallback_to_local"`
	Models              map[string]DecisionModelConfigPublic `json:"models"`
}

// LocalClassifierConfig tunes graph + heuristic D01 classification.
type LocalClassifierConfig struct {
	FastPathConfidenceThreshold int      `json:"fast_path_confidence_threshold"`
	RequireWorkingBackwardsType1 bool    `json:"require_working_backwards_for_type1"`
	GraphCommunitiesThreshold   int      `json:"graph_communities_threshold"`
	GraphImpactedThreshold      int      `json:"graph_impacted_threshold"`
	Type1Keywords               []string `json:"type1_keywords"`
	Type2Keywords               []string `json:"type2_keywords"`
	MigrationPathPatterns       []string `json:"migration_path_patterns"`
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
	Config           CanvasConfig
	ClearAPIKey      map[string]bool `json:"-"`
	APIKeyUpdates    map[string]string `json:"-"`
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

// DefaultCanvasConfig returns factory defaults (not persisted).
func DefaultCanvasConfig() CanvasConfig {
	return CanvasConfig{
		ACP: ACPConfig{
			DefaultProvider:   ACPProviderOpenCode,
			DefaultAgent:      DefaultCanvasAgent,
			DefaultAccessMode: AccessModeFull,
			TimeoutSeconds:    120,
			Providers: map[string]ACPProviderConfig{
				ACPProviderOpenCode:    {Enabled: true, BinaryPath: "opencode", ThinkingEnabled: true, ThinkingLevel: "auto", TitleEnabled: true, TitleModel: "", ModelAccess: "all", DisabledModels: []string{}, EnabledModels: []string{}, ExtraArgs: nil, Env: map[string]string{}},
				ACPProviderCursor:      {Enabled: true, BinaryPath: "cursor-agent", ThinkingEnabled: true, ThinkingLevel: "auto", TitleEnabled: true, TitleModel: "", ModelAccess: "all", DisabledModels: []string{}, EnabledModels: []string{}, ExtraArgs: nil, Env: map[string]string{}},
				ACPProviderAntigravity: {Enabled: true, BinaryPath: "agy", ThinkingEnabled: true, ThinkingLevel: "auto", TitleEnabled: true, TitleModel: "", ModelAccess: "all", DisabledModels: []string{}, EnabledModels: []string{}, ExtraArgs: nil, Env: map[string]string{}},
				ACPProviderClaude:      {Enabled: true, BinaryPath: "claude", ThinkingEnabled: true, ThinkingLevel: "auto", TitleEnabled: true, TitleModel: "", ModelAccess: "all", DisabledModels: []string{}, EnabledModels: []string{}, ExtraArgs: nil, Env: map[string]string{}},
			},
		},
		Build: BuildOrchestrationConfig{
			DefaultOrchestrator: BuildAgentOrchestrator,
			DefaultSubagents:    []string{"explore", "builder", "tester", "reviewer"},
			FastSubagentModel:   "",
			SubagentModels:      map[string]string{},
			MaxRetries:          2,
		},
		Decision: DecisionConfig{
			DefaultModel:        DecisionModelLocal,
			AutoFallbackToLocal: true,
			Models: map[string]DecisionModelConfig{
				DecisionModelLocal: {Enabled: true},
				DecisionModelJev: {
					Enabled: true, ModelID: "jev-latest", Endpoint: defaultJevEndpoint,
					APIKeyEnv: "TYPESAFE_API_KEY", NoulType1Threshold: 0.65,
					ConfidenceFloor: 0.70, TimeoutMS: 15000,
				},
				DecisionModelGemini: {
					Enabled: true, ModelID: "gemini-decision-1", Endpoint: defaultGeminiEndpoint,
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
	}
}