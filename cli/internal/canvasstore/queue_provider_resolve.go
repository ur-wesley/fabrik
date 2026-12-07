package canvasstore

import (
	"context"
	"strings"
)

// ResolveQueueProviderModel returns the effective ACP provider and model for a queue job
// using stored config only: provider falls back to ACP.DefaultProvider (then opencode);
// model falls back to that provider's DefaultModel. Unlike canvasapi's full resolver it never
// probes the provider for its model list, so the result may keep an empty model.
// It is used by the scheduler, which cannot import canvasapi.
func ResolveQueueProviderModel(ctx context.Context, provider, model string) (string, string) {
	p := strings.ToLower(strings.TrimSpace(provider))
	m := strings.TrimSpace(model)
	cfg, err := GetCanvasConfig(ctx)
	if p == "" {
		p = ACPProviderOpenCode
		if err == nil && strings.TrimSpace(cfg.ACP.DefaultProvider) != "" {
			p = strings.ToLower(strings.TrimSpace(cfg.ACP.DefaultProvider))
		}
	}
	if m == "" && err == nil {
		if pc, ok := cfg.ACP.Providers[p]; ok {
			m = strings.TrimSpace(pc.DefaultModel)
		}
	}
	return p, m
}

// QuotaGuardMinFor returns the configured quota guard threshold for an ACP provider (0 = off).
func QuotaGuardMinFor(ctx context.Context, provider string) int {
	cfg, err := GetCanvasConfig(ctx)
	if err != nil {
		return 0
	}
	pc, ok := cfg.ACP.Providers[strings.ToLower(strings.TrimSpace(provider))]
	if !ok {
		return 0
	}
	return pc.QuotaGuardMin()
}
