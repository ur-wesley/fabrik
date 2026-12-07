package canvasacp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func findModel(t *testing.T, models []ModelInfo, id string) ModelInfo {
	t.Helper()
	for _, m := range models {
		if m.ID == id {
			return m
		}
	}
	t.Fatalf("model %q not found", id)
	return ModelInfo{}
}

func TestAnnotateCursorVariantFamilies(t *testing.T) {
	in := []ModelInfo{
		{ID: "gpt-5.3-codex-low", Label: "Codex 5.3 Low"},
		{ID: "gpt-5.3-codex", Label: "Codex 5.3"},
		{ID: "gpt-5.3-codex-high", Label: "Codex 5.3 High"},
		{ID: "gpt-5.3-codex-xhigh", Label: "Codex 5.3 Extra High"},
		{ID: "gpt-5.3-codex-low-fast", Label: "Codex 5.3 Low Fast"},
		{ID: "grok-4.7-medium", Label: "Grok 4.7  Medium"},
		{ID: "cursor-grok-4.6-high", Label: "Grok 4.6"},
		{ID: "gpt-5.2", Label: "GPT-5.2"},
		{ID: "claude-opus-5-thinking-high", Label: "Claude Opus 5 Thinking (High)"},
	}
	got := annotateReasoningVariants(in)
	require.Len(t, got, len(in))

	// Ordering is preserved and the input is not mutated.
	for i := range in {
		assert.Equal(t, in[i].ID, got[i].ID)
	}
	assert.Equal(t, "", in[0].ReasoningMode)

	low := findModel(t, got, "gpt-5.3-codex-low")
	assert.Equal(t, ReasoningModeVariant, low.ReasoningMode)
	assert.Equal(t, "gpt-5.3-codex", low.Family)
	assert.Equal(t, "Codex 5.3", low.FamilyLabel)
	assert.Equal(t, "low", low.Reasoning)

	base := findModel(t, got, "gpt-5.3-codex")
	assert.Equal(t, ReasoningModeVariant, base.ReasoningMode)
	assert.Equal(t, "gpt-5.3-codex", base.Family)
	assert.Equal(t, "Codex 5.3", base.FamilyLabel)
	assert.Equal(t, "default", base.Reasoning)

	assert.Equal(t, "xhigh", findModel(t, got, "gpt-5.3-codex-xhigh").Reasoning)
	assert.Equal(t, "high", findModel(t, got, "gpt-5.3-codex-high").Reasoning)

	fast := findModel(t, got, "gpt-5.3-codex-low-fast")
	assert.Equal(t, "gpt-5.3-codex-fast", fast.Family)
	assert.Equal(t, "Codex 5.3 Fast", fast.FamilyLabel)
	assert.Equal(t, "low", fast.Reasoning)

	grok := findModel(t, got, "grok-4.7-medium")
	assert.Equal(t, "grok-4.7", grok.Family)
	assert.Equal(t, "Grok 4.7", grok.FamilyLabel)
	assert.Equal(t, "medium", grok.Reasoning)

	grok46 := findModel(t, got, "cursor-grok-4.6-high")
	assert.Equal(t, ReasoningModeVariant, grok46.ReasoningMode)
	assert.Equal(t, "cursor-grok-4.6", grok46.Family)
	assert.Equal(t, "Grok 4.6", grok46.FamilyLabel)
	assert.Equal(t, "high", grok46.Reasoning)

	opus := findModel(t, got, "claude-opus-5-thinking-high")
	assert.Equal(t, "claude-opus-5-thinking", opus.Family)
	assert.Equal(t, "Claude Opus 5 Thinking", opus.FamilyLabel)
	assert.Equal(t, "high", opus.Reasoning)

	plain := findModel(t, got, "gpt-5.2")
	assert.Equal(t, "", plain.ReasoningMode)
	assert.Equal(t, "", plain.Family)
	assert.Equal(t, "", plain.Reasoning)
}

func TestAnnotateAntigravityVariantFamilies(t *testing.T) {
	in := []ModelInfo{
		{ID: "gemini-4-carbon-low", Label: "Gemini 4 Carbon (Low)"},
		{ID: "gemini-4-neon-xhigh", Label: "Gemini 4 Neon (XHigh)"},
		{ID: "claude-opus-5-5-medium", Label: "Claude Opus 5.5 (Medium)"},
		{ID: "gemini-pro-orchestrator-neon", Label: "Gemini Pro Orchestrator Neon"},
	}
	got := annotateReasoningVariants(in)

	carbon := findModel(t, got, "gemini-4-carbon-low")
	assert.Equal(t, ReasoningModeVariant, carbon.ReasoningMode)
	assert.Equal(t, "gemini-4-carbon", carbon.Family)
	assert.Equal(t, "Gemini 4 Carbon", carbon.FamilyLabel)
	assert.Equal(t, "low", carbon.Reasoning)

	neon := findModel(t, got, "gemini-4-neon-xhigh")
	assert.Equal(t, "gemini-4-neon", neon.Family)
	assert.Equal(t, "Gemini 4 Neon", neon.FamilyLabel)
	assert.Equal(t, "xhigh", neon.Reasoning)

	opus := findModel(t, got, "claude-opus-5-5-medium")
	assert.Equal(t, "claude-opus-5-5", opus.Family)
	assert.Equal(t, "Claude Opus 5.5", opus.FamilyLabel)
	assert.Equal(t, "medium", opus.Reasoning)

	orch := findModel(t, got, "gemini-pro-orchestrator-neon")
	assert.Equal(t, "", orch.ReasoningMode)
	assert.Equal(t, "", orch.Family)

	final := finalizeCLIReasoning(in)
	assert.Equal(t, ReasoningModeNone, findModel(t, final, "gemini-pro-orchestrator-neon").ReasoningMode)
	assert.Equal(t, ReasoningModeVariant, findModel(t, final, "gemini-4-neon-xhigh").ReasoningMode)
}

func TestAnnotateLabelCleanup(t *testing.T) {
	got := annotateReasoningVariants([]ModelInfo{
		{ID: "x-high", Label: "Zero\u200b  Width\u200b Label"},
	})
	assert.Equal(t, "Zero Width Label", got[0].Label)
}

func TestFamilyLabelFrom(t *testing.T) {
	cases := map[string]string{
		"Codex 5.3 Low Fast":          "Codex 5.3 Fast",
		"Grok 4.7  Extra High":        "Grok 4.7",
		"Gemini 4 Neon (XHigh)":       "Gemini 4 Neon",
		"Codex 5.3 Extra High":        "Codex 5.3",
		"Codex 5.3 (Medium) Fast":     "Codex 5.3 Fast",
		"Foo\u200b Max":               "Foo",
		"High":                        "High",
		"Gemini 4 Hydrogen (Minimal)": "Gemini 4 Hydrogen",
	}
	for in, want := range cases {
		assert.Equal(t, want, familyLabelFrom(in), in)
	}
}

func TestFinalizeCLIReasoningDefaults(t *testing.T) {
	for _, m := range DefaultCursorModels {
		if m.ID == "grok-4.7-high" {
			continue
		}
		assert.Equal(t, ReasoningModeNone, m.ReasoningMode, m.ID)
	}
	grok := findModel(t, DefaultCursorModels, "grok-4.7-high")
	assert.Equal(t, ReasoningModeVariant, grok.ReasoningMode)
	assert.Equal(t, "grok-4.7", grok.Family)
	assert.Equal(t, "Grok 4.7", grok.FamilyLabel)
	assert.Equal(t, "high", grok.Reasoning)
	ag := findModel(t, DefaultAntigravityModels, "gemini-4-hydrogen-high")
	assert.Equal(t, ReasoningModeVariant, ag.ReasoningMode)
	assert.Equal(t, "gemini-4-hydrogen", ag.Family)
	assert.Equal(t, "Gemini 4 Hydrogen", ag.FamilyLabel)
	assert.Equal(t, "high", ag.Reasoning)
	// Every current agy model carries an explicit effort suffix, so the whole
	// catalog is variant-mode reasoning rather than plain "none".
	opusAg := findModel(t, DefaultAntigravityModels, "claude-opus-5-5-high")
	assert.Equal(t, ReasoningModeVariant, opusAg.ReasoningMode)
	assert.Equal(t, "claude-opus-5-5", opusAg.Family)
	assert.Equal(t, "Claude Opus 5.5", opusAg.FamilyLabel)
	assert.Equal(t, "high", opusAg.Reasoning)
}
