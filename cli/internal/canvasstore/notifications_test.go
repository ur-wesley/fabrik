package canvasstore

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNotificationsCRUDDedupeScopeAndPrune(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	// Empty list before any insert.
	empty, err := ListNotifications(ctx, 50)
	require.NoError(t, err)
	assert.Empty(t, empty)

	// Invalid kind/source fail cleanly.
	_, err = CreateNotification(ctx, NotificationInput{Kind: "bogus", Source: NotificationSourceChat})
	require.Error(t, err)
	_, err = CreateNotification(ctx, NotificationInput{Kind: NotificationKindTaskDone, Source: "bogus"})
	require.Error(t, err)

	// Create inputRequired notification and dedupe while unresolved.
	q1, err := CreateNotification(ctx, NotificationInput{
		DedupeKey: "question:q-1",
		Kind:      NotificationKindInputRequired,
		Source:    NotificationSourceChat,
		Title:     "Input required",
		Body:      "Which branch?",
		RepoPath:  `C:\Arbeit\alpha`,
		BoardID:   "cb-1",
		Screen:    "chats",
		SessionID: "sess-1",
	})
	require.NoError(t, err)
	assert.True(t, q1.ID != "")
	assert.Empty(t, q1.ReadAt)
	assert.Empty(t, q1.ResolvedAt)

	qDup, err := CreateNotification(ctx, NotificationInput{
		DedupeKey: "question:q-1",
		Kind:      NotificationKindInputRequired,
		Source:    NotificationSourceChat,
		Title:     "Input required",
		Body:      "Duplicate",
		SessionID: "sess-1",
	})
	require.NoError(t, err)
	assert.Equal(t, q1.ID, qDup.ID)

	// Create taskDone + terminal notifications.
	d1, err := CreateNotification(ctx, NotificationInput{
		DedupeKey:         "term:t-1",
		Kind:              NotificationKindTaskDone,
		Source:            NotificationSourceTerminal,
		Title:             "go test ./...",
		Body:              "Command finished",
		RepoPath:          `c:/Arbeit/alpha/`,
		Screen:            "tasks",
		TerminalSessionID: "term-1",
	})
	require.NoError(t, err)

	q2, err := CreateNotification(ctx, NotificationInput{
		DedupeKey: "queue:job-1:done",
		Kind:      NotificationKindTaskDone,
		Source:    NotificationSourceQueue,
		Title:     "Build finished",
		RepoPath:  `C:\Arbeit\beta`,
		Screen:    "tracker",
		JobID:     "job-1",
	})
	require.NoError(t, err)

	list, err := ListNotifications(ctx, 100)
	require.NoError(t, err)
	require.Len(t, list, 3)

	// Resolve question by dedupe key -> sets resolved_at & read_at.
	require.NoError(t, ResolveNotificationByDedupeKey(ctx, "question:q-1"))
	list, err = ListNotifications(ctx, 100)
	require.NoError(t, err)
	var foundQ1 Notification
	for _, item := range list {
		if item.ID == q1.ID {
			foundQ1 = item
		}
	}
	assert.NotEmpty(t, foundQ1.ResolvedAt)
	assert.NotEmpty(t, foundQ1.ReadAt)

	// Scope mark read by source + normalized Windows repo path.
	require.NoError(t, MarkNotificationsReadByScope(ctx, NotificationScope{
		Source:   NotificationSourceTerminal,
		RepoPath: `C:\Arbeit\alpha`,
	}))
	list, err = ListNotifications(ctx, 100)
	require.NoError(t, err)
	for _, item := range list {
		if item.ID == d1.ID {
			assert.NotEmpty(t, item.ReadAt)
		}
		if item.ID == q2.ID {
			assert.Empty(t, item.ReadAt)
		}
	}

	// Mark single, mark all, dismiss, clear.
	require.NoError(t, MarkNotificationRead(ctx, q2.ID))
	require.NoError(t, MarkAllNotificationsRead(ctx))
	require.NoError(t, DismissNotification(ctx, q2.ID))
	list, err = ListNotifications(ctx, 100)
	require.NoError(t, err)
	assert.Len(t, list, 2)

	require.NoError(t, ClearNotifications(ctx))
	list, err = ListNotifications(ctx, 100)
	require.NoError(t, err)
	assert.Empty(t, list)

	// Auto-prune beyond 200 entries.
	for i := 0; i < 210; i++ {
		_, cerr := CreateNotification(ctx, NotificationInput{
			Kind:   NotificationKindTaskDone,
			Source: NotificationSourceQueue,
			Title:  fmt.Sprintf("Job %d", i),
			Screen: "tracker",
		})
		require.NoError(t, cerr)
	}
	list, err = ListNotifications(ctx, 250)
	require.NoError(t, err)
	assert.Len(t, list, maxStoredNotifications)
}

func TestCountUnreadNotifications(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	// No canvas.db yet: zero unread, no error.
	count, err := CountUnreadNotifications(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, count)

	_, err = CreateNotification(ctx, NotificationInput{
		Kind:      NotificationKindInputRequired,
		Source:    NotificationSourceChat,
		Title:     "Input required",
		SessionID: "sess-1",
	})
	require.NoError(t, err)
	done, err := CreateNotification(ctx, NotificationInput{
		Kind:   NotificationKindTaskDone,
		Source: NotificationSourceQueue,
		Title:  "Build finished",
	})
	require.NoError(t, err)
	_, err = CreateNotification(ctx, NotificationInput{
		Kind:     NotificationKindTaskDone,
		Source:   NotificationSourceQueue,
		Title:    "Already seen",
		MarkRead: true,
	})
	require.NoError(t, err)

	count, err = CountUnreadNotifications(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, count)

	require.NoError(t, MarkNotificationRead(ctx, done.ID))
	count, err = CountUnreadNotifications(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, count)

	require.NoError(t, MarkAllNotificationsRead(ctx))
	count, err = CountUnreadNotifications(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, count)

	require.NoError(t, ClearNotifications(ctx))
	count, err = CountUnreadNotifications(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, count)
}
