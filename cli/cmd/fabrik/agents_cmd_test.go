package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// agentsTestStore points the global canvas store at a temp dir for one test.
func agentsTestStore(t *testing.T) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
}

// TestAgentsCLIAddListRemoveRoundTrip: add persists an instance, list reports
// it, and remove deletes it again.
func TestAgentsCLIAddListRemoveRoundTrip(t *testing.T) {
	agentsTestStore(t)

	out, err := run(t, "agents", "add", "myapp",
		"--driver", "exec", "--cmd", "myapp",
		"--arg=--json", "--model", "m1",
		"--output", "jsonl", "--prompt-mode", "file", "--env", "FOO=bar")
	require.NoError(t, err)
	assert.Contains(t, out, "myapp")
	assert.Contains(t, out, "Next", "the command tells the user the next action")

	cfg, err := canvasstore.GetCanvasConfig(t.Context())
	require.NoError(t, err)
	inst, ok := cfg.ACP.Instances["myapp"]
	require.True(t, ok, "instance persisted into ACP.Instances")
	assert.Equal(t, "exec", inst.Driver)
	assert.Equal(t, []string{"myapp", "--json"}, inst.Command)
	assert.Equal(t, "m1", inst.DefaultModel)
	assert.Equal(t, "jsonl", inst.Output)
	assert.Equal(t, "file", inst.PromptMode)
	assert.Equal(t, "bar", inst.Env["FOO"])
	assert.True(t, inst.Enabled)

	out, err = run(t, "agents", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "myapp")
	assert.Contains(t, out, "exec")

	_, err = run(t, "agents", "remove", "myapp")
	require.NoError(t, err)

	cfg, err = canvasstore.GetCanvasConfig(t.Context())
	require.NoError(t, err)
	_, ok = cfg.ACP.Instances["myapp"]
	assert.False(t, ok, "instance is gone after remove")

	out, err = run(t, "agents", "list")
	require.NoError(t, err)
	assert.NotContains(t, out, "myapp")
}

// TestAgentsCLIAddValidates: an invalid driver is rejected and nothing is saved.
func TestAgentsCLIAddValidates(t *testing.T) {
	agentsTestStore(t)

	_, err := run(t, "agents", "add", "bad", "--driver", "nope", "--cmd", "bad")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "driver")

	cfg, err := canvasstore.GetCanvasConfig(t.Context())
	require.NoError(t, err)
	assert.NotContains(t, cfg.ACP.Instances, "bad")
}

// TestAgentsCLIRemoveUnknown: removing an unknown instance fails and lists the
// configured ids.
func TestAgentsCLIRemoveUnknown(t *testing.T) {
	agentsTestStore(t)

	_, err := run(t, "agents", "remove", "ghost")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ghost")
}

// TestAgentsCLICheckExecReportsBinary: check reports the resolved binary for an
// exec instance and marks an acp handshake as skipped.
func TestAgentsCLICheckExecReportsBinary(t *testing.T) {
	agentsTestStore(t)

	_, err := run(t, "agents", "add", "myapp", "--driver", "exec", "--cmd", "myapp", "--model", "m1")
	require.NoError(t, err)

	prev := agentsLookPath
	agentsLookPath = func(name string) (string, error) {
		return "/usr/local/bin/" + name, nil
	}
	t.Cleanup(func() { agentsLookPath = prev })

	out, err := run(t, "agents", "check", "myapp")
	require.NoError(t, err)
	assert.Contains(t, out, "/usr/local/bin/myapp")

	_, err = run(t, "agents", "add", "acpapp", "--driver", "acp", "--cmd", "acpapp")
	require.NoError(t, err)
	out, err = run(t, "agents", "check", "acpapp")
	require.NoError(t, err)
	assert.Contains(t, strings.ToLower(out), "handshake")
}
