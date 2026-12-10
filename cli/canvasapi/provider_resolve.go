// Provider resolution shared by every entry point that accepts a provider name:
// the five built-in ACP drivers plus the named agent instances Fabrik ships or
// the user configured.
package canvasapi

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// resolveProviderOrInstance resolves name to the id the provider plumbing
// accepts: a built-in ACP driver ("opencode", "claude", …) or an enabled agent
// instance id. Instances match case-insensitively, with or without an
// "acp:"/"exec:" driver prefix, and always win over a built-in driver of the
// same name — exactly like providerFor. isInstance reports which one matched.
// An unknown name fails with the valid drivers, the configured instance ids and
// "did you mean" suggestions.
func resolveProviderOrInstance(ctx context.Context, name string) (string, bool, error) {
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return "", false, err
	}
	return resolveProviderOrInstanceIn(cfg, name)
}

// resolveProviderOrInstanceIn is resolveProviderOrInstance for callers that
// already hold the canvas config.
func resolveProviderOrInstanceIn(cfg canvasstore.CanvasConfig, name string) (string, bool, error) {
	clean := strings.TrimSpace(name)
	if clean == "" {
		return "", false, errors.New("fabrik: provider is required")
	}
	if id, inst, ok := resolveAgentInstance(cfg, clean); ok {
		if !inst.Enabled {
			return "", false, fmt.Errorf("fabrik: agent instance %q is disabled in Canvas config", id)
		}
		return id, true, nil
	}
	if p, perr := canvasacp.NormalizeProvider(clean); perr == nil {
		return string(p), false, nil
	}
	return "", false, unknownProviderError(cfg, clean)
}

// ResolveProviderOrInstance is resolveProviderOrInstance for callers outside
// canvasapi, such as the MCP server's canvas chat bridge.
func ResolveProviderOrInstance(ctx context.Context, name string) (string, bool, error) {
	return resolveProviderOrInstance(ctx, name)
}

// ACPProviderFor returns the adapter that drives provider: a built-in provider's
// adapter, or the adapter of the enabled agent instance the id names.
// FABRIK_CANVAS_FAKE=1 keeps yielding fake providers for both.
func ACPProviderFor(ctx context.Context, provider, model string) (canvasacp.ACPProvider, error) {
	return providerFor(ctx, provider, model)
}
