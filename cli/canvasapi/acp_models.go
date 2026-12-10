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
	modelCacheTTL = 10 * time.Minute
	// modelListProbeTimeout is generous on purpose: a cold CLI start on Windows
	// (`opencode models`, `cursor-agent models`, `agy models`) can take well over
	// 8 s, and a timeout must never blank the model picker.
	modelListProbeTimeout = 15 * time.Second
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
	if len(models) == 0 {
		return
	}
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

// listModelsProbe is the provider probe ListModels reads. Tests swap it to
// simulate a failing probe without shelling out to a real CLI.
//
//nolint:gochecknoglobals // test seam: ListModels reads it, tests replace it.
var listModelsProbe = rawModelsForProvider

// ListModels returns the model picker list for a provider. Disabled models are
// filtered. A failed probe still yields the stale cache entry or the static
// fallback catalog with no error: the picker must never go blank because a
// transient CLI timeout, a cancelled probe, or a missing binary raced it.
func ListModels(ctx context.Context, provider string) ([]ModelInfo, error) {
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return nil, err
	}
	if id, inst, ok := resolveAgentInstance(cfg, provider); ok {
		return listAgentInstanceModels(ctx, id, inst, cfg)
	}
	if ensErr := ensureProviderEnabled(ctx, provider); ensErr != nil {
		return nil, ensErr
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
	raw, probeErr := listModelsProbe(ctx, prov, pc)
	if probeErr != nil {
		if len(raw) == 0 {
			return nil, probeErr
		}
		log.Printf("canvas models: provider=%s probe failed, using %d cached/fallback models: %v",
			p, len(raw), probeErr)
	}
	raw = usableModels(prov, raw)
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

// usableModels deduplicates model IDs (case-insensitive, first occurrence wins,
// order preserved) and falls back to the provider's static catalog when the
// probe produced nothing usable, so the picker never renders an empty list.
func usableModels(provider canvasacp.Provider, raw []ModelInfo) []ModelInfo {
	seen := make(map[string]bool, len(raw))
	out := make([]ModelInfo, 0, len(raw))
	for _, m := range raw {
		id := strings.TrimSpace(m.ID)
		if id == "" {
			continue
		}
		key := strings.ToLower(id)
		if seen[key] {
			continue
		}
		seen[key] = true
		m.ID = id
		if strings.TrimSpace(m.Label) == "" {
			m.Label = id
		}
		out = append(out, m)
	}
	if len(out) > 0 {
		return out
	}
	return fallbackModelsFor(provider)
}

// modelAccessSeedMu serializes the one-time allowlist seed. ListModels runs in
// parallel per provider and every seed rewrites the shared canvas config, so
// without the lock concurrent read-modify-writes would drop each other's updates.
//
//nolint:gochecknoglobals // the allowlist seed lock is intentionally process-wide and mutex-guarded.
var modelAccessSeedMu sync.Mutex

// markModelAccessSeededFor marks every provider of a just-saved config as
// seeded. A config write is the user's explicit model access decision (for
// example Settings "Enable all"), so a later ListModels call must never seed
// that provider again and collapse the choice down to a single model.
func markModelAccessSeededFor(providers map[string]canvasstore.ACPProviderConfig) {
	if len(providers) == 0 {
		return
	}
	keys := make([]string, 0, len(providers))
	for key := range providers {
		keys = append(keys, key)
	}
	if err := canvasstore.MarkAllModelAccessSeeded(background(), keys); err != nil {
		log.Printf("canvas models: seed mark for saved providers: %v", err)
	}
}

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
