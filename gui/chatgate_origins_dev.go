//go:build !headless && !server && !production

package main

import (
	"os"

	"github.com/ur-wesley/fabrik/gui/internal/chatgate"
)

// chatGateParentOrigins includes the Vite dev server origin and the
// port-qualified Wails origins in development builds only.
func chatGateParentOrigins() []string {
	return chatgate.WindowOrigins(true, os.Getenv("FRONTEND_DEVSERVER_URL"))
}
