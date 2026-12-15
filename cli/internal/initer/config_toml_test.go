package initer

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func TestInitWritesCanonicalConfigToml(t *testing.T) {
	repo := t.TempDir()
	f := &exec.Fake{}
	d, _ := testEnv(t, repo, f)
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true, Apps: []string{"cursor"}}, d))

	tomlPath := filepath.Join(repo, ".fabrik", "config.toml")
	require.FileExists(t, tomlPath)
	cfg, err := store.LoadProjectConfig(repo)
	require.NoError(t, err)
	assert.Equal(t, []string{"cursor"}, cfg.Project.Apps)
}

func TestInitReadsAppsFromConfigTomlBeforeYAML(t *testing.T) {
	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".fabrik", "config.toml"),
		[]byte("[project]\napps = [\"cursor\"]\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".fabrik", "config.yaml"),
		[]byte("apps:\n  - pi\n"), 0o644))

	f := &exec.Fake{}
	d, out := testEnv(t, repo, f)
	d.SelectApps = func([]string, bool) ([]string, error) {
		return nil, errors.New("must not prompt when config.toml lists apps")
	}
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true, JSON: true}, d))

	var parsed initJSON
	require.NoError(t, json.Unmarshal(out.Bytes(), &parsed))
	assert.Equal(t, []string{"cursor"}, parsed.Apps)
}

func TestInitReadsLegacyYAMLAppsAndWritesCanonicalToml(t *testing.T) {
	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".fabrik", "config.yaml"),
		[]byte("agent: pi\napps:\n  - cursor\n  - pi\n"), 0o644))

	f := &exec.Fake{}
	d, _ := testEnv(t, repo, f)
	d.SelectApps = func([]string, bool) ([]string, error) {
		return nil, errors.New("must not prompt when config.yaml lists apps")
	}
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true}, d))

	cfg, err := store.LoadProjectConfig(repo)
	require.NoError(t, err)
	assert.Equal(t, []string{"cursor", "pi"}, cfg.Project.Apps)
	require.FileExists(t, filepath.Join(repo, ".fabrik", "config.toml"))
}

func TestInitRepairsEmptyAppsIntoCanonicalToml(t *testing.T) {
	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".fabrik", "config.yaml"),
		[]byte("apps:\n\nagent: pi\n"), 0o644))

	f := &exec.Fake{}
	d, _ := testEnv(t, repo, f)
	require.NoError(t, Init(context.Background(), Config{
		RepoPath: repo, Yes: true, Apps: []string{"cursor", "pi"},
	}, d))

	cfg, err := store.LoadProjectConfig(repo)
	require.NoError(t, err)
	assert.Equal(t, []string{"cursor", "pi"}, cfg.Project.Apps)
	require.FileExists(t, filepath.Join(repo, ".fabrik", "config.toml"))
}

func TestInitTOMLOnlyGetsAppsAndCreatesNoYAML(t *testing.T) {
	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".fabrik", "config.toml"),
		[]byte("[sync]\nissues = false\n"), 0o644))

	f := &exec.Fake{}
	d, out := testEnv(t, repo, f)
	d.SelectApps = func([]string, bool) ([]string, error) {
		return nil, errors.New("must not prompt when --apps is passed")
	}
	require.NoError(t, Init(context.Background(), Config{
		RepoPath: repo, Yes: true, Apps: []string{"cursor"}, JSON: true,
	}, d))

	var parsed initJSON
	require.NoError(t, json.Unmarshal(out.Bytes(), &parsed))
	assert.Equal(t, []string{"cursor"}, parsed.Apps)

	cfg, err := store.LoadProjectConfig(repo)
	require.NoError(t, err)
	assert.Equal(t, []string{"cursor"}, cfg.Project.Apps)
	assert.False(t, cfg.Sync.Issues, "existing TOML sync settings must survive")
	assert.NoFileExists(t, filepath.Join(repo, ".fabrik", "config.yaml"),
		"TOML-only repo must not gain a legacy config.yaml mirror")
}
