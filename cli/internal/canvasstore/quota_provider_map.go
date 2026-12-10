package canvasstore

import "strings"

// Quota provider IDs as emitted by the usage probes (canvasapi/usage_*.go).
const (
	QuotaProviderAnthropic    = "anthropic"
	QuotaProviderOpenAI       = "openai"
	QuotaProviderCopilot      = "copilot"
	QuotaProviderMiniMaxIntl  = "minimax-coding-plan"
	QuotaProviderMiniMaxChina = "minimax-china-coding-plan"
	QuotaProviderZai          = "zai"
	QuotaProviderZhipu        = "zhipu"
	QuotaProviderMistral      = "mistral"
	QuotaProviderKimi         = "kimi-for-coding"
	QuotaProviderSynthetic    = "synthetic"
	QuotaProviderChutes       = "chutes"
	QuotaProviderOpenCodeGo   = "opencode-go"
	QuotaProviderOpenCodeZen  = "opencode-zen"
	QuotaProviderCursor       = "cursor"
	QuotaProviderAntigravity  = "antigravity"
)

// modelPrefixQuotaProviders maps the provider segment of an "<provider>/<model>" id
// (as used by opencode-style model lists) to the quota provider ID it bills against.
var modelPrefixQuotaProviders = map[string]string{ //nolint:gochecknoglobals // read-only lookup table.
	"anthropic":                 QuotaProviderAnthropic,
	"openai":                    QuotaProviderOpenAI,
	"github-copilot":            QuotaProviderCopilot,
	"minimax-coding-plan":       QuotaProviderMiniMaxIntl,
	"minimax-china-coding-plan": QuotaProviderMiniMaxChina,
	"minimax-cn-coding-plan":    QuotaProviderMiniMaxChina,
	"zai":                       QuotaProviderZai,
	"zai-coding-plan":           QuotaProviderZai,
	"zhipuai":                   QuotaProviderZhipu,
	"zhipuai-coding-plan":       QuotaProviderZhipu,
	"mistral":                   QuotaProviderMistral,
	"kimi-for-coding":           QuotaProviderKimi,
	"synthetic":                 QuotaProviderSynthetic,
	"chutes":                    QuotaProviderChutes,
	"opencode-go":               QuotaProviderOpenCodeGo,
	"opencode":                  QuotaProviderOpenCodeZen,
	"cursor":                    QuotaProviderCursor,
	"antigravity":               QuotaProviderAntigravity,
}

// QuotaProviderIDsFor returns the quota provider IDs whose windows govern a job that runs
// on acpProvider with model. Dedicated ACP backends map directly; opencode/acp/other
// backends derive the quota provider from the model's "<provider>/" prefix. Unknown
// combinations return nil (the quota guard then fails open).
func QuotaProviderIDsFor(acpProvider, model string) []string {
	switch strings.ToLower(strings.TrimSpace(acpProvider)) {
	case ACPProviderClaude:
		return []string{QuotaProviderAnthropic}
	case ACPProviderCursor:
		return []string{QuotaProviderCursor}
	case ACPProviderAntigravity:
		return []string{QuotaProviderAntigravity}
	}
	prefix, _, hasSlash := strings.Cut(strings.ToLower(strings.TrimSpace(model)), "/")
	if !hasSlash {
		return nil
	}
	if id, ok := modelPrefixQuotaProviders[strings.TrimSpace(prefix)]; ok {
		return []string{id}
	}
	return nil
}
