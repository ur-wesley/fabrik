package canvaspromote

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func TestMaterializeFeatureWithTasksAndIdempotentRerun(t *testing.T) {
	repo := t.TempDir()
	ctx, boardID, _, _ := setupPromoteBoard(t, repo)

	feat, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindFeature,
		Title: "Offline Canvas Sync",
		Body:  "Queue edits locally and sync on reconnect",
	})
	require.NoError(t, err)
	task1, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindTask,
		Title: "Add SQLite queue table",
		Body:  "Create migration",
	})
	require.NoError(t, err)
	task2, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindTodoDraft,
		Title: "Replay queued mutations",
		Body:  "Flush in FIFO order",
	})
	require.NoError(t, err)

	_, err = canvasstore.CreateEdge(ctx, boardID, feat.ID, task1.ID, canvasstore.EdgeKindLeadsTo, false, 1)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, boardID, feat.ID, task2.ID, canvasstore.EdgeKindLeadsTo, false, 1)
	require.NoError(t, err)

	res, err := MaterializeThought(ctx, boardID, feat.ID)
	require.NoError(t, err)
	assert.Equal(t, "feature", res.ParentKind)
	assert.False(t, res.ParentReused)
	require.NotEmpty(t, res.ParentIssueID)
	require.Len(t, res.Tasks, 2)
	assert.False(t, res.Tasks[0].Reused)
	assert.False(t, res.Tasks[1].Reused)

	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	defer closeQuiet(st)

	parentIssue, err := st.Show(ctx, res.ParentIssueID)
	require.NoError(t, err)
	assert.Equal(t, "feature", parentIssue.Kind)

	for _, pt := range res.Tasks {
		childIssue, cerr := st.Show(ctx, pt.IssueID)
		require.NoError(t, cerr)
		assert.Equal(t, "task", childIssue.Kind)
		require.Len(t, childIssue.Blockers, 1)
		assert.Equal(t, res.ParentIssueID, childIssue.Blockers[0].ID)
	}

	// Second run must reuse existing linked issues cleanly.
	rerun, err := MaterializeThought(ctx, boardID, feat.ID)
	require.NoError(t, err)
	assert.True(t, rerun.ParentReused)
	assert.Equal(t, res.ParentIssueID, rerun.ParentIssueID)
	require.Len(t, rerun.Tasks, 2)
	assert.True(t, rerun.Tasks[0].Reused)
	assert.True(t, rerun.Tasks[1].Reused)
	assert.Equal(t, res.Tasks[0].IssueID, rerun.Tasks[0].IssueID)
}

func TestMaterializeSingleTask(t *testing.T) {
	repo := t.TempDir()
	ctx, boardID, _, _ := setupPromoteBoard(t, repo)

	task, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindTask,
		Title: "Standalone task",
		Body:  "Implement health endpoint",
	})
	require.NoError(t, err)

	res, err := MaterializeThought(ctx, boardID, task.ID)
	require.NoError(t, err)
	assert.Equal(t, "task", res.ParentKind)
	assert.Empty(t, res.Tasks)

	updated, err := canvasstore.GetThought(ctx, task.ID)
	require.NoError(t, err)
	require.NotNil(t, updated.IssueID)
	assert.Equal(t, res.ParentIssueID, *updated.IssueID)
}

func TestMaterializeToleratesTaskImplementsSpecDirection(t *testing.T) {
	repo := t.TempDir()
	ctx, boardID, _, _ := setupPromoteBoard(t, repo)

	spec, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindSpec,
		Title: "Scroll Spec",
		Body:  "Preserve scroll",
	})
	require.NoError(t, err)
	task, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindTask,
		Title: "Keep scrollTop",
		Body:  "Track scroll offset",
	})
	require.NoError(t, err)

	_, err = canvasstore.CreateEdge(ctx, boardID, task.ID, spec.ID, canvasstore.EdgeKindImplements, false, 1)
	require.NoError(t, err)

	res, err := MaterializeThought(ctx, boardID, spec.ID)
	require.NoError(t, err)
	require.Len(t, res.Tasks, 1)
	assert.Equal(t, "Keep scrollTop", res.Tasks[0].Title)
}
