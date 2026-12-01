package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultGlobalDirMigratesLegacyHome(t *testing.T) {
	ResetLegacyMigrationForTest()
	t.Cleanup(ResetLegacyMigrationForTest)

	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	cfg := filepath.Join(tmp, "appdata")
	legacy := filepath.Join(home, ".fabrik")
	if err := os.MkdirAll(filepath.Join(legacy, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "memory.db"), []byte("mem-db"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "gui-cli.json"), []byte(`{"path":"/x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "bin", "fabrik"), []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("FABRIK_DATA_DIR", "")
	t.Setenv("FABRIK_MEMORY_DIR", "")
	t.Setenv("FABRIK_CANVAS_DIR", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", cfg)
	t.Setenv("XDG_CONFIG_HOME", cfg)

	got, err := DefaultGlobalDir()
	if err != nil {
		t.Fatalf("DefaultGlobalDir: %v", err)
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("UserConfigDir: %v", err)
	}
	want := filepath.Join(cfgDir, AppDirName)
	if filepath.Clean(got) != filepath.Clean(want) {
		t.Fatalf("got %q, want %q", got, want)
	}

	for _, rel := range []string{"memory.db", "gui-cli.json", filepath.Join("bin", "fabrik"), legacyMigrationMarker} {
		if _, err := os.Stat(filepath.Join(got, rel)); err != nil {
			t.Fatalf("expected migrated file %s: %v", rel, err)
		}
	}
	// Legacy source remains intact as backup.
	if _, err := os.Stat(filepath.Join(legacy, "memory.db")); err != nil {
		t.Fatalf("expected legacy backup intact: %v", err)
	}
}
