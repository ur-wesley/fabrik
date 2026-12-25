package canvasapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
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
	deps := HostDispatchDeps{
		// Run the queue in the request: the default starts a goroutine that could
		// still write to the test's temp dir while it is being removed.
		Start: func(boardID string) error { return SchedulerProcessBoard(boardID, nil) },
	}
	if notified != nil {
		deps.OnCanvasNotify = func(boardID string) { *notified = boardID }
	}
	h := NewHostDispatchHandler(deps)
	dir := t.TempDir()
	srv, err := hostipc.NewServer(dir, &h)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, srv.Close()) })
	c, err := hostipc.LoadClient(dir)
	require.NoError(t, err)
	return srv, c
}

// errorField returns the error message of a decoded host response.
func errorField(t *testing.T, decoded map[string]any) string {
	t.Helper()
	msg, ok := decoded["error"].(string)
	require.True(t, ok, "expected an error field, got %v", decoded)
	return msg
}

func postHostAction(
	t *testing.T,
	c *hostipc.Client,
	token, path, action string,
	payload map[string]any,
) (int, map[string]any) {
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
	taskID, isString := task["id"].(string)
	require.True(t, isString, "task id must be a string: %v", task)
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
		if _, aerr := canvasstore.AppendChatMessage(ctx, childID, "assistant", "child said hi", "", ""); aerr != nil {
			return "", aerr
		}
		return "child said hi", nil
	})
	defer restore()
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	status, decoded := postHostAction(t, c, token, "/v1/delegate", "thread.delegate", map[string]any{
		"prompt": "read me",
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	task, ok := decoded["task"].(map[string]any)
	require.True(t, ok, "expected task, got %v", decoded)
	taskID, isString := task["id"].(string)
	require.True(t, isString, "task id must be a string: %v", task)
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
	assert.Contains(t, errorField(t, decoded), "read-only")

	status, decoded = postHostAction(t, c, token, "/v1/delegate", "thread.delegate", map[string]any{
		"prompt": "build it",
		"agent":  "builder",
	})
	require.Equal(t, http.StatusForbidden, status, "body: %v", decoded)
	assert.Contains(t, errorField(t, decoded), "read-only")
}

func TestHostDispatchHomeBoardDenial(t *testing.T) {
	boardID, sessionID, _ := setupHostDispatchBoard(t, "", "")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	status, decoded := postHostAction(t, c, token, "/v1/worktree", "worktree.create", map[string]any{
		"branch_slug": "x",
	})
	require.Equal(t, http.StatusForbidden, status, "body: %v", decoded)
	assert.Contains(t, strings.ToLower(errorField(t, decoded)), "linked repository")

	status, decoded = postHostAction(t, c, token, "/v1/ship", "ship.commit", map[string]any{
		"message": "hello",
	})
	require.Equal(t, http.StatusForbidden, status, "body: %v", decoded)
	assert.Contains(t, strings.ToLower(errorField(t, decoded)), "linked repository")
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

type hostScopedSessions struct {
	boardID, primaryID, siblingID, childID, crossChildID string
}

// setupHostScopedSessions creates one board with a primary session, a sibling
// session, a same-board child of primary, and a child on another board.
func setupHostScopedSessions(t *testing.T) hostScopedSessions {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)
	ctx := background()
	project, err := canvasstore.CreateProject(ctx, "HS", "")
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, project.ID, "Board")
	require.NoError(t, err)
	otherBoard, err := canvasstore.CreateBoard(ctx, project.ID, "Other")
	require.NoError(t, err)

	primary, err := canvasstore.CreateACPSessionWithOptions(ctx, board.ID, "opencode", "m", `{}`,
		canvasstore.CreateACPSessionOptions{AccessMode: "full"})
	require.NoError(t, err)
	sibling, err := canvasstore.CreateACPSessionWithOptions(ctx, board.ID, "opencode", "m", `{}`,
		canvasstore.CreateACPSessionOptions{AccessMode: "full"})
	require.NoError(t, err)
	child, err := canvasstore.CreateACPSessionWithOptions(ctx, board.ID, "opencode", "m", `{}`,
		canvasstore.CreateACPSessionOptions{
			AccessMode: "full", ThreadKind: "build", ParentSessionID: primary.ID,
		})
	require.NoError(t, err)
	crossChild, err := canvasstore.CreateACPSessionWithOptions(ctx, otherBoard.ID, "opencode", "m", `{}`,
		canvasstore.CreateACPSessionOptions{
			AccessMode: "full", ThreadKind: "build", ParentSessionID: primary.ID,
		})
	require.NoError(t, err)
	return hostScopedSessions{
		boardID:      board.ID,
		primaryID:    primary.ID,
		siblingID:    sibling.ID,
		childID:      child.ID,
		crossChildID: crossChild.ID,
	}
}

func TestHostDispatchNotifyChangesRejectsUntrustedBoardFallback(t *testing.T) {
	sessions := setupHostScopedSessions(t)
	boardID, primaryID := sessions.boardID, sessions.primaryID
	var notified string
	srv, c := startHostDispatchServer(t, &notified)

	// A non-admin token with no board binding cannot pick a board from the body.
	noBoardToken := srv.MintSession(primaryID, "")
	status, decoded := postHostAction(t, c, noBoardToken, "/v1/notify/changes", "canvas.notify",
		map[string]any{"board_id": "evil-board"})
	require.Equal(t, http.StatusForbidden, status, "body: %v", decoded)
	assert.Empty(t, notified)

	// A mismatched body board is refused.
	token := srv.MintSession(primaryID, boardID)
	status, decoded = postHostAction(t, c, token, "/v1/notify/changes", "canvas.notify",
		map[string]any{"board_id": "other-board"})
	require.Equal(t, http.StatusForbidden, status, "body: %v", decoded)
	assert.Empty(t, notified)

	// Matching token board (or an empty body) works.
	status, decoded = postHostAction(t, c, token, "/v1/notify/changes", "canvas.notify",
		map[string]any{"board_id": boardID})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, boardID, notified)

	// Admin tokens may still target a board from the body.
	notified = ""
	adminToken := srv.MintAdmin()
	status, decoded = postHostAction(t, c, adminToken, "/v1/notify/changes", "canvas.notify",
		map[string]any{"board_id": "admin-board"})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, "admin-board", notified)
}

func TestHostDispatchWorktreeAndShipScopeSessionTargets(t *testing.T) {
	sessions := setupHostScopedSessions(t)
	boardID, primaryID := sessions.boardID, sessions.primaryID
	siblingID, childID, crossChildID := sessions.siblingID, sessions.childID, sessions.crossChildID
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(primaryID, boardID)

	// Worktree: a non-admin session token cannot target a sibling.
	status, decoded := postHostAction(t, c, token, "/v1/worktree", "worktree.status",
		map[string]any{"session_id": siblingID})
	require.Equal(t, http.StatusForbidden, status, "body: %v", decoded)
	assert.Contains(t, errorField(t, decoded), "not owned")

	// A child on another board is refused as well.
	status, decoded = postHostAction(t, c, token, "/v1/worktree", "worktree.status",
		map[string]any{"session_id": crossChildID})
	require.Equal(t, http.StatusForbidden, status, "body: %v", decoded)
	assert.Contains(t, errorField(t, decoded), "does not belong")

	// Own session and same-board child pass ownership (then fail on no worktree).
	status, decoded = postHostAction(t, c, token, "/v1/worktree", "worktree.status",
		map[string]any{"session_id": childID})
	require.Equal(t, http.StatusBadRequest, status, "body: %v", decoded)
	assert.Contains(t, errorField(t, decoded), "no worktree")

	status, decoded = postHostAction(t, c, token, "/v1/worktree", "worktree.status", nil)
	require.Equal(t, http.StatusBadRequest, status, "body: %v", decoded)
	assert.Contains(t, errorField(t, decoded), "no worktree")

	// Ship: sibling targeting is denied; own and child sessions are allowed.
	status, decoded = postHostAction(t, c, token, "/v1/ship", "ship.capabilities",
		map[string]any{"session_id": siblingID})
	require.Equal(t, http.StatusForbidden, status, "body: %v", decoded)
	assert.Contains(t, errorField(t, decoded), "not owned")

	status, decoded = postHostAction(t, c, token, "/v1/ship", "ship.capabilities",
		map[string]any{"session_id": childID})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["ok"])

	status, decoded = postHostAction(t, c, token, "/v1/ship", "ship.capabilities", nil)
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["ok"])

	// Admin tokens keep the ability to target any session.
	adminToken := srv.MintAdmin()
	status, decoded = postHostAction(t, c, adminToken, "/v1/ship", "ship.capabilities",
		map[string]any{"board_id": boardID, "session_id": siblingID})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["ok"])
}

// postSubagentEvent posts one child-subagent event to the host control plane.
func postSubagentEvent(t *testing.T, c *hostipc.Client, token string, payload map[string]any) (int, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	got, status, err := c.WithToken(token).Post(context.Background(), "/v1/subagent/event", raw)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(got, &decoded), "body: %s", string(got))
	return status, decoded
}

// TestHostDispatchSubagentEventInjectsIntoActiveTurn: a child subagent step
// posted to /v1/subagent/event reaches the live turn with a monotonic index,
// is buffered as activity, and survives into activity_json.
func TestHostDispatchSubagentEventInjectsIntoActiveTurn(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()
	t.Cleanup(ResetForTest)

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	release := make(chan PatchEvent, 4)
	sendStarted := make(chan struct{})
	prov := &scriptedChatProvider{
		onSend: func(ctx context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
			close(sendStarted)
			for {
				select {
				case <-ctx.Done():
					return
				case ev, ok := <-release:
					if !ok {
						return
					}
					out <- ev
				}
			}
		},
	}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle:   SessionHandle{ID: "h-subagent", Provider: canvasacp.ProviderOpenCode, BoardID: b.ID, Model: "fake-default"},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	var mu sync.Mutex
	var indexes []int
	var kinds []string
	done := make(chan error, 1)
	go func() {
		_, serr := StreamChatWithAttachments(sess.ID, "delegate the work", "",
			func(ev PatchEvent, index int, _ string) {
				mu.Lock()
				indexes = append(indexes, index)
				kinds = append(kinds, ev.Kind+"/"+ev.Title)
				mu.Unlock()
			})
		done <- serr
	}()
	select {
	case <-sendStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("provider Send never ran")
	}
	var turn ActiveChatTurn
	require.Eventually(t, func() bool {
		turn = GetActiveChatTurn(sess.ID)
		return turn.Active
	}, 2*time.Second, 10*time.Millisecond)

	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sess.ID, b.ID)

	status, decoded := postSubagentEvent(t, c, token, map[string]any{
		"turn_id": turn.TurnID,
		"event": map[string]any{
			"kind": "tool_start", "task_id": "sub:1:t1", "agent": "explorer",
			"title": "read file", "status": "running", "parent_task_id": "run-1", "ts": 1,
		},
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["delivered"])

	// A child step-finish is normalized to "done" so the parent turn's token
	// usage is not double-counted, and a bare child error names its tool.
	status, decoded = postSubagentEvent(t, c, token, map[string]any{
		"turn_id": turn.TurnID,
		"event":   map[string]any{"kind": "activity", "title": "child step", "status": "finish", "tokens_in": 999},
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["delivered"])
	status, decoded = postSubagentEvent(t, c, token, map[string]any{
		"turn_id": turn.TurnID,
		"event":   map[string]any{"kind": "error", "title": "child exploded"},
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)

	// A turn id that names another turn is ignored, never delivered.
	status, decoded = postSubagentEvent(t, c, token, map[string]any{
		"turn_id": "not-this-turn",
		"event":   map[string]any{"kind": "thinking", "detail": "stray"},
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, false, decoded["delivered"])

	// Only progress kinds may be injected: a child never writes the parent's
	// reply or board.
	status, decoded = postSubagentEvent(t, c, token, map[string]any{
		"turn_id": turn.TurnID,
		"event":   map[string]any{"kind": "text", "reply": "child chatter"},
	})
	require.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, false, decoded["ok"])
	status, _ = postSubagentEvent(t, c, token, map[string]any{
		"turn_id": turn.TurnID,
		"event":   map[string]any{"kind": "patch", "op": "create"},
	})
	require.Equal(t, http.StatusBadRequest, status)

	// Finish the provider turn.
	release <- PatchEvent{Kind: canvasacp.EventKindToolStart, TaskID: "run-1", Title: "subagent_run"}
	release <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "all done"}
	close(release)
	select {
	case serr := <-done:
		require.NoError(t, serr)
	case <-time.After(5 * time.Second):
		t.Fatal("chat turn did not finish")
	}

	mu.Lock()
	gotIndexes := append([]int(nil), indexes...)
	gotKinds := append([]string(nil), kinds...)
	mu.Unlock()
	require.GreaterOrEqual(t, len(gotIndexes), 6, "emitted: %v", gotKinds)
	for i := 1; i < len(gotIndexes); i++ {
		assert.Greater(t, gotIndexes[i], gotIndexes[i-1], "indexes must stay monotonic: %v", gotIndexes)
	}
	assert.Equal(t, "tool_start/read file", gotKinds[1], "the injected child step is emitted live: %v", gotKinds)

	msgs, err := canvasstore.ListChatMessages(background(), sess.ID)
	require.NoError(t, err)
	require.NotEmpty(t, msgs)
	last := msgs[len(msgs)-1]
	require.Equal(t, "assistant", last.Role)
	require.NotNil(t, last.ActivityJSON)
	var activity []map[string]any
	require.NoError(t, json.Unmarshal([]byte(*last.ActivityJSON), &activity))

	var injectedTool, injectedDone, injectedErr bool
	for _, a := range activity {
		if a["kind"] == "tool_start" && a["task_id"] == "sub:1:t1" {
			injectedTool = true
			assert.Equal(t, "explorer", a["agent"])
		}
		if a["kind"] == "activity" && a["title"] == "child step" {
			injectedDone = true
			assert.Equal(t, "done", a["status"], "a child finish is normalized so usage is not double-counted")
		}
		if a["kind"] == "error" && a["title"] == "child exploded" {
			injectedErr = true
			assert.Equal(t, "subagent_run", a["tool"])
		}
	}
	assert.True(t, injectedTool, "the injected child step is persisted into activity_json: %v", activity)
	assert.True(t, injectedDone, "the injected child step summary is persisted: %v", activity)
	assert.True(t, injectedErr, "the injected child error is persisted: %v", activity)

	// The straggler never landed anywhere.
	assert.NotContains(t, *last.ActivityJSON, "stray")
}

// TestHostDispatchSubagentEventIdleSessionReportsUndelivered: a post with no
// in-flight turn is accepted but delivers nothing.
func TestHostDispatchSubagentEventIdleSessionReportsUndelivered(t *testing.T) {
	boardID, sessionID, _ := setupHostDispatchBoard(t, "", "")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	status, decoded := postSubagentEvent(t, c, token, map[string]any{
		"event": map[string]any{"kind": "thinking", "detail": "nobody is listening"},
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["ok"])
	assert.Equal(t, false, decoded["delivered"])
}

// TestLateSubagentEventPersisted: a terminal child event that arrives after
// its parent turn ended (no active turn, so emitSynthetic delivers nothing)
// is persisted as a system chat message instead of being dropped, and a
// retried POST does not duplicate it.
func TestLateSubagentEventPersisted(t *testing.T) {
	boardID, sessionID, _ := setupHostDispatchBoard(t, "", "")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	ctx := background()

	// Record control-plane events: a persisted late event must announce
	// canvas-chat-history-changed so open transcripts refresh.
	var mu sync.Mutex
	var emitted []string
	SetControlPlaneHooks(func(name, _, _ string, _ map[string]any) {
		mu.Lock()
		defer mu.Unlock()
		emitted = append(emitted, name)
	}, nil)
	t.Cleanup(func() { SetControlPlaneHooks(nil, nil) })
	historyAnnounced := func() bool {
		mu.Lock()
		defer mu.Unlock()
		for _, n := range emitted {
			if n == CanvasEventChatHistoryChanged {
				return true
			}
		}
		return false
	}

	// Undelivered (no active turn): a done activity persists as a system message.
	status, decoded := postSubagentEvent(t, c, token, map[string]any{
		"event": map[string]any{
			"kind": "activity", "agent": "explorer", "title": "deep search",
			"status": "done", "detail": "found 3 call sites",
		},
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["ok"])
	assert.Equal(t, false, decoded["delivered"])
	assert.Equal(t, true, decoded["persisted"])

	msgs, err := canvasstore.ListChatMessages(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, msgs, 1)
	assert.Equal(t, "system", msgs[0].Role)
	assert.Equal(t, "Subagent explorer: deep search — found 3 call sites", msgs[0].Body)
	assert.True(t, historyAnnounced(), "a persisted late event must announce canvas-chat-history-changed")

	// A retried POST of the same late event must not duplicate the message.
	status, decoded = postSubagentEvent(t, c, token, map[string]any{
		"event": map[string]any{
			"kind": "activity", "agent": "explorer", "title": "deep search",
			"status": "done", "detail": "found 3 call sites",
		},
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["persisted"])
	msgs, err = canvasstore.ListChatMessages(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, msgs, 1, "a retried late event must not duplicate the system message")

	// Error events persist too, without a detail suffix when Detail is empty.
	status, decoded = postSubagentEvent(t, c, token, map[string]any{
		"event": map[string]any{"kind": "error", "agent": "builder", "title": "build failed"},
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["persisted"])
	msgs, err = canvasstore.ListChatMessages(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, msgs, 2)
	assert.Equal(t, "Subagent builder: build failed", msgs[1].Body)

	// A long detail is truncated to 300 runes.
	longDetail := strings.Repeat("ä", 400)
	status, decoded = postSubagentEvent(t, c, token, map[string]any{
		"event": map[string]any{
			"kind": "activity", "agent": "explorer", "title": "scan",
			"status": " FAILED ", "detail": longDetail,
		},
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["persisted"])
	msgs, err = canvasstore.ListChatMessages(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, msgs, 3)
	assert.Equal(t, "Subagent explorer: scan — "+strings.Repeat("ä", 300)+"…", msgs[2].Body)

	// Non-terminal activity stays dropped: no new message, no persisted flag.
	status, decoded = postSubagentEvent(t, c, token, map[string]any{
		"event": map[string]any{"kind": "activity", "agent": "explorer", "title": "still going", "status": "running"},
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, false, decoded["delivered"])
	_, hasPersisted := decoded["persisted"]
	assert.False(t, hasPersisted, "non-terminal late events must not report persisted: %v", decoded)
	msgs, err = canvasstore.ListChatMessages(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, msgs, 3)

	// Heartbeats are lifecycle markers and must never be persisted.
	status, decoded = postSubagentEvent(t, c, token, map[string]any{
		"event": map[string]any{"kind": "session", "status": "heartbeat", "title": "still alive"},
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, false, decoded["delivered"])
	_, hasPersisted = decoded["persisted"]
	assert.False(t, hasPersisted, "heartbeats must never be persisted: %v", decoded)
	msgs, err = canvasstore.ListChatMessages(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, msgs, 3)

	// Blank agent/title fall back to placeholders, keeping the body format.
	status, decoded = postSubagentEvent(t, c, token, map[string]any{
		"event": map[string]any{"kind": "error", "agent": "  ", "title": ""},
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["persisted"])
	msgs, err = canvasstore.ListChatMessages(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, msgs, 4)
	assert.Equal(t, "Subagent subagent: (no title)", msgs[3].Body)
}

// TestLateSubagentEventStoreFailureReturns5xx: a store failure on the persist
// path must surface a 5xx (so the child runtime retries) instead of a silent
// 200 drop. A token for an unknown session passes auth but fails the append's
// session-existence check.
func TestLateSubagentEventStoreFailureReturns5xx(t *testing.T) {
	boardID, _, _ := setupHostDispatchBoard(t, "", "")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession("cas-missing", boardID)

	status, decoded := postSubagentEvent(t, c, token, map[string]any{
		"event": map[string]any{
			"kind": "activity", "agent": "explorer", "title": "deep search",
			"status": "done", "detail": "late result",
		},
	})
	require.Equal(t, http.StatusInternalServerError, status, "body: %v", decoded)
	assert.Equal(t, false, decoded["ok"])
}

// postSubagentPrompt posts one child-subagent question to the host control plane.
func postSubagentPrompt(t *testing.T, c *hostipc.Client, token string, payload map[string]any) (int, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	got, status, err := c.WithToken(token).Post(context.Background(), "/v1/subagent/prompt", raw)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(got, &decoded), "body: %s", string(got))
	return status, decoded
}

// TestHostDispatchSubagentPromptRoundTrip: a child question posted to
// /v1/subagent/prompt blocks until the parent thread answers and returns that
// answer with SourceKind "subagent".
func TestHostDispatchSubagentPromptRoundTrip(t *testing.T) {
	boardID, sessionID, _ := setupHostDispatchBoard(t, "", "")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	var seen ForwardedPrompt
	replied := make(chan struct{})
	go func() {
		defer close(replied)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if pending := ListForwardedPrompts(boardID, sessionID); len(pending) > 0 {
				seen = pending[0]
				//nolint:errcheck // test helper: a failed reply fails the forward below.
				_ = ReplyForwardedQuestionByOrigin(boardID, sessionID, "q-sub", [][]string{{"B"}})
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	status, decoded := postSubagentPrompt(t, c, token, map[string]any{
		"run_id": "run-1",
		"question": map[string]any{
			"id": "q-sub", "title": "Pick?",
			"fields": []any{map[string]any{
				"key": "choice", "title": "Choice?", "type": "select",
				"options": []any{
					map[string]any{"value": "A", "label": "Alpha"},
					map[string]any{"value": "B", "label": "Beta"},
				},
			}},
		},
	})
	<-replied
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["ok"])
	answer, ok := decoded["answer"].(map[string]any)
	require.True(t, ok, "expected answer, got %v", decoded)
	assert.Equal(t, "B", answer["choice"])
	assert.Equal(t, "subagent", seen.SourceKind)
	assert.Equal(t, "run-1", seen.SourceID)
}

// TestHostDispatchSubagentPromptTimeout: an unanswered child question surfaces
// a timeout (not a hang) so the child falls back to its safe default.
func TestHostDispatchSubagentPromptTimeout(t *testing.T) {
	boardID, sessionID, _ := setupHostDispatchBoard(t, "", "")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	prev := GetPromptBridge()
	SetPromptBridge(NewPromptBridge(nil, 50*time.Millisecond))
	defer SetPromptBridge(prev)
	status, decoded := postSubagentPrompt(t, c, token, map[string]any{
		"run_id":   "run-t",
		"question": map[string]any{"id": "q-t", "title": "?"},
	})
	require.Equal(t, http.StatusGatewayTimeout, status, "body: %v", decoded)
	assert.Equal(t, false, decoded["ok"])
}

// TestHostDispatchSubagentPromptValidation: the prompt endpoint requires a run
// id and a question.
func TestHostDispatchSubagentPromptValidation(t *testing.T) {
	boardID, sessionID, _ := setupHostDispatchBoard(t, "", "")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	status, decoded := postSubagentPrompt(t, c, token, map[string]any{
		"question": map[string]any{"id": "q-v", "title": "?"},
	})
	require.Equal(t, http.StatusBadRequest, status, "body: %v", decoded)
	assert.Equal(t, false, decoded["ok"])

	status, decoded = postSubagentPrompt(t, c, token, map[string]any{"run_id": "run-v"})
	require.Equal(t, http.StatusBadRequest, status, "body: %v", decoded)
	assert.Equal(t, false, decoded["ok"])
}
