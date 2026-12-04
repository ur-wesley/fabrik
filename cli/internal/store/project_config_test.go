package store

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/stretchr/testify/require"
)

func writeProjectFile(t *testing.T, repo, name, body string) string {
	t.Helper()
	path := filepath.Join(repo, ".fabrik", name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
	return path
}

func TestLoadProjectConfigDefaults(t *testing.T) {
	repo := t.TempDir()

	cfg, err := LoadProjectConfig(repo)
	require.NoError(t, err)

	require.True(t, cfg.Sync.Issues)
	require.True(t, cfg.Sync.Memory)
	require.False(t, cfg.Sync.Canvas)
	require.True(t, cfg.Sync.AutoImport)
	require.True(t, cfg.Sync.AutoExport)
	require.Empty(t, cfg.Sync.Branch)
	require.Equal(t, ".fabrik/wiki", cfg.Wiki.Dir)
	require.Equal(t, "auto", cfg.Wiki.Mode)
	require.NotNil(t, cfg.Wiki.Site)
	require.True(t, *cfg.Wiki.Site)
	require.True(t, cfg.Session.AutoLock)
	require.False(t, cfg.Session.AutoCommit)
	require.Empty(t, cfg.Project.Agent)
	require.Empty(t, cfg.Project.Apps)
}

func TestLoadProjectConfigFromTOML(t *testing.T) {
	repo := t.TempDir()
	writeProjectFile(t, repo, "config.toml", `
[sync]
issues = false
memory = false
canvas = true
auto_import = false
auto_export = false
branch = "fabrik-sync"

[wiki]
dir = "docs/wiki"
mode = "ai"
site = false
root_llms_txt = true

[session]
auto_lock = false
auto_commit = true

[project]
agent = "opencode"
apps = ["cursor", "opencode"]
skills = ["tdd"]
subagents = ["builder", "tester"]
models = { default = "inherit" }

[project.tools]
rtk = true
ponytail = "on"
`)

	cfg, err := LoadProjectConfig(repo)
	require.NoError(t, err)

	require.False(t, cfg.Sync.Issues)
	require.False(t, cfg.Sync.Memory)
	require.True(t, cfg.Sync.Canvas)
	require.False(t, cfg.Sync.AutoImport)
	require.False(t, cfg.Sync.AutoExport)
	require.Equal(t, "fabrik-sync", cfg.Sync.Branch)
	require.Equal(t, "docs/wiki", cfg.Wiki.Dir)
	require.Equal(t, "ai", cfg.Wiki.Mode)
	require.NotNil(t, cfg.Wiki.Site)
	require.False(t, *cfg.Wiki.Site)
	require.True(t, cfg.Wiki.RootLLMsTxt)
	require.False(t, cfg.Session.AutoLock)
	require.True(t, cfg.Session.AutoCommit)
	require.Equal(t, "opencode", cfg.Project.Agent)
	require.Equal(t, []string{"cursor", "opencode"}, cfg.Project.Apps)
	require.Equal(t, []string{"tdd"}, cfg.Project.Skills)
	require.Equal(t, []string{"builder", "tester"}, cfg.Project.Subagents)
	require.Equal(t, "inherit", cfg.Project.Models["default"])
	require.Equal(t, true, cfg.Project.Tools["rtk"])
	require.Equal(t, "on", cfg.Project.Tools["ponytail"])
}

func TestLoadProjectConfigYAMLFallback(t *testing.T) {
	repo := t.TempDir()
	writeProjectFile(t, repo, "config.yaml", `
agent: pi
apps:
  - cursor
  - pi
models:
  default: inherit
skills:
  - tdd
subagents:
  - builder
  - tester
session:
  auto_lock: false
  auto_commit: true
wiki:
  dir: docs/wiki
  mode: deterministic
  site: false
  root_llms_txt: true
tools:
  rtk: true
`)

	cfg, err := LoadProjectConfig(repo)
	require.NoError(t, err)

	require.True(t, cfg.Sync.Issues, "sync defaults survive a YAML-only config")
	require.True(t, cfg.Sync.Memory)
	require.Equal(t, "pi", cfg.Project.Agent)
	require.Equal(t, []string{"cursor", "pi"}, cfg.Project.Apps)
	require.Equal(t, []string{"tdd"}, cfg.Project.Skills)
	require.Equal(t, []string{"builder", "tester"}, cfg.Project.Subagents)
	require.Equal(t, "inherit", cfg.Project.Models["default"])
	require.Equal(t, true, cfg.Project.Tools["rtk"])
	require.False(t, cfg.Session.AutoLock)
	require.True(t, cfg.Session.AutoCommit)
	require.Equal(t, "docs/wiki", cfg.Wiki.Dir)
	require.Equal(t, "deterministic", cfg.Wiki.Mode)
	require.NotNil(t, cfg.Wiki.Site)
	require.False(t, *cfg.Wiki.Site)
	require.True(t, cfg.Wiki.RootLLMsTxt)
}

func TestLoadProjectConfigTOMLOverridesYAMLNonDestructively(t *testing.T) {
	repo := t.TempDir()
	yamlPath := writeProjectFile(t, repo, "config.yaml", "agent: pi\napps:\n  - cursor\nwiki:\n  dir: docs/wiki\n")
	before, err := os.ReadFile(yamlPath)
	require.NoError(t, err)

	writeProjectFile(t, repo, "config.toml", `
[sync]
issues = false

[project]
agent = "opencode"
`)

	cfg, err := LoadProjectConfig(repo)
	require.NoError(t, err)

	require.Equal(t, "opencode", cfg.Project.Agent, "TOML wins over YAML")
	require.Equal(t, []string{"cursor"}, cfg.Project.Apps, "missing TOML field falls back to YAML")
	require.Equal(t, "docs/wiki", cfg.Wiki.Dir, "missing TOML section falls back to YAML")
	require.False(t, cfg.Sync.Issues)
	require.True(t, cfg.Sync.Memory, "unset sibling bool keeps its default")

	after, err := os.ReadFile(yamlPath)
	require.NoError(t, err)
	require.Equal(t, before, after, "YAML fallback must not be modified")
}

func TestLoadProjectConfigPartialTOMLKeepsYAMLDefaults(t *testing.T) {
	repo := t.TempDir()
	writeProjectFile(t, repo, "config.yaml", "agent: pi\nsession:\n  auto_commit: true\n")
	writeProjectFile(t, repo, "config.toml", "[wiki]\nmode = \"ai\"\n")

	cfg, err := LoadProjectConfig(repo)
	require.NoError(t, err)
	require.Equal(t, "pi", cfg.Project.Agent)
	require.True(t, cfg.Session.AutoCommit)
	require.Equal(t, "ai", cfg.Wiki.Mode)
	require.Equal(t, ".fabrik/wiki", cfg.Wiki.Dir)
}

func TestSaveProjectConfigWritesCanonicalTOML(t *testing.T) {
	repo := t.TempDir()

	cfg := DefaultProjectConfig()
	cfg.Sync.Issues = false
	cfg.Sync.Branch = "fabrik-sync"
	cfg.Project.Agent = "opencode"
	cfg.Project.Apps = []string{"cursor", "opencode"}
	cfg.Project.Tools = map[string]any{"rtk": true}

	require.NoError(t, SaveProjectConfig(repo, cfg))

	path := filepath.Join(repo, ".fabrik", "config.toml")
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(raw), "[sync]")
	require.Contains(t, string(raw), "[project]")

	var decoded ProjectConfig
	require.NoError(t, toml.Unmarshal(raw, &decoded))
	require.False(t, decoded.Sync.Issues)
	require.Equal(t, "fabrik-sync", decoded.Sync.Branch)
	require.Equal(t, "opencode", decoded.Project.Agent)
	require.Equal(t, []string{"cursor", "opencode"}, decoded.Project.Apps)

	loaded, err := LoadProjectConfig(repo)
	require.NoError(t, err)
	require.Equal(t, cfg.Project, loaded.Project)
}

func TestSaveProjectConfigIsAtomicAndOverwrites(t *testing.T) {
	repo := t.TempDir()
	writeProjectFile(t, repo, "config.toml", "# stale\n[sync]\nissues = true\n")

	cfg := DefaultProjectConfig()
	cfg.Sync.Issues = false
	require.NoError(t, SaveProjectConfig(repo, cfg))

	entries, err := os.ReadDir(filepath.Join(repo, ".fabrik"))
	require.NoError(t, err)
	for _, entry := range entries {
		require.NotContains(t, entry.Name(), ".tmp", "temp file should be renamed away")
	}

	raw, err := os.ReadFile(filepath.Join(repo, ".fabrik", "config.toml"))
	require.NoError(t, err)
	require.NotContains(t, string(raw), "# stale")
	require.Contains(t, string(raw), "issues = false")
}

func TestSaveProjectConfigRoundTripPreservesExplicitFalse(t *testing.T) {
	repo := t.TempDir()
	cfg := DefaultProjectConfig()
	cfg.Sync.Issues = false
	cfg.Sync.Memory = false
	cfg.Sync.AutoImport = false
	cfg.Sync.AutoExport = false
	cfg.Wiki.Site = boolPtr(false)
	cfg.Wiki.RootLLMsTxt = true
	cfg.Session.AutoLock = false

	require.NoError(t, SaveProjectConfig(repo, cfg))
	loaded, err := LoadProjectConfig(repo)
	require.NoError(t, err)
	require.False(t, loaded.Sync.Issues)
	require.False(t, loaded.Sync.Memory)
	require.False(t, loaded.Sync.AutoImport)
	require.False(t, loaded.Sync.AutoExport)
	require.NotNil(t, loaded.Wiki.Site)
	require.False(t, *loaded.Wiki.Site)
	require.True(t, loaded.Wiki.RootLLMsTxt)
	require.False(t, loaded.Session.AutoLock)
}

func boolPtr(value bool) *bool {
	return &value
}

func TestSaveProjectConfigRejectsUnsafeBranch(t *testing.T) {
	for _, branch := range []string{"bad branch", "-flag", "a..b", "x~y", "refs?x"} {
		t.Run(branch, func(t *testing.T) {
			repo := t.TempDir()
			cfg := DefaultProjectConfig()
			cfg.Sync.Branch = branch
			require.Error(t, SaveProjectConfig(repo, cfg))
			require.NoFileExists(t, filepath.Join(repo, ".fabrik", "config.toml"))
		})
	}
}

func TestSaveProjectConfigRejectsInvalidWikiMode(t *testing.T) {
	repo := t.TempDir()
	cfg := DefaultProjectConfig()
	cfg.Wiki.Mode = "magic"
	require.Error(t, SaveProjectConfig(repo, cfg))
}

func TestSaveProjectConfigNeverWritesQuickReach(t *testing.T) {
	repo := t.TempDir()
	cfg := DefaultProjectConfig()
	require.NoError(t, SaveProjectConfig(repo, cfg))

	raw, err := os.ReadFile(filepath.Join(repo, ".fabrik", "config.toml"))
	require.NoError(t, err)
	lower := strings.ToLower(string(raw))
	require.NotContains(t, lower, "quickreach")
	require.NotContains(t, lower, "quick_reach")
	require.NotContains(t, lower, "quick-reach")
}

func TestLoadProjectConfigIgnoresQuickReachInSyncSection(t *testing.T) {
	repo := t.TempDir()
	writeProjectFile(t, repo, "config.toml", "[sync]\nissues = false\nquickreach = true\n")

	cfg, err := LoadProjectConfig(repo)
	require.NoError(t, err)
	require.False(t, cfg.Sync.Issues)

	var buf bytes.Buffer
	require.NoError(t, EncodeProjectConfig(&buf, cfg))
	require.NotContains(t, strings.ToLower(buf.String()), "quickreach")
}

func TestValidateProjectConfigAcceptsEmptyBranchAndModes(t *testing.T) {
	cfg := DefaultProjectConfig()
	require.NoError(t, ValidateProjectConfig(cfg))
	for _, mode := range []string{"auto", "deterministic", "ai", "AI"} {
		cfg.Wiki.Mode = mode
		require.NoError(t, ValidateProjectConfig(cfg))
	}
}

func TestProjectConfigExists(t *testing.T) {
	repo := t.TempDir()
	require.False(t, ProjectConfigExists(repo))
	writeProjectFile(t, repo, "config.yaml", "agent: pi\n")
	require.True(t, ProjectConfigExists(repo))

	repo2 := t.TempDir()
	writeProjectFile(t, repo2, "config.toml", "[sync]\nissues = true\n")
	require.True(t, ProjectConfigExists(repo2))
}

func TestLoadProjectConfigInvalidYAML(t *testing.T) {
	repo := t.TempDir()
	writeProjectFile(t, repo, "config.yaml", "agent: [unclosed\n")
	_, err := LoadProjectConfig(repo)
	require.Error(t, err)

	// A valid canonical TOML file makes a broken legacy YAML irrelevant.
	writeProjectFile(t, repo, "config.toml", "[sync]\nissues = false\n")
	cfg, err := LoadProjectConfig(repo)
	require.NoError(t, err)
	require.False(t, cfg.Sync.Issues)
}

func TestLoadProjectConfigInvalidTOML(t *testing.T) {
	repo := t.TempDir()
	writeProjectFile(t, repo, "config.toml", "[sync\nissues = false\n")
	_, err := LoadProjectConfig(repo)
	require.Error(t, err)
}
