//go:build !windows

package launcher

import "errors"

// BuildWindowsExplorerDirCmdLine is unused on non-Windows platforms.
func BuildWindowsExplorerDirCmdLine(dir string) string { return dir }

// BuildWindowsExplorerSelectCmdLine is unused on non-Windows platforms.
func BuildWindowsExplorerSelectCmdLine(absPath string) string { return absPath }

func openDirInWindowsExplorer(_ string) error {
	return errors.New("unsupported platform")
}

func revealFileInWindowsExplorer(_ string) error {
	return errors.New("unsupported platform")
}

func openSystemDefaultWindows(_ string) error {
	return errors.New("unsupported platform")
}
