package wiki

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func writeWikiConfig(t *testing.T, repo, name, body string) {
	t.Helper()
	path := filepath.Join(repo, ".fabrik", name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
}

func TestLoadConfigDefaultsWithoutFiles(t *testing.T) {
	cfg := LoadConfig(t.TempDir())
	require.Equal(t, DefaultOutDirRel, cfg.Dir)
	require.Equal(t, "auto", cfg.Mode)
	require.NotNil(t, cfg.Site)
	require.True(t, *cfg.Site)
	require.False(t, cfg.RootLLMsTxt)
}

func TestLoadConfigReadsTOML(t *testing.T) {
	repo := t.TempDir()
	writeWikiConfig(t, repo, "config.toml", `
[wiki]
dir = "docs/wiki"
mode = "ai"
site = false
root_llms_txt = true
`)

	cfg := LoadConfig(repo)
	require.Equal(t, "docs/wiki", cfg.Dir)
	require.Equal(t, "ai", cfg.Mode)
	require.NotNil(t, cfg.Site)
	require.False(t, *cfg.Site)
	require.True(t, cfg.RootLLMsTxt)
}

func TestLoadConfigFallsBackToYAML(t *testing.T) {
	repo := t.TempDir()
	writeWikiConfig(t, repo, "config.yaml", "wiki:\n  dir: old/wiki\n  mode: deterministic\n  site: false\n")

	cfg := LoadConfig(repo)
	require.Equal(t, "old/wiki", cfg.Dir)
	require.Equal(t, "deterministic", cfg.Mode)
	require.False(t, *cfg.Site)
}

func TestLoadConfigTOMLOverridesYAML(t *testing.T) {
	repo := t.TempDir()
	writeWikiConfig(t, repo, "config.yaml", "wiki:\n  dir: old/wiki\n  mode: deterministic\n")
	writeWikiConfig(t, repo, "config.toml", "[wiki]\nmode = \"ai\"\n")

	cfg := LoadConfig(repo)
	require.Equal(t, "old/wiki", cfg.Dir, "missing TOML field falls back to YAML")
	require.Equal(t, "ai", cfg.Mode)
}

func TestResolveOutDirUsesTOML(t *testing.T) {
	repo := t.TempDir()
	writeWikiConfig(t, repo, "config.toml", "[wiki]\ndir = \"site/wiki\"\n")
	require.Equal(t, filepath.Join(repo, "site", "wiki"), ResolveOutDir(repo, ""))
}
