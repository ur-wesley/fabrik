//go:build !windows && !headless

package main

import "github.com/wailsapp/wails/v3/pkg/application"

func installPlatformDropTarget(_ *application.WebviewWindow) {}
