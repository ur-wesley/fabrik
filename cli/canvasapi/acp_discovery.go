// Canvas ACP discovery and provider lifecycle for the global thinking-canvas sidecar.
package canvasapi

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/exec"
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
	Provider         string      `json:"provider"`
	Binary           string      `json:"binary"`
	ConfiguredBinary string      `json:"configured_binary,omitempty"`
	Enabled          bool        `json:"enabled"`
	IsDefault        bool        `json:"is_default"`
	DefaultModel     string      `json:"default_model,omitempty"`
	ThinkingEnabled  bool        `json:"thinking_enabled"`
	ThinkingLevel    string      `json:"thinking_level"`
	ModelAccess      string      `json:"model_access"`
	TotalModelsCount int         `json:"total_models_count"`
	AvailableModels  []ModelInfo `json:"available_models"`
	Installed        bool        `json:"installed"`
	Version          string      `json:"version,omitempty"`
	ModelsCount      int         `json:"models_count"`
	Fallback         bool        `json:"fallback"`
	Error            string      `json:"error,omitempty"`
}

type acpAdapterRegistry struct {
	mu          sync.Mutex
	openCode    *canvasacp.OpenCodeAdapter
	cursor      *canvasacp.CursorAdapter
	antigravity *canvasacp.AntigravityAdapter
	claude      *canvasacp.ClaudeAdapter
}

var defaultACPRegistry = &acpAdapterRegistry{}

func (r *acpAdapterRegistry) refresh(cfg canvasstore.CanvasConfig) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range []canvasacp.Provider{canvasacp.ProviderOpenCode, canvasacp.ProviderCursor, canvasacp.ProviderAntigravity, canvasacp.ProviderClaude} {
		pc, ok := cfg.ACP.Providers[string(p)]
		if !ok {
			continue
		}
		opts := acpAdapterOptions(pc)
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
			r.cursor = canvasacp.NewCursorAdapterWithOptions(nil, acpAdapterOptions(pc))
		}
		return r.cursor
	case canvasacp.ProviderAntigravity:
		if r.antigravity == nil {
			pc := cfg.ACP.Providers[canvasstore.ACPProviderAntigravity]
			r.antigravity = canvasacp.NewAntigravityAdapterWithOptions(nil, acpAdapterOptions(pc))
		}
		return r.antigravity
	case canvasacp.ProviderClaude:
		if r.claude == nil {
			pc := cfg.ACP.Providers[canvasstore.ACPProviderClaude]
			r.claude = canvasacp.NewClaudeAdapterWithOptions(nil, acpAdapterOptions(pc))
		}
		return r.claude
	default:
		if r.openCode == nil {
			pc := cfg.ACP.Providers[canvasstore.ACPProviderOpenCode]
			r.openCode = canvasacp.NewOpenCodeAdapterWithOptions(nil, acpAdapterOptions(pc))
		}
		return r.openCode
	}
}

func acpAdapterOptions(pc canvasstore.ACPProviderConfig) canvasacp.AdapterOptions {
	te := pc.ThinkingEnabled
	return canvasacp.AdapterOptions{
		Binary:          pc.BinaryPath,
		ExtraArgs:       append([]string(nil), pc.ExtraArgs...),
		Env:             pc.Env,
		ThinkingEnabled: &te,
		ThinkingLevel:   pc.ThinkingLevel,
	}
}

// RefreshACPFromConfig reapplies binary/args/env overrides on cached adapters.
func RefreshACPFromConfig(cfg canvasstore.CanvasConfig) {
	clearModelCache()
	clearUsageCache()
	defaultACPRegistry.refresh(cfg)
}

func ensureProviderEnabled(provider string) error {
	cfg, err := canvasstore.GetCanvasConfig(background())
	if err != nil {
		return err
	}
	p := strings.ToLower(strings.TrimSpace(provider))
	pc, ok := cfg.ACP.Providers[p]
	if !ok {
		return fmt.Errorf("fabrik: unknown ACP provider %q", provider)
	}
	if !pc.Enabled {
		return fmt.Errorf("fabrik: ACP provider %q is disabled in Canvas config", provider)
	}
	return nil
}

func defaultModelForProvider(provider string) string {
	cfg, err := canvasstore.GetCanvasConfig(background())
	if err != nil {
		return ""
	}
	pc, ok := cfg.ACP.Providers[strings.ToLower(strings.TrimSpace(provider))]
	if !ok {
		return ""
	}
	return strings.TrimSpace(pc.DefaultModel)
}

// providerFor resolves (and caches, for real CLIs) the ACPProvider for
// provider. FABRIK_CANVAS_FAKE=1 forces a FakeProvider so tests never shell out.
func providerFor(provider, model string) (canvasacp.ACPProvider, error) {
	p, err := canvasacp.NormalizeProvider(provider)
	if err != nil {
		return nil, err
	}
	if err := ensureProviderEnabled(string(p)); err != nil {
		return nil, err
	}
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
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
		return canvasacp.NewFakeProvider(p, models...), nil
	}
	cfg, _ := canvasstore.GetCanvasConfig(background())
	return defaultACPRegistry.getOrCreate(p, cfg), nil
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
	pc, bin, _ := canvasstore.ACPProviderSettings(cfg, key)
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

// DiscoverACP returns health cards for opencode + cursor + antigravity + claude. Missing
// binaries yield Installed=false (fallback list counted) — never an error.
func DiscoverACP() []ACPDiscovery {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	RefreshACPFromConfig(cfg)
	providers := []canvasacp.Provider{
		canvasacp.ProviderOpenCode,
		canvasacp.ProviderCursor,
		canvasacp.ProviderAntigravity,
		canvasacp.ProviderClaude,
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
