package canvasapi

import (
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
)

// ActiveSteeringForProvider reports whether a provider supports mid-run steering.
func ActiveSteeringForProvider(provider string) bool {
	p, err := canvasacp.NormalizeProvider(strings.TrimSpace(provider))
	if err != nil {
		return false
	}
	return canvasacp.CapabilitiesForProvider(p).ActiveSteering
}
