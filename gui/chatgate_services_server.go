//go:build server && !headless

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// chatGateServices is empty in the server build: chat is hidden there.
func (a *App) chatGateServices() []application.Service { return nil }
