// Subagent target addressing for the `subagent_run` MCP tool.
//
// A host agent addresses a cross-provider target as
// "<instance-or-provider>[:<model>]" — "vibe", "vibe:devstral-2", or
// "opencode:opencode-go/deepseek-v4-flash". This file parses such a target,
// rejects unusable ones before a session starts (unknown id, disabled target,
// missing binary, model outside the target's known list), and lists the targets
// an agent may address so a typo becomes a suggestion instead of a late,
// confusing failure.
package canvasapi

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

// Subagent error codes carried by SubagentError.Code and
// SubagentRunOut.ErrorCode. They are stable machine codes: a host agent can
// branch on them instead of parsing messages.
const (
	// SubagentErrorNotFound is an unknown target or an unknown model.
	SubagentErrorNotFound = "not_found"
	// SubagentErrorUnhealthy is a target that is disabled or cannot launch.
	SubagentErrorUnhealthy = "unhealthy"
	// SubagentErrorDeniedByRole is an agent rejected by the role allowlist.
	SubagentErrorDeniedByRole = "denied_by_role"
	// SubagentErrorDeniedByAccess is a write agent under a read-only parent.
	SubagentErrorDeniedByAccess = "denied_by_access"
	// SubagentErrorDepthLimit is a run past the recursion cap.
	SubagentErrorDepthLimit = "depth_limit"
)

const (
	// maxSubagentSuggestions caps the "did you mean" list of an error.
	maxSubagentSuggestions = 3
	// subagentSuggestDistance bounds how far a suggested id may be from the
	// requested one before it stops being useful.
	subagentSuggestDistance = 8
	// subagentModelSampleSize caps how many known models an error lists.
	subagentModelSampleSize = 5
)

// SubagentError is a typed subagent_run rejection: a stable machine code, a
// message that names the fix, and up to three suggestions for a typo.
type SubagentError struct {
	// Code is one of the SubagentError* codes.
	Code string `json:"code"`
	// Message is the human-readable explanation, including the fix hint.
	Message string `json:"message"`
	// Suggestions lists close alternatives the caller probably meant.
	Suggestions []string `json:"suggestions,omitempty"`
}

// Error implements error.
func (e *SubagentError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// SubagentTarget is one addressable subagent_run target: a built-in ACP
// provider or a named agent instance, with its health and known model ids.
type SubagentTarget struct {
	ID           string   `json:"id"`
	Driver       string   `json:"driver"`
	DisplayName  string   `json:"display_name"`
	DefaultModel string   `json:"default_model,omitempty"`
	Models       []string `json:"models"`
	Enabled      bool     `json:"enabled"`
	Healthy      bool     `json:"healthy"`
	// Reason explains why a target is unhealthy: "disabled", "binary missing",
	// "not logged in" or "quota critical". It is empty when the target is
	// healthy.
	Reason string `json:"reason,omitempty"`
}

// subagentTargetSpec is the resolved configuration of one addressable target.
type subagentTargetSpec struct {
	ID           string
	Driver       string
	DisplayName  string
	Binary       string
	DefaultModel string
	Models       []string
	Enabled      bool
	// Instance marks a named agent instance rather than a built-in provider.
	Instance bool
	// FreeForm marks a target that accepts any model id, so a model can never
	// be validated against a list.
	FreeForm bool
}

// subagentBinaryInstalled reports whether a target's launch binary resolves,
// plus the reason it does not. It is a package-level seam so tests can simulate
// a missing CLI without touching PATH.
//
//nolint:gochecknoglobals // test seam: target health reads it.
var subagentBinaryInstalled = func(bin string, provider canvasacp.Provider) (bool, string) {
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		return true, ""
	}
	if strings.TrimSpace(bin) == "" {
		return false, "no binary or command is configured"
	}
	_, _, installed := resolveProviderBinary(exec.OSRunner{}, provider, bin, defaultProviderVersionDeps())
	if installed {
		return true, ""
	}
	return false, fmt.Sprintf("binary %q is not on PATH", strings.TrimSpace(bin))
}

// subagentProviderAuthStatuses reports the cached provider auth state for
// target health: CheckProviderAuth with force=false serves the 30s cache, so
// the listing stays cheap. It is a seam so tests can simulate logged-out
// providers (or an unknown auth state) without spawning CLIs. ok=false means
// "unknown", which fails open to healthy.
//
//nolint:gochecknoglobals // test seam: target health reads it.
var subagentProviderAuthStatuses = func(ctx context.Context) ([]ProviderAuthStatus, bool) {
	statuses, err := CheckProviderAuth(ctx, false)
	if err != nil || len(statuses) == 0 {
		return nil, false
	}
	return statuses, true
}

// subagentQuotaSnapshot returns the cached quota providers for target health.
// It never probes: an empty cache simply means "unknown", which fails open to
// healthy. It is a seam so tests can simulate exhausted quota.
//
//nolint:gochecknoglobals // test seam: target health reads it.
var subagentQuotaSnapshot = func(ctx context.Context) []QuotaProvider {
	_, _, cached := defaultUsageCache.snapshot(false)
	return cached
}

// subagentTargetAuthHealthy reports whether a target's provider is logged in.
// Providers missing from the auth state (unprobed drivers, agent instances on
// an exec driver) are unknown and fail open to healthy.
func subagentTargetAuthHealthy(ctx context.Context, spec subagentTargetSpec) bool {
	statuses, ok := subagentProviderAuthStatuses(ctx)
	if !ok {
		return true
	}
	byID := make(map[string]ProviderAuthStatus, len(statuses))
	for _, st := range statuses {
		if id := strings.ToLower(strings.TrimSpace(st.Provider)); id != "" {
			byID[id] = st
		}
	}
	for _, key := range []string{spec.ID, spec.Driver} {
		if id := strings.ToLower(strings.TrimSpace(key)); id != "" {
			if st, found := byID[id]; found {
				return st.Authenticated
			}
		}
	}
	return true
}

// subagentTargetQuotaCritical reports whether a target's quota is exhausted:
// any window of a matching supported, fresh quota provider at the critical
// alert level (see quotaAlertLevel). Unmapped providers, missing snapshots,
// stale windows and expired quota credentials fail open to not-critical: the
// auth check covers login state separately.
func subagentTargetQuotaCritical(ctx context.Context, spec subagentTargetSpec) bool {
	quota := subagentQuotaSnapshot(ctx)
	if len(quota) == 0 {
		return false
	}
	byID := make(map[string]QuotaProvider, len(quota))
	for _, q := range quota {
		if id := strings.ToLower(strings.TrimSpace(q.ID)); id != "" {
			byID[id] = q
		}
	}
	key := strings.ToLower(strings.TrimSpace(spec.Driver))
	if key == "" {
		key = strings.ToLower(strings.TrimSpace(spec.ID))
	}
	for _, id := range canvasstore.QuotaProviderIDsFor(key, spec.DefaultModel) {
		q, ok := byID[strings.ToLower(strings.TrimSpace(id))]
		if !ok || !q.Supported || q.Stale || q.AuthExpired {
			continue
		}
		for _, w := range q.Windows {
			if level, _ := quotaAlertLevel(w.PercentLeft); level == "critical" {
				return true
			}
		}
	}
	return false
}

// subagentTargetHealth is the single source of truth for target health: the
// listing, the pool picker and the usability errors all read it, so a target
// the pool skips is also reported unhealthy. reason is "" when healthy, else
// "disabled", "binary missing", "not logged in" or "quota critical".
// binaryDetail carries the binary seam's explanation for error messages.
func subagentTargetHealth(
	ctx context.Context,
	spec subagentTargetSpec,
) (healthy bool, reason string, binaryDetail string) {
	if !spec.Enabled {
		return false, "disabled", ""
	}
	bin, provider := subagentLaunchBinary(spec)
	if ok, detail := subagentBinaryInstalled(bin, provider); !ok {
		return false, "binary missing", detail
	}
	if !subagentTargetAuthHealthy(ctx, spec) {
		return false, "not logged in", ""
	}
	if subagentTargetQuotaCritical(ctx, spec) {
		return false, "quota critical", ""
	}
	return true, "", ""
}

// SubagentTargets lists the targets a subagent run may address: the built-in
// ACP providers from the config, then the effective agent instances. It reports
// health and model ids but never starts a session or probes a provider CLI.
func SubagentTargets(ctx context.Context) []SubagentTarget {
	cfg := subagentConfig(ctx)
	specs := subagentTargetSpecs(cfg)
	out := make([]SubagentTarget, 0, len(specs))
	for _, spec := range specs {
		healthy, reason, _ := subagentTargetHealth(ctx, spec)
		models := subagentKnownModels(ctx, cfg, spec)
		if len(models) == 0 {
			models = []string{}
			if spec.DefaultModel != "" {
				models = []string{spec.DefaultModel}
			}
		}
		out = append(out, SubagentTarget{
			ID:           spec.ID,
			Driver:       spec.Driver,
			DisplayName:  subagentTargetDisplayName(spec),
			DefaultModel: spec.DefaultModel,
			Models:       models,
			Enabled:      spec.Enabled,
			Healthy:      healthy,
			Reason:       reason,
		})
	}
	return out
}

// subagentTargetDisplayName falls back to the id when a target has no label.
func subagentTargetDisplayName(spec subagentTargetSpec) string {
	if name := strings.TrimSpace(spec.DisplayName); name != "" {
		return name
	}
	return spec.ID
}

// resolveSubagentTargetTarget parses and validates one target, returning the
// provider (the target id) and the model a run must use. A target naming a
// model always validates that model; a target that only names an instance takes
// the instance default.
func resolveSubagentTargetTarget(
	ctx context.Context,
	target string,
) (string, string, *SubagentError) {
	cfg := subagentConfig(ctx)
	specs := subagentTargetSpecs(cfg)
	index := subagentSpecIndex(specs)

	spec, model, explicitModel, serr := parseSubagentTarget(subagentTargetRegistry(specs), index, target)
	if serr != nil {
		return "", "", serr
	}
	if serr := subagentTargetUsable(ctx, spec); serr != nil {
		return "", "", serr
	}
	provider, model := resolveQueueProviderAndModel(ctx, spec.ID, model)
	if explicitModel {
		if serr := validateSubagentModel(ctx, cfg, spec, model); serr != nil {
			return "", "", serr
		}
	}
	return provider, model, nil
}

// parseSubagentTarget splits a target with the instance registry, which knows
// every instance id, driver name and default model, and reports whether the
// caller named a model explicitly.
func parseSubagentTarget(
	reg *canvasacp.InstanceRegistry,
	index map[string]subagentTargetSpec,
	target string,
) (subagentTargetSpec, string, bool, *SubagentError) {
	clean := strings.TrimSpace(target)
	if clean == "" {
		return subagentTargetSpec{}, "", false,
			&SubagentError{Code: SubagentErrorNotFound, Message: "fabrik: subagent target is required"}
	}
	inst, model, err := reg.ResolveTarget(clean)
	if err != nil {
		// A disabled target still resolves to its spec so the caller reports
		// "unhealthy" with the fix hint instead of "unknown target".
		if spec, ok := disabledSubagentTarget(index, clean); ok {
			return spec, "", false, nil
		}
		return subagentTargetSpec{}, "", false, subagentTargetNotFound(reg, clean)
	}
	spec, ok := index[strings.ToLower(strings.TrimSpace(inst.ID))]
	if !ok {
		spec = subagentInstanceSpec(inst.ID, canvasstore.ProviderInstanceConfig{
			ID: inst.ID, Driver: inst.Driver, DisplayName: inst.DisplayName,
			BinaryPath: inst.BinaryPath, DefaultModel: inst.DefaultModel,
			Models: inst.Models, Enabled: inst.Enabled,
		})
	}
	explicitModel := strings.TrimSpace(model) != "" &&
		!strings.EqualFold(model, strings.TrimSpace(inst.DefaultModel))
	return spec, model, explicitModel, nil
}

// disabledSubagentTarget finds the spec of a disabled target named exactly or
// as the prefix of "id:model".
func disabledSubagentTarget(
	index map[string]subagentTargetSpec,
	target string,
) (subagentTargetSpec, bool) {
	clean := strings.ToLower(strings.TrimSpace(target))
	if spec, ok := index[clean]; ok && !spec.Enabled {
		return spec, true
	}
	if prefix, _, found := strings.Cut(clean, ":"); found {
		if spec, ok := index[strings.TrimSpace(prefix)]; ok && !spec.Enabled {
			return spec, true
		}
	}
	return subagentTargetSpec{}, false
}

// subagentTargetNotFound builds the not_found error for an unknown target.
func subagentTargetNotFound(reg *canvasacp.InstanceRegistry, target string) *SubagentError {
	suggestions := reg.Suggest(target, maxSubagentSuggestions)
	msg := fmt.Sprintf(
		"fabrik: unknown subagent target %q (want an agent instance id, "+
			"opencode|cursor|antigravity|claude|acp, optionally \":<model>\")", target)
	if len(suggestions) > 0 {
		msg += "; did you mean " + strings.Join(suggestions, ", ") + "?"
	}
	return &SubagentError{Code: SubagentErrorNotFound, Message: msg, Suggestions: suggestions}
}

// subagentTargetUsable rejects a target that cannot start a session: disabled
// in config, launched by a missing binary, not logged in, or quota-critical.
// The messages name the fix; the machine-readable reason lives on
// SubagentTarget.Reason via the shared subagentTargetHealth.
func subagentTargetUsable(ctx context.Context, spec subagentTargetSpec) *SubagentError {
	healthy, reason, binaryDetail := subagentTargetHealth(ctx, spec)
	if healthy {
		return nil
	}
	switch reason {
	case "not logged in":
		return &SubagentError{
			Code: SubagentErrorUnhealthy,
			Message: fmt.Sprintf(
				"fabrik: subagent target %q is not logged in; log in so subagent runs can start",
				spec.ID),
		}
	case "quota critical":
		return &SubagentError{
			Code: SubagentErrorUnhealthy,
			Message: fmt.Sprintf(
				"fabrik: subagent target %q is quota-critical; wait for the quota window to reset or pick another target",
				spec.ID),
		}
	case "binary missing":
		return &SubagentError{
			Code: SubagentErrorUnhealthy,
			Message: fmt.Sprintf(
				"fabrik: subagent target %q cannot start: %s; "+
					"install the CLI or set its path in Canvas config", spec.ID, binaryDetail),
		}
	default:
		bin, provider := subagentLaunchBinary(spec)
		hint := "enable it under ACP instances or providers in Canvas config"
		if bin != "" {
			if ok, _ := subagentBinaryInstalled(bin, provider); !ok {
				hint = fmt.Sprintf("install %q or set its path in Canvas config", bin)
			}
		}
		return &SubagentError{
			Code:    SubagentErrorUnhealthy,
			Message: fmt.Sprintf("fabrik: subagent target %q is disabled; %s", spec.ID, hint),
		}
	}
}

// validateSubagentModel rejects a model outside the target's known model list.
// A target without a known list (free-form drivers, providers whose list cannot
// be fetched) accepts any model id.
func validateSubagentModel(
	ctx context.Context,
	cfg canvasstore.CanvasConfig,
	spec subagentTargetSpec,
	model string,
) *SubagentError {
	want := strings.TrimSpace(model)
	if want == "" {
		return nil
	}
	known := subagentKnownModels(ctx, cfg, spec)
	if len(known) == 0 {
		return nil
	}
	for _, id := range known {
		if strings.EqualFold(id, want) {
			return nil
		}
	}
	suggestions := closestModelIDs(want, known, maxSubagentSuggestions)
	msg := fmt.Sprintf("fabrik: model %q is not available on %q (known: %s)",
		want, spec.ID, subagentModelSample(known))
	if len(suggestions) > 0 {
		msg += "; did you mean " + strings.Join(suggestions, ", ") + "?"
	}
	return &SubagentError{Code: SubagentErrorNotFound, Message: msg, Suggestions: suggestions}
}

// subagentKnownModels returns the model ids a target declares, without starting
// a session: the instance's configured models, else the provider's configured
// allowlist, else its cached model list. An empty result means "unknown", which
// lets validation pass instead of rejecting a working model.
func subagentKnownModels(
	ctx context.Context,
	cfg canvasstore.CanvasConfig,
	spec subagentTargetSpec,
) []string {
	if spec.FreeForm {
		return nil
	}
	if len(spec.Models) > 0 {
		return append([]string(nil), spec.Models...)
	}
	provider, err := canvasacp.NormalizeProvider(spec.Driver)
	if err != nil {
		return nil
	}
	pc, ok := cfg.ACP.Providers[string(provider)]
	if !ok {
		return nil
	}
	if strings.EqualFold(strings.TrimSpace(pc.ModelAccess), "allowlist") && len(pc.EnabledModels) > 0 {
		return trimmedModelIDs(pc.EnabledModels)
	}
	models, ok := cachedSubagentModels(provider, pc)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(models))
	for _, m := range models {
		if id := strings.TrimSpace(m.ID); id != "" && pc.IsModelEnabled(id) {
			out = append(out, id)
		}
	}
	return out
}

// cachedSubagentModels reads a provider's cached model list without probing the
// CLI, so validation and the read-only listing stay fast.
func cachedSubagentModels(
	provider canvasacp.Provider,
	pc canvasstore.ACPProviderConfig,
) ([]ModelInfo, bool) {
	fresh, hasFresh, stale, hasStale := defaultModelCache.getFreshOrStale(subagentModelCacheKey(provider, pc))
	switch {
	case hasFresh:
		return fresh, true
	case hasStale:
		return stale, true
	default:
		return nil, false
	}
}

// subagentModelCacheKey is the model cache key rawModelsForProvider uses.
func subagentModelCacheKey(provider canvasacp.Provider, pc canvasstore.ACPProviderConfig) string {
	return string(provider) + "|" + strings.TrimSpace(pc.BinaryPath)
}

// subagentModelSample renders up to five known model ids for an error message.
func subagentModelSample(known []string) string {
	sample := known
	if len(sample) > subagentModelSampleSize {
		sample = sample[:subagentModelSampleSize]
	}
	out := strings.Join(sample, ", ")
	if len(known) > subagentModelSampleSize {
		out += ", …"
	}
	return out
}

// closestModelIDs ranks known model ids by edit distance and returns up to n of
// the closest, so a typo comes back with the ids the caller probably meant.
func closestModelIDs(want string, known []string, n int) []string {
	query := strings.ToLower(strings.TrimSpace(want))
	if query == "" || n <= 0 {
		return nil
	}
	type candidate struct {
		id   string
		dist int
	}
	ranked := make([]candidate, 0, len(known))
	for _, raw := range known {
		clean := strings.TrimSpace(raw)
		if clean == "" {
			continue
		}
		dist := subagentEditDistance(query, strings.ToLower(clean))
		if dist > subagentSuggestDistance {
			continue
		}
		ranked = append(ranked, candidate{id: clean, dist: dist})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].dist != ranked[j].dist {
			return ranked[i].dist < ranked[j].dist
		}
		return ranked[i].id < ranked[j].id
	})
	if len(ranked) > n {
		ranked = ranked[:n]
	}
	out := make([]string, 0, len(ranked))
	for _, c := range ranked {
		out = append(out, c.id)
	}
	return out
}

// subagentEditDistance is the Levenshtein distance between a and b in runes.
func subagentEditDistance(a, b string) int {
	ar, br := []rune(a), []rune(b)
	if len(ar) == 0 {
		return len(br)
	}
	prev := make([]int, len(br)+1)
	cur := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		cur[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			cur[j] = subagentMin3(cur[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(br)]
}

// subagentMin3 returns the smallest of a, b and c.
func subagentMin3(a, b, c int) int {
	if b < a {
		a = b
	}
	if c < a {
		return c
	}
	return a
}

// subagentTargetSpecs lists the addressable targets: the built-in ACP providers
// the config carries, then the effective agent instances (stored ones win over
// the shipped defaults, so an instance id also shadows a provider id).
func subagentTargetSpecs(cfg canvasstore.CanvasConfig) []subagentTargetSpec {
	out := make([]subagentTargetSpec, 0, len(cfg.ACP.Providers)+2)
	index := make(map[string]int, len(cfg.ACP.Providers)+2)
	for _, provider := range []canvasacp.Provider{
		canvasacp.ProviderOpenCode, canvasacp.ProviderCursor, canvasacp.ProviderAntigravity,
		canvasacp.ProviderClaude, canvasacp.ProviderACP,
	} {
		pc, ok := cfg.ACP.Providers[string(provider)]
		if !ok {
			continue
		}
		index[strings.ToLower(string(provider))] = len(out)
		out = append(out, subagentTargetSpec{
			ID:           string(provider),
			Driver:       string(provider),
			DisplayName:  string(provider),
			Binary:       strings.TrimSpace(pc.BinaryPath),
			DefaultModel: strings.TrimSpace(pc.DefaultModel),
			Enabled:      pc.Enabled,
		})
	}
	instances := agentInstances(cfg)
	ids := make([]string, 0, len(instances))
	for id := range instances {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		spec := subagentInstanceSpec(id, instances[id])
		if at, ok := index[strings.ToLower(id)]; ok {
			out[at] = spec
			continue
		}
		index[strings.ToLower(id)] = len(out)
		out = append(out, spec)
	}
	return out
}

// subagentInstanceSpec describes one agent instance target.
func subagentInstanceSpec(id string, inst canvasstore.ProviderInstanceConfig) subagentTargetSpec {
	bin := strings.TrimSpace(inst.BinaryPath)
	if len(inst.Command) > 0 {
		if head := strings.TrimSpace(inst.Command[0]); head != "" {
			bin = head
		}
	}
	driver := strings.TrimSpace(inst.Driver)
	freeForm := true
	if provider, err := canvasacp.NormalizeInstanceDriver(driver); err == nil {
		freeForm = provider == canvasacp.Provider(canvasacp.DriverExec) || provider == canvasacp.ProviderACP
	}
	return subagentTargetSpec{
		ID:           id,
		Driver:       driver,
		DisplayName:  strings.TrimSpace(inst.DisplayName),
		Binary:       bin,
		DefaultModel: strings.TrimSpace(inst.DefaultModel),
		Models:       trimmedModelIDs(inst.Models),
		Enabled:      inst.Enabled,
		Instance:     true,
		FreeForm:     freeForm,
	}
}

// subagentSpecIndex maps lowercased target ids to their spec.
func subagentSpecIndex(specs []subagentTargetSpec) map[string]subagentTargetSpec {
	out := make(map[string]subagentTargetSpec, len(specs))
	for _, spec := range specs {
		out[strings.ToLower(spec.ID)] = spec
	}
	return out
}

// subagentSpecForProvider resolves a provider argument (an instance id, an
// "acp:"/"exec:" prefixed id, or a driver name) to its target spec.
func subagentSpecForProvider(cfg canvasstore.CanvasConfig, provider string) (subagentTargetSpec, bool) {
	specs := subagentTargetSpecs(cfg)
	index := subagentSpecIndex(specs)
	if spec, ok := index[strings.ToLower(strings.TrimSpace(provider))]; ok {
		return spec, true
	}
	id, inst, ok := resolveAgentInstance(cfg, provider)
	if !ok {
		return subagentTargetSpec{}, false
	}
	if spec, found := index[strings.ToLower(strings.TrimSpace(id))]; found {
		return spec, true
	}
	return subagentInstanceSpec(id, inst), true
}

// subagentTargetRegistry indexes the specs as provider instances so target
// splitting ("id:model") and "did you mean" suggestions follow the instance
// registry rules exactly.
func subagentTargetRegistry(specs []subagentTargetSpec) *canvasacp.InstanceRegistry {
	instances := make(map[string]canvasacp.ProviderInstanceConfig, len(specs))
	for _, spec := range specs {
		instances[spec.ID] = canvasacp.ProviderInstanceConfig{
			ID:           spec.ID,
			Driver:       spec.Driver,
			DisplayName:  spec.DisplayName,
			BinaryPath:   spec.Binary,
			DefaultModel: spec.DefaultModel,
			Models:       append([]string(nil), spec.Models...),
			Enabled:      spec.Enabled,
		}
	}
	return canvasacp.NewInstanceRegistry(instances)
}

// subagentLaunchBinary is the binary a target launches and the driver it speaks,
// which is what a health check needs.
func subagentLaunchBinary(spec subagentTargetSpec) (string, canvasacp.Provider) {
	if spec.Instance {
		provider, err := canvasacp.NormalizeInstanceDriver(spec.Driver)
		if err != nil {
			provider = canvasacp.Provider(canvasacp.DriverExec)
		}
		return strings.TrimSpace(spec.Binary), provider
	}
	provider, err := canvasacp.NormalizeProvider(spec.Driver)
	if err != nil {
		provider = canvasacp.ProviderOpenCode
	}
	bin := strings.TrimSpace(spec.Binary)
	if bin == "" {
		bin = binaryFor(provider)
	}
	return bin, provider
}

// trimmedModelIDs trims, drops empties and deduplicates model ids in order.
func trimmedModelIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, raw := range ids {
		clean := strings.TrimSpace(raw)
		if clean == "" {
			continue
		}
		key := strings.ToLower(clean)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, clean)
	}
	return out
}
