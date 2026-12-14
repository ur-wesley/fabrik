package canvasapi

import (
	"encoding/json"
	"net/http"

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

// CLIChatHostDeps carries the desktop-GUI callbacks that serve the `fabrik
// chat` CLI over the host control plane. Every callback is optional; nil
// callbacks answer 501 because only the desktop GUI host can serve them.
type CLIChatHostDeps struct {
	Open   func(body []byte) (int, any)
	List   func(body []byte) (int, any)
	Status func(body []byte) (int, any)
	Cancel func(body []byte) (int, any)
	Logs   func(body []byte) (int, any)
	Models func(body []byte) (int, any)
	Stream func(w http.ResponseWriter, r *http.Request, body []byte)
	Window func(body []byte) (int, any)
}

const cliChatUnavailableError = "CLI GUI endpoints are only available in the Fabrik desktop GUI"

func cliChatUnavailable() (int, any) {
	return http.StatusNotImplemented, map[string]any{"ok": false, "error": cliChatUnavailableError}
}

func wireCLIChatHandler(fn func(body []byte) (int, any)) hostipc.HandlerFunc {
	return func(_, _ string, _ bool, body []byte) (int, any) {
		if fn == nil {
			return cliChatUnavailable()
		}
		return fn(body)
	}
}

func wireCLIChatStream(fn func(w http.ResponseWriter, r *http.Request, body []byte)) hostipc.StreamHandlerFunc {
	return func(w http.ResponseWriter, r *http.Request, body []byte) {
		if fn == nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotImplemented)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": cliChatUnavailableError})
			return
		}
		fn(w, r, body)
	}
}

// StartHostServer serves the loopback host control plane (<canvasDir>/host.json)
// with the given dispatch handlers. It is best-effort for callers: any error
// is returned and no token minter is registered.
func StartHostServer(canvasDir string, deps HostDispatchDeps) (HostServer, error) {
	handlers := NewHostDispatchHandler(deps)
	return hostipc.NewServerWithOptions(canvasDir, hostipc.ServerOptions{
		HostKind: deps.HostKind,
		ExePath:  deps.ExePath,
	}, &handlers)
}
