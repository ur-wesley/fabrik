// Cross-provider subagent pool for the `subagent_run` MCP tool.
//
// A host agent that delegates work without naming a target ("use subagents")
// should not silently stay on its own provider. The configured
// Build.SubagentPool lists ordered `"<id>[:<model>]"` targets the host rotates
// over before falling back to the parent provider, so parallel runs spread
// across providers instead of piling onto one.
package canvasapi

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// subagentPoolCursor is the process-wide round-robin position. Parallel
// `subagent_run` calls each advance it, so consecutive picks spread across the
// pool instead of all landing on the first healthy entry.
//
//nolint:gochecknoglobals // process-wide cursor, atomic and read-only outside Add/Store.
var subagentPoolCursor atomic.Uint64

// resetSubagentPoolCursorForTest rewinds the round-robin cursor so pool tests
// start from a deterministic position.
func resetSubagentPoolCursorForTest() {
	subagentPoolCursor.Store(0)
}

// effectiveSubagentPool returns the pool pickPoolTarget rotates over: the
// configured Build.SubagentPool when it names at least one target. Otherwise,
// when Build.PreferCrossProvider is true, it auto-fills from the bare ids of
// all enabled and healthy SubagentTargets whose driver and id differ from
// parentProvider, in SubagentTargets order (each entry takes the target
// default model). It is empty when the pool is unconfigured and cross-provider
// auto-fill is off (or nothing else is healthy), in which case the caller
// falls back to the parent provider.
func effectiveSubagentPool(
	ctx context.Context,
	cfg canvasstore.CanvasConfig,
	parentProvider string,
) []string {
	for _, raw := range cfg.Build.SubagentPool {
		if strings.TrimSpace(raw) != "" {
			return cfg.Build.SubagentPool
		}
	}
	if !cfg.Build.PreferCrossProvider {
		return nil
	}
	parent := strings.ToLower(strings.TrimSpace(parentProvider))
	var out []string
	for _, target := range SubagentTargets(ctx) {
		if !target.Enabled || !target.Healthy {
			continue
		}
		if parent != "" &&
			(strings.EqualFold(target.Driver, parent) || strings.EqualFold(target.ID, parent)) {
			continue
		}
		if id := strings.TrimSpace(target.ID); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// effectivePoolCacheTTL bounds how long hydrateHandle trusts a computed pool:
// the auto-fill path reads cached auth (30s), a cached quota snapshot and
// cached model lists, but a cold auth cache would otherwise spawn one CLI
// probe per provider on every chat turn.
const effectivePoolCacheTTL = 30 * time.Second

// effectivePoolCache memoizes the effective subagent pool per process so
// hydrateHandle (every chat turn) stays cheap.
//
//nolint:gochecknoglobals // process-wide 30s cache, mutex-guarded.
var effectivePoolCache = struct {
	sync.Mutex
	at   time.Time
	key  string
	pool []string
}{}

// resetEffectivePoolCacheForTest drops the memoized pool so pool tests start
// from a deterministic state.
func resetEffectivePoolCacheForTest() {
	effectivePoolCache.Lock()
	effectivePoolCache.at = time.Time{}
	effectivePoolCache.key = ""
	effectivePoolCache.pool = nil
	effectivePoolCache.Unlock()
}

// cachedEffectiveSubagentPool is effectiveSubagentPool memoized per process for
// 30s, keyed by the pool config and parent provider. Health staleness is
// bounded by the TTL: a login/logout inside the window takes effect on the
// next turn after it expires.
func cachedEffectiveSubagentPool(
	ctx context.Context,
	cfg canvasstore.CanvasConfig,
	parentProvider string,
) []string {
	key := strings.Join([]string{
		strings.ToLower(strings.Join(trimmedPoolIDs(cfg.Build.SubagentPool), ",")),
		strings.ToLower(strings.TrimSpace(parentProvider)),
		preferCrossProviderFlag(cfg),
	}, "\x00")
	effectivePoolCache.Lock()
	if !effectivePoolCache.at.IsZero() &&
		time.Since(effectivePoolCache.at) < effectivePoolCacheTTL &&
		effectivePoolCache.key == key {
		out := append([]string(nil), effectivePoolCache.pool...)
		effectivePoolCache.Unlock()
		return out
	}
	effectivePoolCache.Unlock()
	pool := effectiveSubagentPool(ctx, cfg, parentProvider)
	effectivePoolCache.Lock()
	effectivePoolCache.at = time.Now()
	effectivePoolCache.key = key
	effectivePoolCache.pool = append([]string(nil), pool...)
	effectivePoolCache.Unlock()
	return pool
}

// trimmedPoolIDs drops blank pool entries for the cache key.
func trimmedPoolIDs(pool []string) []string {
	out := make([]string, 0, len(pool))
	for _, raw := range pool {
		if clean := strings.TrimSpace(raw); clean != "" {
			out = append(out, clean)
		}
	}
	return out
}

// preferCrossProviderFlag renders Build.PreferCrossProvider for the cache key.
func preferCrossProviderFlag(cfg canvasstore.CanvasConfig) string {
	if cfg.Build.PreferCrossProvider {
		return "1"
	}
	return "0"
}

// pickPoolTarget returns the next healthy pool entry for a run without an
// explicit target. It scans forward from the round-robin cursor and takes the
// first entry that parses, is not excluded, survives the cross-provider filter
// and is usable (enabled, binary installed). The cursor advances past the
// picked entry so consecutive calls spread across eligible entries. It reports
// false when the pool is empty or every entry is excluded/unhealthy, in which
// case the caller falls back to the existing parent-provider behaviour.
func pickPoolTarget(
	ctx context.Context,
	cfg canvasstore.CanvasConfig,
	parentProvider string,
	exclude map[string]bool,
) (target string, ok bool) {
	pool := make([]string, 0, len(cfg.Build.SubagentPool))
	for _, raw := range effectiveSubagentPool(ctx, cfg, parentProvider) {
		if entry := strings.TrimSpace(raw); entry != "" {
			pool = append(pool, entry)
		}
	}
	if len(pool) == 0 {
		return "", false
	}
	specs := subagentTargetSpecs(cfg)
	registry := subagentTargetRegistry(specs)
	index := subagentSpecIndex(specs)
	parent := strings.ToLower(strings.TrimSpace(parentProvider))
	//nolint:gosec // G115: remainder modulo len(pool) always fits in int.
	start := int((subagentPoolCursor.Add(1) - 1) % uint64(len(pool)))
	for offset := range pool {
		entry := pool[(start+offset)%len(pool)]
		spec, _, _, serr := parseSubagentTarget(registry, index, entry)
		if serr != nil {
			continue
		}
		if exclude[strings.ToLower(entry)] || exclude[strings.ToLower(spec.ID)] {
			continue
		}
		if cfg.Build.PreferCrossProvider && parent != "" &&
			strings.EqualFold(spec.Driver, parent) {
			continue
		}
		if healthy, _, _ := subagentTargetHealth(ctx, spec); !healthy {
			continue
		}
		// Advance the cursor past the picked entry so the next call starts
		// after it (the scan itself already consumed one tick above).
		subagentPoolCursor.Add(uint64(offset))
		return entry, true
	}
	return "", false
}

// resolveSubagentPoolTarget resolves one picked pool entry to the provider and
// model a run must use. The entry was already parsed and health-checked by
// pickPoolTarget; the model is taken as configured, never re-validated against
// a cached model list the operator did not ask about.
func resolveSubagentPoolTarget(
	ctx context.Context,
	cfg canvasstore.CanvasConfig,
	target string,
) (string, string, *SubagentError) {
	specs := subagentTargetSpecs(cfg)
	spec, model, _, serr := parseSubagentTarget(subagentTargetRegistry(specs), subagentSpecIndex(specs), target)
	if serr != nil {
		return "", "", serr
	}
	if serr := subagentTargetUsable(ctx, spec); serr != nil {
		return "", "", serr
	}
	provider, model := resolveQueueProviderAndModel(ctx, spec.ID, model)
	return provider, model, nil
}
