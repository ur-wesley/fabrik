package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

// startStubHost spins a real hostipc server whose endpoints echo canned
// payloads, and points the MCP host client at it via FABRIK_CANVAS_DIR.
func startStubHost(t *testing.T) (token string) {
	t.Helper()
	dir := t.TempDir()
	h := hostipc.Handlers{
		QueueDispatch: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			req := decodeStubBody(t, body)
			return http.StatusOK, map[string]any{
				"ok": true, "action": req["action"], "sid": sessionID, "bid": boardID,
				"jobs": []any{}, "state": map[string]any{"paused": false},
			}
		},
		Delegate: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			req := decodeStubBody(t, body)
			return http.StatusOK, map[string]any{
				"ok": true, "action": req["action"],
				"task":     map[string]any{"id": "task-1", "status": "running"},
				"messages": []any{map[string]any{"role": "assistant", "body": "hi"}},
				"summary":  "hi",
			}
		},
		Worktree: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			req := decodeStubBody(t, body)
			return http.StatusOK, map[string]any{
				"ok": true, "action": req["action"],
				"worktree": map[string]any{"path": "/tmp/wt", "branch": "b"},
				"status":   map[string]any{"branch": "b", "dirty": false},
			}
		},
		Ship: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			req := decodeStubBody(t, body)
			return http.StatusOK, map[string]any{
				"ok": true, "action": req["action"],
				"result":       map[string]any{"commit_sha": "abc123"},
				"capabilities": map[string]any{"has_repo": true, "dirty": false},
			}
		},
		NotifyChanges: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			return http.StatusOK, map[string]any{"ok": true}
		},
	}
	srv, err := hostipc.NewServer(dir, &h)
	require.NoError(t, err)
	t.Cleanup(func() {
		if cerr := srv.Close(); cerr != nil {
			t.Logf("close host server: %v", cerr)
		}
	})
	t.Setenv("FABRIK_CANVAS_DIR", dir)
	t.Setenv("FABRIK_HOST_TOKEN", srv.MintSession("cas-test", "cb-test"))
	t.Setenv("FABRIK_SESSION_ID", "cas-test")
	t.Setenv("FABRIK_BOARD_ID", "cb-test")
	t.Setenv("FABRIK_TURN_ID", "turn-1")
	return srv.MintSession("cas-test", "cb-test")
}

func TestThreadToolsRegistered(t *testing.T) {
	t.Setenv("FABRIK_MCP_TOOLS", "all")
	names := EnabledToolNames()
	for _, want := range []string{
		"thread_delegate", "thread_status", "thread_cancel", "thread_read",
		"thread_worktree", "git_ship",
	} {
		assert.Contains(t, names, want)
		assert.True(t, knownTools[want], want)
	}
}

func TestCanvasThinkLiveDispatchViaHost(t *testing.T) {
	startStubHost(t)
	t.Setenv("FABRIK_MCP_AGENT", "1")
	ctx := context.Background()

	out, err := CanvasQueue(ctx, canvasQueueIn{Action: "start", BoardID: "cb-test"})
	require.NoError(t, err)
	assert.Equal(t, "start", out.Action)

	out, err = CanvasQueue(ctx, canvasQueueIn{Action: "pause", BoardID: "cb-test"})
	require.NoError(t, err)
	assert.Equal(t, "pause", out.Action)

	out, err = CanvasQueue(ctx, canvasQueueIn{Action: "status", BoardID: "cb-test"})
	require.NoError(t, err)
	assert.Equal(t, "status", out.Action)

	_, err = CanvasQueue(ctx, canvasQueueIn{Action: "bogus-action"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid queue action")
}

func TestCanvasQueueStartOfflineDegrades(t *testing.T) {
	t.Setenv("FABRIK_MCP_AGENT", "1")
	t.Setenv("FABRIK_HOST_TOKEN", "")
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	// start is an alias of process: it degrades to enqueue-only when the
	// host is offline instead of failing closed.
	out, err := CanvasQueue(context.Background(), canvasQueueIn{Action: "start", BoardID: "cb-x"})
	require.NoError(t, err)
	assert.True(t, out.Queued)
	assert.Equal(t, "host_online", out.StartsWhen)
}

func TestThreadDelegateRoundTrip(t *testing.T) {
	startStubHost(t)
	ctx := context.Background()

	out, err := ThreadDelegate(ctx, threadDelegateIn{Agent: "general", Prompt: "do work"})
	require.NoError(t, err)
	m, ok := out.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, true, m["ok"])

	_, err = ThreadDelegate(ctx, threadDelegateIn{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "prompt")
}

func TestThreadStatusCancelReadRoundTrip(t *testing.T) {
	startStubHost(t)
	ctx := context.Background()

	out, err := ThreadStatus(ctx, threadStatusIn{TaskID: "task-1"})
	require.NoError(t, err)
	assertThreadOK(t, out)

	out, err = ThreadCancel(ctx, threadCancelIn{TaskID: "task-1"})
	require.NoError(t, err)
	assertThreadOK(t, out)

	_, err = ThreadCancel(ctx, threadCancelIn{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "task_id")

	out, err = ThreadRead(ctx, threadReadIn{TaskID: "task-1", Limit: 5})
	require.NoError(t, err)
	assertThreadOK(t, out)

	_, err = ThreadRead(ctx, threadReadIn{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "task_id")
}

func TestThreadWorktreeRoundTrip(t *testing.T) {
	startStubHost(t)
	ctx := context.Background()

	for _, action := range []string{"create", "status", "remove"} {
		out, err := ThreadWorktree(ctx, threadWorktreeIn{Action: action, BranchSlug: "x"})
		require.NoError(t, err, action)
		assertThreadOK(t, out, action)
	}
	_, err := ThreadWorktree(ctx, threadWorktreeIn{Action: "bogus"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid thread_worktree action")
}

func TestGitShipRoundTrip(t *testing.T) {
	startStubHost(t)
	ctx := context.Background()

	for _, action := range []string{"capabilities", "commit", "push", "pr", "merge"} {
		out, err := GitShip(ctx, gitShipIn{Action: action, Message: "m", Title: "t"})
		require.NoError(t, err, action)
		assertThreadOK(t, out, action)
	}
	_, err := GitShip(ctx, gitShipIn{Action: "bogus"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid git_ship action")
}

func TestThreadToolsOfflineHostError(t *testing.T) {
	t.Setenv("FABRIK_HOST_TOKEN", "")
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ctx := context.Background()

	// Host-owned task state has no in-process fallback and still fails
	// closed. (ThreadDelegate, ThreadWorktree and GitShip degrade instead;
	// see host_fallback_test.go.)
	_, err := ThreadStatus(ctx, threadStatusIn{TaskID: "t"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not running")

	_, err = ThreadCancel(ctx, threadCancelIn{TaskID: "t"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not running")

	_, err = ThreadRead(ctx, threadReadIn{TaskID: "t"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not running")
}

// decodeStubBody decodes one stub host request body. The echo handlers below
// only ever receive well-formed JSON, so a failure is a test bug.
func decodeStubBody(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		t.Errorf("decode stub body: %v", err)
	}
	return req
}

// assertThreadOK requires a thread tool result to be an object with ok=true.
func assertThreadOK(t *testing.T, out any, msgAndArgs ...any) {
	t.Helper()
	fields, isMap := out.(map[string]any)
	require.True(t, isMap, "thread result is an object, got %T", out)
	assert.Equal(t, true, fields["ok"], msgAndArgs...)
}
