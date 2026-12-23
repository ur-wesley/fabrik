package t3engine

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

// ListT3Providers returns the full provider descriptors from server.getConfig.
func (b *Backend) ListT3Providers(ctx context.Context) ([]ServerProvider, error) {
	cfg, err := b.getConfig(ctx)
	if err != nil {
		return nil, err
	}
	if cfg.Providers == nil {
		return []ServerProvider{}, nil
	}
	return cfg.Providers, nil
}

func matchProvider(providers []ServerProvider, provider string) (ServerProvider, bool) {
	want := strings.ToLower(strings.TrimSpace(NormalizeToT3Provider(provider)))
	if want == "" {
		return ServerProvider{}, false
	}
	for _, p := range providers {
		if strings.ToLower(strings.TrimSpace(p.InstanceID)) == want {
			return p, true
		}
	}
	for _, p := range providers {
		if strings.ToLower(strings.TrimSpace(p.Driver)) == want {
			return p, true
		}
	}
	return ServerProvider{}, false
}

func pickDefaultProvider(providers []ServerProvider) (ServerProvider, bool) {
	for _, p := range providers {
		if p.Enabled && p.Installed {
			return p, true
		}
	}
	for _, p := range providers {
		if p.Enabled {
			return p, true
		}
	}
	if len(providers) > 0 {
		return providers[0], true
	}
	return ServerProvider{}, false
}

func defaultModelForProvider(p ServerProvider) string {
	for _, m := range p.Models {
		if m.IsDefault != nil && *m.IsDefault {
			if slug := strings.TrimSpace(m.Slug); slug != "" {
				return slug
			}
		}
	}
	for _, m := range p.Models {
		if slug := strings.TrimSpace(m.Slug); slug != "" {
			return slug
		}
	}
	return ""
}

// ACPDiscovery returns provider health cards derived from t3's server config.
func (b *Backend) ACPDiscovery(ctx context.Context) ([]canvasapi.ACPDiscovery, error) {
	cfg, err := b.getConfig(ctx)
	if err != nil {
		return nil, err
	}
	out := MapProvidersToDiscovery(cfg.Providers)
	if out == nil {
		out = []canvasapi.ACPDiscovery{}
	}
	return out, nil
}

// ListModels returns the models advertised by the provider matching provider.
func (b *Backend) ListModels(ctx context.Context, provider string) ([]canvasapi.ModelInfo, error) {
	if strings.TrimSpace(provider) == "" {
		return nil, errors.New("t3engine: provider is required")
	}
	cfg, err := b.getConfig(ctx)
	if err != nil {
		return nil, err
	}
	p, ok := matchProvider(cfg.Providers, provider)
	if !ok {
		return nil, fmt.Errorf("t3engine: provider %q not found in t3 config", provider)
	}
	out := MapProviderModels(p)
	if out == nil {
		out = []canvasapi.ModelInfo{}
	}
	return out, nil
}

// RefreshProviders asks t3 to re-probe all configured providers.
func (b *Backend) RefreshProviders(ctx context.Context) error {
	return b.rpcCall(ctx, MethodServerRefreshProviders, map[string]any{}, nil)
}

func (b *Backend) resolveModelSelection(
	ctx context.Context,
	provider, model string,
) (ModelSelection, ServerProvider, error) {
	cfg, err := b.getConfig(ctx)
	if err != nil {
		return ModelSelection{}, ServerProvider{}, err
	}
	var (
		p  ServerProvider
		ok bool
	)
	if strings.TrimSpace(provider) == "" {
		p, ok = pickDefaultProvider(cfg.Providers)
	} else {
		p, ok = matchProvider(cfg.Providers, provider)
	}
	if !ok {
		return ModelSelection{}, ServerProvider{}, fmt.Errorf("t3engine: provider %q not found in t3 config", provider)
	}
	chosen := strings.TrimSpace(model)
	if chosen == "" {
		chosen = defaultModelForProvider(p)
	}
	if chosen == "" {
		return ModelSelection{}, ServerProvider{}, fmt.Errorf("t3engine: provider %q has no models", provider)
	}
	instance := strings.TrimSpace(p.InstanceID)
	if instance == "" {
		instance = strings.TrimSpace(p.Driver)
	}
	if instance == "" {
		instance = NormalizeToT3Provider(provider)
	}
	return ModelSelection{InstanceID: instance, Model: chosen}, p, nil
}
