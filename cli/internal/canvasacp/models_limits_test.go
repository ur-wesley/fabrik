package canvasacp

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResolveModelContextLimits(t *testing.T) {
	cw, mo := ResolveModelContextLimits(ProviderOpenCode, "anthropic/claude-sonnet-4#high")
	assert.Equal(t, 200_000, cw)
	assert.Equal(t, 64_000, mo)

	cw, _ = ResolveModelContextLimits(ProviderAntigravity, "gemini-4-hydrogen-high")
	assert.Equal(t, 1_000_000, cw)

	cw, _ = ResolveModelContextLimits(ProviderOpenCode, "openai/gpt-5-mini")
	assert.Equal(t, 400_000, cw)

	cw, _ = ResolveModelContextLimits(ProviderClaude, "claude-opus-4-6[1m]")
	assert.Equal(t, 1_000_000, cw)

	cw, _ = ResolveModelContextLimits(ProviderOpenCode, "unknown-local-model")
	assert.Equal(t, 128_000, cw)
}

func TestAnnotateModelContextLimitsPreservesExplicit(t *testing.T) {
	models := AnnotateModelContextLimits(ProviderOpenCode, []ModelInfo{
		{ID: "custom/x", Label: "Custom", ContextWindow: 512_000, MaxOutput: 32_000},
		{ID: "anthropic/claude-sonnet-4", Label: "Sonnet"},
	})
	assert.Equal(t, 512_000, models[0].ContextWindow)
	assert.Equal(t, 32_000, models[0].MaxOutput)
	assert.Equal(t, 200_000, models[1].ContextWindow)
	assert.Equal(t, 64_000, models[1].MaxOutput)
}
