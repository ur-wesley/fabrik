package canvasstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

func normalizeModelList(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, m := range in {
		t := strings.TrimSpace(m)
		if t == "" {
			continue
		}
		lower := strings.ToLower(t)
		if seen[lower] {
			continue
		}
		seen[lower] = true
		out = append(out, t)
	}
	return out
}

// normalizeFailoverChain trims chain targets, drops empties and deduplicates
// case-insensitively, keeping the first spelling.
func normalizeFailoverChain(in []string) []string {
	return normalizeModelList(in)
}

func normalizeCanvasConfig(cfg *CanvasConfig) {
	def := DefaultCanvasConfig()
	if strings.TrimSpace(cfg.ACP.DefaultProvider) == "" {
		cfg.ACP.DefaultProvider = def.ACP.DefaultProvider
	}
	if ag, err := NormalizeCanvasAgent(cfg.ACP.DefaultAgent); err == nil {
		cfg.ACP.DefaultAgent = ag
	} else {
		cfg.ACP.DefaultAgent = def.ACP.DefaultAgent
	}
	if am, err := NormalizeAccessMode(cfg.ACP.DefaultAccessMode); err == nil {
		cfg.ACP.DefaultAccessMode = am
	} else {
		cfg.ACP.DefaultAccessMode = def.ACP.DefaultAccessMode
	}
	// TimeoutSeconds <= 0 means "use per-agent defaults" (sendTimeoutFor);
	// never force it back to a fixed value.
	if cfg.ACP.MaxAutoContinue < 0 {
		cfg.ACP.MaxAutoContinue = DefaultMaxAutoContinue
	}
	if ic, err := NormalizeIdleCompaction(cfg.ACP.IdleCompaction); err == nil {
		cfg.ACP.IdleCompaction = ic
	} else {
		cfg.ACP.IdleCompaction = IdleCompactionOnReturn
	}
	cfg.ACP.FailoverChain = normalizeFailoverChain(cfg.ACP.FailoverChain)
	if cfg.ACP.Providers == nil {
		cfg.ACP.Providers = map[string]ACPProviderConfig{}
	}
	for _, k := range []string{ACPProviderOpenCode, ACPProviderCursor, ACPProviderAntigravity,
		ACPProviderClaude, ACPProviderACP} {
		cur, ok := cfg.ACP.Providers[k]
		if !ok {
			if k == ACPProviderACP {
				cur = ACPProviderConfig{
					Enabled:         false,
					DefaultModel:    "default",
					ThinkingEnabled: true,
					ThinkingLevel:   ThinkingAuto,
					TitleEnabled:    true,
					ModelAccess:     "all",
					DisabledModels:  []string{},
					EnabledModels:   []string{},
					Env:             map[string]string{},
					ExtraArgs:       []string{},
				}
			} else {
				cur = def.ACP.Providers[k]
			}
		}
		if strings.TrimSpace(cur.BinaryPath) == "" {
			cur.BinaryPath = def.ACP.Providers[k].BinaryPath
		}
		if cur.Env == nil {
			cur.Env = map[string]string{}
		}
		if cur.ExtraArgs == nil {
			cur.ExtraArgs = []string{}
		}
		if lvl, err := NormalizeThinkingLevel(cur.ThinkingLevel); err == nil {
			cur.ThinkingLevel = lvl
		} else {
			cur.ThinkingLevel = ThinkingAuto
		}
		cur.TitleModel = strings.TrimSpace(cur.TitleModel)
		cur.QuotaGuardMinPercent = clampQuotaGuardMin(cur.QuotaGuardMinPercent)
		if strings.EqualFold(strings.TrimSpace(cur.ModelAccess), "allowlist") {
			cur.ModelAccess = "allowlist"
		} else {
			cur.ModelAccess = "all"
		}
		cur.DisabledModels = normalizeModelList(cur.DisabledModels)
		cur.EnabledModels = normalizeModelList(cur.EnabledModels)
		if ic, err := NormalizeOptionalIdleCompaction(cur.IdleCompaction); err == nil {
			cur.IdleCompaction = ic
		} else {
			cur.IdleCompaction = ""
		}
		if cur.AutoCompactWindow < 0 {
			cur.AutoCompactWindow = 0
		}
		cfg.ACP.Providers[k] = cur
	}
	normalizeBuildConfig(&cfg.Build, def.Build)
	normalizeDecisionConfig(&cfg.Decision, def.Decision)
	normalizeClassifierAndRubric(&cfg.Classifier, &cfg.Rubric, def)
	cfg.RTK.BinaryPath = strings.TrimSpace(cfg.RTK.BinaryPath)
}

func normalizeBuildConfig(b *BuildOrchestrationConfig, def BuildOrchestrationConfig) {
	if orch, err := NormalizeDefaultBuildOrchestrator(b.DefaultOrchestrator); err == nil {
		b.DefaultOrchestrator = orch
	} else {
		b.DefaultOrchestrator = def.DefaultOrchestrator
	}
	if b.DefaultSubagents == nil {
		b.DefaultSubagents = append([]string(nil), def.DefaultSubagents...)
	} else {
		valid := make([]string, 0, len(b.DefaultSubagents))
		seen := map[string]bool{}
		for _, raw := range b.DefaultSubagents {
			s := strings.ToLower(strings.TrimSpace(raw))
			if s == "" || seen[s] {
				continue
			}
			if norm, err := NormalizeAllowedSubagents([]string{s}); err == nil && len(norm) == 1 {
				seen[s] = true
				valid = append(valid, s)
			}
		}
		b.DefaultSubagents = valid
	}
	b.FastSubagentModel = strings.TrimSpace(b.FastSubagentModel)
	b.SubagentModels = SanitizeSubagentModels(b.SubagentModels)
	// normalizeModelList keeps pool entries trimmed, non-empty and unique
	// (case-insensitive), like the failover chain.
	b.SubagentPool = normalizeModelList(b.SubagentPool)
	if b.MaxRetries < 0 {
		b.MaxRetries = 0
	} else if b.MaxRetries > 5 {
		b.MaxRetries = 5
	}
}

func normalizeDecisionConfig(d *DecisionConfig, def DecisionConfig) {
	d.DefaultModel = NormalizeDecisionModelKey(d.DefaultModel)
	if d.DefaultModel == "" {
		d.DefaultModel = def.DefaultModel
	}
	if d.Models == nil {
		d.Models = map[string]DecisionModelConfig{}
	}
	migrateLegacyGeminiDecisionModel(d, def)
	for _, k := range []string{DecisionModelLocal, DecisionModelJev, DecisionModelGemini} {
		cur, ok := d.Models[k]
		if !ok {
			cur = def.Models[k]
		}
		if k == DecisionModelLocal {
			d.Models[k] = cur
			continue
		}
		normalizeHostedDecisionModel(&cur, def.Models[k])
		if k == DecisionModelGemini &&
			strings.EqualFold(strings.TrimSpace(cur.ModelID), DecisionModelGeminiLegacy) {
			cur.ModelID = def.Models[DecisionModelGemini].ModelID
		}
		d.Models[k] = cur
	}
}

// migrateLegacyGeminiDecisionModel moves a persisted "gemini-decision-1" map
// entry onto DecisionModelGemini, upgrading the old default ModelID while
// preserving custom ModelIDs, API keys and other settings.
func migrateLegacyGeminiDecisionModel(d *DecisionConfig, def DecisionConfig) {
	legacy, hasLegacy := d.Models[DecisionModelGeminiLegacy]
	if !hasLegacy {
		return
	}
	if cur, hasCur := d.Models[DecisionModelGemini]; !hasCur {
		if strings.TrimSpace(legacy.ModelID) == "" ||
			strings.EqualFold(strings.TrimSpace(legacy.ModelID), DecisionModelGeminiLegacy) {
			legacy.ModelID = def.Models[DecisionModelGemini].ModelID
		}
		d.Models[DecisionModelGemini] = legacy
	} else {
		if strings.TrimSpace(cur.APIKey) == "" && strings.TrimSpace(legacy.APIKey) != "" {
			cur.APIKey = legacy.APIKey
		}
		if strings.EqualFold(strings.TrimSpace(cur.ModelID), DecisionModelGeminiLegacy) {
			cur.ModelID = def.Models[DecisionModelGemini].ModelID
		}
		d.Models[DecisionModelGemini] = cur
	}
	delete(d.Models, DecisionModelGeminiLegacy)
}

func normalizeHostedDecisionModel(cur *DecisionModelConfig, def DecisionModelConfig) {
	if strings.TrimSpace(cur.ModelID) == "" {
		cur.ModelID = def.ModelID
	}
	if strings.TrimSpace(cur.Endpoint) == "" {
		cur.Endpoint = def.Endpoint
	}
	if strings.TrimSpace(cur.APIKeyEnv) == "" {
		cur.APIKeyEnv = def.APIKeyEnv
	}
	if cur.NoulType1Threshold <= 0 {
		cur.NoulType1Threshold = def.NoulType1Threshold
	}
	if cur.ConfidenceFloor <= 0 {
		cur.ConfidenceFloor = def.ConfidenceFloor
	}
	if cur.TimeoutMS <= 0 {
		cur.TimeoutMS = def.TimeoutMS
	}
}

func normalizeClassifierAndRubric(c *LocalClassifierConfig, r *RubricConfig, def CanvasConfig) {
	if c.FastPathConfidenceThreshold <= 0 {
		c.FastPathConfidenceThreshold = def.Classifier.FastPathConfidenceThreshold
	}
	if c.GraphCommunitiesThreshold <= 0 {
		c.GraphCommunitiesThreshold = def.Classifier.GraphCommunitiesThreshold
	}
	if c.GraphImpactedThreshold <= 0 {
		c.GraphImpactedThreshold = def.Classifier.GraphImpactedThreshold
	}
	if len(c.Type1Keywords) == 0 {
		c.Type1Keywords = def.Classifier.Type1Keywords
	}
	if len(c.Type2Keywords) == 0 {
		c.Type2Keywords = def.Classifier.Type2Keywords
	}
	if len(c.MigrationPathPatterns) == 0 {
		c.MigrationPathPatterns = def.Classifier.MigrationPathPatterns
	}
	if len(r.DefaultCriteria) == 0 {
		r.DefaultCriteria = def.Rubric.DefaultCriteria
	}
	if r.ScoreScaleMin <= 0 {
		r.ScoreScaleMin = def.Rubric.ScoreScaleMin
	}
	if r.ScoreScaleMax <= 0 {
		r.ScoreScaleMax = def.Rubric.ScoreScaleMax
	}
}

// ResolveDecisionAPIKey returns stored key or env var for a hosted decision model.
func ResolveDecisionAPIKey(cfg DecisionModelConfig) string {
	if s := strings.TrimSpace(cfg.APIKey); s != "" {
		return s
	}
	if env := strings.TrimSpace(cfg.APIKeyEnv); env != "" {
		return strings.TrimSpace(os.Getenv(env))
	}
	return ""
}

func apiKeyPreview(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	if len(key) <= 8 {
		return "••••"
	}
	return key[:4] + "••••" + key[len(key)-2:]
}

// ToPublic masks API keys for UI/export.
func (c CanvasConfig) ToPublic() CanvasConfigPublic {
	pub := CanvasConfigPublic{
		ACP:         c.ACP,
		Build:       c.Build,
		Classifier:  c.Classifier,
		Rubric:      c.Rubric,
		Compression: c.Compression,
		RTK:         c.RTK,
		Decision: DecisionConfigPublic{
			DefaultModel:        c.Decision.DefaultModel,
			AutoFallbackToLocal: c.Decision.AutoFallbackToLocal,
			Models:              map[string]DecisionModelConfigPublic{},
		},
	}
	for k, m := range c.Decision.Models {
		resolved := ResolveDecisionAPIKey(m)
		pub.Decision.Models[k] = DecisionModelConfigPublic{
			Enabled:            m.Enabled,
			ModelID:            m.ModelID,
			Endpoint:           m.Endpoint,
			APIKeyEnv:          m.APIKeyEnv,
			APIKeySet:          resolved != "",
			APIKeyPreview:      apiKeyPreview(resolved),
			NoulType1Threshold: m.NoulType1Threshold,
			ConfidenceFloor:    m.ConfidenceFloor,
			TimeoutMS:          m.TimeoutMS,
		}
	}
	return pub
}

// GetCanvasConfig loads config from canvas.db (defaults when missing).
func GetCanvasConfig(ctx context.Context) (CanvasConfig, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return CanvasConfig{}, err
	}
	defer releaseDB(db)
	row := db.QueryRowContext(ctx, `SELECT value_json FROM canvas_config WHERE key = ?`, configKeyDefault)
	var raw string
	err = row.Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return DefaultCanvasConfig(), nil
	}
	if err != nil {
		return CanvasConfig{}, err
	}
	var cfg CanvasConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return CanvasConfig{}, fmt.Errorf("fabrik: canvas config corrupt: %w", err)
	}
	preserveLegacyThinkingEnabled(raw, &cfg)
	preserveLegacyMaxAutoContinue(raw, &cfg)
	preserveLegacyAutoFailover(raw, &cfg)
	preserveLegacyBackgroundCompaction(raw, &cfg)
	normalizeCanvasConfig(&cfg)
	return cfg, nil
}

func preserveLegacyThinkingEnabled(raw string, cfg *CanvasConfig) {
	var envelope struct {
		ACP struct {
			Providers map[string]json.RawMessage `json:"providers"`
		} `json:"acp"`
		Build json.RawMessage `json:"build"`
		RTK   json.RawMessage `json:"rtk"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		return
	}
	preserveLegacyRTK(envelope.RTK, cfg)
	preserveLegacyBuild(envelope.Build, cfg)
	preserveLegacyProviders(envelope.ACP.Providers, cfg)
}

func preserveLegacyRTK(raw json.RawMessage, cfg *CanvasConfig) {
	if len(bytesTrimSpace(raw)) == 0 {
		cfg.RTK = DefaultCanvasConfig().RTK
		return
	}
	var rtkFields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rtkFields); err != nil {
		return
	}
	if _, has := rtkFields["enabled"]; !has {
		cfg.RTK.Enabled = DefaultCanvasConfig().RTK.Enabled
	}
	if _, has := rtkFields["auto_rewrite_workflows"]; !has {
		cfg.RTK.AutoRewriteWorkflows = DefaultCanvasConfig().RTK.AutoRewriteWorkflows
	}
}

func preserveLegacyBuild(raw json.RawMessage, cfg *CanvasConfig) {
	if len(bytesTrimSpace(raw)) == 0 {
		cfg.Build = DefaultCanvasConfig().Build
		return
	}
	var buildFields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &buildFields); err != nil {
		return
	}
	if _, has := buildFields["max_retries"]; !has {
		cfg.Build.MaxRetries = DefaultCanvasConfig().Build.MaxRetries
	}
	// Stored configs that predate the pool setting (no prefer_cross_provider
	// key) default to cross-provider routing. An explicit false stays off.
	if _, has := buildFields["prefer_cross_provider"]; !has {
		cfg.Build.PreferCrossProvider = true
	}
}

// preserveLegacyAutoFailover defaults stored configs that predate the
// failover-chain setting (no auto_failover key) to true. An explicit false
// stays untouched; only a missing key flips on.
func preserveLegacyAutoFailover(raw string, cfg *CanvasConfig) {
	var envelope struct {
		ACP struct {
			AutoFailover *bool `json:"auto_failover"`
		} `json:"acp"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		return
	}
	if envelope.ACP.AutoFailover == nil {
		cfg.ACP.AutoFailover = true
	}
}

// preserveLegacyBackgroundCompaction defaults stored configs that predate the
// background-compaction setting (no background_compaction key) to true. An
// explicit false stays untouched; only a missing key flips on.
func preserveLegacyBackgroundCompaction(raw string, cfg *CanvasConfig) {
	var envelope struct {
		ACP struct {
			BackgroundCompaction *bool `json:"background_compaction"`
		} `json:"acp"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		return
	}
	if envelope.ACP.BackgroundCompaction == nil {
		cfg.ACP.BackgroundCompaction = true
	}
}

// preserveLegacyMaxAutoContinue defaults stored configs that predate the
// circuit-breaker setting (no max_auto_continue key) to DefaultMaxAutoContinue.
// An explicit 0 (unlimited) stays untouched; negatives are normalized later.
func preserveLegacyMaxAutoContinue(raw string, cfg *CanvasConfig) {
	var envelope struct {
		ACP struct {
			MaxAutoContinue *int `json:"max_auto_continue"`
		} `json:"acp"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		return
	}
	if envelope.ACP.MaxAutoContinue == nil {
		cfg.ACP.MaxAutoContinue = DefaultMaxAutoContinue
	}
}

func preserveLegacyProviders(providers map[string]json.RawMessage, cfg *CanvasConfig) {
	if providers == nil {
		return
	}
	for _, k := range []string{ACPProviderOpenCode, ACPProviderCursor, ACPProviderAntigravity,
		ACPProviderClaude, ACPProviderACP} {
		provRaw, ok := providers[k]
		if !ok || len(provRaw) == 0 {
			continue
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(provRaw, &fields); err != nil {
			continue
		}
		if _, has := fields["thinking_enabled"]; !has {
			if pc, ok := cfg.ACP.Providers[k]; ok {
				pc.ThinkingEnabled = true
				cfg.ACP.Providers[k] = pc
			}
		}
		if _, has := fields["title_enabled"]; !has {
			if pc, ok := cfg.ACP.Providers[k]; ok {
				pc.TitleEnabled = true
				cfg.ACP.Providers[k] = pc
			}
		}
	}
}

// SaveCanvasConfig persists the full config document, merging API keys when omitted.
func SaveCanvasConfig(ctx context.Context, in SaveCanvasConfigInput) (CanvasConfig, error) {
	normalizeCanvasConfig(&in.Config)
	existing, cerr := GetCanvasConfig(ctx)
	if cerr != nil {
		return CanvasConfig{}, cerr
	}
	clearKeys := normalizeDecisionBoolMap(in.ClearAPIKey)
	updateKeys := normalizeDecisionStringMap(in.APIKeyUpdates)
	for modelKey, m := range in.Config.Decision.Models {
		if clearKeys[modelKey] {
			m.APIKey = ""
			in.Config.Decision.Models[modelKey] = m
			continue
		}
		if upd, ok := updateKeys[modelKey]; ok && strings.TrimSpace(upd) != "" {
			m.APIKey = strings.TrimSpace(upd)
			in.Config.Decision.Models[modelKey] = m
			continue
		}
		if strings.TrimSpace(m.APIKey) == "" {
			if prev, ok := existing.Decision.Models[modelKey]; ok {
				m.APIKey = prev.APIKey
				in.Config.Decision.Models[modelKey] = m
			}
		}
	}
	raw, err := json.Marshal(in.Config)
	if err != nil {
		return CanvasConfig{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return CanvasConfig{}, err
	}
	defer releaseDB(db)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := execWrite(ctx, db, `
INSERT INTO canvas_config (key, value_json, updated_at) VALUES (?, ?, ?)
ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`,
		configKeyDefault, string(raw), now); err != nil {
		return CanvasConfig{}, err
	}
	return in.Config, nil
}

func normalizeDecisionBoolMap(in map[string]bool) map[string]bool {
	if in == nil {
		return nil
	}
	out := make(map[string]bool, len(in))
	for k, v := range in {
		nk := NormalizeDecisionModelKey(k)
		if nk == k {
			out[nk] = v
		} else if _, exists := out[nk]; !exists {
			out[nk] = v
		}
	}
	return out
}

func normalizeDecisionStringMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		nk := NormalizeDecisionModelKey(k)
		if nk == k {
			out[nk] = v
		} else if _, exists := out[nk]; !exists {
			out[nk] = v
		}
	}
	return out
}

// ResetCanvasConfig deletes stored config and returns defaults.
func ResetCanvasConfig(ctx context.Context) (CanvasConfig, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return CanvasConfig{}, err
	}
	defer releaseDB(db)
	if _, err := execWrite(ctx, db, `DELETE FROM canvas_config WHERE key = ?`, configKeyDefault); err != nil {
		return CanvasConfig{}, err
	}
	// A reset is a fresh setup, so model allowlist seeding runs again.
	if _, err := execWrite(ctx, db, `DELETE FROM canvas_config WHERE key = ?`, modelAccessSeededKey); err != nil {
		return CanvasConfig{}, err
	}
	return DefaultCanvasConfig(), nil
}

// ACPProviderSettings resolves one provider from global config.
func ACPProviderSettings(cfg CanvasConfig, provider string) (ACPProviderConfig, string, error) {
	p := strings.ToLower(strings.TrimSpace(provider))
	pc, ok := cfg.ACP.Providers[p]
	if !ok {
		return ACPProviderConfig{}, "", fmt.Errorf("fabrik: unknown ACP provider %q", provider)
	}
	bin := strings.TrimSpace(pc.BinaryPath)
	if bin == "" {
		switch p {
		case ACPProviderCursor:
			bin = "cursor-agent"
		case ACPProviderAntigravity:
			bin = "agy"
		case ACPProviderClaude:
			bin = "claude"
		case ACPProviderACP:
			bin = ""
		default:
			bin = "opencode"
		}
	}
	return pc, bin, nil
}

func bytesTrimSpace(b []byte) []byte {
	return []byte(strings.TrimSpace(string(b)))
}
