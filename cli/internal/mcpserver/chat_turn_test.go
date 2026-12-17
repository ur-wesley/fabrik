package mcpserver

import (
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestTurnPolicyEnforcedAtDiscoveryAndExecution(t *testing.T) {
	ctx := t.Context()
	repo := initSessionRepo(t, "Existing")
	sess, board := chatFixture(t, repo, "{}")
	cfg := SessionConfig{RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID, TurnID: "turn1"}
	cs := connectTestClient(t, NewServerWithConfig(cfg))
	appendTurn(t, sess.ID, "i want to have a test build from the flutter code to the web, would it be possible?")
	id, _, err := canvasstore.LastChatRequest(ctx, sess.ID)
	require.NoError(t, err)
	require.NoError(t, canvasstore.BeginChatPolicy(ctx, sess.ID, cfg.TurnID, id, "read"))
	require.Contains(t, callSessionTool(t, cs, "fabrik_search", map[string]any{"query": "issue_show"}), "issue_show")
	for _, name := range []string{"subagent_run", "thread_delegate", "thread_worktree", "fabrik_exec", "mem_save", "issue_create", "canvas_patch", "mcp_call_tool"} {
		body := callSessionTool(t, cs, "fabrik_search", map[string]any{"query": name})
		require.NotContains(t, body, name)
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{"tool": name, "arguments": map[string]any{}}})
		require.NoError(t, err)
		require.True(t, res.IsError, name)
	}
	appendTurn(t, sess.ID, "Create an issue for this")
	id, _, err = canvasstore.LastChatRequest(ctx, sess.ID)
	require.NoError(t, err)
	require.NoError(t, canvasstore.BeginChatPolicy(ctx, sess.ID, "turn2", id, "tools"))
	require.NoError(t, canvasstore.EndChatPolicy(ctx, sess.ID, "turn1"))
	_, err = currentChatPolicy(WithSessionConfig(ctx, cfg))
	require.ErrorContains(t, err, "no longer active")
	cfg.TurnID = "turn2"
	policy, err := currentChatPolicy(WithSessionConfig(ctx, cfg))
	require.NoError(t, err)
	require.True(t, policy.allows("issue_create"))
	require.False(t, policy.allows("subagent_run"))
	require.NoError(t, canvasstore.EndChatPolicy(ctx, sess.ID, "turn2"))
	_, err = currentChatPolicy(WithSessionConfig(ctx, cfg))
	require.ErrorContains(t, err, "no longer active")
}
