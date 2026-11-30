package canvasapi

import (
	"context"
	"fmt"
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
	models    []ModelInfo
	fetchedAt time.Time
}

type modelCacheStore struct {
	mu      sync.Mutex
	entries map[string]cachedModelList
}

var defaultModelCache = &modelCacheStore{
	entries: map[string]cachedModelList{},
}

func (c *modelCacheStore) clear() {
	c.mu.Lock()
	c.entries = map[string]cachedModelList{}
	c.mu.Unlock()
}

func (c *modelCacheStore) getFreshOrStale(key string) (fresh []ModelInfo, hasFresh bool, stale []ModelInfo, hasStale bool) {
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

func rawModelsForProvider(ctx context.Context, provider canvasacp.Provider, pc canvasstore.ACPProviderConfig) ([]ModelInfo, error) {
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		fake := canvasacp.NewFakeProvider(provider, canvasacp.DefaultFakeModels...)
		return fake.ListModels(ctx)
	}
	cacheKey := string(provider) + "|" + strings.TrimSpace(pc.BinaryPath)
	if fresh, ok, stale, hasStale := defaultModelCache.getFreshOrStale(cacheKey); ok {
		return fresh, nil
	} else {
		opts := acpAdapterOptions(pc)
		var prov canvasacp.ACPProvider
		switch provider {
		case canvasacp.ProviderCursor:
			prov = canvasacp.NewCursorAdapterWithOptions(nil, opts)
		case canvasacp.ProviderAntigravity:
			prov = canvasacp.NewAntigravityAdapterWithOptions(nil, opts)
		case canvasacp.ProviderClaude:
			prov = canvasacp.NewClaudeAdapterWithOptions(nil, opts)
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
}

func fallbackModelsFor(provider canvasacp.Provider) []ModelInfo {
	switch provider {
	case canvasacp.ProviderCursor:
		return append([]ModelInfo(nil), canvasacp.DefaultCursorModels...)
	case canvasacp.ProviderAntigravity:
		return append([]ModelInfo(nil), canvasacp.DefaultAntigravityModels...)
	case canvasacp.ProviderClaude:
		return append([]ModelInfo(nil), canvasacp.DefaultClaudeModels...)
	default:
		return append([]ModelInfo(nil), canvasacp.DefaultOpenCodeModels...)
	}
}

// ListModels returns the model picker list for a provider. Missing binaries
// yield the static fallback list with no error; disabled models are filtered.
func ListModels(provider string) ([]ModelInfo, error) {
	if err := ensureProviderEnabled(provider); err != nil {
		return nil, err
	}
	cfg, err := canvasstore.GetCanvasConfig(background())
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
	raw, err := rawModelsForProvider(context.Background(), prov, pc)
	if err != nil {
		return nil, err
	}
	out := []ModelInfo{}
	for _, m := range raw {
		if pc.IsModelEnabled(m.ID) {
			out = append(out, m)
		}
	}
	return out, nil
}
