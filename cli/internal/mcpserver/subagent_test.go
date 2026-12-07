package mcpserver

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func setupSubagentMCPTest(t *testing.T) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	t.Setenv("FABRIK_HOME_DIR", filepath.Join(t.TempDir(), "home"))
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	t.Setenv("FABRIK_PARENT_PROVIDER", "")
	t.Setenv("FABRIK_ACCESS_MODE", "")
	t.Setenv("FABRIK_ALLOWED_SUBAGENTS", "")
	t.Setenv("FABRIK_SUBAGENT_MODELS", "")
	t.Setenv("FABRIK_FAST_SUBAGENT_MODEL", "")
	t.Setenv("FABRIK_SUBAGENT_DEPTH", "")
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
}

func TestSubagentRunToolRegistered(t *testing.T) {
	t.Setenv("FABRIK_MCP_TOOLS", "all")
	srv := NewServer()
	cs := connectTestClient(t, srv)
	assert.Contains(t, listToolNames(t, cs), "subagent_run")
}

func TestSubagentRunToolDelegates(t *testing.T) {
	setupSubagentMCPTest(t)

	out, err := SubagentRun(context.Background(), subagentRunIn{
		Agent:    "explore",
		Prompt:   "scan the workspace",
		RepoPath: t.TempDir(),
	})
	require.NoError(t, err)
	assert.Equal(t, "done", out.Status)
	assert.Equal(t, "explore", out.Agent)
	assert.NotEmpty(t, out.Output)
	assert.NotEmpty(t, out.Provider)
}

func TestSubagentRunToolRejectsWriteOnReadOnly(t *testing.T) {
	setupSubagentMCPTest(t)
	t.Setenv("FABRIK_ACCESS_MODE", "read-only")

	_, err := SubagentRun(context.Background(), subagentRunIn{Agent: "builder", Prompt: "edit files"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "requires write access")
}
