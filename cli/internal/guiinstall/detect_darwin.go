//go:build darwin

package guiinstall

import (
	"os"
	"path/filepath"
)

func platformCandidates() []string {
	out := []string{
		"/Applications/Fabrik.app/Contents/MacOS/fabrik-gui",
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		out = append(out, filepath.Join(home, "Applications", "Fabrik.app", "Contents", "MacOS", "fabrik-gui"))
	}
	out = append(out, "/Applications/fabrik-gui.app/Contents/MacOS/fabrik-gui")
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		out = append(out, filepath.Join(home, "Applications", "fabrik-gui.app", "Contents", "MacOS", "fabrik-gui"))
	}
	return dedupeStrings(out)
}
