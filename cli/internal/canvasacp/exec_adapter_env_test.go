package canvasacp

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// specEnvMap folds a launch spec's KEY=VAL env list into a map.
func specEnvMap(env []string) map[string]string {
	out := make(map[string]string, len(env))
	for _, entry := range env {
		if key, value, ok := strings.Cut(entry, "="); ok {
			out[key] = value
		}
	}
	return out
}

// TestExecAdapterInjectsHandleFabrikEnv: the exec driver cannot receive MCP
// servers over a protocol, so the session scope of a spawned `fabrik mcp`
// reaches the child CLI through env instead.
func TestExecAdapterInjectsHandleFabrikEnv(t *testing.T) {
	l := newFakeExecLauncher()
	l.stdout = "done\n"
	cfg := execTestConfig("vibe", "{prompt}")
	// Read-only exec sessions need an explicit read-only mapping (fail closed).
	cfg.AccessArgs = map[string][]string{canvasstore.AccessModeReadOnly: {"--read-only"}}
	a := newExecTestAdapter(cfg, l)

	handle, err := a.StartSession(context.Background(), "board-9", "devstral", nil)
	require.NoError(t, err)
	handle.RepoPath = t.TempDir()
	handle.AccessMode = canvasstore.AccessModeReadOnly
	handle.SubagentDepth = 2

	ch, err := a.Send(context.Background(), handle, "Say PING")
	require.NoError(t, err)
	require.NotEmpty(t, collectEvents(t, ch, 5*time.Second))

	env := specEnvMap(l.spec.Env)
	assert.Equal(t, "board-9", env["FABRIK_BOARD_ID"])
	assert.Equal(t, handle.RepoPath, env["FABRIK_REPO_PATH"])
	assert.Equal(t, "2", env["FABRIK_SUBAGENT_DEPTH"])
	assert.Equal(t, canvasstore.AccessModeReadOnly, env["FABRIK_ACCESS_MODE"])
}

// TestExecAdapterOmitsEmptyHandleFabrikEnv: a plain session exports nothing, so
// the child CLI keeps its own environment.
func TestExecAdapterOmitsEmptyHandleFabrikEnv(t *testing.T) {
	l := newFakeExecLauncher()
	l.stdout = "done\n"
	cfg := execTestConfig("vibe", "{prompt}")
	// Read-only exec sessions need an explicit read-only mapping (fail closed).
	cfg.AccessArgs = map[string][]string{canvasstore.AccessModeReadOnly: {"--read-only"}}
	a := newExecTestAdapter(cfg, l)

	handle, err := a.StartSession(context.Background(), "board-9", "devstral", nil)
	require.NoError(t, err)

	ch, err := a.Send(context.Background(), handle, "Say PING")
	require.NoError(t, err)
	require.NotEmpty(t, collectEvents(t, ch, 5*time.Second))

	env := specEnvMap(l.spec.Env)
	assert.NotContains(t, env, "FABRIK_REPO_PATH")
	assert.NotContains(t, env, "FABRIK_SUBAGENT_DEPTH")
	assert.NotContains(t, env, "FABRIK_ACCESS_MODE")
	assert.Equal(t, "board-9", env["FABRIK_BOARD_ID"], "the board always identifies the session")
}

// TestExecAdapterHandleEnvKeepsInstanceEnv: the instance config env survives and
// the handle scope wins on a conflicting key.
func TestExecAdapterHandleEnvKeepsInstanceEnv(t *testing.T) {
	l := newFakeExecLauncher()
	l.stdout = "done\n"
	cfg := execTestConfig("vibe", "{prompt}")
	cfg.Env = map[string]string{
		"FABRIK_BOARD_ID": "instance-board",
		"SOME_KEY":        "some-value",
	}
	a := newExecTestAdapter(cfg, l)

	handle, err := a.StartSession(context.Background(), "board-9", "devstral", nil)
	require.NoError(t, err)
	handle.AccessMode = canvasstore.AccessModeFull

	ch, err := a.Send(context.Background(), handle, "Say PING")
	require.NoError(t, err)
	require.NotEmpty(t, collectEvents(t, ch, 5*time.Second))

	env := specEnvMap(l.spec.Env)
	assert.Equal(t, "some-value", env["SOME_KEY"])
	assert.Equal(t, "board-9", env["FABRIK_BOARD_ID"], "the handle scope wins")
	assert.Equal(t, canvasstore.AccessModeFull, env["FABRIK_ACCESS_MODE"])

	seen := map[string]bool{}
	for _, entry := range l.spec.Env {
		key, _, _ := strings.Cut(entry, "=")
		assert.False(t, seen[key], "duplicate env key %q", key)
		seen[key] = true
	}
}
