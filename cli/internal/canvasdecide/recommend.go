package canvasdecide

import (
	"context"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// FieldRecommendation holds Jev's (or another hosted decision model's)
// recommended answer and confidence for one QuestionField.
type FieldRecommendation struct {
	Probabilities     map[string]float64 `json:"probabilities,omitempty"`
	Key               string             `json:"key"`
	RecommendedValue  string             `json:"recommended_value,omitempty"`
	RecommendedValues []string           `json:"recommended_values,omitempty"`
	Confidence        float64            `json:"confidence,omitempty"`
}

// QuestionRecommendation holds per-field recommendations for a QuestionRequest.
type QuestionRecommendation struct {
	Fields     map[string]FieldRecommendation `json:"fields"`
	QuestionID string                         `json:"question_id"`
	ModelKey   string                         `json:"model_key,omitempty"`
}

// RecommendQuestion evaluates a QuestionRequest's choice and boolean fields
// using Jev (preferred) or another configured hosted decision model.
// When no hosted model is enabled/keyed, it returns an empty recommendation
// with nil error so the UI remains non-blocking and noise-free.
func RecommendQuestion(
	ctx context.Context,
	full canvasstore.CanvasConfig,
	stateContext string,
	question canvasacp.QuestionRequest,
) (QuestionRecommendation, error) {
	out := QuestionRecommendation{
		QuestionID: question.ID,
		Fields:     map[string]FieldRecommendation{},
	}
	modelKey, mc, apiKey, ok := selectRecommendationModel(full)
	if !ok {
		return out, nil
	}

	questions := map[string]any{}
	fieldKinds := map[string]string{}
	for _, field := range question.Fields {
		addFieldQuestions(modelKey, field, questions, fieldKinds)
	}
	if len(questions) == 0 {
		return out, nil
	}

	var state strings.Builder
	if strings.TrimSpace(question.Title) != "" {
		fmt.Fprintf(&state, "Question form: %s\n\n", strings.TrimSpace(question.Title))
	}
	if strings.TrimSpace(stateContext) != "" {
		state.WriteString(strings.TrimSpace(stateContext))
	} else {
		state.WriteString("Recommend the best engineering choice for the user.")
	}

	flavor := "jev"
	stateKey := "state"
	if modelKey == canvasstore.DecisionModelGemini {
		flavor = "gemini"
		stateKey = "input"
	}
	body := map[string]any{
		"model":     mc.ModelID,
		stateKey:    state.String(),
		"questions": questions,
	}

	answersRaw, err := postDecisionJSON(ctx, DecisionPostRequest{
		Endpoint:  mc.Endpoint,
		APIKey:    apiKey,
		Flavor:    flavor,
		Body:      body,
		TimeoutMS: mc.TimeoutMS,
	})
	if err != nil {
		return out, err
	}
	out.ModelKey = modelKey
	for key, kind := range fieldKinds {
		rawAns, exists := answersRaw[key].(map[string]any)
		if !exists {
			continue
		}
		rec := parseFieldRecommendation(key, kind, rawAns)
		if rec.RecommendedValue != "" || len(rec.RecommendedValues) > 0 {
			out.Fields[key] = rec
		}
	}
	return out, nil
}

func selectRecommendationModel(full canvasstore.CanvasConfig) (string, canvasstore.DecisionModelConfig, string, bool) {
	candidates := recommendationCandidates(full)
	for _, key := range candidates {
		mc, ok := lookupDecisionModel(full.Decision.Models, key)
		if !ok || !mc.Enabled || strings.TrimSpace(mc.Endpoint) == "" {
			continue
		}
		apiKey := canvasstore.ResolveDecisionAPIKey(mc)
		if apiKey == "" {
			continue
		}
		return key, mc, apiKey, true
	}
	return "", canvasstore.DecisionModelConfig{}, "", false
}

// addFieldQuestions appends the hosted questions for one form field,
// skipping hidden, keyless, and under-specified fields.
func addFieldQuestions(
	modelKey string, field canvasacp.QuestionField, questions map[string]any, fieldKinds map[string]string,
) {
	if field.Hidden || strings.TrimSpace(field.Key) == "" {
		return
	}
	instr := strings.TrimSpace(field.Title)
	if instr == "" {
		instr = field.Key
	}
	if desc := strings.TrimSpace(field.Description); desc != "" {
		instr = instr + "\n" + desc
	}
	switch strings.ToLower(strings.TrimSpace(field.Type)) {
	case "boolean", "bool", "confirm", "yesno", "yes_no":
		q := map[string]any{
			"type":         "noul",
			"instructions": instr,
		}
		if modelKey == canvasstore.DecisionModelGemini {
			q["criteria"] = map[string]string{
				"true_description":  "Yes / enable / confirm",
				"false_description": "No / skip / disable",
			}
		}
		questions[field.Key] = q
		fieldKinds[field.Key] = "boolean"
	case "multiselect", "multi_select", "multi-select", "multi", "checkbox", "checkboxes", "array":
		criteria := choiceCriteria(field)
		if len(criteria) < 2 {
			return
		}
		questions[field.Key] = map[string]any{
			"type":         "choice",
			"instructions": instr,
			"criteria":     criteria,
		}
		fieldKinds[field.Key] = "multiselect"
	case "string", "text", "textarea", "select", "single", "single_select", "single-select", "radio", "choice", "enum", "dropdown", "":
		criteria := choiceCriteria(field)
		if len(criteria) < 2 {
			return
		}
		questions[field.Key] = map[string]any{
			"type":         "choice",
			"instructions": instr,
			"criteria":     criteria,
		}
		fieldKinds[field.Key] = "string"
	}
}

// choiceCriteria maps option values to display labels, dropping blanks.
func choiceCriteria(field canvasacp.QuestionField) map[string]string {
	if len(field.Options) < 2 {
		return nil
	}
	criteria := make(map[string]string, len(field.Options))
	for _, opt := range field.Options {
		val := strings.TrimSpace(opt.Value)
		if val == "" {
			val = strings.TrimSpace(opt.Label)
		}
		if val == "" {
			continue
		}
		label := strings.TrimSpace(opt.Label)
		if desc := strings.TrimSpace(opt.Description); desc != "" {
			if label != "" {
				label = label + " — " + desc
			} else {
				label = desc
			}
		}
		if label == "" {
			label = val
		}
		criteria[val] = label
	}
	return criteria
}

// recommendationCandidates prefers Jev, then a custom configured default,
// then Gemini. A bare local/empty default keeps the standard order.
func recommendationCandidates(full canvasstore.CanvasConfig) []string {
	def := canvasstore.NormalizeDecisionModelKey(full.Decision.DefaultModel)
	if def != "" && def != canvasstore.DecisionModelLocal && def != canvasstore.DecisionModelJev {
		return []string{canvasstore.DecisionModelJev, def, canvasstore.DecisionModelGemini}
	}
	return []string{canvasstore.DecisionModelJev, canvasstore.DecisionModelGemini}
}

func parseFieldRecommendation(key, kind string, raw map[string]any) FieldRecommendation {
	rec := FieldRecommendation{Key: key}
	if kind == "boolean" {
		p := floatVal(raw["noul"], raw["probability"], raw["value"])
		if p >= 0.5 {
			rec.RecommendedValue = "true"
			rec.Confidence = p
		} else if p > 0 || raw["noul"] != nil || raw["probability"] != nil ||
			raw["value"] != nil {
			rec.RecommendedValue = "false"
			rec.Confidence = 1 - p
		}
		return rec
	}

	choice, _ := raw["choice"].(string)
	choice = strings.TrimSpace(choice)
	if choice == "" {
		if s, ok := raw["selected_option"].(string); ok {
			choice = strings.TrimSpace(s)
		}
	}
	if choice == "" {
		if s, ok := raw["value"].(string); ok {
			choice = strings.TrimSpace(s)
		}
	}
	conf := floatVal(raw["confidence"])
	probs := map[string]float64{}
	if probsRaw, ok := raw["probabilities"].(map[string]any); ok {
		for k, v := range probsRaw {
			probs[k] = floatVal(v)
		}
	}
	if choice == "" && len(probs) > 0 {
		bestK := ""
		bestP := -1.0
		for k, p := range probs {
			if p > bestP {
				bestP = p
				bestK = k
			}
		}
		choice = bestK
		if conf == 0 && bestP > 0 {
			conf = bestP
		}
	}
	if conf == 0 && choice != "" {
		if p, ok := probs[choice]; ok {
			conf = p
		}
	}
	rec.RecommendedValue = choice
	rec.Confidence = conf
	if len(probs) > 0 {
		rec.Probabilities = probs
	}
	if kind == "multiselect" && choice != "" {
		var multi []string
		for k, p := range probs {
			if p >= 0.3 {
				multi = append(multi, k)
			}
		}
		if len(multi) == 0 {
			multi = []string{choice}
		}
		rec.RecommendedValues = multi
	}
	return rec
}
