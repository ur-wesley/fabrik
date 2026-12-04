package settingsfile

import (
	"os"
	"path/filepath"
	"strings"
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

func TestSyncGlobalRoundTripsAndNeverIncludesQuickReach(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.toml")
	st := NewStore(func() (string, error) { return path, nil })

	cfg, err := st.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit: %v", err)
	}
	cfg.Sync.Global = GlobalSyncSettings{
		Enabled:  true,
		Dir:      "/home/user/.fabrik/global-sync",
		Remote:   "git@example.com:me/fabrik-sync.git",
		Branch:   "",
		Include:  []string{"memory", "quickreach", "canvas", "memory", "unknown"},
		AutoSync: true,
	}
	saved, err := st.Save(cfg)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if saved.Sync.Global.Branch != "main" {
		t.Fatalf("expected branch default main, got %q", saved.Sync.Global.Branch)
	}
	if strings.Join(saved.Sync.Global.Include, ",") != "memory,canvas" {
		t.Fatalf("expected sanitized include, got %v", saved.Sync.Global.Include)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "[sync.global]") {
		t.Fatalf("expected [sync.global] in settings.toml:\n%s", raw)
	}
	if strings.Contains(strings.ToLower(string(raw)), "quickreach") {
		t.Fatalf("settings.toml must never contain Quick Reach sync:\n%s", raw)
	}

	reloaded, err := st.LoadOrInit()
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !reloaded.Sync.Global.Enabled || reloaded.Sync.Global.Remote != cfg.Sync.Global.Remote {
		t.Fatalf("expected [sync.global] to survive save+reload, got %+v", reloaded.Sync.Global)
	}
}

func TestSyncGlobalDefaultsWhenAbsent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.toml")
	st := NewStore(func() (string, error) { return path, nil })

	def := DefaultUserSettings()
	if def.Sync.Global.Branch != "main" {
		t.Fatalf("expected default branch main, got %q", def.Sync.Global.Branch)
	}
	if strings.Join(def.Sync.Global.Include, ",") != "memory,canvas,flows" {
		t.Fatalf("expected default include, got %v", def.Sync.Global.Include)
	}

	// A file without [sync.global] keeps defaults; saving it writes the section
	// so store.SaveGlobalSyncConfig and this store never disagree.
	if err := os.WriteFile(path, []byte("[appearance]\ntheme = \"dark\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit: %v", err)
	}
	if loaded.Sync.Global.Branch != "main" || len(loaded.Sync.Global.Include) != 3 {
		t.Fatalf("expected [sync.global] defaults, got %+v", loaded.Sync.Global)
	}
	if _, err := st.Save(loaded); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "[sync.global]") {
		t.Fatalf("expected Save to emit [sync.global]:\n%s", raw)
	}
}
