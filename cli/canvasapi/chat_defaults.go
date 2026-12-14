package canvasapi

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// CLIChatModelOption is one model row of the `fabrik chat models` catalog.
type CLIChatModelOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// CLIChatProviderOption is one provider row of the `fabrik chat models` catalog.
type CLIChatProviderOption struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	Enabled      bool                 `json:"enabled"`
	IsDefault    bool                 `json:"is_default"`
	DefaultModel string               `json:"default_model,omitempty"`
	Models       []CLIChatModelOption `json:"models"`
}

// CLIChatCatalog is the provider/model catalog printed by `fabrik chat models`.
type CLIChatCatalog struct {
	DefaultProvider string                  `json:"default_provider"`
	DefaultModel    string                  `json:"default_model"`
	Providers       []CLIChatProviderOption `json:"providers"`
}

// ResolveChatProviderModel resolves a CLI chat provider/model pair against
// Canvas config. Empty provider/model fall back to the configured default
// provider and its default (or first enabled) model. A `provider:model`
// shorthand is honored only when the prefix resolves to a known provider or
// agent instance; model ids containing `/` (e.g. OpenCode's
// `opencode-go/deepseek-v4.1-flash#high`) are never split.
func ResolveChatProviderModel(ctx context.Context, provider, model string) (resolvedProvider, resolvedModel string, err error) {
	ctx = nonNilContext(ctx)
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return "", "", err
	}

	if provider == "" && strings.Contains(model, ":") {
		prefix, rest, _ := strings.Cut(model, ":")
		prefix = strings.TrimSpace(prefix)
		if prefix != "" {
			if id, _, rerr := resolveProviderOrInstanceIn(cfg, prefix); rerr == nil {
				provider = id
				model = strings.TrimSpace(rest)
			}
		}
	}

	if provider == "" {
		selected, serr := defaultCLIChatProvider(ctx, cfg)
		if serr != nil {
			return "", "", serr
		}
		provider = selected
	}

	resolvedProvider, isInstance, err := resolveProviderOrInstanceIn(cfg, provider)
	if err != nil {
		return "", "", err
	}

	if isInstance {
		inst, ok := AgentInstance(cfg, resolvedProvider)
		if !ok {
			return "", "", fmt.Errorf("fabrik: agent instance %q not found", resolvedProvider)
		}
		if model != "" && len(inst.Models) > 0 {
			available, matched := matchInstanceModel(inst.Models, model)
			if matched == "" {
				return "", "", fmt.Errorf(
					"fabrik: model %q is not available for agent instance %q (available: %s); run 'fabrik chat models'",
					model, resolvedProvider, strings.Join(available, ", "))
			}
			model = matched
		}
		resolvedModel, err = resolveStartInstanceModel(ctx, cfg, resolvedProvider, model, inst)
		if err != nil {
			return "", "", err
		}
		return resolvedProvider, resolvedModel, nil
	}

	pc, ok := cfg.ACP.Providers[resolvedProvider]
	if !ok {
		return "", "", fmt.Errorf("fabrik: unknown ACP provider %q", resolvedProvider)
	}
	if !pc.Enabled {
		return "", "", fmt.Errorf("fabrik: ACP provider %q is disabled in Canvas config", resolvedProvider)
	}
	resolvedModel, err = resolveStartModel(ctx, resolvedProvider, model, pc)
	if err != nil {
		return "", "", fmt.Errorf("%w; run 'fabrik chat models' to list available models", err)
	}
	if !pc.IsModelEnabled(resolvedModel) {
		return "", "", fmt.Errorf(
			"fabrik: model %q is disabled for provider %q; run 'fabrik chat models' to list available models",
			resolvedModel, resolvedProvider)
	}
	return resolvedProvider, resolvedModel, nil
}

// defaultCLIChatProvider picks the provider for a chat without an explicit
// provider: the configured default when usable, else the first enabled
// discovered provider (preferring installed opencode, then any installed
// provider, then the first enabled provider in config).
func defaultCLIChatProvider(ctx context.Context, cfg canvasstore.CanvasConfig) (string, error) {
	if def := strings.TrimSpace(cfg.ACP.DefaultProvider); def != "" {
		if id, isInstance, err := resolveProviderOrInstanceIn(cfg, def); err == nil {
			if providerUsableInConfig(cfg, id, isInstance) {
				return id, nil
			}
		}
	}

	cards := DiscoverACPContext(ctx)
	for _, card := range cards {
		if card.Provider == canvasstore.ACPProviderOpenCode && card.Enabled && card.Installed {
			return card.Provider, nil
		}
	}
	for _, card := range cards {
		if card.Enabled && card.Installed {
			return card.Provider, nil
		}
	}

	canonical := []string{
		canvasstore.ACPProviderOpenCode,
		canvasstore.ACPProviderCursor,
		canvasstore.ACPProviderAntigravity,
		canvasstore.ACPProviderClaude,
		canvasstore.ACPProviderACP,
	}
	seen := make(map[string]bool, len(cfg.ACP.Providers))
	for _, key := range canonical {
		seen[key] = true
		if pc, ok := cfg.ACP.Providers[key]; ok && pc.Enabled {
			return key, nil
		}
	}
	extra := make([]string, 0, len(cfg.ACP.Providers))
	for key := range cfg.ACP.Providers {
		if !seen[key] {
			extra = append(extra, key)
		}
	}
	sort.Strings(extra)
	for _, key := range extra {
		if pc := cfg.ACP.Providers[key]; pc.Enabled {
			return key, nil
		}
	}
	return "", errors.New("fabrik: no enabled ACP provider in Canvas config; enable one in Settings or run 'fabrik chat models'")
}

func providerUsableInConfig(cfg canvasstore.CanvasConfig, id string, isInstance bool) bool {
	if isInstance {
		_, inst, ok := resolveAgentInstance(cfg, id)
		return ok && inst.Enabled
	}
	pc, ok := cfg.ACP.Providers[strings.ToLower(strings.TrimSpace(id))]
	return ok && pc.Enabled
}

// matchInstanceModel returns the trimmed model list and the canonical matching
// entry (case-insensitive) for model, or "" when it is not declared.
func matchInstanceModel(models []string, model string) (available []string, matched string) {
	available = make([]string, 0, len(models))
	for _, raw := range models {
		clean := strings.TrimSpace(raw)
		if clean == "" {
			continue
		}
		available = append(available, clean)
		if matched == "" && strings.EqualFold(clean, model) {
			matched = clean
		}
	}
	return available, matched
}

// ListCLIChatCatalog returns the provider/model catalog for `fabrik chat
// models`. providerFilter narrows the providers list case-insensitively; an
// empty filter includes every discovered provider.
func ListCLIChatCatalog(ctx context.Context, providerFilter string) (CLIChatCatalog, error) {
	ctx = nonNilContext(ctx)
	catalog := CLIChatCatalog{Providers: []CLIChatProviderOption{}}
	if dp, dm, err := ResolveChatProviderModel(ctx, "", ""); err == nil {
		catalog.DefaultProvider = dp
		catalog.DefaultModel = dm
	}
	filter := strings.ToLower(strings.TrimSpace(providerFilter))
	for _, card := range DiscoverACPContext(ctx) {
		if filter != "" && strings.ToLower(strings.TrimSpace(card.Provider)) != filter {
			continue
		}
		models := []CLIChatModelOption{}
		if list, err := ListModels(ctx, card.Provider); err == nil {
			for _, m := range list {
				id := strings.TrimSpace(m.ID)
				if id == "" {
					continue
				}
				name := strings.TrimSpace(m.Label)
				if name == "" {
					name = id
				}
				models = append(models, CLIChatModelOption{ID: id, Name: name})
			}
		}
		isDefault := catalog.DefaultProvider != "" && strings.EqualFold(catalog.DefaultProvider, card.Provider)
		if catalog.DefaultProvider == "" {
			isDefault = card.IsDefault
		}
		name := providerAuthDisplayName(canvasacp.Provider(card.Provider))
		if strings.TrimSpace(name) == "" {
			name = card.Provider
		}
		catalog.Providers = append(catalog.Providers, CLIChatProviderOption{
			ID:           card.Provider,
			Name:         name,
			Enabled:      card.Enabled,
			IsDefault:    isDefault,
			DefaultModel: strings.TrimSpace(card.DefaultModel),
			Models:       models,
		})
	}
	return catalog, nil
}
