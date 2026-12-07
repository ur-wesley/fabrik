package canvasapi

import (
	"strings"
	"sync"
)

// Wave 4 host token plumbing (Hardening Matrix E4): the GUI/headless host
// owns the loopback hostipc server and its secret. It registers a minter so
// hydrateHandle (chat turns) and the queue executor (dispatched jobs) stamp
// every spawned agent process with FABRIK_HOST_TOKEN bound to the owning
// (session_id, board_id). Without a registered minter (plain CLI runs) the
// handle carries no token and MCP subprocesses fall back to headless CLI mode.

//nolint:gochecknoglobals // process-wide hook is intentionally global and mutex-guarded.
var hostTokenHook = struct {
	sync.RWMutex
	mint func(sessionID, boardID string) string
}{}

// SetHostTokenMinter installs the host's scoped token minter. A nil fn clears it.
// The host calls this once at startup with its live hostipc server's MintSession.
func SetHostTokenMinter(fn func(sessionID, boardID string) string) {
	hostTokenHook.Lock()
	hostTokenHook.mint = fn
	hostTokenHook.Unlock()
}

// mintHostToken mints a scoped host token for (sessionID, boardID), or "" when
// no host registered one (headless CLI fallback).
func mintHostToken(sessionID, boardID string) string {
	sessionID = strings.TrimSpace(sessionID)
	boardID = strings.TrimSpace(boardID)
	if sessionID == "" || boardID == "" {
		return ""
	}
	hostTokenHook.RLock()
	mint := hostTokenHook.mint
	hostTokenHook.RUnlock()
	if mint == nil {
		return ""
	}
	return strings.TrimSpace(mint(sessionID, boardID))
}
