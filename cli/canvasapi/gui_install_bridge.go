package canvasapi

import (
	"runtime"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/guiinstall"
)

// GUIInstallRecord is the persisted desktop GUI install record written to
// <globalDir>/gui-install.json.
type GUIInstallRecord = guiinstall.InstallRecord

// WriteGUIInstallRecord writes the desktop GUI install record atomically into
// <globalDir>/gui-install.json (store.DefaultGlobalDir).
func WriteGUIInstallRecord(exePath, appImage, appVersion string) error {
	rec := guiinstall.InstallRecord{
		ExePath:    strings.TrimSpace(exePath),
		AppImage:   strings.TrimSpace(appImage),
		AppVersion: strings.TrimSpace(appVersion),
		Platform:   runtime.GOOS,
		UpdatedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	return guiinstall.WriteInstallRecord("", rec)
}
