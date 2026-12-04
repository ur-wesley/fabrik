package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// runWithRepo runs the CLI with the persistent -C flag set to repo.
func runWithRepo(t *testing.T, repo string, args ...string) (string, error) {
	t.Helper()
	full := make([]string, 0, len(args)+2)
	full = append(full, "-C", repo)
	full = append(full, args...)
	return run(t, full...)
}

func TestConfigCLIShowDefaults(t *testing.T) {
	repo := t.TempDir()

	out, err := runWithRepo(t, repo, "config", "--json", "show")
	require.NoError(t, err)
	require.Contains(t, out, `"sync"`)
	require.Contains(t, out, `"issues": true`)
	require.Contains(t, out, `"dir": ".fabrik/wiki"`)
}

func TestConfigCLIShowHumanTOML(t *testing.T) {
	repo := t.TempDir()

	out, err := runWithRepo(t, repo, "config", "show")
	require.NoError(t, err)
	require.Contains(t, out, "[sync]")
	require.Contains(t, out, "[wiki]")
	require.Contains(t, out, "[project]")
}

func TestConfigCLIGetAndSet(t *testing.T) {
	repo := t.TempDir()

	out, err := runWithRepo(t, repo, "config", "get", "sync.issues")
	require.NoError(t, err)
	require.Equal(t, "true", strings.TrimSpace(out))

	out, err = runWithRepo(t, repo, "config", "set", "sync.issues", "false")
	require.NoError(t, err)
	require.Contains(t, out, "sync.issues = false")

	out, err = runWithRepo(t, repo, "config", "get", "sync.issues")
	require.NoError(t, err)
	require.Equal(t, "false", strings.TrimSpace(out))

	out, err = runWithRepo(t, repo, "config", "set", "project.apps", "cursor,opencode")
	require.NoError(t, err)
	out, err = runWithRepo(t, repo, "config", "get", "project.apps")
	require.NoError(t, err)
	require.Equal(t, `["cursor","opencode"]`, strings.TrimSpace(out))

	out, err = runWithRepo(t, repo, "config", "set", "project.models", `{"default":"inherit"}`)
	require.NoError(t, err)
	out, err = runWithRepo(t, repo, "config", "get", "project.models.default")
	require.NoError(t, err)
	require.Equal(t, "inherit", strings.TrimSpace(out))

	out, err = runWithRepo(t, repo, "config", "set", "project.tools.rtk", "true")
	require.NoError(t, err)
	out, err = runWithRepo(t, repo, "config", "get", "project.tools.rtk")
	require.NoError(t, err)
	require.Equal(t, "true", strings.TrimSpace(out))

	out, err = runWithRepo(t, repo, "config", "set", "wiki.site", "false")
	require.NoError(t, err)
	out, err = runWithRepo(t, repo, "config", "get", "wiki.site")
	require.NoError(t, err)
	require.Equal(t, "false", strings.TrimSpace(out))

	raw, readErr := os.ReadFile(filepath.Join(repo, ".fabrik", "config.toml"))
	require.NoError(t, readErr)
	require.Contains(t, string(raw), "issues = false")
	require.NotContains(t, strings.ToLower(string(raw)), "quickreach")
}

func TestConfigCLIGetUnknownKey(t *testing.T) {
	repo := t.TempDir()

	_, err := runWithRepo(t, repo, "config", "get", "sync.nope")
	require.Error(t, err)
	_, err = runWithRepo(t, repo, "config", "get", "project.tools.missing")
	require.Error(t, err)
}

func TestConfigCLISetUnsafeBranch(t *testing.T) {
	repo := t.TempDir()

	_, err := runWithRepo(t, repo, "config", "set", "sync.branch", "bad branch")
	require.Error(t, err)
	require.NoFileExists(t, filepath.Join(repo, ".fabrik", "config.toml"))
}

func TestConfigCLIPath(t *testing.T) {
	repo := t.TempDir()

	out, err := runWithRepo(t, repo, "config", "path")
	require.NoError(t, err)
	require.Equal(t, filepath.Join(repo, ".fabrik", "config.toml"), strings.TrimSpace(out))
}

func TestConfigCLIMigrateFromYAML(t *testing.T) {
	repo := t.TempDir()
	yamlPath := filepath.Join(repo, ".fabrik", "config.yaml")
	require.NoError(t, os.MkdirAll(filepath.Dir(yamlPath), 0o755))
	yamlBody := "agent: pi\napps:\n  - cursor\nwiki:\n  dir: docs/wiki\n"
	require.NoError(t, os.WriteFile(yamlPath, []byte(yamlBody), 0o644))

	out, err := runWithRepo(t, repo, "config", "migrate")
	require.NoError(t, err)
	require.Contains(t, out, "wrote")
	require.FileExists(t, filepath.Join(repo, ".fabrik", "config.toml"))

	raw, readErr := os.ReadFile(filepath.Join(repo, ".fabrik", "config.toml"))
	require.NoError(t, readErr)
	require.Contains(t, string(raw), "[project]")
	require.Contains(t, string(raw), `agent = "pi"`)
	require.Contains(t, string(raw), `dir = "docs/wiki"`)

	keptYAML, readYAML := os.ReadFile(yamlPath)
	require.NoError(t, readYAML)
	require.Equal(t, yamlBody, string(keptYAML))
}
