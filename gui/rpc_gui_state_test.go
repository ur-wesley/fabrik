package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/settingsfile"
)

func TestGuiStateServiceBootstrapAndLegacyImport(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_DATA_DIR", dir)
	t.Setenv("FABRIK_CANVAS_DIR", dir)
	t.Setenv("FABRIK_MEMORY_DIR", dir)
	canvasapi.ResetForTest()
	t.Cleanup(canvasapi.ResetForTest)

	svc := newGuiStateService(nil)
	boot, err := svc.Bootstrap()
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	if boot.Initialized {
		t.Fatalf("expected fresh bootstrap Initialized=false")
	}
	if filepath.Clean(boot.SettingsPath) != filepath.Clean(filepath.Join(dir, "settings.toml")) {
		t.Fatalf("unexpected SettingsPath: %q", boot.SettingsPath)
	}
	if _, statErr := os.Stat(boot.SettingsPath); statErr != nil {
		t.Fatalf("expected settings.toml to exist: %v", statErr)
	}

	importedSettings := settingsfile.DefaultUserSettings()
	importedSettings.Appearance.Theme = "dark"
	importedSettings.Editor.Preset = "vscode"

	imported, err := svc.ImportLegacyLocalStorage(LegacyImportPayload{
		Settings: &importedSettings,
		StateEntries: map[string]string{
			"fabrik.workspace.v1": `{"version":1,"status":"ready","context":{"recents":["C:\\repo\\a"],` +
				`"openTabs":["C:\\repo\\a"],"selectedTab":"C:\\repo\\a","collapsedLanes":[],` +
				`"memFilterProject":true},"savedAt":1}`,
		},
	})
	if err != nil {
		t.Fatalf("ImportLegacyLocalStorage: %v", err)
	}
	if !imported.Initialized {
		t.Fatalf("expected Initialized=true after import")
	}
	if imported.Settings.Appearance.Theme != "dark" || imported.Settings.Editor.Preset != "vscode" {
		t.Fatalf("unexpected imported settings: %+v", imported.Settings)
	}
	if imported.StateEntries["fabrik.workspace.v1"] == "" {
		t.Fatalf("expected imported workspace state entry")
	}

	// Second import must be idempotent and not overwrite newer values.
	updated := imported.Settings
	updated.Appearance.Theme = "light"
	if _, saveErr := svc.SaveSettings(updated); saveErr != nil {
		t.Fatalf("SaveSettings: %v", saveErr)
	}
	reimported, err := svc.ImportLegacyLocalStorage(LegacyImportPayload{
		Settings: &importedSettings,
	})
	if err != nil {
		t.Fatalf("second ImportLegacyLocalStorage: %v", err)
	}
	if reimported.Settings.Appearance.Theme != "light" {
		t.Fatalf("expected second import to be no-op, got theme %q", reimported.Settings.Appearance.Theme)
	}
}
