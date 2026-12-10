package canvasapi

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNotificationsSQLiteRoundtrip(t *testing.T) {
	ResetForTest()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Cleanup(ResetForTest)

	empty, err := ListNotifications(50)
	require.NoError(t, err)
	assert.Empty(t, empty)

	q1, err := CreateNotification(CanvasNotificationInput{
		DedupeKey: "question:q-1",
		Kind:      "inputRequired",
		Source:    "chat",
		Title:     "Input required",
		Body:      "Approve?",
		RepoPath:  `C:\Arbeit\alpha`,
		BoardID:   "cb-1",
		Screen:    "chats",
		SessionID: "sess-1",
	})
	require.NoError(t, err)
	assert.NotEmpty(t, q1.ID)

	dup, err := CreateNotification(CanvasNotificationInput{
		DedupeKey: "question:q-1",
		Kind:      "inputRequired",
		Source:    "chat",
		Title:     "Input required",
		SessionID: "sess-1",
	})
	require.NoError(t, err)
	assert.Equal(t, q1.ID, dup.ID)

	term, err := CreateNotification(CanvasNotificationInput{
		Kind:              "taskDone",
		Source:            "terminal",
		Title:             "go test ./...",
		RepoPath:          `c:/Arbeit/alpha/`,
		Screen:            "tasks",
		TerminalSessionID: "term-1",
	})
	require.NoError(t, err)

	job, err := CreateNotification(CanvasNotificationInput{
		DedupeKey: "queue:j-1:done",
		Kind:      "taskDone",
		Source:    "queue",
		Title:     "Build passed",
		RepoPath:  `C:\Arbeit\beta`,
		Screen:    "tracker",
		JobID:     "j-1",
	})
	require.NoError(t, err)

	require.NoError(t, ResolveNotificationByDedupeKey("question:q-1"))
	require.NoError(t, MarkNotificationsReadByScope(CanvasNotificationScope{
		Source:   "terminal",
		RepoPath: `C:\Arbeit\alpha`,
	}))

	list, err := ListNotifications(100)
	require.NoError(t, err)
	require.Len(t, list, 3)

	for _, item := range list {
		switch item.ID {
		case q1.ID:
			assert.NotEmpty(t, item.ResolvedAt)
			assert.NotEmpty(t, item.ReadAt)
		case term.ID:
			assert.NotEmpty(t, item.ReadAt)
		case job.ID:
			assert.Empty(t, item.ReadAt)
		}
	}

	require.NoError(t, MarkNotificationRead(job.ID))
	require.NoError(t, MarkAllNotificationsRead())
	require.NoError(t, DismissNotification(job.ID))
	list, err = ListNotifications(100)
	require.NoError(t, err)
	assert.Len(t, list, 2)

	require.NoError(t, ClearNotifications())
	list, err = ListNotifications(100)
	require.NoError(t, err)
	assert.Empty(t, list)

	for i := 0; i < 205; i++ {
		_, cerr := CreateNotification(CanvasNotificationInput{
			Kind:   "taskDone",
			Source: "queue",
			Title:  fmt.Sprintf("Job %d", i),
			Screen: "tracker",
		})
		require.NoError(t, cerr)
	}
	list, err = ListNotifications(250)
	require.NoError(t, err)
	assert.Len(t, list, 200)
}

func TestCountUnreadNotifications(t *testing.T) {
	ResetForTest()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Cleanup(ResetForTest)

	count, err := CountUnreadNotifications()
	require.NoError(t, err)
	assert.Equal(t, 0, count)

	_, err = CreateNotification(CanvasNotificationInput{
		Kind:   "taskDone",
		Source: "queue",
		Title:  "Build finished",
	})
	require.NoError(t, err)
	question, err := CreateNotification(CanvasNotificationInput{
		Kind:      "inputRequired",
		Source:    "chat",
		Title:     "Input required",
		SessionID: "sess-1",
	})
	require.NoError(t, err)
	_, err = CreateNotification(CanvasNotificationInput{
		Kind:     "taskDone",
		Source:   "queue",
		Title:    "Already seen",
		MarkRead: true,
	})
	require.NoError(t, err)

	count, err = CountUnreadNotifications()
	require.NoError(t, err)
	assert.Equal(t, 2, count)

	require.NoError(t, MarkNotificationRead(question.ID))
	count, err = CountUnreadNotifications()
	require.NoError(t, err)
	assert.Equal(t, 1, count)

	require.NoError(t, MarkAllNotificationsRead())
	count, err = CountUnreadNotifications()
	require.NoError(t, err)
	assert.Equal(t, 0, count)

	require.NoError(t, ClearNotifications())
	count, err = CountUnreadNotifications()
	require.NoError(t, err)
	assert.Equal(t, 0, count)
}
