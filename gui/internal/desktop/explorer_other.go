//go:build !windows

package desktop

import "errors"

func openDirInWindowsExplorer(_ string) error {
	return errors.New("unsupported platform")
}

func revealFileInWindowsExplorer(_ string) error {
	return errors.New("unsupported platform")
}
