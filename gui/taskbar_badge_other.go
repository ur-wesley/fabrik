//go:build !windows || headless

package main

// newPlatformDockBadgeService is a passthrough on non-Windows platforms and in
// headless builds: those keep the Wails dock service unchanged. The signature is
// deliberately generic so this file compiles without importing Wails or the
// desktop package, which are excluded from headless builds.
func newPlatformDockBadgeService[W any, D any](_ W, dockSvc D) D {
	return dockSvc
}
