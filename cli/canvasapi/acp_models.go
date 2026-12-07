package canvasapi

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

const (
	modelCacheTTL         = 10 * time.Minute
	modelListProbeTimeout = 8 * time.Second
)

type cachedModelList struct {
	fetchedAt time.Time
	models    []ModelInfo
}

type modelCacheStore struct {
	entries map[string]cachedModelList
	mu      sync.Mutex
}

//nolint:gochecknoglobals // model list cache is intentionally process-wide and mutex-guarded.
var defaultModelCache = &modelCacheStore{
	entries: map[string]cachedModelList{},
}

func (c *modelCacheStore) clear() {
	c.mu.Lock()
	c.entries = map[string]cachedModelList{}
	c.mu.Unlock()
}

func (c *modelCacheStore) getFreshOrStale(
	key string,
) (fresh []ModelInfo, hasFresh bool, stale []ModelInfo, hasStale bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cached, ok := c.entries[key]
	if !ok {
		return nil, false, nil, false
	}
	if time.Since(cached.fetchedAt) < modelCacheTTL {
		return append([]ModelInfo(nil), cached.models...), true, nil, false
	}
	if len(cached.models) > 0 {
		return nil, false, append([]ModelInfo(nil), cached.models...), true
	}
	return nil, false, nil, false
}

func (c *modelCacheStore) set(key string, models []ModelInfo) {
	c.mu.Lock()
	c.entries[key] = cachedModelList{
		models:    append([]ModelInfo(nil), models...),
		fetchedAt: time.Now(),
	}
	c.mu.Unlock()
}

func clearModelCache() {
	defaultModelCache.clear()
}

func rawModelsForProvider(
	ctx context.Context,
	provider canvasacp.Provider,
	pc canvasstore.ACPProviderConfig,
) ([]ModelInfo, error) {
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		fake := canvasacp.NewFakeProvider(provider, canvasacp.DefaultFakeModels...)
		return fake.ListModels(ctx)
	}
	cacheKey := string(provider) + "|" + strings.TrimSpace(pc.BinaryPath)
	fresh, ok, stale, hasStale := defaultModelCache.getFreshOrStale(cacheKey)
	if ok {
		return fresh, nil
	}
	return probeProviderModels(ctx, provider, pc, cacheKey, stale, hasStale)
}

// probeProviderModels lists models via the real provider binary, falling back
// to stale cache entries and finally the static fallback list.
func probeProviderModels(
	ctx context.Context,
	provider canvasacp.Provider,
	pc canvasstore.ACPProviderConfig,
	cacheKey string,
	stale []ModelInfo,
	hasStale bool,
) ([]ModelInfo, error) {
	cfg, cfgErr := canvasstore.GetCanvasConfig(ctx)
	if cfgErr != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	opts := acpAdapterOptions(provider, cfg, pc)
	var prov canvasacp.ACPProvider
	switch provider {
	case canvasacp.ProviderCursor:
		prov = canvasacp.NewCursorAdapterWithOptions(nil, opts)
	case canvasacp.ProviderAntigravity:
		prov = canvasacp.NewAntigravityAdapterWithOptions(nil, opts)
	case canvasacp.ProviderClaude:
		prov = canvasacp.NewClaudeAdapterWithOptions(nil, opts)
	case canvasacp.ProviderACP:
		prov = canvasacp.NewStdioACPAdapter(opts)
	case canvasacp.ProviderOpenCode:
		prov = canvasacp.NewOpenCodeAdapterWithOptions(nil, opts)
	default:
		prov = canvasacp.NewOpenCodeAdapterWithOptions(nil, opts)
	}
	probeCtx, cancel := context.WithTimeout(ctx, modelListProbeTimeout)
	defer cancel()
	models, err := prov.ListModels(probeCtx)
	if err != nil {
		if hasStale {
			return stale, fmt.Errorf("fabrik: model list (cached): %w", err)
		}
		return fallbackModelsFor(provider), fmt.Errorf("fabrik: model list: %w", err)
	}
	defaultModelCache.set(cacheKey, models)
	return models, nil
}

func fallbackModelsFor(provider canvasacp.Provider) []ModelInfo {
	switch provider {
	case canvasacp.ProviderCursor:
		return append([]ModelInfo(nil), canvasacp.DefaultCursorModels...)
	case canvasacp.ProviderAntigravity:
		return append([]ModelInfo(nil), canvasacp.DefaultAntigravityModels...)
	case canvasacp.ProviderClaude:
		return append([]ModelInfo(nil), canvasacp.DefaultClaudeModels...)
	case canvasacp.ProviderACP:
		return append([]ModelInfo(nil), canvasacp.DefaultACPModels...)
	case canvasacp.ProviderOpenCode:
		return append([]ModelInfo(nil), canvasacp.DefaultOpenCodeModels...)
	default:
		return append([]ModelInfo(nil), canvasacp.DefaultOpenCodeModels...)
	}
}

// ListModels returns the model picker list for a provider. Missing binaries
// yield the static fallback list with no error; disabled models are filtered.
func ListModels(ctx context.Context, provider string) ([]ModelInfo, error) {
	if err := ensureProviderEnabled(ctx, provider); err != nil {
		return nil, err
	}
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return nil, err
	}
	p := strings.ToLower(strings.TrimSpace(provider))
	pc, ok := cfg.ACP.Providers[p]
	if !ok {
		return nil, fmt.Errorf("fabrik: unknown ACP provider %q", provider)
	}
	prov, err := canvasacp.NormalizeProvider(provider)
	if err != nil {
		return nil, err
	}
	raw, err := rawModelsForProvider(ctx, prov, pc)
	if err != nil {
		return nil, err
	}
	raw = canvasacp.AnnotateModelContextLimits(prov, raw)
	pc = seedModelAllowlistOnce(ctx, p, pc, raw)
	out := []ModelInfo{}
	for _, m := range raw {
		if pc.IsModelEnabled(m.ID) {
			out = append(out, m)
		}
	}
	return out, nil
}

// modelAccessSeedMu serializes the one-time allowlist seed. ListModels runs in
// parallel per provider and every seed rewrites the shared canvas config, so
// without the lock concurrent read-modify-writes would drop each other's updates.
var modelAccessSeedMu sync.Mutex

// seedModelAllowlistOnce runs the one-time model access seed for provider key.
// A provider still on "all" with no DisabledModels is switched to an allowlist
// holding one model. Either way the provider is marked seeded so it never runs
// again. Errors are logged and never fail ListModels: the caller keeps pc.
func seedModelAllowlistOnce(
	ctx context.Context,
	key string,
	pc canvasstore.ACPProviderConfig,
	raw []ModelInfo,
) canvasstore.ACPProviderConfig {
	if len(raw) == 0 {
		return pc
	}
	modelAccessSeedMu.Lock()
	defer modelAccessSeedMu.Unlock()
	seeded, err := canvasstore.ModelAccessSeeded(ctx, key)
	if err != nil {
		log.Printf("canvas models: seed check provider=%s: %v", key, err)
		return pc
	}
	if seeded {
		return pc
	}
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		log.Printf("canvas models: seed load provider=%s: %v", key, err)
		return pc
	}
	cur, ok := cfg.ACP.Providers[key]
	if !ok {
		return pc
	}
	result := pc
	if cur.ModelAccess == "all" && len(cur.DisabledModels) == 0 {
		cur.ModelAccess = "allowlist"
		cur.EnabledModels = []string{seedModelID(cur.DefaultModel, raw)}
		cfg.ACP.Providers[key] = cur
		if _, err := canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg}); err != nil {
			log.Printf("canvas models: seed save provider=%s: %v", key, err)
			return pc
		}
		result = cur
	}
	if err := canvasstore.MarkModelAccessSeeded(ctx, key); err != nil {
		log.Printf("canvas models: seed mark provider=%s: %v", key, err)
	}
	return result
}

// seedModelID prefers the configured default model when it exists in raw
// (case-insensitive, trimmed); otherwise it falls back to the first model.
func seedModelID(defaultModel string, raw []ModelInfo) string {
	want := strings.TrimSpace(defaultModel)
	if want != "" {
		for _, m := range raw {
			if strings.EqualFold(strings.TrimSpace(m.ID), want) {
				return m.ID
			}
		}
	}
	return raw[0].ID
}
