package mcpserver

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// chatFixture builds an isolated board, project and chat session for repo.
func chatFixture(t *testing.T, repo, toolsJSON string) (canvasstore.ACPSession, canvasstore.Board) {
	t.Helper()
	ctx := t.Context()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)

	project, err := canvasstore.CreateProject(ctx, "Chat policy", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, project.ID, "Policy board")
	require.NoError(t, err)
	sess, err := canvasstore.CreateACPSessionWithOptions(ctx, board.ID, "opencode", "test", "[]",
		canvasstore.CreateACPSessionOptions{ToolsConfigJSON: toolsJSON, Agent: "general"})
	require.NoError(t, err)
	return sess, board
}

func appendTurn(t *testing.T, sessionID, text string) {
	t.Helper()
	_, err := canvasstore.AppendChatMessage(t.Context(), sessionID, "user", text, "", "")
	require.NoError(t, err)
}

func issueIDFrom(t *testing.T, body string) string {
	t.Helper()
	var issue struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &issue))
	require.NotEmpty(t, issue.ID)
	return issue.ID
}

func gitForPolicy(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

// TestChatIssueWritesRequireRequestInTheActualCallPath proves discovery and the
// real fabrik_call share one intent policy: a summary mention permits reads,
// not close/claim/create, while an explicit create request succeeds.
func TestChatIssueWritesRequireRequestInTheActualCallPath(t *testing.T) {
	ctx := t.Context()
	repo := initSessionRepo(t, "Existing ticket")

	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	issues, err := st.List(ctx, "")
	require.NoError(t, err)
	require.Len(t, issues, 1)
	existing := issues[0].ID
	require.NoError(t, st.Close())

	sess, board := chatFixture(t, repo, `{}`)
	cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
		RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID,
	}))

	appendTurn(t, sess.ID, "Summarize @issue:"+existing)
	for _, call := range []struct {
		name string
		args map[string]any
	}{
		{"issue_close", map[string]any{"id": existing}},
		{"issue_claim", map[string]any{"id": existing}},
		{"issue_create", map[string]any{"title": "Should not exist"}},
	} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{
			"tool": call.name, "arguments": call.args,
		}})
		require.NoError(t, err)
		require.True(t, res.IsError, "%s must be denied after a summary mention", call.name)
	}

	// Reads stay available on the same turn.
	shown := callSessionTool(t, cs, "fabrik_call", map[string]any{
		"tool": "issue_show", "arguments": map[string]any{"id": existing},
	})
	require.Contains(t, shown, "Existing ticket")

	appendTurn(t, sess.ID, "Track steps 1 and 2")
	first := issueIDFrom(t, callSessionTool(t, cs, "fabrik_call", map[string]any{
		"tool": "issue_create", "arguments": map[string]any{"title": "First"},
	}))
	again := issueIDFrom(t, callSessionTool(t, cs, "fabrik_call", map[string]any{
		"tool": "issue_create", "arguments": map[string]any{"title": "First"},
	}))
	second := issueIDFrom(t, callSessionTool(t, cs, "fabrik_call", map[string]any{
		"tool": "issue_create", "arguments": map[string]any{"title": "Second"},
	}))
	require.Equal(t, first, again, "a retried create reuses the request-key id")
	require.NotEqual(t, first, second)

	stored, err := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	var data map[string][]string
	require.NoError(t, json.Unmarshal([]byte(stored.ToolsConfigJSON), &data))
	assert.Equal(t, []string{first, second}, data["linked_issues"])

	// A requested claim keeps the outer client's identity through fabrik_call.
	appendTurn(t, sess.ID, "Claim "+existing)
	claimed := callSessionTool(t, cs, "fabrik_call", map[string]any{
		"tool": "issue_claim", "arguments": map[string]any{"id": existing},
	})
	var issue struct {
		Assignee string `json:"assignee"`
	}
	require.NoError(t, json.Unmarshal([]byte(claimed), &issue))
	assert.Equal(t, "test-client", issue.Assignee)
}

// TestChatAutoTrackOnlyWithExplicitConfig: a bare implementation imperative
// cannot create a ticket unless the thread/project explicitly enabled
// tracking.
func TestChatAutoTrackOnlyWithExplicitConfig(t *testing.T) {
	ctx := t.Context()
	repo := initSessionRepo(t, "Existing ticket")
	sessAuto, board := chatFixture(t, repo, `{"tracking":true}`)
	sessOff, err := canvasstore.CreateACPSessionWithOptions(ctx, board.ID, "opencode", "test", "[]",
		canvasstore.CreateACPSessionOptions{ToolsConfigJSON: `{}`, Agent: "general"})
	require.NoError(t, err)

	auto := connectTestClient(t, NewServerWithConfig(SessionConfig{
		RawTools: "chat", Cwd: repo, SessionID: sessAuto.ID, BoardID: board.ID,
	}))
	off := connectTestClient(t, NewServerWithConfig(SessionConfig{
		RawTools: "chat", Cwd: repo, SessionID: sessOff.ID, BoardID: board.ID,
	}))

	appendTurn(t, sessAuto.ID, "Implement the login fix")
	appendTurn(t, sessOff.ID, "Implement the login fix")

	res, err := off.CallTool(ctx, &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{
		"tool": "issue_create", "arguments": map[string]any{"title": "Implicit"},
	}})
	require.NoError(t, err)
	require.True(t, res.IsError, "tracking is off by default")

	created := callSessionTool(t, auto, "fabrik_call", map[string]any{
		"tool": "issue_create", "arguments": map[string]any{"title": "Implicit"},
	})
	require.Contains(t, created, "Implicit")
}

// TestChatPinsProjectAndBoardArguments: a chat's ticket and board calls cannot
// be redirected to another repo or board by provider-supplied arguments.
func TestChatPinsProjectAndBoardArguments(t *testing.T) {
	ctx := t.Context()
	repoA := initSessionRepo(t, "Alpha ticket")
	repoB := initSessionRepo(t, "Beta ticket")

	stB, err := issuestore.Open(ctx, repoB)
	require.NoError(t, err)
	issuesB, err := stB.List(ctx, "")
	require.NoError(t, err)
	require.Len(t, issuesB, 1)
	beta := issuesB[0].ID
	require.NoError(t, stB.Close())

	sess, boardA := chatFixture(t, repoA, `{}`)
	projectB, err := canvasstore.CreateProject(ctx, "Other", repoB)
	require.NoError(t, err)
	boardB, err := canvasstore.CreateBoard(ctx, projectB.ID, "Other board")
	require.NoError(t, err)

	cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
		RawTools: "chat", Cwd: repoA, SessionID: sess.ID, BoardID: boardA.ID,
	}))

	appendTurn(t, sess.ID, "Show the board")
	list := callSessionTool(t, cs, "fabrik_call", map[string]any{
		"tool": "issue_list", "arguments": map[string]any{"project_path": repoB},
	})
	require.Contains(t, list, "Alpha ticket")
	require.NotContains(t, list, "Beta ticket")

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{
		"tool": "issue_show", "arguments": map[string]any{"id": beta},
	}})
	require.NoError(t, err)
	require.True(t, res.IsError, "another repository's ticket must not resolve")

	// The current board stays readable, but a different board is refused.
	_ = callSessionTool(t, cs, "fabrik_call", map[string]any{
		"tool": "canvas_state", "arguments": map[string]any{},
	})
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{
		"tool": "canvas_state", "arguments": map[string]any{"board_id": boardB.ID},
	}})
	require.NoError(t, err)
	require.True(t, res.IsError)

	// A read-only board turn cannot patch, while an explicit card request can.
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{
		"tool": "canvas_patch", "arguments": map[string]any{
			"events": []map[string]any{{"op": "create", "payload": map[string]any{"kind": "task", "title": "Denied"}}},
		},
	}})
	require.NoError(t, err)
	require.True(t, res.IsError, "showing the board must not authorize a patch")

	appendTurn(t, sess.ID, "/canvas show")
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "fabrik_call", Arguments: map[string]any{
		"tool": "canvas_patch", "arguments": map[string]any{
			"events": []map[string]any{{"op": "create", "payload": map[string]any{"kind": "task", "title": "Denied"}}},
		},
	}})
	require.NoError(t, err)
	require.True(t, res.IsError, "/canvas show must not authorize a patch")

	appendTurn(t, sess.ID, "Add a child card")
	patched := callSessionTool(t, cs, "fabrik_call", map[string]any{
		"tool": "canvas_patch", "arguments": map[string]any{
			"events": []map[string]any{{"op": "create", "payload": map[string]any{"kind": "task", "title": "Child card"}}},
		},
	})
	require.Contains(t, patched, `"applied"`)
	require.Contains(t, patched, `"op":"create"`)
}

// TestChatWorktreeReadsProjectStore: a thread running in a worktree without its
// own .fabrik store still reads the project's ticket store.
func TestChatWorktreeReadsProjectStore(t *testing.T) {
	repo := initSessionRepo(t, "Worktree ticket")
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	gitForPolicy(t, repo, "add", "-A")
	gitForPolicy(t, repo, "-c", "user.email=test@example.com", "-c", "user.name=Test",
		"commit", "-m", "init")
	worktree := filepath.Join(t.TempDir(), "wt")
	gitForPolicy(t, repo, "worktree", "add", "-b", "feature", worktree)
	require.NoError(t, os.RemoveAll(filepath.Join(worktree, ".fabrik")))

	sess, board := chatFixture(t, repo, `{}`)
	cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
		RawTools: "chat", Cwd: worktree, RepoPath: worktree, SessionID: sess.ID, BoardID: board.ID,
	}))
	appendTurn(t, sess.ID, "List the issues")
	list := callSessionTool(t, cs, "fabrik_call", map[string]any{
		"tool": "issue_list", "arguments": map[string]any{},
	})
	require.Contains(t, list, "Worktree ticket")
}
