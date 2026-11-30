package settingsfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreLoadSaveAndExternalReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.toml")
	st := NewStore(func() (string, error) { return path, nil })

	cfg, err := st.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit: %v", err)
	}
	if cfg.Appearance.Theme != "system" || cfg.Workflow.Type2Threshold != 70 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("expected settings.toml to be created: %v", statErr)
	}

	cfg.Appearance.Theme = "dark"
	cfg.Terminal.FontSize = 99 // clamped to 24
	cfg.Hotkeys.Overrides["workspace.quickOpen"] = "Mod+P"
	saved, err := st.Save(cfg)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if saved.Terminal.FontSize != 24 {
		t.Fatalf("expected FontSize clamped to 24, got %d", saved.Terminal.FontSize)
	}

	// Self-writes should not trigger external change.
	if _, changed := st.CheckExternalChange(); changed {
		t.Fatalf("expected no external change after Save")
	}

	// Simulate manual user edit in external editor.
	if err := os.WriteFile(path, []byte("[appearance]\ntheme = \"light\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reloaded, changed := st.CheckExternalChange()
	if !changed {
		t.Fatalf("expected CheckExternalChange to detect external edit")
	}
	if reloaded.Appearance.Theme != "light" || !reloaded.Notifications.SoundsEnabled {
		t.Fatalf("expected partial TOML to keep defaults: %+v", reloaded)
	}
}
