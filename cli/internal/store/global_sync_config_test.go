package store

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSaveGlobalSyncConfigPreservesUnknownSettings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_DATA_DIR", dir)
	t.Setenv("FABRIK_MEMORY_DIR", "")
	t.Setenv("FABRIK_CANVAS_DIR", "")

	path := filepath.Join(dir, "settings.toml")
	require.NoError(t, os.WriteFile(path, []byte(
		"# keep this comment\n[ui]\ntheme = \"dark\"\nfont_size = 13\n\n"+
			"[sync.global]\nenabled = false\n",
	), 0o644))

	cfg, err := LoadGlobalSyncConfig()
	require.NoError(t, err)
	assert.False(t, cfg.Enabled)
	assert.Equal(t, "main", cfg.Branch)
	assert.Equal(t, []string{"memory", "canvas", "flows"}, cfg.Include)

	cfg.Enabled = true
	cfg.Remote = "git@example.com:me/fabrik-data.git"
	cfg.Include = []string{"quickreach", "memory", "canvas", "flows", "secrets"}
	require.NoError(t, SaveGlobalSyncConfig(cfg))

	raw, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, toml.Unmarshal(raw, &doc))

	ui, ok := doc["ui"].(map[string]any)
	require.True(t, ok, "unknown [ui] section must be preserved")
	assert.Equal(t, "dark", ui["theme"])

	syncSection, ok := doc["sync"].(map[string]any)
	require.True(t, ok)
	global, ok := syncSection["global"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, true, global["enabled"])
	assert.Equal(t, "main", global["branch"])
	include, ok := global["include"].([]any)
	require.True(t, ok)
	assert.Equal(t, []any{"memory", "canvas", "flows"}, include)

	reloaded, err := LoadGlobalSyncConfig()
	require.NoError(t, err)
	assert.True(t, reloaded.Enabled)
	assert.Equal(t, "git@example.com:me/fabrik-data.git", reloaded.Remote)
}
