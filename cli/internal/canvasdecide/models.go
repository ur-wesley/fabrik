package canvasdecide

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// ModelTestResult is a health-check outcome for a hosted decision model.
type ModelTestResult struct {
	ModelKey  string `json:"model_key"`
	Message   string `json:"message,omitempty"`
	LatencyMS int    `json:"latency_ms"`
	OK        bool   `json:"ok"`
}

// OptionScoreSuggestion is one suggested criterion score from a decision model.
type OptionScoreSuggestion struct {
	Scores   map[string]float64 `json:"scores"`
	BranchID string             `json:"branch_id"`
	Label    string             `json:"label"`
}

// DecisionPostRequest configures hosted JSON calls to decision endpoints.
type DecisionPostRequest struct {
	Body      map[string]any
	Endpoint  string
	APIKey    string
	Flavor    string
	TimeoutMS int
}

// EvaluateInput configures EvaluateThought.
type EvaluateInput struct {
	Thought       canvasstore.Thought
	RepoPath      string
	ModelOverride string
	Options       []OptionInput
	Config        canvasstore.CanvasConfig
}

// ScoreOptionsInput configures ScoreOptionsWithModel.
type ScoreOptionsInput struct {
	Thought  canvasstore.Thought
	RepoPath string
	ModelKey string
	Options  []OptionInput
	Config   canvasstore.CanvasConfig
}

type hostedAnswers struct {
	OptionScores map[string]map[string]float64
	DoorChoice   string
	IsType1Prob  float64
	Confidence   float64
}

func buildDecisionState(thought canvasstore.Thought, local Classification) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Title: %s\n\nBody:\n%s\n", thought.Title, thought.Body)
	if len(local.Reasons) > 0 {
		b.WriteString("\nLocal signals:\n")
		for _, r := range local.Reasons {
			fmt.Fprintf(&b, "- %s\n", r)
		}
	}
	if local.Signals != nil {
		if raw, err := json.Marshal(local.Signals); err == nil {
			fmt.Fprintf(&b, "\nSignals JSON:\n%s\n", string(raw))
		}
	}
	return b.String()
}

func addOptionScoreQuestions(
	questions map[string]any, scoreOptions []OptionInput, criteria []Criterion, withSuffix bool,
) {
	levels := make([]string, 0, len(criteria))
	for _, c := range criteria {
		levels = append(levels, c.Name)
	}
	if len(levels) < 2 {
		return
	}
	for i, o := range scoreOptions {
		instr := fmt.Sprintf("Rate option %q", o.Label)
		if withSuffix {
			instr += " on engineering trade-offs"
		}
		questions[fmt.Sprintf("score_%d", i)] = map[string]any{
			"type":         "score",
			"instructions": instr,
			"criteria":     levels,
		}
	}
}

func callJev(
	ctx context.Context, cfg canvasstore.DecisionModelConfig, state string,
	scoreOptions []OptionInput, criteria []Criterion,
) (hostedAnswers, error) {
	key := canvasstore.ResolveDecisionAPIKey(cfg)
	if key == "" {
		return hostedAnswers{}, fmt.Errorf("jev: missing API key (%s)", cfg.APIKeyEnv)
	}
	questions := map[string]any{
		"is_type1": map[string]any{
			"type":         "noul",
			"instructions": "This engineering change is a Type-1 one-way door (hard to reverse)",
		},
		"door_type": map[string]any{
			"type":         "choice",
			"instructions": "Classify reversibility",
			"criteria": map[string]string{
				"type1": "One-way door: schema, auth, public API, migrations",
				"type2": "Two-way door: reversible UI or internal refactor",
			},
		},
	}
	addOptionScoreQuestions(questions, scoreOptions, criteria, true)
	return postHostedDecision(ctx, DecisionPostRequest{
		Endpoint:  cfg.Endpoint,
		APIKey:    key,
		Flavor:    "jev",
		TimeoutMS: cfg.TimeoutMS,
		Body: map[string]any{
			"model":     cfg.ModelID,
			"state":     state,
			"questions": questions,
		},
	})
}

func callGeminiDecision(
	ctx context.Context, cfg canvasstore.DecisionModelConfig, state string,
	scoreOptions []OptionInput, criteria []Criterion,
) (hostedAnswers, error) {
	key := canvasstore.ResolveDecisionAPIKey(cfg)
	if key == "" {
		return hostedAnswers{}, fmt.Errorf("gemini-decision-2: missing API key (%s)", cfg.APIKeyEnv)
	}
	questions := map[string]any{
		"is_type1": map[string]any{
			"type":         "noul",
			"instructions": "This engineering change is a Type-1 one-way door (hard to reverse)",
			"criteria": map[string]string{
				"true_description":  "Hard to reverse: schema, auth, API, migrations",
				"false_description": "Reversible change",
			},
		},
		"door_type": map[string]any{
			"type":         "choice",
			"instructions": "Classify reversibility",
			"criteria": map[string]string{
				"type1": "One-way door",
				"type2": "Two-way door",
			},
		},
	}
	addOptionScoreQuestions(questions, scoreOptions, criteria, false)
	return postHostedDecision(ctx, DecisionPostRequest{
		Endpoint:  cfg.Endpoint,
		APIKey:    key,
		Flavor:    "gemini",
		TimeoutMS: cfg.TimeoutMS,
		Body: map[string]any{
			"model":     cfg.ModelID,
			"input":     state,
			"questions": questions,
		},
	})
}

func postDecisionJSON(ctx context.Context, post DecisionPostRequest) (map[string]any, error) {
	timeoutMS := post.TimeoutMS
	if timeoutMS <= 0 {
		timeoutMS = 15000
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeoutMS)*time.Millisecond)
	defer cancel()
	raw, err := json.Marshal(post.Body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSpace(post.Endpoint), bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if post.Flavor == "gemini" {
		req.Header.Set("x-goog-api-key", post.APIKey)
	} else {
		req.Header.Set("Authorization", "Bearer "+post.APIKey)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if cerr := resp.Body.Close(); cerr != nil && err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("decision API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	var doc map[string]any
	if err := json.Unmarshal(respBody, &doc); err != nil {
		return nil, fmt.Errorf("decision API: invalid JSON: %w", err)
	}
	answersRaw, ok := doc["answers"].(map[string]any)
	if !ok || answersRaw == nil {
		answersRaw = doc
	}
	return answersRaw, nil
}

func postHostedDecision(ctx context.Context, post DecisionPostRequest) (hostedAnswers, error) {
	answersRaw, err := postDecisionJSON(ctx, post)
	if err != nil {
		return hostedAnswers{}, err
	}
	out := hostedAnswers{OptionScores: map[string]map[string]float64{}}
	if a, ok := answersRaw["is_type1"].(map[string]any); ok {
		out.IsType1Prob = floatVal(a["noul"], a["probability"], a["value"])
	}
	if a, ok := answersRaw["door_type"].(map[string]any); ok {
		choice, _ := a["choice"].(string)
		if strings.TrimSpace(choice) == "" {
			choice, _ = a["selected_option"].(string)
		}
		if strings.TrimSpace(choice) == "" {
			choice, _ = a["value"].(string)
		}
		if s := strings.ToLower(strings.TrimSpace(choice)); s != "" {
			out.DoorChoice = s
		}
		out.Confidence = floatVal(a["confidence"])
	}
	for k, v := range answersRaw {
		if !strings.HasPrefix(k, "score_") {
			continue
		}
		m, ok := v.(map[string]any)
		if !ok {
			continue
		}
		score := floatVal(m["score"])
		probs, ok := m["probabilities"].(map[string]any)
		if !ok {
			probs = nil
		}
		row := map[string]float64{}
		if len(probs) > 0 {
			for name, p := range probs {
				row[name] = floatVal(p)
			}
		} else if score > 0 {
			row["_weighted"] = score
		}
		out.OptionScores[k] = row
	}
	return out, nil
}

func floatVal(vals ...any) float64 {
	for _, v := range vals {
		switch t := v.(type) {
		case float64:
			return t
		case json.Number:
			if f, err := t.Float64(); err == nil {
				return f
			}
		}
	}
	return 0
}

func mergeHostedClassification(
	local Classification, hosted hostedAnswers, cfg canvasstore.DecisionModelConfig, modelKey string,
) Classification {
	rev := Type2
	conf := local.Confidence
	if hosted.DoorChoice == Type1 || hosted.DoorChoice == Type2 {
		rev = hosted.DoorChoice
	} else if hosted.IsType1Prob >= cfg.NoulType1Threshold {
		rev = Type1
	}
	if hosted.Confidence > 0 {
		conf = min(100, int(hosted.Confidence*100))
	} else if rev == Type1 {
		conf = int(hosted.IsType1Prob * 100)
	}
	reasons := append([]string{}, local.Reasons...)
	reasons = append(reasons, fmt.Sprintf("decision model %q verdict: %s", modelKey, rev))
	if local.Signals == nil {
		local.Signals = map[string]any{}
	}
	local.Signals["model_used"] = modelKey
	local.Signals["model_confidence"] = hosted.Confidence
	local.Signals["model_is_type1_prob"] = hosted.IsType1Prob
	local.Signals["fallback_used"] = false
	return Classification{
		Reversibility: rev,
		Confidence:    conf,
		Reasons:       reasons,
		Signals:       local.Signals,
	}
}

// EvaluateThought runs local grounding then optional hosted decision models.
func EvaluateThought(ctx context.Context, input EvaluateInput) (Classification, error) {
	local := ClassifyWithConfig(ctx, input.Thought, input.RepoPath, input.Config.Classifier)
	modelKey := strings.TrimSpace(input.ModelOverride)
	if modelKey == "" {
		modelKey = input.Config.Decision.DefaultModel
	}
	modelKey = canvasstore.NormalizeDecisionModelKey(modelKey)
	if modelKey == canvasstore.DecisionModelLocal {
		return local, nil
	}
	mc, ok := lookupDecisionModel(input.Config.Decision.Models, modelKey)
	if !ok || !mc.Enabled {
		if input.Config.Decision.AutoFallbackToLocal {
			local.Signals["fallback_used"] = true
			local.Signals["fallback_reason"] = "model disabled or unknown"
			return local, nil
		}
		return Classification{}, fmt.Errorf("fabrik: decision model %q is disabled", modelKey)
	}
	criteria := rubricFromConfig(input.Config.Rubric)
	state := buildDecisionState(input.Thought, local)
	var scoreOpts []OptionInput
	var scoreCrit []Criterion
	if input.Config.Rubric.AutoScoreOptionsWithModel && len(input.Options) > 0 {
		scoreOpts, scoreCrit = input.Options, criteria
	}
	hosted, known, err := invokeDecisionModel(ctx, modelKey, mc, state, scoreOpts, scoreCrit)
	if !known {
		return local, nil
	}
	if err != nil {
		if input.Config.Decision.AutoFallbackToLocal {
			local.Signals["fallback_used"] = true
			local.Signals["fallback_reason"] = err.Error()
			return local, nil
		}
		return Classification{}, err
	}
	return mergeHostedClassification(local, hosted, mc, modelKey), nil
}

func invokeDecisionModel(
	ctx context.Context,
	modelKey string,
	mc canvasstore.DecisionModelConfig,
	state string,
	options []OptionInput,
	criteria []Criterion,
) (hostedAnswers, bool, error) {
	modelKey = canvasstore.NormalizeDecisionModelKey(modelKey)
	switch modelKey {
	case canvasstore.DecisionModelJev:
		res, err := callJev(ctx, mc, state, options, criteria)
		return res, true, err
	case canvasstore.DecisionModelGemini:
		res, err := callGeminiDecision(ctx, mc, state, options, criteria)
		return res, true, err
	default:
		return hostedAnswers{}, false, nil
	}
}

// lookupDecisionModel resolves a normalized model key, falling back to the
// legacy gemini-decision-1 map entry for configs not yet migrated by the store.
func lookupDecisionModel(
	models map[string]canvasstore.DecisionModelConfig, modelKey string,
) (canvasstore.DecisionModelConfig, bool) {
	if mc, ok := models[modelKey]; ok {
		return mc, true
	}
	if modelKey == canvasstore.DecisionModelGemini {
		mc, ok := models[canvasstore.DecisionModelGeminiLegacy]
		return mc, ok
	}
	return canvasstore.DecisionModelConfig{}, false
}

func rubricFromConfig(r canvasstore.RubricConfig) []Criterion {
	out := make([]Criterion, 0, len(r.DefaultCriteria))
	for _, c := range r.DefaultCriteria {
		out = append(out, Criterion{Name: c.Name, Weight: c.Weight})
	}
	if len(out) == 0 {
		return DefaultCriteria()
	}
	return out
}

// ScoreOptionsWithModel returns suggested scores per branch from a hosted model.
func ScoreOptionsWithModel(ctx context.Context, input ScoreOptionsInput) ([]OptionScoreSuggestion, error) {
	modelKey := strings.TrimSpace(input.ModelKey)
	if modelKey == "" {
		modelKey = input.Config.Decision.DefaultModel
	}
	modelKey = canvasstore.NormalizeDecisionModelKey(modelKey)
	if modelKey == canvasstore.DecisionModelLocal || len(input.Options) == 0 {
		return nil, fmt.Errorf("fabrik: scoring requires a hosted decision model and options")
	}
	mc, ok := lookupDecisionModel(input.Config.Decision.Models, modelKey)
	if !ok || !mc.Enabled {
		return nil, fmt.Errorf("fabrik: decision model %q is disabled", modelKey)
	}
	criteria := rubricFromConfig(input.Config.Rubric)
	local := ClassifyWithConfig(ctx, input.Thought, input.RepoPath, input.Config.Classifier)
	state := buildDecisionState(input.Thought, local)
	hosted, known, err := invokeDecisionModel(ctx, modelKey, mc, state, input.Options, criteria)
	if !known {
		return nil, fmt.Errorf("fabrik: model %q does not support auto-scoring", modelKey)
	}
	if err != nil {
		return nil, err
	}
	minS, maxS := input.Config.Rubric.ScoreScaleMin, input.Config.Rubric.ScoreScaleMax
	if minS <= 0 {
		minS = 1
	}
	if maxS <= 0 {
		maxS = 5
	}
	span := float64(maxS - minS)
	out := make([]OptionScoreSuggestion, 0, len(input.Options))
	for i, o := range input.Options {
		probs := hosted.OptionScores[fmt.Sprintf("score_%d", i)]
		scores := map[string]float64{}
		for _, c := range criteria {
			if p, ok := probs[c.Name]; ok && p >= 0 {
				scores[c.Name] = float64(minS) + span*p
			} else {
				scores[c.Name] = float64(minS + (maxS-minS)/2)
			}
		}
		out = append(out, OptionScoreSuggestion{BranchID: o.BranchID, Label: o.Label, Scores: scores})
	}
	return out, nil
}

// TestDecisionModel pings a hosted model with a minimal noul question.
func TestDecisionModel(ctx context.Context, full canvasstore.CanvasConfig, modelKey string) (ModelTestResult, error) {
	modelKey = canvasstore.NormalizeDecisionModelKey(modelKey)
	start := time.Now()
	res := ModelTestResult{ModelKey: modelKey}
	if modelKey == canvasstore.DecisionModelLocal {
		res.OK = true
		res.Message = "local classifier (no remote call)"
		res.LatencyMS = int(time.Since(start).Milliseconds())
		return res, nil
	}
	mc, ok := lookupDecisionModel(full.Decision.Models, modelKey)
	if !ok {
		return res, fmt.Errorf("fabrik: unknown decision model %q", modelKey)
	}
	_, known, merr := invokeDecisionModel(ctx, modelKey, mc, "Test ping from Fabrik Canvas configuration panel.", nil, nil)
	errMsg := ""
	if !known {
		errMsg = fmt.Sprintf("fabrik: model %q is not testable", modelKey)
	} else if merr != nil {
		errMsg = merr.Error()
	}
	res.LatencyMS = int(time.Since(start).Milliseconds())
	if errMsg != "" {
		res.OK = false
		res.Message = errMsg
		return res, nil
	}
	res.OK = true
	res.Message = "ok"
	return res, nil
}
