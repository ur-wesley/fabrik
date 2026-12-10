package canvasapi

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// stubAgentLookPath replaces the PATH seam for one test.
func stubAgentLookPath(t *testing.T, found ...string) {
	t.Helper()
	allow := make(map[string]bool, len(found))
	for _, name := range found {
		allow[name] = true
	}
	prev := agentLookPath
	agentLookPath = func(name string) (string, error) {
		if allow[name] {
			return filepath.Join("/usr/bin", name), nil
		}
		return "", errors.New("not found in PATH")
	}
	t.Cleanup(func() { agentLookPath = prev })
}

// TestDefaultAgentInstancesFollowPath: the shipped defaults are enabled only
// when their binary resolves, and they carry the documented launch settings.
func TestDefaultAgentInstancesFollowPath(t *testing.T) {
	withVibe := defaultAgentInstances(func(name string) (string, error) {
		if name == "vibe" {
			return "/usr/bin/vibe", nil
		}
		return "", errors.New("not found in PATH")
	})
	vibe, ok := withVibe["vibe"]
	require.True(t, ok, "vibe default instance exists")
	assert.True(t, vibe.Enabled)
	assert.Equal(t, "exec", vibe.Driver)
	assert.Equal(t, "Mistral Vibe", vibe.DisplayName)
	assert.Equal(t, "deepseek-v4-1-flash-1017", vibe.DefaultModel)
	assert.Equal(t, "jsonl", vibe.Output)
	assert.Equal(t, "file", vibe.PromptMode)
	assert.Equal(t, "vibe", vibe.Command[0])
	joined := strings.Join(vibe.Command, " ")
	for _, want := range []string{"--auto-approve", "--trust", "{model}", "{thinking}", "{workdir}", "{prompt_file}"} {
		assert.Contains(t, joined, want)
	}

	vibeACP, ok := withVibe["vibe-acp"]
	require.True(t, ok, "vibe-acp default instance exists")
	assert.False(t, vibeACP.Enabled, "vibe-acp stays disabled while the binary is missing")
	assert.Equal(t, "acp", vibeACP.Driver)
	assert.Equal(t, []string{"vibe-acp"}, vibeACP.Command)

	none := defaultAgentInstances(func(string) (string, error) {
		return "", errors.New("not found in PATH")
	})
	assert.False(t, none["vibe"].Enabled)
	assert.False(t, none["vibe-acp"].Enabled)

	both := defaultAgentInstances(func(name string) (string, error) {
		return filepath.Join("/usr/bin", name), nil
	})
	assert.True(t, both["vibe"].Enabled)
	assert.True(t, both["vibe-acp"].Enabled)
}

// TestAgentInstancesUserConfigWins: a stored instance always shadows the
// shipped default with the same id, and other defaults stay available.
func TestAgentInstancesUserConfigWins(t *testing.T) {
	stubAgentLookPath(t, "vibe")
	cfg := canvasstore.DefaultCanvasConfig()
	cfg.ACP.Instances = map[string]canvasstore.ProviderInstanceConfig{
		"vibe": {
			ID: "vibe", Driver: "acp", Command: []string{"my-vibe", "--acp"},
			DisplayName: "My Vibe", DefaultModel: "mine", Enabled: true,
		},
	}

	merged := agentInstances(cfg)
	got := merged["vibe"]
	assert.Equal(t, "acp", got.Driver)
	assert.Equal(t, []string{"my-vibe", "--acp"}, got.Command)
	assert.Equal(t, "My Vibe", got.DisplayName)
	assert.Equal(t, "mine", got.DefaultModel)
	assert.Contains(t, merged, "vibe-acp", "untouched default instances survive the merge")
}

// TestResolveAgentInstanceMatchesCaseInsensitively: provider lookup accepts the
// bare id, the driver-prefixed id, and any casing.
func TestResolveAgentInstanceMatchesCaseInsensitively(t *testing.T) {
	stubAgentLookPath(t, "vibe")
	cfg := canvasstore.DefaultCanvasConfig()
	cfg.ACP.Instances = map[string]canvasstore.ProviderInstanceConfig{
		"myapp": {ID: "myapp", Driver: "acp", Command: []string{"myapp"}, Enabled: true},
	}

	for _, name := range []string{"myapp", "MyApp", "acp:myapp", "exec:MYAPP", "  myapp  "} {
		id, inst, ok := resolveAgentInstance(cfg, name)
		require.True(t, ok, "resolves %q", name)
		assert.Equal(t, "myapp", id)
		assert.Equal(t, "acp", inst.Driver)
	}

	if _, _, ok := resolveAgentInstance(cfg, "nope"); ok {
		t.Fatal("unknown name must not resolve")
	}
	if _, _, ok := resolveAgentInstance(cfg, "acp:myapp:extra"); ok {
		t.Fatal("a model target must not resolve as an instance id")
	}
}

// TestListAgentInstanceModelsPrefersConfig: configured models win over the
// default model, and an instance without either falls back to its adapter.
func TestListAgentInstanceModelsPrefersConfig(t *testing.T) {
	cfg := canvasstore.DefaultCanvasConfig()

	fromList := canvasstore.ProviderInstanceConfig{
		ID: "x", Driver: "exec", Command: []string{"x"}, Enabled: true,
		Models: []string{"a", "b"}, DefaultModel: "c",
	}
	models, err := listAgentInstanceModels(t.Context(), "x", fromList, cfg)
	require.NoError(t, err)
	require.Len(t, models, 2)
	assert.Equal(t, "a", models[0].ID)
	assert.Equal(t, "b", models[1].ID)

	fromDefault := canvasstore.ProviderInstanceConfig{
		ID: "y", Driver: "exec", Command: []string{"y"}, Enabled: true, DefaultModel: "only",
	}
	models, err = listAgentInstanceModels(t.Context(), "y", fromDefault, cfg)
	require.NoError(t, err)
	require.Len(t, models, 1)
	assert.Equal(t, "only", models[0].ID)

	disabled := fromList
	disabled.Enabled = false
	_, err = listAgentInstanceModels(t.Context(), "x", disabled, cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "disabled")
}
