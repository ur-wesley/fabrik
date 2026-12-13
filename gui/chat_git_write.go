package main

import (
	"context"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// allowAgentGitWrite reports whether the agent-led turn started by this request
// may perform host-side Git writes. A local desktop request has no remote
// marker and keeps full local Git write ability. A remote request is capped by
// the device's CapGitWrite grant for this one request; denying it never blocks
// ordinary chat, it only denies Git writes the agent would otherwise request.
func allowAgentGitWrite(ctx context.Context) bool {
	allowed, _ := remoteserver.RemoteGitWrite(ctx)
	return allowed
}
