package canvasapi

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasdecide"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/trimproxy"
)

// CanvasConfigPublic re-exports the masked config document for Wails/CLI.
type CanvasConfigPublic = canvasstore.CanvasConfigPublic

// CompressionStatus re-exports live compression proxy status for Wails/CLI.
type CompressionStatus = trimproxy.Status

// DecisionModelTestResult is the connection test payload.
type DecisionModelTestResult = canvasdecide.ModelTestResult

// DecideScoreSuggestions is option scoring output from a hosted model.
type DecideScoreSuggestions struct {
	ModelKey string                               `json:"model_key"`
	Options  []canvasdecide.OptionScoreSuggestion `json:"options"`
}

// SaveCanvasConfigRequest is the write payload from the GUI (secrets optional).
type SaveCanvasConfigRequest struct {
	APIKeyUpdates map[string]string        `json:"api_key_updates,omitempty"`
	ClearAPIKeys  map[string]bool          `json:"clear_api_keys,omitempty"`
	Config        canvasstore.CanvasConfig `json:"config"`
}

// GetCanvasConfig returns the persisted config with API keys masked.
func GetCanvasConfig() (CanvasConfigPublic, error) {
	cfg, err := canvasstore.GetCanvasConfig(background())
	if err != nil {
		return CanvasConfigPublic{}, err
	}
	//nolint:errcheck,gosec // best-effort: config read succeeds regardless; proxy failure surfaces on use.
	trimproxy.DefaultManager.Apply(trimproxy.Config{
		InEnabled:  cfg.Compression.InEnabled,
		InMode:     cfg.Compression.InMode,
		OutEnabled: cfg.Compression.OutEnabled,
		OutMode:    cfg.Compression.OutMode,
	})
	return cfg.ToPublic(), nil
}

// GetCompressionStatus returns live compression proxy status and session savings.
func GetCompressionStatus() CompressionStatus {
	return trimproxy.DefaultManager.Status()
}

// GetCanvasConfigFull returns the full config including stored API keys (host only).
func GetCanvasConfigFull() (canvasstore.CanvasConfig, error) {
	return canvasstore.GetCanvasConfig(background())
}

// SaveCanvasConfig persists config and refreshes ACP adapter overrides.
func SaveCanvasConfig(req SaveCanvasConfigRequest) (CanvasConfigPublic, error) {
	saved, err := canvasstore.SaveCanvasConfig(background(), canvasstore.SaveCanvasConfigInput{
		Config:        req.Config,
		APIKeyUpdates: req.APIKeyUpdates,
		ClearAPIKey:   req.ClearAPIKeys,
	})
	if err != nil {
		return CanvasConfigPublic{}, err
	}
	markModelAccessSeededFor(saved.ACP.Providers)
	RefreshACPFromConfig(saved)
	return saved.ToPublic(), nil
}

// ResetCanvasConfig clears stored config and refreshes ACP adapters.
func ResetCanvasConfig() (CanvasConfigPublic, error) {
	cfg, err := canvasstore.ResetCanvasConfig(background())
	if err != nil {
		return CanvasConfigPublic{}, err
	}
	RefreshACPFromConfig(cfg)
	return cfg.ToPublic(), nil
}

// TestDecisionModel checks connectivity for jev or gemini-decision-2.
func TestDecisionModel(modelKey string) (DecisionModelTestResult, error) {
	cfg, err := canvasstore.GetCanvasConfig(background())
	if err != nil {
		return DecisionModelTestResult{}, err
	}
	return canvasdecide.TestDecisionModel(background(), cfg, strings.TrimSpace(modelKey))
}

// DecideScoreOptions suggests trade-off scores via a hosted decision model.
func DecideScoreOptions(thoughtID, modelKey, optionsJSON string) (DecideScoreSuggestions, error) {
	thoughtID = strings.TrimSpace(thoughtID)
	if thoughtID == "" {
		return DecideScoreSuggestions{}, fmt.Errorf("fabrik: thought id is required")
	}
	th, repo, err := repoPathForThought(thoughtID)
	if err != nil {
		return DecideScoreSuggestions{}, err
	}
	cfg, err := canvasstore.GetCanvasConfig(background())
	if err != nil {
		return DecideScoreSuggestions{}, err
	}
	var options []canvasdecide.OptionInput
	if strings.TrimSpace(optionsJSON) == "" {
		return DecideScoreSuggestions{}, fmt.Errorf("fabrik: options JSON is required")
	}
	if uerr := json.Unmarshal([]byte(optionsJSON), &options); uerr != nil {
		return DecideScoreSuggestions{}, fmt.Errorf("fabrik: invalid options JSON: %w", uerr)
	}
	modelKey = canvasstore.NormalizeDecisionModelKey(modelKey)
	if modelKey == "" {
		modelKey = canvasstore.NormalizeDecisionModelKey(cfg.Decision.DefaultModel)
	}
	scored, err := canvasdecide.ScoreOptionsWithModel(background(), canvasdecide.ScoreOptionsInput{
		Thought:  th,
		RepoPath: repo,
		Config:   cfg,
		ModelKey: modelKey,
		Options:  options,
	})
	if err != nil {
		return DecideScoreSuggestions{}, err
	}
	return DecideScoreSuggestions{ModelKey: modelKey, Options: scored}, nil
}
