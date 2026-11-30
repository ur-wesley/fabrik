package dshpatch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpsertAppendsManagedBlock(t *testing.T) {
	updated := Upsert("- id: other\n  name: x\n", "fabrik-test", "- insert:\n    - id: probe")
	assert.Contains(t, updated, "- id: other")
	assert.Contains(t, updated, "# >>> fabrik-test")
	assert.Contains(t, updated, "- insert:\n    - id: probe")
	assert.Contains(t, updated, "# <<< fabrik-test")
	assert.True(t, strings.HasSuffix(updated, "\n"))
}

func TestUpsertReplacesRootArrayLiteral(t *testing.T) {
	updated := Upsert("# header\n[]\n", "fabrik-test", "- insert:\n    - id: probe")
	assert.Contains(t, updated, "# header")
	assert.Contains(t, updated, "id: probe")
	assert.NotContains(t, updated, "[]")
}

func TestUpsertReplacesManagedBlock(t *testing.T) {
	first := Upsert("", "fabrik-test", "- insert:\n    - id: probe")
	second := Upsert(first, "fabrik-test", "- insert:\n    - id: replacement")
	assert.Equal(t, 1, strings.Count(second, "# >>> fabrik-test"))
	assert.Contains(t, second, "id: replacement")
	assert.NotContains(t, second, "id: probe")
}

func TestUpsertPreservesCRLF(t *testing.T) {
	updated := Upsert("# patch\r\n[]\r\n", "fabrik-test", "- insert:\n    - id: probe")
	assert.NotContains(t, updated, "\r\r")
	assert.True(t, strings.HasSuffix(updated, "\r\n"))
	assert.NotContains(t, updated, "\n[]")
}

func TestRemoveManagedBlock(t *testing.T) {
	content := Upsert("- id: before\n  name: a\n", "fabrik-test", "- insert:\n    - id: probe")
	removed := Remove(content, "fabrik-test")
	assert.Contains(t, removed, "- id: before")
	assert.NotContains(t, removed, "fabrik-test")
	assert.NotContains(t, removed, "id: probe")
}

func TestProfilesListsManifestProfiles(t *testing.T) {
	home := t.TempDir()
	desktop := filepath.Join(home, "profiles", "desktop")
	web := filepath.Join(home, "profiles", "web")
	nodeModules := filepath.Join(home, "profiles", "node_modules")
	require.NoError(t, os.MkdirAll(desktop, 0o755))
	require.NoError(t, os.MkdirAll(web, 0o755))
	require.NoError(t, os.MkdirAll(nodeModules, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(desktop, "package.json"), []byte("{}"), 0o644))

	got, err := Profiles(home)
	require.NoError(t, err)
	assert.Equal(t, []string{desktop}, got)
}

func TestProfilesMissingDirectoryIsNil(t *testing.T) {
	got, err := Profiles(t.TempDir())
	require.NoError(t, err)
	assert.Empty(t, got)
}
