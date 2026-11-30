package canvasapi

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func TestArchiveThoughtCascadesIssuesAndChats(t *testing.T) {
	ResetForTest()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Cleanup(ResetForTest)

	repo := t.TempDir()
	ctx := background()
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	iss, err := st.Create(ctx, issuestore.CreateInput{
		Title: "Linked task",
		Kind:  "task",
	})
	require.NoError(t, err)
	jobIss, err := st.Create(ctx, issuestore.CreateInput{
		Title: "Job-linked task",
		Kind:  "task",
	})
	require.NoError(t, err)
	alreadyDone, err := st.Create(ctx, issuestore.CreateInput{
		Title: "Already done task",
		Kind:  "task",
	})
	require.NoError(t, err)
	_, err = st.CloseIssueBy(ctx, alreadyDone.ID, "Previously done", "tester", true)
	require.NoError(t, st.Close())
	require.NoError(t, err)

	proj, err := CreateProject("RepoProject", repo)
	require.NoError(t, err)
	board, err := CreateBoard(proj.ID, "Main")
	require.NoError(t, err)

	spec, err := CreateThought(board.ID, ThoughtInput{Kind: "spec", Title: "Spec"})
	require.NoError(t, err)
	task, err := CreateThought(board.ID, ThoughtInput{Kind: "task", Title: "Task"})
	require.NoError(t, err)
	doneTask, err := CreateThought(board.ID, ThoughtInput{Kind: "task", Title: "DoneTask"})
	require.NoError(t, err)
	_, err = LinkThoughtIssue(task.ID, iss.ID, repo)
	require.NoError(t, err)
	_, err = LinkThoughtIssue(doneTask.ID, alreadyDone.ID, repo)
	require.NoError(t, err)
	_, err = CreateEdge(board.ID, spec.ID, task.ID, "leads_to", false, 1)
	require.NoError(t, err)
	_, err = CreateEdge(board.ID, spec.ID, doneTask.ID, "leads_to", false, 1)
	require.NoError(t, err)
	_, err = SchedulerEnqueue(board.ID, canvasstore.QueueJobInput{
		RepoPath:  repo,
		ThoughtID: spec.ID,
		IssueID:   jobIss.ID,
		Kind:      "build",
		Lane:      "sequential",
	})
	require.NoError(t, err)

	res, err := ArchiveThought(ArchiveThoughtInput{
		ThoughtID:      spec.ID,
		IncludeSubtree: true,
		Archived:       true,
		CloseIssues:    true,
		IssueReason:    "Shipped",
	})
	require.NoError(t, err)
	// spec tracks jobIss directly without spawning a duplicate build node.
	require.Len(t, res.Thoughts, 3)
	assert.ElementsMatch(t, []string{iss.ID, jobIss.ID}, res.ClosedIssues)

	st2, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	gotIss, err := st2.Get(ctx, iss.ID)
	require.NoError(t, err)
	gotJobIss, err := st2.Get(ctx, jobIss.ID)
	require.NoError(t, st2.Close())
	require.NoError(t, err)
	assert.Equal(t, "done", gotIss.Status)
	assert.Equal(t, "done", gotJobIss.Status)

	// Restoring does not fail and clears archived_at on all three thoughts.
	restored, err := ArchiveThought(ArchiveThoughtInput{
		ThoughtID:      spec.ID,
		IncludeSubtree: true,
		Archived:       false,
	})
	require.NoError(t, err)
	require.Len(t, restored.Thoughts, 3)
	for _, th := range restored.Thoughts {
		assert.Empty(t, th.ArchivedAt)
	}
}

func TestDeleteThoughtClosesLinkedIssues(t *testing.T) {
	ResetForTest()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Cleanup(ResetForTest)

	repo := t.TempDir()
	ctx := background()
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	openIss, err := st.Create(ctx, issuestore.CreateInput{Title: "Open linked task", Kind: "task"})
	require.NoError(t, err)
	activeIss, err := st.Create(ctx, issuestore.CreateInput{Title: "Active job task", Kind: "task"})
	require.NoError(t, err)
	_, err = st.Transition(ctx, activeIss.ID, "active", "tester", "started", true)
	require.NoError(t, err)
	blockedIss, err := st.Create(ctx, issuestore.CreateInput{Title: "Blocked job task", Kind: "task"})
	require.NoError(t, err)
	_, err = st.Transition(ctx, blockedIss.ID, "blocked", "tester", "waiting", true)
	require.NoError(t, err)
	cancelledIss, err := st.Create(ctx, issuestore.CreateInput{Title: "Cancelled task", Kind: "task"})
	require.NoError(t, err)
	_, err = st.Transition(ctx, cancelledIss.ID, "cancelled", "tester", "dropped", true)
	require.NoError(t, st.Close())
	require.NoError(t, err)

	proj, err := CreateProject("DeleteProject", repo)
	require.NoError(t, err)
	board, err := CreateBoard(proj.ID, "Main")
	require.NoError(t, err)
	th, err := CreateThought(board.ID, ThoughtInput{Kind: canvasstore.ThoughtKindBuild, Title: "Deletable build"})
	require.NoError(t, err)
	_, err = LinkThoughtIssue(th.ID, openIss.ID, repo)
	require.NoError(t, err)

	for _, issID := range []string{activeIss.ID, blockedIss.ID, cancelledIss.ID} {
		_, err = SchedulerEnqueue(board.ID, canvasstore.QueueJobInput{
			RepoPath:  repo,
			ThoughtID: th.ID,
			IssueID:   issID,
			Kind:      "build",
			Lane:      "sequential",
		})
		require.NoError(t, err)
	}

	require.NoError(t, DeleteThought(th.ID))

	st2, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	defer func() { require.NoError(t, st2.Close()) }()

	gotOpen, err := st2.Get(ctx, openIss.ID)
	require.NoError(t, err)
	gotActive, err := st2.Get(ctx, activeIss.ID)
	require.NoError(t, err)
	gotBlocked, err := st2.Get(ctx, blockedIss.ID)
	require.NoError(t, err)
	gotCancelled, err := st2.Get(ctx, cancelledIss.ID)
	require.NoError(t, err)

	assert.Equal(t, "done", gotOpen.Status)
	assert.Equal(t, "done", gotActive.Status)
	assert.Equal(t, "done", gotBlocked.Status)
	assert.Equal(t, "cancelled", gotCancelled.Status)
}

func TestDeleteBoardClosesLinkedIssues(t *testing.T) {
	ResetForTest()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Cleanup(ResetForTest)

	repo := t.TempDir()
	ctx := background()
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	openIss, err := st.Create(ctx, issuestore.CreateInput{Title: "Board open task", Kind: "task"})
	require.NoError(t, err)
	reviewIss, err := st.Create(ctx, issuestore.CreateInput{Title: "Board review feature", Kind: "feature"})
	require.NoError(t, err)
	_, err = st.Transition(ctx, reviewIss.ID, "in_review", "tester", "ready", true)
	require.NoError(t, st.Close())
	require.NoError(t, err)

	proj, err := CreateProject("DeleteBoardProject", repo)
	require.NoError(t, err)
	board, err := CreateBoard(proj.ID, "Disposable")
	require.NoError(t, err)
	t1, err := CreateThought(board.ID, ThoughtInput{Kind: "task", Title: "Task 1"})
	require.NoError(t, err)
	t2, err := CreateThought(board.ID, ThoughtInput{Kind: "feature", Title: "Feature 2"})
	require.NoError(t, err)
	_, err = LinkThoughtIssue(t1.ID, openIss.ID, repo)
	require.NoError(t, err)
	_, err = LinkThoughtIssue(t2.ID, reviewIss.ID, repo)
	require.NoError(t, err)

	require.NoError(t, DeleteBoard(board.ID))

	st2, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	defer func() { require.NoError(t, st2.Close()) }()

	gotOpen, err := st2.Get(ctx, openIss.ID)
	require.NoError(t, err)
	gotReview, err := st2.Get(ctx, reviewIss.ID)
	require.NoError(t, err)

	assert.Equal(t, "done", gotOpen.Status)
	assert.Equal(t, "done", gotReview.Status)
}
