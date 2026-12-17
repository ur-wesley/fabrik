package mcpserver

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/chatintent"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

// chatActionHost starts a live loopback host whose /v1/ship endpoint records the
// forwarded body. It returns the scoped session token the MCP session must use.
func chatActionHost(t *testing.T, sessID, boardID string, captured *string) string {
	t.Helper()
	dir := os.Getenv("FABRIK_CANVAS_DIR")
	require.NotEmpty(t, dir, "chatFixture must set the canvas dir first")
	h := &hostipc.Handlers{Ship: func(_, _ string, _ bool, body []byte) (int, any) {
		if captured != nil {
			*captured = string(body)
		}
		return 200, map[string]any{
			"ok":        true,
			"operation": "chat_action",
			"commits":   []map[string]any{{"sha": "abc1234", "subject": "feat: grouped"}},
		}
	}}
	srv, err := hostipc.NewServer(dir, h)
	require.NoError(t, err)
	t.Cleanup(func() { _ = srv.Close() })
	return srv.MintSession(sessID, boardID)
}

// beginAgentChatTurn appends the current user message and grants the live
// tools turn to the agent for turnID.
func beginAgentChatTurn(t *testing.T, sessID, turnID, message string, gitWrite bool) {
	t.Helper()
	ctx := t.Context()
	msg, err := canvasstore.AppendChatMessage(ctx, sessID, "user", message, "", "")
	require.NoError(t, err)
	require.NoError(t, canvasstore.BeginChatPolicy(ctx, sessID, turnID, msg.ID, "tools"))
	require.NoError(t, canvasstore.BeginAgentTurn(ctx, sessID, turnID, msg.ID, gitWrite))
}

func beginReadChatTurn(t *testing.T, sessID, turnID, message string) {
	t.Helper()
	ctx := t.Context()
	msg, err := canvasstore.AppendChatMessage(ctx, sessID, "user", message, "", "")
	require.NoError(t, err)
	require.NoError(t, canvasstore.BeginChatPolicy(ctx, sessID, turnID, msg.ID, "read"))
}

// TestChatAgentTurnDiscoversAndForwardsCommit proves the new tools are
// discoverable through fabrik_search and that fabrik_call forwards only the
// narrow host contract: current turn identity, evidence, snapshot id and groups.
func TestChatAgentTurnDiscoversAndForwardsCommit(t *testing.T) {
	repo := initSessionRepo(t, "Existing ticket")
	sess, board := chatFixture(t, repo, `{}`)
	const message = "git commit everything grouped logically and by change with a short concise conventional message."
	beginAgentChatTurn(t, sess.ID, "turn1", message, true)
	var body string
	token := chatActionHost(t, sess.ID, board.ID, &body)
	cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
		RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID,
		TurnID: "turn1", HostToken: token, AccessMode: "full",
	}))

	catalog := callSessionTool(t, cs, "fabrik_search", map[string]any{"query": "git"})
	require.Contains(t, catalog, "git_inspect")
	require.Contains(t, catalog, "git_commit")
	require.NotContains(t, catalog, "git_ship", "the broad ship tool stays unavailable")
	schema := callSessionTool(t, cs, "fabrik_search", map[string]any{"query": "git_commit"})
	require.Contains(t, schema, "input_schema")
	// Existing ticket reads stay available under the same write gate: a Git
	// request does not authorize creating a ticket.
	tickets := callSessionTool(t, cs, "fabrik_search", map[string]any{"query": "ticket"})
	require.Contains(t, tickets, "issue_show")
	require.NotContains(t, tickets, "issue_create")

	result := callSessionTool(t, cs, "fabrik_call", map[string]any{
		"tool": "git_commit",
		"arguments": map[string]any{
			"evidence":    message,
			"snapshot_id": "snap-1",
			"groups": []map[string]any{
				{"subject": "feat: grouped change", "ids": []string{"file:main.go"}},
			},
		},
	})
	require.Contains(t, result, "abc1234")

	var payload map[string]any
	require.NoError(t, json.Unmarshal([]byte(body), &payload), body)
	assert.Equal(t, "chat_action", payload["action"])
	assert.Equal(t, "git_commit", payload["operation"])
	assert.Equal(t, "turn1", payload["turn_id"])
	assert.Equal(t, sess.ID, payload["session_id"])
	assert.Equal(t, board.ID, payload["board_id"])
	assert.Equal(t, "snap-1", payload["snapshot_id"])
	assert.Equal(t, message, payload["evidence"])
	for _, forbidden := range []string{"repo_path", "project_path", "model", "provider", "agent"} {
		_, ok := payload[forbidden]
		assert.False(t, ok, "the model must not set %s", forbidden)
	}
	groups, ok := payload["groups"].([]any)
	require.True(t, ok, "groups: %v", payload["groups"])
	require.Len(t, groups, 1)
}

// TestChatAgentTurnForwardsEachOperation covers inspect, local build and
// implementation forwarding with their own minimal argument shapes.
func TestChatAgentTurnForwardsEachOperation(t *testing.T) {
	cases := []struct {
		name      string
		message   string
		arguments map[string]any
		operation string
	}{
		{
			name:      "inspect",
			message:   "Show me what is staged.",
			arguments: map[string]any{},
			operation: "git_inspect",
		},
		{
			name:    "local build",
			message: "Build the project locally.",
			arguments: map[string]any{
				"evidence": "Build the project locally.",
				"target":   "go build",
			},
			operation: "local_build",
		},
		{
			name:    "implement",
			message: "Fix the login bug.",
			arguments: map[string]any{
				"evidence": "Fix the login bug.",
				"target":   "login fix",
			},
			operation: "implement",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := initSessionRepo(t, "Existing ticket")
			sess, board := chatFixture(t, repo, `{}`)
			beginAgentChatTurn(t, sess.ID, "turn1", tc.message, true)
			var body string
			token := chatActionHost(t, sess.ID, board.ID, &body)
			cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
				RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID,
				TurnID: "turn1", HostToken: token,
			}))

			callSessionTool(t, cs, "fabrik_call", map[string]any{
				"tool": tc.operation, "arguments": tc.arguments,
			})
			var payload map[string]any
			require.NoError(t, json.Unmarshal([]byte(body), &payload), body)
			assert.Equal(t, "chat_action", payload["action"])
			assert.Equal(t, tc.operation, payload["operation"])
			assert.Equal(t, "turn1", payload["turn_id"])
		})
	}
}

// TestChatReadTurnInspectsButCannotMutate: a live read turn can inspect the
// checkout but does not discover or run a commit.
func TestChatReadTurnInspectsButCannotMutate(t *testing.T) {
	repo := initSessionRepo(t, "Existing ticket")
	sess, board := chatFixture(t, repo, `{}`)
	beginReadChatTurn(t, sess.ID, "turn1", "Show me what is staged.")
	var body string
	token := chatActionHost(t, sess.ID, board.ID, &body)
	cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
		RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID,
		TurnID: "turn1", HostToken: token,
	}))

	catalog := callSessionTool(t, cs, "fabrik_search", map[string]any{"query": "git"})
	require.Contains(t, catalog, "git_inspect")
	require.NotContains(t, catalog, "git_commit")

	callSessionTool(t, cs, "fabrik_call", map[string]any{"tool": "git_inspect", "arguments": map[string]any{}})
	var payload map[string]any
	require.NoError(t, json.Unmarshal([]byte(body), &payload))
	assert.Equal(t, "git_inspect", payload["operation"])

	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{
		"tool": "git_commit",
		"arguments": map[string]any{
			"evidence": "Show me what is staged.",
			"groups":   []map[string]any{{"subject": "x", "ids": []string{"a"}}},
		},
	}})
	require.NoError(t, err)
	require.True(t, res.IsError, "a read turn cannot commit")
}

// TestChatAgentTurnStaleAndCrossSession: a finished turn, a newer user message
// and another session that reuses the same turn id are all denied.
func TestChatAgentTurnStaleAndCrossSession(t *testing.T) {
	ctx := t.Context()

	t.Run("ended turn", func(t *testing.T) {
		repo := initSessionRepo(t, "Existing ticket")
		sess, board := chatFixture(t, repo, `{}`)
		beginAgentChatTurn(t, sess.ID, "turn1", "git commit everything", true)
		require.NoError(t, canvasstore.EndChatPolicy(ctx, sess.ID, "turn1"))
		cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
			RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID, TurnID: "turn1",
		}))
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{
			"tool": "git_commit", "arguments": map[string]any{
				"evidence": "git commit everything",
				"groups":   []map[string]any{{"subject": "x", "ids": []string{"a"}}},
			},
		}})
		require.NoError(t, err)
		require.True(t, res.IsError)
	})

	t.Run("newer user message", func(t *testing.T) {
		repo := initSessionRepo(t, "Existing ticket")
		sess, board := chatFixture(t, repo, `{}`)
		beginAgentChatTurn(t, sess.ID, "turn1", "git commit everything", true)
		appendTurn(t, sess.ID, "and how do I commit?")
		cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
			RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID, TurnID: "turn1",
		}))
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{
			"tool": "git_commit", "arguments": map[string]any{
				"evidence": "git commit everything",
				"groups":   []map[string]any{{"subject": "x", "ids": []string{"a"}}},
			},
		}})
		require.NoError(t, err)
		require.True(t, res.IsError)
	})

	t.Run("cross session", func(t *testing.T) {
		repo := initSessionRepo(t, "Existing ticket")
		sess, board := chatFixture(t, repo, `{}`)
		beginAgentChatTurn(t, sess.ID, "turn1", "git commit everything", true)
		other, err := canvasstore.CreateACPSessionWithOptions(ctx, board.ID, "opencode", "test", "[]",
			canvasstore.CreateACPSessionOptions{Agent: "general"})
		require.NoError(t, err)
		cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
			RawTools: "chat", Cwd: repo, SessionID: other.ID, BoardID: board.ID, TurnID: "turn1",
		}))
		catalog := callSessionTool(t, cs, "fabrik_search", map[string]any{"query": "git"})
		require.NotContains(t, catalog, "git_commit", "another session never inherits a grant")
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{
			"tool": "git_commit", "arguments": map[string]any{
				"evidence": "git commit everything",
				"groups":   []map[string]any{{"subject": "x", "ids": []string{"a"}}},
			},
		}})
		require.NoError(t, err)
		require.True(t, res.IsError)
	})
}

// TestChatActionNoModelIdentityOverride: the model cannot redirect the
// operation to another repository, session, turn or provider.
func TestChatActionNoModelIdentityOverride(t *testing.T) {
	repo := initSessionRepo(t, "Existing ticket")
	sess, board := chatFixture(t, repo, `{}`)
	beginAgentChatTurn(t, sess.ID, "turn1", "git commit everything", true)
	token := chatActionHost(t, sess.ID, board.ID, nil)
	cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
		RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID,
		TurnID: "turn1", HostToken: token,
	}))

	for _, key := range []string{"repo_path", "session_id", "turn_id", "model"} {
		res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{
			"tool": "git_commit",
			"arguments": map[string]any{
				key:        "override",
				"evidence": "git commit everything",
				"groups":   []map[string]any{{"subject": "x", "ids": []string{"a"}}},
			},
		}})
		require.NoError(t, err)
		require.True(t, res.IsError, key)
		assert.Contains(t, toolResultJSON(t, res), "current thread")
	}
}

// TestChatActionNeverFallsBackOffline: a chat action forwards only to the live
// host; without one the call fails instead of running in-process.
func TestChatActionNeverFallsBackOffline(t *testing.T) {
	repo := initSessionRepo(t, "Existing ticket")
	sess, board := chatFixture(t, repo, `{}`)
	beginReadChatTurn(t, sess.ID, "turn1", "Show me what is staged.")
	cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
		RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID, TurnID: "turn1",
	}))

	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{
		"tool": "git_inspect", "arguments": map[string]any{},
	}})
	require.NoError(t, err)
	require.True(t, res.IsError, "no host means no inspection")
	assert.Contains(t, toolResultJSON(t, res), "host")
}

// chatStatusHost starts a live loopback host whose /v1/ship endpoint answers
// with a fixed status and body, so the chat action result path can be driven
// without a real Git operation.
func chatStatusHost(t *testing.T, sessID, boardID string, status int, resp any) string {
	t.Helper()
	dir := os.Getenv("FABRIK_CANVAS_DIR")
	require.NotEmpty(t, dir, "chatFixture must set the canvas dir first")
	h := &hostipc.Handlers{Ship: func(_, _ string, _ bool, _ []byte) (int, any) {
		return status, resp
	}}
	srv, err := hostipc.NewServer(dir, h)
	require.NoError(t, err)
	t.Cleanup(func() { _ = srv.Close() })
	return srv.MintSession(sessID, boardID)
}

// partialCommitBody is a host answer for a grouped commit that landed its first
// group and then failed: HTTP 200 with ok:false, the real commit and the exact
// remaining work.
func partialCommitBody() map[string]any {
	return map[string]any{
		"ok":        false,
		"action":    "git_commit",
		"partial":   true,
		"commits":   []map[string]any{{"sha": "abc1234", "subject": "feat: first group"}},
		"remaining": []string{"beta.go", "beta_test.go"},
		"error":     "fabrik: git hook failed on group 2",
	}
}

// TestChatActionPartialCommitKeepsStructuredResult: a partially successful
// grouped commit must reach the model as an error that still carries the
// commits, their hashes, the remaining paths and the failure — never as a
// dropped body and never as a false success.
func TestChatActionPartialCommitKeepsStructuredResult(t *testing.T) {
	repo := initSessionRepo(t, "Existing ticket")
	sess, board := chatFixture(t, repo, `{}`)
	const message = "git commit everything grouped logically and by change with a short concise conventional message."
	beginAgentChatTurn(t, sess.ID, "turn1", message, true)
	token := chatStatusHost(t, sess.ID, board.ID, 200, partialCommitBody())
	cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
		RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID,
		TurnID: "turn1", HostToken: token,
	}))

	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{
		"tool": "git_commit",
		"arguments": map[string]any{
			"evidence":    message,
			"snapshot_id": "snap-1",
			"groups": []map[string]any{
				{"subject": "feat: first group", "ids": []string{"file:alpha.go"}},
			},
		},
	}})
	require.NoError(t, err)
	require.True(t, res.IsError, "a partial commit is not a success")
	text := toolResultJSON(t, res)
	assert.Contains(t, text, "abc1234", "the landed commit hash must survive")
	assert.Contains(t, text, "feat: first group", "the landed commit subject must survive")
	assert.Contains(t, text, "beta.go", "the remaining paths must survive")
	assert.Contains(t, text, "git hook failed on group 2", "the exact failure must survive")
	assert.Contains(t, text, `"ok":false`)
	assert.Contains(t, text, `"partial":true`)
}

// TestChatActionRefusalKeepsPlainError: a 403 policy refusal keeps its plain
// error and never becomes a structured semi-result.
func TestChatActionRefusalKeepsPlainError(t *testing.T) {
	repo := initSessionRepo(t, "Existing ticket")
	sess, board := chatFixture(t, repo, `{}`)
	const message = "git commit everything grouped logically and by change with a short concise conventional message."
	beginAgentChatTurn(t, sess.ID, "turn1", message, true)
	token := chatStatusHost(t, sess.ID, board.ID, 403, map[string]any{
		"ok":        false,
		"commits":   []map[string]any{{"sha": "decoy99", "subject": "feat: not real"}},
		"error":     `fabrik: the current request does not authorize "git_commit"`,
		"partial":   true,
		"remaining": []string{"alpha.go"},
	})
	cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
		RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID,
		TurnID: "turn1", HostToken: token,
	}))

	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{
		"tool": "git_commit",
		"arguments": map[string]any{
			"evidence":    message,
			"snapshot_id": "snap-1",
			"groups": []map[string]any{
				{"subject": "feat: first group", "ids": []string{"file:alpha.go"}},
			},
		},
	}})
	require.NoError(t, err)
	require.True(t, res.IsError)
	text := toolResultJSON(t, res)
	assert.Contains(t, text, "does not authorize")
	assert.NotContains(t, text, "decoy99", "a refusal carries no structured result")
}

// TestChatGitCommitRequiresSnapshotID: the git_commit schema and payload
// validation both require the snapshot id git_inspect returned.
func TestChatGitCommitRequiresSnapshotID(t *testing.T) {
	var commitSchema *chatActionSchema
	for i := range chatActionTools {
		if chatActionTools[i].Name == chatintent.OperationGitCommit {
			commitSchema = &chatActionTools[i]
			break
		}
	}
	require.NotNil(t, commitSchema, "git_commit schema must be catalogued")
	required, ok := commitSchema.Schema["required"].([]string)
	require.True(t, ok, "required: %v", commitSchema.Schema["required"])
	assert.Contains(t, required, "snapshot_id")

	repo := initSessionRepo(t, "Existing ticket")
	sess, board := chatFixture(t, repo, `{}`)
	beginAgentChatTurn(t, sess.ID, "turn1", "git commit everything", true)
	token := chatActionHost(t, sess.ID, board.ID, nil)
	cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
		RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID,
		TurnID: "turn1", HostToken: token,
	}))
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{
		"tool": "git_commit",
		"arguments": map[string]any{
			"evidence": "git commit everything",
			"groups":   []map[string]any{{"subject": "feat: grouped", "ids": []string{"file:main.go"}}},
		},
	}})
	require.NoError(t, err)
	require.True(t, res.IsError, "git_commit without snapshot_id must fail")
	assert.Contains(t, toolResultJSON(t, res), "snapshot_id is required")
}

// TestChatGitInspectResultOrderAndPreviewElision covers the git_inspect tool
// result shape: handle fields first, indented JSON, and hunk previews elided
// when a large snapshot would otherwise exceed the result budget.
func TestChatGitInspectResultOrderAndPreviewElision(t *testing.T) {
	t.Run("field order", func(t *testing.T) {
		repo := initSessionRepo(t, "Existing ticket")
		sess, board := chatFixture(t, repo, `{}`)
		beginReadChatTurn(t, sess.ID, "turn1", "Show me what is staged.")
		token := chatStatusHost(t, sess.ID, board.ID, 200, map[string]any{
			"ok": true, "action": "git_inspect", "dir": repo, "message_id": "msg-1",
			"snapshot_id": "snap-order",
			"snapshot": map[string]any{
				"id": "snap-order", "root": repo, "branch": "main", "head": "abc123", "clean": false,
				"changes": []map[string]any{{
					"id": "file:alpha.go", "source": "unstaged", "kind": "modified",
					"path": "alpha.go", "additions": 1, "deletions": 0,
					"hunks": []map[string]any{{
						"index": 0, "oldStart": 1, "oldLines": 1, "newStart": 1, "newLines": 1,
						"additions": 1, "deletions": 0, "preview": "+alpha",
					}},
				}},
			},
		})
		cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
			RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID,
			TurnID: "turn1", HostToken: token,
		}))
		text := callSessionTool(t, cs, "fabrik_call", map[string]any{
			"tool": "git_inspect", "arguments": map[string]any{},
		})
		assert.Contains(t, text, "\n", "git_inspect must be indented, not single-line")
		idxSnapshotID := strings.Index(text, `"snapshot_id"`)
		idxID := strings.Index(text, `"id"`)
		idxChanges := strings.Index(text, `"changes"`)
		require.GreaterOrEqual(t, idxSnapshotID, 0, text)
		require.GreaterOrEqual(t, idxID, 0, text)
		require.GreaterOrEqual(t, idxChanges, 0, text)
		assert.Less(t, idxSnapshotID, idxChanges, "snapshot_id must precede changes: %s", text)
		assert.Less(t, idxID, idxChanges, "snapshot id must precede changes: %s", text)
	})

	t.Run("large snapshot elides previews", func(t *testing.T) {
		repo := initSessionRepo(t, "Existing ticket")
		sess, board := chatFixture(t, repo, `{}`)
		beginReadChatTurn(t, sess.ID, "turn1", "Show me what is staged.")
		bigPreview := "PREVIEW_MARKER" + strings.Repeat("+ a long preview line\n", 4000)
		token := chatStatusHost(t, sess.ID, board.ID, 200, map[string]any{
			"ok": true, "action": "git_inspect", "dir": repo, "message_id": "msg-1",
			"snapshot": map[string]any{
				"id": "big-snap", "root": repo, "branch": "main", "head": "abc123", "clean": false,
				"changes": []map[string]any{
					{
						"id": "hunk:one", "source": "unstaged", "kind": "modified",
						"path": "one.go", "additions": 7, "deletions": 0,
						"hunk": map[string]any{
							"context": "ctx-one", "index": 0, "oldStart": 1, "oldLines": 1,
							"newStart": 1, "newLines": 1, "additions": 7, "deletions": 0,
							"preview": bigPreview,
						},
					},
					{
						"id": "hunk:two", "source": "unstaged", "kind": "modified",
						"path": "two.go", "additions": 3, "deletions": 0,
						"hunks": []map[string]any{{
							"context": "ctx-two", "index": 0, "oldStart": 1, "oldLines": 1,
							"newStart": 1, "newLines": 1, "additions": 3, "deletions": 0,
							"preview": bigPreview,
						}},
					},
				},
			},
		})
		cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
			RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID,
			TurnID: "turn1", HostToken: token,
		}))
		text := callSessionTool(t, cs, "fabrik_call", map[string]any{
			"tool": "git_inspect", "arguments": map[string]any{},
		})
		assert.Less(t, len(text), 24*1024, "large git_inspect result must fit the tool budget")
		assert.NotContains(t, text, "PREVIEW_MARKER", "hunk previews must be elided")
		assert.Contains(t, text, `"snapshot_id": "big-snap"`)
		for _, id := range []string{"hunk:one", "hunk:two"} {
			assert.Contains(t, text, id, "change id must survive size elision")
		}
		assert.Contains(t, text, "one.go")
		assert.Contains(t, text, "two.go")
		assert.Contains(t, text, "ctx-one", "hunk context must survive size elision")
	})
}

// TestHostCallChatActionTimeoutBudget: the chat action RPC uses the host's 15m
// operation budget, not the generic 5m ship cap.
func TestHostCallChatActionTimeoutBudget(t *testing.T) {
	assert.Equal(t, 15*time.Minute, chatActionHostTimeout)
	assert.Equal(t, 5*time.Minute, hostCallTimeout("/v1/ship"))
	assert.Equal(t, 5*time.Minute, hostCallTimeout("/v1/worktree"))
	assert.Equal(t, 60*time.Second, hostCallTimeout("/v1/delegate"))
}

// TestChatRemoteGitDiscoveryRequiresGitWriteAndWritableSession covers the new
// remote-Git chat actions in fabrik_search: they appear only on a live agent
// turn that carries the Git-write grant on a writable thread.
func TestChatRemoteGitDiscoveryRequiresGitWriteAndWritableSession(t *testing.T) {
	t.Run("granted turn discovers all three", func(t *testing.T) {
		repo := initSessionRepo(t, "Existing ticket")
		sess, board := chatFixture(t, repo, `{}`)
		beginAgentChatTurn(t, sess.ID, "turn1", "git pull and push and fetch", true)
		token := chatActionHost(t, sess.ID, board.ID, nil)
		cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
			RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID,
			TurnID: "turn1", HostToken: token, AccessMode: "full",
		}))

		for q, want := range map[string]string{
			"git pull": "git_pull", "git push": "git_push", "git fetch": "git_fetch",
			"pull": "git_pull", "push": "git_push", "fetch": "git_fetch",
		} {
			catalog := callSessionTool(t, cs, "fabrik_search", map[string]any{"query": q})
			require.Contains(t, catalog, want, "query %q", q)
		}
		for _, q := range []string{"git", "remote sync"} {
			catalog := callSessionTool(t, cs, "fabrik_search", map[string]any{"query": q})
			for _, name := range []string{"git_fetch", "git_pull", "git_push"} {
				require.Contains(t, catalog, name, "query %q", q)
			}
		}
		schema := callSessionTool(t, cs, "fabrik_search", map[string]any{"query": "git_push"})
		require.Contains(t, schema, "input_schema")
	})

	t.Run("no git write hides remote tools", func(t *testing.T) {
		repo := initSessionRepo(t, "Existing ticket")
		sess, board := chatFixture(t, repo, `{}`)
		beginAgentChatTurn(t, sess.ID, "turn1", "git pull and push and fetch", false)
		token := chatActionHost(t, sess.ID, board.ID, nil)
		cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
			RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID,
			TurnID: "turn1", HostToken: token, AccessMode: "full",
		}))
		catalog := callSessionTool(t, cs, "fabrik_search", map[string]any{"query": "git"})
		for _, name := range []string{"git_fetch", "git_pull", "git_push"} {
			require.NotContains(t, catalog, name)
		}
	})

	t.Run("read-only session hides remote tools", func(t *testing.T) {
		repo := initSessionRepo(t, "Existing ticket")
		sess, board := chatFixture(t, repo, `{}`)
		beginAgentChatTurn(t, sess.ID, "turn1", "git pull and push and fetch", true)
		_, err := canvasstore.SetACPSessionAccessMode(t.Context(), sess.ID, "read-only")
		require.NoError(t, err)
		token := chatActionHost(t, sess.ID, board.ID, nil)
		cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
			RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID,
			TurnID: "turn1", HostToken: token, AccessMode: "full",
		}))
		catalog := callSessionTool(t, cs, "fabrik_search", map[string]any{"query": "git"})
		for _, name := range []string{"git_fetch", "git_pull", "git_push"} {
			require.NotContains(t, catalog, name)
		}
	})
}

// TestChatRemoteGitActionPayloadValidation checks missing evidence for each
// remote-Git operation is rejected before anything reaches the host.
func TestChatRemoteGitActionPayloadValidation(t *testing.T) {
	repo := initSessionRepo(t, "Existing ticket")
	sess, board := chatFixture(t, repo, `{}`)
	beginAgentChatTurn(t, sess.ID, "turn1", "git fetch and pull and push", true)
	token := chatActionHost(t, sess.ID, board.ID, nil)
	cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
		RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID,
		TurnID: "turn1", HostToken: token,
	}))
	for _, op := range []string{"git_fetch", "git_pull", "git_push"} {
		res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{
			"tool": op, "arguments": map[string]any{},
		}})
		require.NoError(t, err)
		require.True(t, res.IsError, op)
		assert.Contains(t, toolResultJSON(t, res), op+" needs evidence from the current message")
	}
}

// TestChatRemoteGitActionForwardsRemoteAndUpstream checks the host contract
// carries the normalized remote name and the set_upstream flag.
func TestChatRemoteGitActionForwardsRemoteAndUpstream(t *testing.T) {
	repo := initSessionRepo(t, "Existing ticket")
	sess, board := chatFixture(t, repo, `{}`)
	beginAgentChatTurn(t, sess.ID, "turn1", "git fetch and push", true)
	var body string
	token := chatActionHost(t, sess.ID, board.ID, &body)
	cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
		RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID,
		TurnID: "turn1", HostToken: token,
	}))

	callSessionTool(t, cs, "fabrik_call", map[string]any{
		"tool": "git_fetch",
		"arguments": map[string]any{
			"evidence": "git fetch",
			"remote":   " origin ",
		},
	})
	var fetched map[string]any
	require.NoError(t, json.Unmarshal([]byte(body), &fetched), body)
	assert.Equal(t, "git_fetch", fetched["operation"])
	assert.Equal(t, "origin", fetched["remote"])
	assert.Equal(t, false, fetched["set_upstream"])
	assert.Equal(t, "git fetch", fetched["evidence"])

	callSessionTool(t, cs, "fabrik_call", map[string]any{
		"tool": "git_push",
		"arguments": map[string]any{
			"evidence":     "push",
			"set_upstream": true,
		},
	})
	var pushed map[string]any
	require.NoError(t, json.Unmarshal([]byte(body), &pushed), body)
	assert.Equal(t, "git_push", pushed["operation"])
	assert.Equal(t, true, pushed["set_upstream"])
	assert.Equal(t, "", pushed["remote"])
}

// TestChatActionDivergedPullKeepsStructuredResult: a host 200 ok:false answer
// for a diverged pull must surface as a structured MCP tool error that keeps
// the failure kind and message.
func TestChatActionDivergedPullKeepsStructuredResult(t *testing.T) {
	repo := initSessionRepo(t, "Existing ticket")
	sess, board := chatFixture(t, repo, `{}`)
	beginAgentChatTurn(t, sess.ID, "turn1", "git pull", true)
	token := chatStatusHost(t, sess.ID, board.ID, 200, map[string]any{
		"ok":     false,
		"action": "git_pull",
		"dir":    repo,
		"kind":   "diverged",
		"error":  "diverged: cannot fast-forward main from origin/main (1 ahead, 1 behind); reconcile divergence manually",
	})
	cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
		RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID,
		TurnID: "turn1", HostToken: token,
	}))
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{
		"tool": "git_pull", "arguments": map[string]any{"evidence": "git pull"},
	}})
	require.NoError(t, err)
	require.True(t, res.IsError)
	text := toolResultJSON(t, res)
	assert.Contains(t, text, `"ok":false`)
	assert.Contains(t, text, `"kind":"diverged"`)
	assert.Contains(t, text, "reconcile divergence manually")
}

// TestHostCallDispatchErrorKeepsBody: the seam keeps the host body on a live
// but unsuccessful answer, without turning it into an offline failure, and
// only the chat action path surfaces it as a structured result.
func TestHostCallDispatchErrorKeepsBody(t *testing.T) {
	repo := initSessionRepo(t, "Existing ticket")
	sess, board := chatFixture(t, repo, `{}`)
	beginAgentChatTurn(t, sess.ID, "turn1", "git commit everything", true)
	token := chatStatusHost(t, sess.ID, board.ID, 200, partialCommitBody())
	cfg := SessionConfig{
		Cwd: repo, SessionID: sess.ID, BoardID: board.ID, TurnID: "turn1", HostToken: token,
	}
	ctx := WithSessionConfig(t.Context(), cfg)

	out, err := callHostThread(ctx, "/v1/ship", map[string]any{"action": "chat_action"})
	require.Error(t, err)
	assert.Nil(t, out, "an unsuccessful host answer never returns a body as success")
	assert.Contains(t, err.Error(), "host dispatch failed: fabrik: git hook failed on group 2")
	assert.False(t, isHostOffline(err), "a live host error is not an offline failure")

	var dispatch *hostDispatchError
	require.ErrorAs(t, err, &dispatch)
	assert.Equal(t, 200, dispatch.Status)
	assert.Equal(t, false, dispatch.Body["ok"])
	assert.NotNil(t, chatActionFailureResult(err), "a 2xx ok:false body is a structured chat result")

	forbidden := &hostDispatchError{
		Status: 403,
		Body:   partialCommitBody(),
		msg:    "fabrik: host dispatch failed: forbidden",
	}
	assert.Nil(t, chatActionFailureResult(forbidden), "a 403 refusal keeps its plain error")
	assert.Nil(t, chatActionFailureResult(fmt.Errorf("fabrik: host dispatch failed: boom")))
}
