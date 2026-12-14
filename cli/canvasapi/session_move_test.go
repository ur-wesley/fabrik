package canvasapi

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

type capturedControlEvent struct {
	name      string
	boardID   string
	sessionID string
	payload   map[string]any
}

func setupIdleMoveSession(t *testing.T) (context.Context, canvasstore.Board, canvasstore.Project, canvasstore.Board, canvasstore.ACPSession) {
	t.Helper()
	_, sourceBoard := setupToolsTestBoard(t)
	ResetForTest()
	t.Cleanup(ResetForTest)
	ctx := background()
	targetProject, err := canvasstore.CreateProject(ctx, "Target Project", "")
	require.NoError(t, err)
	targetBoard, err := canvasstore.CreateBoard(ctx, targetProject.ID, "Main")
	require.NoError(t, err)
	sess, err := canvasstore.CreateACPSession(ctx, sourceBoard.ID, "opencode", "fake-default", `["th-scope"]`)
	require.NoError(t, err)
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sess.ID, "native-old"))
	_, err = canvasstore.AppendChatMessage(ctx, sess.ID, "user", "keep this history", "", "")
	require.NoError(t, err)
	return ctx, sourceBoard, targetProject, targetBoard, sess
}

func TestMoveChatSessionToBoardIdleCommitsAndEmitsScopedEvents(t *testing.T) {
	ctx, sourceBoard, targetProject, targetBoard, sess := setupIdleMoveSession(t)
	var events []capturedControlEvent
	var drained []string
	SetControlPlaneHooks(
		func(name, boardID, sessionID string, payload map[string]any) {
			events = append(events, capturedControlEvent{name: name, boardID: boardID, sessionID: sessionID, payload: payload})
		},
		NewChatContinuationService(nil, func(boardID, sessionID string) {
			drained = append(drained, boardID+"/"+sessionID)
		}),
	)

	res, err := MoveChatSessionToBoard(ctx, sess.ID, targetBoard.ID, MoveChatSessionOptions{
		ContinuePrompt: "continue in the new project",
		SwitchTo:       true,
	})
	require.NoError(t, err)
	assert.True(t, res.OK)
	assert.False(t, res.Deferred)
	assert.True(t, res.Queued)
	assert.Equal(t, targetProject.ID, res.ProjectID)
	assert.Equal(t, "Target Project", res.ProjectTitle)
	assert.Equal(t, targetBoard.ID, res.BoardID)
	assert.Equal(t, targetBoard.ID, res.Session.BoardID)
	assert.True(t, res.Session.ReplayPending)
	assert.Empty(t, res.Session.ProviderSessionID)
	assert.Equal(t, "[]", res.Session.ScopeJSON)

	stored, err := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, targetBoard.ID, stored.BoardID)
	assert.True(t, stored.ReplayPending)
	assert.Empty(t, stored.ProviderSessionID)
	assert.Equal(t, "[]", stored.ScopeJSON)

	queue, err := ListChatQueue(sess.ID)
	require.NoError(t, err)
	require.Len(t, queue, 1)
	assert.Equal(t, "continue in the new project", queue[0].Body)
	assert.Equal(t, []string{targetBoard.ID + "/" + sess.ID}, drained)

	msgs, err := canvasstore.ListChatMessages(ctx, sess.ID)
	require.NoError(t, err)
	var activity string
	for _, m := range msgs {
		if m.ActivityJSON != nil && strings.Contains(*m.ActivityJSON, "Moved chat to project") {
			activity = *m.ActivityJSON
		}
	}
	require.NotEmpty(t, activity, "expected a persisted move activity marker")
	assert.Contains(t, activity, `Moved chat to project \"Target Project\"`)

	names := make([]string, 0, len(events))
	for _, ev := range events {
		names = append(names, ev.name)
	}
	assert.Equal(t, []string{
		CanvasEventBoardChanged,
		CanvasEventBoardChanged,
		CanvasEventChatSessionMoved,
		CanvasEventChatHistoryChanged,
	}, names)
	assert.Equal(t, sourceBoard.ID, events[0].boardID)
	assert.Empty(t, events[0].sessionID)
	assert.Equal(t, "session-moved-out", events[0].payload["reason"])
	_, hasOldSID := events[0].payload["session_id"]
	assert.False(t, hasOldSID, "moved-out event must not carry the session id")
	assert.Equal(t, targetBoard.ID, events[1].boardID)
	assert.Equal(t, "session-moved-in", events[1].payload["reason"])
	assert.Equal(t, CanvasEventChatSessionMoved, events[2].name)
	assert.Equal(t, targetProject.ID, events[2].payload["project_id"])
	assert.Equal(t, "Target Project", events[2].payload["project_title"])
	assert.Equal(t, true, events[2].payload["switch_to"])
	assert.Equal(t, "project-moved", events[3].payload["reason"])
}

func TestMoveChatSessionStagedMoveClearedWhenContinueEnqueueFails(t *testing.T) {
	ctx, _, _, targetBoard, sess := setupIdleMoveSession(t)
	turn, err := defaultActiveTurns.begin(sess.ID, func() {})
	require.NoError(t, err)
	t.Cleanup(func() { defaultActiveTurns.end(sess.ID, turn) })
	prev := enqueueMoveContinuePrompt
	enqueueMoveContinuePrompt = func(context.Context, string, string, string) (canvasstore.ChatQueueItem, error) {
		return canvasstore.ChatQueueItem{}, errors.New("enqueue failed")
	}
	t.Cleanup(func() { enqueueMoveContinuePrompt = prev })

	_, err = MoveChatSessionToBoard(ctx, sess.ID, targetBoard.ID, MoveChatSessionOptions{
		ContinuePrompt: "continue in the new project", SwitchTo: true,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "enqueue failed")
	assert.Nil(t, turn.takePendingSessionMove(),
		"a failed move request must clear its staged move so the session stays put")
	stored, err := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, sess.BoardID, stored.BoardID)
}

func TestMoveChatSessionToRepoCreatesProjectBoard(t *testing.T) {
	ctx, _, _, _, sess := setupIdleMoveSession(t)
	repo := t.TempDir()

	res, err := MoveChatSessionToRepo(ctx, sess.ID, repo, MoveChatSessionOptions{SwitchTo: true})
	require.NoError(t, err)
	assert.True(t, res.OK)
	assert.Equal(t, filepath.Base(repo), res.ProjectTitle)
	assert.Equal(t, repo, res.RepoPath)
	assert.False(t, res.Deferred)
	proj, err := canvasstore.GetProject(ctx, res.ProjectID)
	require.NoError(t, err)
	require.NotNil(t, proj.RepoPath)
	assert.Equal(t, repo, *proj.RepoPath)
	stored, err := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, res.BoardID, stored.BoardID)
	assert.True(t, stored.ReplayPending)
}

func TestMoveChatSessionRejectsUnsafeMovesAndRunningDelegation(t *testing.T) {
	ctx, sourceBoard, _, targetBoard, sess := setupIdleMoveSession(t)

	_, err := MoveChatSessionToBoard(ctx, sess.ID, sess.BoardID, MoveChatSessionOptions{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already in this project")

	archived, err := canvasstore.CreateACPSession(ctx, sourceBoard.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	_, err = canvasstore.SetACPSessionArchived(ctx, archived.ID, true)
	require.NoError(t, err)
	_, err = MoveChatSessionToBoard(ctx, archived.ID, targetBoard.ID, MoveChatSessionOptions{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "archived")

	parent, err := canvasstore.CreateACPSession(ctx, sourceBoard.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	child, err := canvasstore.CreateACPSession(ctx, sourceBoard.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	_, err = canvasstore.CreateDelegatedTask(ctx, canvasstore.DelegatedTaskInput{
		ParentSessionID: parent.ID, ChildSessionID: child.ID, BoardID: sourceBoard.ID,
		Agent: "general", Provider: "opencode", Model: "m",
	})
	if err != nil {
		t.Logf("skipping delegated-task rejection: cannot seed delegated task: %v", err)
		return
	}
	_, err = MoveChatSessionToBoard(ctx, parent.ID, targetBoard.ID, MoveChatSessionOptions{})
	require.Error(t, err)
	assert.Contains(t, strings.ToLower(err.Error()), "delegated")
}

func TestMidTurnDeferredMoveCommitsAfterTurnAndReplaysIntoNewRepo(t *testing.T) {
	_, sourceBoard := setupToolsTestBoard(t)
	ResetForTest()
	t.Cleanup(ResetForTest)
	ctx := background()
	sourceRepo := resolveBoardRepo(t, ctx, sourceBoard)

	targetRepo := t.TempDir()
	targetProject, err := canvasstore.CreateProject(ctx, "Target", targetRepo)
	require.NoError(t, err)
	targetBoard, err := canvasstore.CreateBoard(ctx, targetProject.ID, "Main")
	require.NoError(t, err)

	sess, err := StartChatWithOptions(sourceBoard.ID, "opencode", "fake-default", "[]", StartChatOptions{
		Agent: canvasstore.CanvasAgentGeneral, AccessMode: canvasstore.AccessModeFull,
	})
	require.NoError(t, err)
	_, err = canvasstore.AppendChatMessage(ctx, sess.ID, "user", "earlier question", "", "")
	require.NoError(t, err)
	_, err = canvasstore.AppendChatMessage(ctx, sess.ID, "assistant", "earlier answer", "", "")
	require.NoError(t, err)
	require.NoError(t, canvasstore.SetACPSessionReplayPending(ctx, sess.ID, true))
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sess.ID, "native-before-move"))

	started := make(chan struct{})
	release := make(chan struct{})
	var (
		mu      sync.Mutex
		sent    []string
		handles []SessionHandle
	)
	prov := &scriptedChatProvider{onSend: func(_ context.Context, h SessionHandle, msg string, out chan<- PatchEvent) {
		mu.Lock()
		sent = append(sent, msg)
		handles = append(handles, h)
		n := len(sent)
		mu.Unlock()
		if n == 1 {
			close(started)
			<-release
		}
		out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: fmt.Sprintf("reply %d", n)}
	}}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{ID: "h-move-1", Provider: canvasacp.ProviderOpenCode,
			BoardID: sourceBoard.ID, Model: "fake-default", RepoPath: sourceRepo},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	prev := liveProviderFor
	liveProviderFor = func(context.Context, string, string) (canvasacp.ACPProvider, error) { return prov, nil }
	t.Cleanup(func() { liveProviderFor = prev })

	turn1 := make(chan struct {
		out ChatSendOut
		err error
	}, 1)
	go func() {
		out, err := StreamChat(sess.ID, "turn one", nil)
		turn1 <- struct {
			out ChatSendOut
			err error
		}{out: out, err: err}
	}()
	select {
	case <-started:
	case <-time.After(20 * time.Second):
		t.Fatal("timed out waiting for Turn 1 provider Send")
	}

	moveRes, err := MoveChatSessionToBoard(ctx, sess.ID, targetBoard.ID, MoveChatSessionOptions{
		SwitchTo: true,
	})
	require.NoError(t, err)
	assert.True(t, moveRes.Deferred, "a move during an active turn is deferred")
	assert.Equal(t, targetBoard.ID, moveRes.BoardID)
	assert.Equal(t, "Target", moveRes.ProjectTitle)

	active := GetActiveChatTurn(sess.ID)
	var sawMoveActivity bool
	for _, ev := range active.Events {
		if ev.Kind == canvasacp.EventKindActivity && ev.Title == "Moving chat to Target after this turn" {
			sawMoveActivity = true
		}
	}
	assert.True(t, sawMoveActivity, "deferred move emits a live activity line: %+v", active.Events)

	beforeCommit, err := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, sourceBoard.ID, beforeCommit.BoardID, "session must not move while Turn 1 is active")

	close(release)
	select {
	case res1 := <-turn1:
		require.NoError(t, res1.err)
		assert.Equal(t, targetBoard.ID, res1.out.Session.BoardID)
		assert.True(t, res1.out.Session.ReplayPending,
			"turn 1 started with replay pending; after finalize clears it, the move must set it back")
		assert.Empty(t, res1.out.Session.ProviderSessionID)
	case <-time.After(20 * time.Second):
		t.Fatal("timed out waiting for Turn 1 to finish")
	}

	afterMove, err := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, targetBoard.ID, afterMove.BoardID)
	assert.True(t, afterMove.ReplayPending, "deferred move after a replay turn keeps ReplayPending true")
	assert.Empty(t, afterMove.ProviderSessionID)

	msgs, err := canvasstore.ListChatMessages(ctx, sess.ID)
	require.NoError(t, err)
	var sawMovedMarker bool
	for _, m := range msgs {
		if m.ActivityJSON != nil && strings.Contains(*m.ActivityJSON, "Moved chat to project") {
			sawMovedMarker = true
		}
	}
	assert.True(t, sawMovedMarker)

	res2, err := StreamChat(sess.ID, "turn two", nil)
	require.NoError(t, err)
	assert.Equal(t, targetBoard.ID, res2.Session.BoardID)
	assert.False(t, res2.Session.ReplayPending, "a successful Turn 2 clears replay pending")

	mu.Lock()
	secondMsg := ""
	secondHandle := SessionHandle{}
	if len(sent) > 1 {
		secondMsg = sent[1]
	}
	if len(handles) > 1 {
		secondHandle = handles[1]
	}
	mu.Unlock()
	assert.True(t, strings.HasPrefix(secondMsg, replayHeaderForTest),
		"Turn 2 replays the transcript after the deferred move: %q", secondMsg)
	assert.Contains(t, secondMsg, "[user] earlier question")
	assert.Contains(t, secondMsg, "[assistant] earlier answer")
	assert.Equal(t, targetBoard.ID, secondHandle.BoardID)
	assert.Equal(t, targetRepo, secondHandle.RepoPath,
		"Turn 2 must hydrate the handle with the NEW project's repo path")
}

func resolveBoardRepo(t *testing.T, ctx context.Context, board canvasstore.Board) string {
	t.Helper()
	proj, err := canvasstore.GetProject(ctx, board.ProjectID)
	require.NoError(t, err)
	require.NotNil(t, proj.RepoPath)
	return strings.TrimSpace(*proj.RepoPath)
}
