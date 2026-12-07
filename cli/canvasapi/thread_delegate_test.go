package canvasapi

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func setupDelegateBoard(t *testing.T) (string, ACPSession) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)
	project, err := canvasstore.CreateProject(background(), "Del", "")
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(background(), project.ID, "Board")
	require.NoError(t, err)
	sess, err := canvasstore.CreateACPSession(background(), board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	return board.ID, sess
}

func waitForTaskStatus(t *testing.T, id, want string) canvasstore.DelegatedTask {
	t.Helper()
	ctx := background()
	deadline := time.Now().Add(3 * time.Second)
	for {
		task, err := canvasstore.GetDelegatedTask(ctx, id)
		require.NoError(t, err)
		if task.Status == want {
			return task
		}
		if time.Now().After(deadline) {
			t.Fatalf("task %s still %s, want %s", id, task.Status, want)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestDelegateLifecycleFinishAndWakeup(t *testing.T) {
	boardID, parent := setupDelegateBoard(t)
	ctx := background()
	restore := SetDelegatedTurnRunnerForTest(func(ctx context.Context, childID, prompt string) (string, error) {
		_, err := canvasstore.AppendChatMessage(ctx, childID, "assistant", "child did work", "", "")
		return "child did work", err
	})
	defer restore()
	task, err := StartDelegatedTask(ctx, StartDelegatedTaskInput{
		BoardID: boardID, ParentSessionID: parent.ID, Task: "do thing", Agent: "general",
	})
	require.NoError(t, err)
	assert.Equal(t, canvasstore.DelegatedStatusRunning, task.Status)
	done := waitForTaskStatus(t, task.ID, canvasstore.DelegatedStatusDone)
	assert.Contains(t, done.Summary, "child did work")
	got, err := GetDelegatedTask(boardID, task.ID)
	require.NoError(t, err)
	assert.Equal(t, done.ID, got.ID)
	list, err := ListDelegatedTasks(boardID, parent.ID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	msgs, summary, err := ReadDelegatedTaskTranscript(boardID, task.ID, 10)
	require.NoError(t, err)
	assert.NotEmpty(t, msgs)
	_ = summary
	// Parent should have a continuation wake queued exactly once.
	deadline := time.Now().Add(3 * time.Second)
	found := false
	for !found && time.Now().Before(deadline) {
		items, err := canvasstore.ListChatQueue(ctx, parent.ID)
		require.NoError(t, err)
		for _, it := range items {
			if it.DedupeKey == "cont:task:"+task.ID {
				found = true
			}
		}
		if !found {
			time.Sleep(20 * time.Millisecond)
		}
	}
	assert.True(t, found, "finished delegate must wake the parent via continuation")
}

func TestDelegateDepthLimit(t *testing.T) {
	boardID, parent := setupDelegateBoard(t)
	ctx := background()
	restore := SetDelegatedTurnRunnerForTest(func(ctx context.Context, childID, prompt string) (string, error) {
		return "ok", nil
	})
	defer restore()
	l1, err := StartDelegatedTask(ctx, StartDelegatedTaskInput{BoardID: boardID, ParentSessionID: parent.ID, Task: "l1"})
	require.NoError(t, err)
	waitForTaskStatus(t, l1.ID, canvasstore.DelegatedStatusDone)
	l1task, err := canvasstore.GetDelegatedTask(ctx, l1.ID)
	require.NoError(t, err)
	l2, err := StartDelegatedTask(ctx, StartDelegatedTaskInput{BoardID: boardID, ParentSessionID: l1task.ChildSessionID, Task: "l2"})
	require.NoError(t, err)
	waitForTaskStatus(t, l2.ID, canvasstore.DelegatedStatusDone)
	l2task, err := canvasstore.GetDelegatedTask(ctx, l2.ID)
	require.NoError(t, err)
	_, err = StartDelegatedTask(ctx, StartDelegatedTaskInput{BoardID: boardID, ParentSessionID: l2task.ChildSessionID, Task: "l3"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "depth limit")
}

func TestDelegateReadOnlyCeiling(t *testing.T) {
	boardID, parent := setupDelegateBoard(t)
	ctx := background()
	_, err := canvasstore.SetACPSessionAccessMode(ctx, parent.ID, "read-only")
	require.NoError(t, err)
	_, err = StartDelegatedTask(ctx, StartDelegatedTaskInput{
		BoardID: boardID, ParentSessionID: parent.ID, Task: "build it", Agent: "builder",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read-only")
}

func TestDelegateCancel(t *testing.T) {
	boardID, parent := setupDelegateBoard(t)
	ctx := background()
	release := make(chan struct{})
	restore := SetDelegatedTurnRunnerForTest(func(ctx context.Context, childID, prompt string) (string, error) {
		<-release
		return "late", nil
	})
	defer restore()
	defer close(release)
	task, err := StartDelegatedTask(ctx, StartDelegatedTaskInput{BoardID: boardID, ParentSessionID: parent.ID, Task: "slow"})
	require.NoError(t, err)
	cancelled, err := CancelDelegatedTask(ctx, boardID, task.ID)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.DelegatedStatusCancelled, cancelled.Status)
}
