package canvasapi

import (
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// ActiveSteeringForProvider reports whether a provider supports mid-run steering.
// A named agent instance steers when its driver does.
func ActiveSteeringForProvider(provider string) bool {
	if p, err := canvasacp.NormalizeProvider(strings.TrimSpace(provider)); err == nil {
		return canvasacp.CapabilitiesForProvider(p).ActiveSteering
	}
	ctx := background()
	id, isInstance, err := resolveProviderOrInstance(ctx, strings.TrimSpace(provider))
	if err != nil || !isInstance {
		return false
	}
	cfg, cerr := canvasstore.GetCanvasConfig(ctx)
	if cerr != nil {
		return false
	}
	inst, ok := AgentInstance(cfg, id)
	if !ok {
		return false
	}
	driver, derr := canvasacp.NormalizeInstanceDriver(inst.Driver)
	if derr != nil {
		return false
	}
	return canvasacp.CapabilitiesForProvider(driver).ActiveSteering
}
