package canvasstore

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// shippedACPProviderInstanceIDs are the agent instance ids Fabrik ships with.
// Persisted rows may name them before the user stores them in the config, so a
// chat, delegation or handoff works out of the box.
//
//nolint:gochecknoglobals // read-only id list, never mutated.
var shippedACPProviderInstanceIDs = []string{"vibe", "vibe-acp"}

// NormalizeACPProviderID normalizes the provider of a persisted row (ACP
// session, delegated task): a built-in ACP driver, a configured agent instance
// id, or one of the shipped instance ids. Whether an id can actually run is
// decided by canvasapi, which owns the effective instance map; the store only
// keeps obviously wrong values out.
func NormalizeACPProviderID(ctx context.Context, provider string) (string, error) {
	if p, err := NormalizeACPProvider(provider); err == nil {
		return p, nil
	}
	clean := strings.ToLower(strings.TrimSpace(provider))
	if clean == "" {
		return "", errors.New("fabrik: ACP provider is required")
	}
	for _, id := range shippedACPProviderInstanceIDs {
		if clean == id {
			return clean, nil
		}
	}
	cfg, err := GetCanvasConfig(ctx)
	if err != nil {
		return "", err
	}
	for id, inst := range cfg.ACP.Instances {
		if strings.EqualFold(strings.TrimSpace(id), clean) ||
			strings.EqualFold(strings.TrimSpace(inst.ID), clean) {
			return clean, nil
		}
	}
	return "", fmt.Errorf(
		"fabrik: invalid ACP provider %q (want opencode|cursor|antigravity|claude|acp or an agent instance id)",
		provider,
	)
}
