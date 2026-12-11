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
	"sync/atomic"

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
	for _, raw := range cfg.Build.SubagentPool {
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
	start := int(subagentPoolCursor.Add(1)-1) % len(pool)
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
		if subagentTargetUsable(spec) != nil {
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
	if serr := subagentTargetUsable(spec); serr != nil {
		return "", "", serr
	}
	provider, model := resolveQueueProviderAndModel(ctx, spec.ID, model)
	return provider, model, nil
}
