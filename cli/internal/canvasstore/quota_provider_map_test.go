package canvasstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestQuotaProviderIDsFor(t *testing.T) {
	tests := []struct {
		name     string
		acp      string
		model    string
		expected []string
	}{
		{name: "claude maps to anthropic regardless of model", acp: "claude", model: "sonnet",
			expected: []string{"anthropic"}},
		{name: "cursor maps to cursor", acp: "cursor", model: "gpt-5", expected: []string{"cursor"}},
		{name: "antigravity maps to antigravity", acp: "antigravity", model: "gemini", expected: []string{"antigravity"}},
		{name: "provider name is case and space insensitive", acp: " Claude ", model: "", expected: []string{"anthropic"}},
		{name: "opencode anthropic model", acp: "opencode", model: "anthropic/claude-sonnet-4",
			expected: []string{"anthropic"}},
		{name: "opencode openai model", acp: "opencode", model: "openai/gpt-5", expected: []string{"openai"}},
		{name: "opencode copilot model", acp: "opencode", model: "github-copilot/gpt-4.1", expected: []string{"copilot"}},
		{name: "opencode z.ai model", acp: "opencode", model: "zai-coding-plan/glm-4.6", expected: []string{"zai"}},
		{name: "opencode zhipu model", acp: "opencode", model: "zhipuai/glm-4.6", expected: []string{"zhipu"}},
		{name: "opencode minimax intl model", acp: "opencode", model: "minimax-coding-plan/MiniMax-M2",
			expected: []string{"minimax-coding-plan"}},
		{name: "opencode minimax china model", acp: "opencode", model: "minimax-china-coding-plan/MiniMax-M2",
			expected: []string{"minimax-china-coding-plan"}},
		{name: "opencode mistral model", acp: "opencode", model: "mistral/devstral", expected: []string{"mistral"}},
		{name: "opencode kimi model", acp: "opencode", model: "kimi-for-coding/k2", expected: []string{"kimi-for-coding"}},
		{name: "opencode synthetic model", acp: "opencode", model: "synthetic/llama", expected: []string{"synthetic"}},
		{name: "opencode chutes model", acp: "opencode", model: "chutes/qwen", expected: []string{"chutes"}},
		{name: "opencode go model", acp: "opencode", model: "opencode-go/kimi", expected: []string{"opencode-go"}},
		{name: "opencode zen model", acp: "opencode", model: "opencode/big-pickle", expected: []string{"opencode-zen"}},
		{name: "acp backend derives from model prefix", acp: "acp", model: "Anthropic/claude",
			expected: []string{"anthropic"}},
		{name: "unknown prefix returns nil", acp: "opencode", model: "someone/else", expected: nil},
		{name: "model without prefix returns nil", acp: "opencode", model: "claude-sonnet", expected: nil},
		{name: "empty model returns nil", acp: "opencode", model: "", expected: nil},
		{name: "empty provider with known prefix still maps", acp: "", model: "openai/gpt-5", expected: []string{"openai"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, QuotaProviderIDsFor(tt.acp, tt.model))
		})
	}
}
