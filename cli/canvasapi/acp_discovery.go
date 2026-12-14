// Canvas ACP discovery and provider lifecycle for the global thinking-canvas sidecar.
package canvasapi

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/connectors"
	"github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/trimproxy"
)

// Public ACP type aliases: identical JSON shapes, no internal import needed
// by gui.
type (
	ModelInfo     = canvasacp.ModelInfo
	PatchEvent    = canvasacp.PatchEvent
	SessionHandle = canvasacp.SessionHandle
)

// ACP binary names on PATH.
const (
	OpenCodeBinary    = "opencode"
	CursorBinary      = "cursor-agent"
	AntigravityBinary = "agy"
	ClaudeBinary      = "claude"
)

// ACPDiscovery is one provider health card (spec 8.3 /acp route +
// acp-health shape). Missing binaries report Installed=false with the
// static fallback list — never an error.
type ACPDiscovery struct {
	Version          string                         `json:"version,omitempty"`
	ThinkingLevel    string                         `json:"thinking_level"`
	ConfiguredBinary string                         `json:"configured_binary,omitempty"`
	Error            string                         `json:"error,omitempty"`
	Provider         string                         `json:"provider"`
	DefaultModel     string                         `json:"default_model,omitempty"`
	Binary           string                         `json:"binary"`
	ModelAccess      string                         `json:"model_access"`
	AvailableModels  []ModelInfo                    `json:"available_models"`
	TotalModelsCount int                            `json:"total_models_count"`
	ModelsCount      int                            `json:"models_count"`
	Capabilities     canvasacp.ProviderCapabilities `json:"capabilities"`
	ThinkingEnabled  bool                           `json:"thinking_enabled"`
	Installed        bool                           `json:"installed"`
	IsDefault        bool                           `json:"is_default"`
	Fallback         bool                           `json:"fallback"`
	Enabled          bool                           `json:"enabled"`
}

type acpAdapterRegistry struct {
	openCode    *canvasacp.OpenCodeAdapter
	cursor      *canvasacp.CursorAdapter
	antigravity *canvasacp.AntigravityAdapter
	claude      *canvasacp.ClaudeAdapter
	acp         *canvasacp.StdioACPAdapter
	// instances caches one adapter per named agent instance, keyed by the
	// lowercased instance id.
	instances map[string]canvasacp.ACPProvider
	mu        sync.Mutex
}

//nolint:gochecknoglobals // provider adapters are intentionally cached process-wide.
var defaultACPRegistry = &acpAdapterRegistry{}

func (r *acpAdapterRegistry) refresh(cfg canvasstore.CanvasConfig) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.instances = buildInstanceAdapters(cfg)
	for _, p := range []canvasacp.Provider{
		canvasacp.ProviderOpenCode, canvasacp.ProviderCursor,
		canvasacp.ProviderAntigravity, canvasacp.ProviderClaude,
		canvasacp.ProviderACP,
	} {
		pc, ok := cfg.ACP.Providers[string(p)]
		if !ok {
			continue
		}
		opts := acpAdapterOptions(p, cfg, pc)
		switch p {
		case canvasacp.ProviderCursor:
			if r.cursor == nil {
				r.cursor = canvasacp.NewCursorAdapterWithOptions(nil, opts)
			} else {
				r.cursor.SetOptions(opts)
			}
		case canvasacp.ProviderAntigravity:
			if r.antigravity == nil {
				r.antigravity = canvasacp.NewAntigravityAdapterWithOptions(nil, opts)
			} else {
				r.antigravity.SetOptions(opts)
			}
		case canvasacp.ProviderClaude:
			if r.claude == nil {
				r.claude = canvasacp.NewClaudeAdapterWithOptions(nil, opts)
			} else {
				r.claude.SetOptions(opts)
			}
		case canvasacp.ProviderACP:
			if r.acp == nil {
				r.acp = canvasacp.NewStdioACPAdapter(opts)
			} else {
				r.acp.SetOptions(opts)
			}
		case canvasacp.ProviderOpenCode:
			if r.openCode == nil {
				r.openCode = canvasacp.NewOpenCodeAdapterWithOptions(nil, opts)
			} else {
				r.openCode.SetOptions(opts)
			}
		default:
			if r.openCode == nil {
				r.openCode = canvasacp.NewOpenCodeAdapterWithOptions(nil, opts)
			} else {
				r.openCode.SetOptions(opts)
			}
		}
	}
}

func (r *acpAdapterRegistry) getOrCreate(p canvasacp.Provider, cfg canvasstore.CanvasConfig) canvasacp.ACPProvider {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch p {
	case canvasacp.ProviderCursor:
		if r.cursor == nil {
			pc := cfg.ACP.Providers[canvasstore.ACPProviderCursor]
			r.cursor = canvasacp.NewCursorAdapterWithOptions(nil, acpAdapterOptions(canvasacp.ProviderCursor, cfg, pc))
		}
		return r.cursor
	case canvasacp.ProviderAntigravity:
		if r.antigravity == nil {
			pc := cfg.ACP.Providers[canvasstore.ACPProviderAntigravity]
			r.antigravity = canvasacp.NewAntigravityAdapterWithOptions(nil,
				acpAdapterOptions(canvasacp.ProviderAntigravity, cfg, pc))
		}
		return r.antigravity
	case canvasacp.ProviderClaude:
		if r.claude == nil {
			pc := cfg.ACP.Providers[canvasstore.ACPProviderClaude]
			r.claude = canvasacp.NewClaudeAdapterWithOptions(nil, acpAdapterOptions(canvasacp.ProviderClaude, cfg, pc))
		}
		return r.claude
	case canvasacp.ProviderACP:
		if r.acp == nil {
			pc := cfg.ACP.Providers[canvasstore.ACPProviderACP]
			r.acp = canvasacp.NewStdioACPAdapter(acpAdapterOptions(canvasacp.ProviderACP, cfg, pc))
		}
		return r.acp
	case canvasacp.ProviderOpenCode:
		if r.openCode == nil {
			pc := cfg.ACP.Providers[canvasstore.ACPProviderOpenCode]
			r.openCode = canvasacp.NewOpenCodeAdapterWithOptions(nil, acpAdapterOptions(canvasacp.ProviderOpenCode, cfg, pc))
		}
		return r.openCode
	default:
		if r.openCode == nil {
			pc := cfg.ACP.Providers[canvasstore.ACPProviderOpenCode]
			r.openCode = canvasacp.NewOpenCodeAdapterWithOptions(nil, acpAdapterOptions(canvasacp.ProviderOpenCode, cfg, pc))
		}
		return r.openCode
	}
}

// buildInstanceAdapters constructs one adapter per enabled agent instance, so a
// config refresh swaps the whole instance cache and drops removed instances.
func buildInstanceAdapters(cfg canvasstore.CanvasConfig) map[string]canvasacp.ACPProvider {
	out := map[string]canvasacp.ACPProvider{}
	for id, inst := range agentInstances(cfg) {
		if !inst.Enabled {
			continue
		}
		prov, err := instanceAdapter(id, inst, cfg)
		if err != nil {
			continue
		}
		out[strings.ToLower(id)] = prov
	}
	return out
}

// getOrCreateInstance returns the cached adapter for an instance, building it on
// first use and refreshing an exec adapter's launch config in place.
func (r *acpAdapterRegistry) getOrCreateInstance(
	cfg canvasstore.CanvasConfig,
	id string,
	inst canvasstore.ProviderInstanceConfig,
) (canvasacp.ACPProvider, error) {
	key := strings.ToLower(id)
	r.mu.Lock()
	defer r.mu.Unlock()
	if prov, ok := r.instances[key]; ok {
		if execProv, isExec := prov.(*canvasacp.ExecAdapter); isExec {
			execProv.SetConfig(toACPInstance(id, inst))
		}
		return prov, nil
	}
	prov, err := instanceAdapter(id, inst, cfg)
	if err != nil {
		return nil, err
	}
	if r.instances == nil {
		r.instances = map[string]canvasacp.ACPProvider{}
	}
	r.instances[key] = prov
	return prov, nil
}

func acpAdapterOptions(
	provider canvasacp.Provider,
	cfg canvasstore.CanvasConfig,
	pc canvasstore.ACPProviderConfig,
) canvasacp.AdapterOptions {
	return acpAdapterOptionsWithDeps(provider, cfg, pc, exec.OSRunner{}, defaultProviderVersionDeps())
}

// acpAdapterOptionsWithDeps resolves the provider binary (including fallback
// install directories outside PATH) before building adapter options.
func acpAdapterOptionsWithDeps(
	provider canvasacp.Provider,
	cfg canvasstore.CanvasConfig,
	pc canvasstore.ACPProviderConfig,
	runner exec.Runner,
	deps providerVersionDeps,
) canvasacp.AdapterOptions {
	bin := strings.TrimSpace(pc.BinaryPath)
	if provider != canvasacp.ProviderACP {
		effectiveBin, _, installed := resolveProviderBinary(runner, provider, bin, deps)
		if installed && strings.TrimSpace(effectiveBin) != "" {
			bin = effectiveBin
		}
	}
	te := pc.ThinkingEnabled
	return canvasacp.AdapterOptions{
		Binary:            bin,
		ExtraArgs:         append([]string(nil), pc.ExtraArgs...),
		Env:               injectRTKIntoEnvMap(cfg, pc.Env),
		ThinkingEnabled:   &te,
		ThinkingLevel:     pc.ThinkingLevel,
		TimeoutSeconds:    cfg.ACP.TimeoutSeconds,
		AutoCompactWindow: pc.AutoCompactWindow,
	}
}

func (r *acpAdapterRegistry) releaseWorkDir(workDir string) {
	r.mu.Lock()
	oc := r.openCode
	r.mu.Unlock()
	if oc != nil {
		oc.CloseWorkDir(workDir)
	}
}

func (r *acpAdapterRegistry) Close() {
	r.mu.Lock()
	oc := r.openCode
	r.openCode = nil
	r.mu.Unlock()
	if oc != nil {
		oc.Close()
	}
}

// Shutdown tears down cached ACP server processes, pooled MCP sessions, and active scheduler workers.
func Shutdown() int {
	defaultACPRegistry.Close()
	connectors.ClosePooledSessions()
	return SchedulerShutdown()
}

// RefreshACPFromConfig reapplies binary/args/env overrides on cached adapters.
func RefreshACPFromConfig(cfg canvasstore.CanvasConfig) {
	RefreshACPFromConfigContext(background(), cfg)
}

// RefreshACPFromConfigContext reapplies binary/args/env overrides on cached adapters using ctx.
func RefreshACPFromConfigContext(ctx context.Context, cfg canvasstore.CanvasConfig) {
	clearModelCache()
	clearAuthCache()
	clearUsageCache()
	clearMCPProbeCache()
	defaultACPRegistry.refresh(cfg)
	//nolint:errcheck,gosec // best-effort: proxy apply failure surfaces on next request; config refresh continues.
	trimproxy.DefaultManager.ApplyContext(ctx, trimproxy.Config{
		InEnabled:  cfg.Compression.InEnabled,
		InMode:     cfg.Compression.InMode,
		OutEnabled: cfg.Compression.OutEnabled,
		OutMode:    cfg.Compression.OutMode,
	})
}

// ensureProviderEnabled rejects disabled backends. A configured agent instance
// counts as a provider: it is accepted when enabled and rejected when disabled.
func ensureProviderEnabled(ctx context.Context, provider string) error {
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return err
	}
	if id, inst, ok := resolveAgentInstance(cfg, provider); ok {
		if !inst.Enabled {
			return fmt.Errorf("fabrik: agent instance %q is disabled in Canvas config", id)
		}
		return nil
	}
	p := strings.ToLower(strings.TrimSpace(provider))
	pc, ok := cfg.ACP.Providers[p]
	if !ok {
		return unknownProviderError(cfg, provider)
	}
	if !pc.Enabled {
		return fmt.Errorf("fabrik: ACP provider %q is disabled in Canvas config", provider)
	}
	return nil
}

// unknownProviderError explains an unresolvable provider: the valid drivers, the
// configured instance ids, and any close instance the user may have meant.
func unknownProviderError(cfg canvasstore.CanvasConfig, provider string) error {
	ids := agentInstanceIDs(cfg)
	msg := fmt.Sprintf(
		"fabrik: unknown ACP provider %q (want opencode|cursor|antigravity|claude|acp, or an agent instance id)",
		provider,
	)
	if len(ids) > 0 {
		msg += "; instances: " + strings.Join(ids, ", ")
	}
	suggest := canvasacp.NewInstanceRegistry(toACPInstances(agentInstances(cfg))).Suggest(provider, 3)
	if len(suggest) > 0 {
		msg += "; did you mean " + strings.Join(suggest, ", ") + "?"
	}
	return errors.New(msg)
}

// providerFor resolves (and caches, for real CLIs) the ACPProvider for
// provider. A named agent instance resolves to its driver's adapter; otherwise
// the fixed providers apply. FABRIK_CANVAS_FAKE=1 forces a FakeProvider so
// tests never shell out.
func providerFor(ctx context.Context, provider, model string) (canvasacp.ACPProvider, error) {
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return nil, err
	}
	if id, inst, ok := resolveAgentInstance(cfg, provider); ok {
		if !inst.Enabled {
			return nil, fmt.Errorf("fabrik: agent instance %q is disabled in Canvas config", id)
		}
		if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
			return fakeInstanceProvider(id, inst, model), nil
		}
		return defaultACPRegistry.getOrCreateInstance(cfg, id, inst)
	}
	p, err := canvasacp.NormalizeProvider(provider)
	if err != nil {
		return nil, unknownProviderError(cfg, provider)
	}
	if ensErr := ensureProviderEnabled(ctx, string(p)); ensErr != nil {
		return nil, ensErr
	}
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		return canvasacp.NewFakeProvider(p, fakeModelsFor(model)...), nil
	}
	return defaultACPRegistry.getOrCreate(p, cfg), nil
}

// fakeModelsFor returns the fake model list, appending the requested model when unknown.
func fakeModelsFor(model string) []canvasacp.ModelInfo {
	models := append([]canvasacp.ModelInfo(nil), canvasacp.DefaultFakeModels...)
	if trimModel := strings.TrimSpace(model); trimModel != "" {
		known := false
		for _, m := range models {
			if m.ID == trimModel {
				known = true
				break
			}
		}
		if !known {
			models = append(models, canvasacp.ModelInfo{ID: trimModel, Label: trimModel})
		}
	}
	return models
}

// binaryFor maps provider -> PATH binary name.
func binaryFor(p canvasacp.Provider) string {
	switch p {
	case canvasacp.ProviderCursor:
		return CursorBinary
	case canvasacp.ProviderAntigravity:
		return AntigravityBinary
	case canvasacp.ProviderClaude:
		return ClaudeBinary
	case canvasacp.ProviderOpenCode:
		return OpenCodeBinary
	case canvasacp.ProviderACP:
		return ""
	default:
		return OpenCodeBinary
	}
}

// binaryVersion runs `<bin> --version` (short timeout); "" when missing or failed.
func binaryVersion(ctx context.Context, bin string) string {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	out, err := runProviderCommand(ctx, exec.OSRunner{}, runtime.GOOS, bin, "--version")
	if err != nil {
		return ""
	}
	out = strings.TrimSpace(out)
	if i := strings.IndexByte(out, '\n'); i >= 0 {
		out = strings.TrimSpace(out[:i])
	}
	return out
}

// discoverOne builds the health card for a single provider.
func discoverOne(ctx context.Context, provider canvasacp.Provider, cfg canvasstore.CanvasConfig) ACPDiscovery {
	key := string(provider)
	pc, bin, serr := canvasstore.ACPProviderSettings(cfg, key)
	if serr != nil {
		pc = canvasstore.ACPProviderConfig{}
		bin = ""
	}
	effectiveBin, _, installed := resolveProviderBinary(exec.OSRunner{}, provider, bin, defaultProviderVersionDeps())
	d := ACPDiscovery{
		Provider:         key,
		Binary:           effectiveBin,
		ConfiguredBinary: strings.TrimSpace(pc.BinaryPath),
		Enabled:          pc.Enabled,
		IsDefault:        strings.EqualFold(cfg.ACP.DefaultProvider, key),
		DefaultModel:     strings.TrimSpace(pc.DefaultModel),
		ThinkingEnabled:  pc.ThinkingEnabled,
		ThinkingLevel:    pc.ThinkingLevel,
		ModelAccess:      pc.ModelAccess,
		AvailableModels:  []ModelInfo{},
		Installed:        installed,
		Capabilities:     canvasacp.CapabilitiesForProvider(provider),
	}
	if d.Installed {
		d.Version = binaryVersion(ctx, effectiveBin)
	}
	raw, err := rawModelsForProvider(ctx, provider, pc)
	if raw == nil {
		raw = []ModelInfo{}
	}
	if err != nil {
		d.Error = err.Error()
	}
	raw = canvasacp.AnnotateModelContextLimits(provider, raw)
	d.AvailableModels = raw
	d.TotalModelsCount = len(raw)
	if !pc.Enabled {
		d.ModelsCount = 0
		d.Fallback = !d.Installed
		return d
	}
	enabledCount := 0
	for _, m := range raw {
		if pc.IsModelEnabled(m.ID) {
			enabledCount++
		}
	}
	d.ModelsCount = enabledCount
	d.Fallback = !d.Installed
	return d
}

// RefreshACPDiscovery bypasses any cached discovery state and re-probes the
// existing 5 providers (+ configured provider instances) live. It clears the
// model/auth/usage/MCP probe caches, reapplies the current canvas config to the
// cached adapters, and re-runs full discovery with fresh PATH/version probes.
func RefreshACPDiscovery(ctx context.Context) []ACPDiscovery {
	ctx, cancel := context.WithTimeout(nonNilContext(ctx), 30*time.Second)
	defer cancel()
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return DiscoverACPContext(ctx)
	}
	RefreshACPFromConfigContext(ctx, cfg)
	return DiscoverACPContext(ctx)
}

// DiscoverACP returns health cards for opencode + cursor + antigravity + claude + acp. Missing
// binaries yield Installed=false (fallback list counted) — never an error.
func DiscoverACP() []ACPDiscovery {
	return DiscoverACPContext(background())
}

// DiscoverACPContext returns health cards using ctx for store and proxy lookups.
func DiscoverACPContext(ctx context.Context) []ACPDiscovery {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	RefreshACPFromConfigContext(ctx, cfg)
	providers := []canvasacp.Provider{
		canvasacp.ProviderOpenCode,
		canvasacp.ProviderCursor,
		canvasacp.ProviderAntigravity,
		canvasacp.ProviderClaude,
		canvasacp.ProviderACP,
	}
	out := make([]ACPDiscovery, len(providers))
	var wg sync.WaitGroup
	wg.Add(len(providers))
	for i, p := range providers {
		go func(idx int, prov canvasacp.Provider) {
			defer wg.Done()
			out[idx] = discoverOne(ctx, prov, cfg)
		}(i, p)
	}
	wg.Wait()
	return out
}
