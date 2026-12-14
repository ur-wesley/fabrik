package canvasapi

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
)

func TestDrainChatEventsOmitsFocusFromActivity(t *testing.T) {
	startEv := PatchEvent{Kind: canvasacp.EventKindActivity, Title: "Starting agent", Status: "running"}
	ch := make(chan PatchEvent, 4)
	ch <- PatchEvent{Kind: canvasacp.EventKindFocus, Title: "Reading files", Status: "running"}
	ch <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "hello"}
	ch <- PatchEvent{Kind: canvasacp.EventKindCompaction, Title: "Context compacted", Status: "compacted"}
	close(ch)

	var emitted []PatchEvent
	events, activity, _, err := drainChatEvents(context.Background(), "sid-focus", ch, startEv,
		func(ev PatchEvent, _ int) {
			emitted = append(emitted, ev)
		}, nil)
	require.NoError(t, err)

	// Focus is emitted live and kept in events...
	require.Len(t, emitted, 3)
	assert.Equal(t, canvasacp.EventKindFocus, emitted[0].Kind)
	foundFocusEvent := false
	for _, ev := range events {
		if ev.Kind == canvasacp.EventKindFocus {
			foundFocusEvent = true
		}
	}
	assert.True(t, foundFocusEvent, "focus must stay in events")

	// ...but never persisted to activity.
	for _, ev := range activity {
		assert.NotEqual(t, canvasacp.EventKindFocus, ev.Kind, "focus must not persist to activity")
	}
	// Text and compaction are persisted normally.
	kinds := map[string]bool{}
	for _, ev := range activity {
		kinds[ev.Kind] = true
	}
	assert.True(t, kinds[canvasacp.EventKindText], "text must persist")
	assert.True(t, kinds[canvasacp.EventKindCompaction], "compaction must persist")
}

func TestAppendActivityEventKeepsLatestTodosOnly(t *testing.T) {
	var activity []PatchEvent
	activity = appendActivityEvent(activity, PatchEvent{
		Kind:   canvasacp.EventKindTodos,
		Title:  "Todos updated",
		Status: "updated",
		Todos: []canvasacp.TodoItem{
			{ID: "1", Content: "first", Status: "in_progress"},
		},
	})
	activity = appendActivityEvent(activity, PatchEvent{
		Kind:  canvasacp.EventKindText,
		Reply: "working",
	})
	activity = appendActivityEvent(activity, PatchEvent{
		Kind:   canvasacp.EventKindTodos,
		Title:  "Todos updated",
		Status: "updated",
		Todos: []canvasacp.TodoItem{
			{ID: "1", Content: "first", Status: "completed"},
			{ID: "2", Content: "second", Status: "in_progress"},
		},
	})
	activity = appendActivityEvent(activity, PatchEvent{
		Kind:   canvasacp.EventKindTodos,
		Title:  "Todos updated",
		Status: "updated",
		Todos: []canvasacp.TodoItem{
			{ID: "2", Content: "second", Status: "completed"},
		},
	})

	count := 0
	var last PatchEvent
	for _, ev := range activity {
		if ev.Kind == canvasacp.EventKindTodos {
			count++
			last = ev
		}
	}
	assert.Equal(t, 1, count, "only the latest todo snapshot per turn may persist")
	require.Len(t, last.Todos, 1)
	assert.Equal(t, "2", last.Todos[0].ID)
	assert.Equal(t, "completed", last.Todos[0].Status)
}

func TestStructuredToolEventsSurviveActivityJSONRoundTrip(t *testing.T) {
	exitCode := 0
	activity := []PatchEvent{
		{Kind: canvasacp.EventKindActivity, Title: "Starting agent", Status: "running"},
		{
			Kind:   canvasacp.EventKindToolStart,
			Tool:   "edit",
			Title:  "Editing file",
			Status: "running",
			Edit: &canvasacp.ToolEditEvent{
				Path:      "src/app.ts",
				Operation: "update",
				Diff:      "@@ -1 +1 @@\n-old\n+new",
				OldText:   "old",
				NewText:   "new",
				Adds:      1,
				Dels:      1,
				StartLine: 10,
			},
			Locations: []canvasacp.ToolLocation{
				{Path: "src/app.ts", StartLine: 10, EndLine: 12},
			},
		},
		{
			Kind:   canvasacp.EventKindToolEnd,
			Tool:   "exec",
			Title:  "Ran tests",
			Status: "done",
			Exec: &canvasacp.ToolExecEvent{
				Command:    "go test ./...",
				Cwd:        "/repo",
				Output:     "ok",
				ExitCode:   &exitCode,
				DurationMS: 42,
			},
			Locations: []canvasacp.ToolLocation{
				{Path: "src/util.ts", StartLine: 1, EndLine: 3},
			},
		},
	}

	replies, body, _, activityJSON := collectRepliesAndPatches(nil, activity)
	require.Empty(t, replies, "no text events means no replies")
	require.Empty(t, body, "no text events means no body")
	require.NotEmpty(t, activityJSON)

	var decoded []PatchEvent
	require.NoError(t, json.Unmarshal([]byte(activityJSON), &decoded))
	require.Len(t, decoded, len(activity))

	require.NotNil(t, decoded[1].Edit)
	assert.Equal(t, "src/app.ts", decoded[1].Edit.Path)
	assert.Equal(t, "update", decoded[1].Edit.Operation)
	assert.Equal(t, "@@ -1 +1 @@\n-old\n+new", decoded[1].Edit.Diff)
	assert.Equal(t, 1, decoded[1].Edit.Adds)
	require.Len(t, decoded[1].Locations, 1)
	assert.Equal(t, "src/app.ts", decoded[1].Locations[0].Path)
	assert.Equal(t, 10, decoded[1].Locations[0].StartLine)

	require.NotNil(t, decoded[2].Exec)
	assert.Equal(t, "go test ./...", decoded[2].Exec.Command)
	assert.Equal(t, "ok", decoded[2].Exec.Output)
	require.NotNil(t, decoded[2].Exec.ExitCode)
	assert.Equal(t, 0, *decoded[2].Exec.ExitCode)
	require.Len(t, decoded[2].Locations, 1)
	assert.Equal(t, "src/util.ts", decoded[2].Locations[0].Path)
}
