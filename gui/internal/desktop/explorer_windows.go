//go:build windows

package desktop

import "github.com/ur-wesley/fabrik/gui/internal/launcher"

func buildWindowsExplorerDirCmdLine(dir string) string {
	return launcher.BuildWindowsExplorerDirCmdLine(dir)
}

func buildWindowsExplorerSelectCmdLine(absPath string) string {
	return launcher.BuildWindowsExplorerSelectCmdLine(absPath)
}
