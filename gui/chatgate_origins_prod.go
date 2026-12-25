//go:build !headless && !server && production

package main

import "github.com/ur-wesley/fabrik/gui/internal/chatgate"

// chatGateParentOrigins lists only Fabrik's production Wails window origins.
func chatGateParentOrigins() []string {
	return chatgate.WindowOrigins(false, "")
}
