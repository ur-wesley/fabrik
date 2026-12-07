package canvasapi

import (
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

// HostServer is the running loopback host control plane. GUI/host code holds
// it opaquely (this package bridges cli/internal/hostipc so the gui module
// never imports cli/internal directly).
type HostServer interface {
	// MintSession mints a scoped bearer token for (sessionID, boardID).
	MintSession(sessionID, boardID string) string
	// URL returns the server base URL.
	URL() string
	// Close shuts the server down and removes host.json when it still points
	// at this server instance.
	Close() error
}

// StartHostServer serves the loopback host control plane (<canvasDir>/host.json)
// with the given dispatch handlers. It is best-effort for callers: any error
// is returned and no token minter is registered.
func StartHostServer(canvasDir string, deps HostDispatchDeps) (HostServer, error) {
	handlers := NewHostDispatchHandler(deps)
	return hostipc.NewServer(canvasDir, &handlers)
}
