package canvasapi

import "github.com/ur-wesley/fabrik/cli/internal/store"

// GlobalDir returns the global Fabrik AppData directory (<UserConfigDir>/io.w4y.fabrik).
func GlobalDir() (string, error) {
	return store.FabrikDir()
}

// SettingsTOMLPath returns the path to settings.toml in the global Fabrik directory.
func SettingsTOMLPath() (string, error) {
	return store.SettingsTOMLPath()
}

// ListenJSONPath returns the path to listen.json in the global Fabrik directory.
func ListenJSONPath() (string, error) {
	return store.ListenJSONPath()
}

// CustomCLIConfigPath returns the path to gui-cli.json in the global Fabrik directory.
func CustomCLIConfigPath() (string, error) {
	return store.CustomCLIConfigPath()
}

// ManagedCLIBinPath returns the managed CLI binary path under <AppData>/io.w4y.fabrik/bin.
func ManagedCLIBinPath(baseName string) (string, error) {
	return store.ManagedCLIBinPath(baseName)
}

// WebView2DataDir returns the WebView2 user-data directory under local cache AppData.
func WebView2DataDir() (string, error) {
	return store.WebView2DataDir()
}
