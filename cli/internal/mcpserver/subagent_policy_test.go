package mcpserver

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

// TestBuildSessionSubagentEnvDefaultsToFullBuildList: a build chat that sets no
// allowlist keeps every default build subagent delegable. The role default that
// narrows the build agent's own native subagents must not reach subagent_run.
func TestBuildSessionSubagentEnvDefaultsToFullBuildList(t *testing.T) {
	setupSubagentMCPTest(t)
	ctx := WithSessionConfig(context.Background(), SessionConfig{
		RepoPath:    t.TempDir(),
		ParentAgent: "build",
	})

	runIn := withSessionSubagentEnv(ctx, subagentRunIn{Agent: "builder", Prompt: "build it"})
	require.NotNil(t, runIn.Env)
	assert.True(t, runIn.Env.HasAllowedSubagents, "a build session always carries an explicit allowlist")
	assert.Contains(t, runIn.Env.AllowedSubagents, "builder",
		"no user allowlist means the full default build list, not the scout role default")

	out, err := SubagentRun(ctx, subagentRunIn{Agent: "builder", Prompt: "build it"})
	require.NoError(t, err)
	assert.Equal(t, "done", out.Status)
}

// TestBuildSessionSubagentEnvHonoursUserAllowlist: a user-configured allowlist
// that omits builder keeps builder forbidden.
func TestBuildSessionSubagentEnvHonoursUserAllowlist(t *testing.T) {
	setupSubagentMCPTest(t)
	ctx := WithSessionConfig(context.Background(), SessionConfig{
		RepoPath:            t.TempDir(),
		ParentAgent:         "build",
		AllowedSubagents:    []string{"explore", "tester"},
		HasAllowedSubagents: true,
	})

	out, err := SubagentRun(ctx, subagentRunIn{Agent: "builder", Prompt: "build it"})
	require.Error(t, err)
	assert.Equal(t, canvasapi.SubagentErrorDeniedByRole, out.ErrorCode)
}
