package canvasapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

func setupHostDispatchBoard(t *testing.T, repoPath, accessMode string) (boardID, sessionID, thoughtID string) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)
	ctx := background()
	project, err := canvasstore.CreateProject(ctx, "HD", repoPath)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, project.ID, "Board")
	require.NoError(t, err)
	th, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: "task", Title: "Build thing", Body: "do it",
	})
	require.NoError(t, err)
	var sess canvasstore.ACPSession
	if accessMode != "" {
		sess, err = canvasstore.CreateACPSessionWithOptions(ctx, board.ID, "opencode", "m", `{}`,
			canvasstore.CreateACPSessionOptions{AccessMode: accessMode})
	} else {
		sess, err = canvasstore.CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	}
	require.NoError(t, err)
	return board.ID, sess.ID, th.ID
}

func startHostDispatchServer(t *testing.T, notified *string) (*hostipc.Server, *hostipc.Client) {
	t.Helper()
	deps := HostDispatchDeps{}
	if notified != nil {
		deps.OnCanvasNotify = func(boardID string) { *notified = boardID }
	}
	h := NewHostDispatchHandler(deps)
	dir := t.TempDir()
	srv, err := hostipc.NewServer(dir, &h)
	require.NoError(t, err)
	t.Cleanup(func() { _ = srv.Close() })
	c, err := hostipc.LoadClient(dir)
	require.NoError(t, err)
	return srv, c
}

func postHostAction(t *testing.T, c *hostipc.Client, token, path, action string, payload map[string]any) (int, map[string]any) {
	t.Helper()
	if payload == nil {
		payload = map[string]any{}
	}
	payload["action"] = action
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	got, status, err := c.WithToken(token).Post(context.Background(), path, raw)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(got, &decoded), "body: %s", string(got))
	return status, decoded
}

func TestHostDispatchQueueStatusAndStart(t *testing.T) {
	boardID, sessionID, _ := setupHostDispatchBoard(t, "", "")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	status, decoded := postHostAction(t, c, token, "/v1/queue/dispatch", "queue.status", nil)
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, true, decoded["ok"])

	status, decoded = postHostAction(t, c, token, "/v1/queue/dispatch", "queue.start", nil)
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, true, decoded["ok"])
	assert.Equal(t, true, decoded["started"])
}

func TestHostDispatchQueueEnqueueSubtreeOrigin(t *testing.T) {
	boardID, sessionID, thoughtID := setupHostDispatchBoard(t, "", "")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	status, decoded := postHostAction(t, c, token, "/v1/queue/dispatch", "queue.enqueue_subtree", map[string]any{
		"thought_id": thoughtID,
		"turn_id":    "turn-7",
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["ok"])
	jobs, ok := decoded["jobs"].([]any)
	require.True(t, ok && len(jobs) > 0, "expected jobs, got %v", decoded)
	for _, j := range jobs {
		m, ok := j.(map[string]any)
		require.True(t, ok)
		assert.Equal(t, sessionID, m["origin_session_id"], "job must carry origin session")
		assert.Equal(t, "turn-7", m["origin_turn_id"], "job must carry origin turn")
	}
}

func TestHostDispatchDelegateLifecycle(t *testing.T) {
	boardID, sessionID, _ := setupHostDispatchBoard(t, "", "")
	restore := SetDelegatedTurnRunnerForTest(func(ctx context.Context, childID, prompt string) (string, error) {
		return "delegated ok", nil
	})
	defer restore()
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	status, decoded := postHostAction(t, c, token, "/v1/delegate", "thread.delegate", map[string]any{
		"prompt": "do delegated work",
		"agent":  "general",
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	task, ok := decoded["task"].(map[string]any)
	require.True(t, ok, "expected task, got %v", decoded)
	taskID, _ := task["id"].(string)
	require.NotEmpty(t, taskID)

	status, decoded = postHostAction(t, c, token, "/v1/delegate", "thread.status", map[string]any{
		"task_id": taskID,
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["ok"])

	status, decoded = postHostAction(t, c, token, "/v1/delegate", "thread.cancel", map[string]any{
		"task_id": taskID,
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	cancelled, ok := decoded["task"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "cancelled", cancelled["status"])
}

func TestHostDispatchDelegateRead(t *testing.T) {
	boardID, sessionID, _ := setupHostDispatchBoard(t, "", "")
	restore := SetDelegatedTurnRunnerForTest(func(ctx context.Context, childID, prompt string) (string, error) {
		_, _ = canvasstore.AppendChatMessage(ctx, childID, "assistant", "child said hi", "", "")
		return "child said hi", nil
	})
	defer restore()
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	status, decoded := postHostAction(t, c, token, "/v1/delegate", "thread.delegate", map[string]any{
		"prompt": "read me",
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	task, _ := decoded["task"].(map[string]any)
	taskID, _ := task["id"].(string)
	require.NotEmpty(t, taskID)

	status, decoded = postHostAction(t, c, token, "/v1/delegate", "thread.read", map[string]any{
		"task_id": taskID,
		"limit":   10,
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["ok"])
	assert.Contains(t, decoded, "messages")
}

func TestHostDispatchReadOnlyDenial(t *testing.T) {
	boardID, sessionID, _ := setupHostDispatchBoard(t, "", "read-only")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	status, decoded := postHostAction(t, c, token, "/v1/queue/dispatch", "queue.start", nil)
	require.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, false, decoded["ok"])
	assert.Contains(t, decoded["error"].(string), "read-only")

	status, decoded = postHostAction(t, c, token, "/v1/delegate", "thread.delegate", map[string]any{
		"prompt": "build it",
		"agent":  "builder",
	})
	require.Equal(t, http.StatusForbidden, status, "body: %v", decoded)
	assert.Contains(t, decoded["error"].(string), "read-only")
}

func TestHostDispatchHomeBoardDenial(t *testing.T) {
	boardID, sessionID, _ := setupHostDispatchBoard(t, "", "")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	status, decoded := postHostAction(t, c, token, "/v1/worktree", "worktree.create", map[string]any{
		"branch_slug": "x",
	})
	require.Equal(t, http.StatusForbidden, status, "body: %v", decoded)
	assert.Contains(t, strings.ToLower(decoded["error"].(string)), "linked repository")

	status, decoded = postHostAction(t, c, token, "/v1/ship", "ship.commit", map[string]any{
		"message": "hello",
	})
	require.Equal(t, http.StatusForbidden, status, "body: %v", decoded)
	assert.Contains(t, strings.ToLower(decoded["error"].(string)), "linked repository")
}

func TestHostDispatchCanvasNotify(t *testing.T) {
	boardID, sessionID, _ := setupHostDispatchBoard(t, "", "")
	var notified string
	srv, c := startHostDispatchServer(t, &notified)
	token := srv.MintSession(sessionID, boardID)

	status, decoded := postHostAction(t, c, token, "/v1/notify/changes", "canvas.notify", nil)
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, true, decoded["ok"])
	assert.Equal(t, boardID, notified)
}
