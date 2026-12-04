package canvasacp

import "strings"

const defaultContextWindow = 128_000

// ResolveModelContextLimits returns known (contextWindow, maxOutput) token limits
// for a provider/model pair, falling back to a conservative provider default.
func ResolveModelContextLimits(provider Provider, modelID string) (contextWindow, maxOutput int) {
	id := strings.ToLower(strings.TrimSpace(modelID))
	if id == "" {
		if provider == ProviderClaude {
			return 200_000, 32_000
		}
		return defaultContextWindow, 16_384
	}
	// Strip provider prefix like "anthropic/claude-sonnet-4" or variant suffix "#high".
	if idx := strings.Index(id, "#"); idx >= 0 {
		id = id[:idx]
	}
	if slash := strings.Index(id, "/"); slash >= 0 {
		id = id[slash+1:]
	}

	switch {
	case strings.Contains(id, "[1m]") || strings.Contains(id, "-1m"):
		return 1_000_000, 64_000
	case strings.Contains(id, "gemini-"):
		return 1_000_000, 65_536
	case strings.Contains(id, "gpt-5") || strings.Contains(id, "gpt-6") || strings.Contains(id, "codex"):
		return 400_000, 128_000
	case strings.Contains(id, "grok"):
		return 256_000, 64_000
	case strings.HasPrefix(id, "o3") || strings.HasPrefix(id, "o4") || strings.HasPrefix(id, "gpt-4.1"):
		return 200_000, 100_000
	case strings.Contains(id, "claude-") || id == "default" || id == "opus" || id == "sonnet" || id == "haiku":
		return 200_000, 64_000
	case strings.Contains(id, "deepseek"):
		return 128_000, 32_000
	case strings.Contains(id, "composer") || id == "auto":
		return 200_000, 32_000
	case strings.Contains(id, "qwen") || strings.Contains(id, "kimi") || strings.Contains(id, "glm"):
		return 200_000, 32_000
	default:
		return providerDefaultLimits(provider)
	}
}

// providerDefaultLimits returns the conservative fallback limits per provider.
func providerDefaultLimits(provider Provider) (contextWindow, maxOutput int) {
	if provider == ProviderClaude {
		return 200_000, 64_000
	}
	if provider == ProviderAntigravity {
		return 1_000_000, 65_536
	}
	return defaultContextWindow, 16_384
}

// AnnotateModelContextLimits fills missing ContextWindow / MaxOutput values on models.
func AnnotateModelContextLimits(provider Provider, models []ModelInfo) []ModelInfo {
	out := make([]ModelInfo, len(models))
	for i, m := range models {
		out[i] = m
		if out[i].ContextWindow <= 0 || out[i].MaxOutput <= 0 {
			cw, mo := ResolveModelContextLimits(provider, m.ID)
			if out[i].ContextWindow <= 0 {
				out[i].ContextWindow = cw
			}
			if out[i].MaxOutput <= 0 {
				out[i].MaxOutput = mo
			}
		}
	}
	return out
}
