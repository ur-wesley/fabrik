package canvasapi

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasflow"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// flowGateBoard creates a project (with a repo), a board, and a plan root.
func flowGateBoard(t *testing.T) (boardID, rootID, repo string) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)

	repo = t.TempDir()
	proj, err := CreateProject("Flow gate", repo)
	require.NoError(t, err)
	board, err := CreateBoard(proj.ID, "Main")
	require.NoError(t, err)
	root, err := CreateThought(board.ID, ThoughtInput{Kind: "spec", Title: "Plan", Body: "Plan body"})
	require.NoError(t, err)
	return board.ID, root.ID, repo
}

func TestFlowEvaluateGateApproveNoTasksBlocks(t *testing.T) {
	boardID, rootID, _ := flowGateBoard(t)

	v, err := FlowEvaluateGate(FlowGateInput{BoardID: boardID, RootID: rootID, Gate: "approve"})
	require.NoError(t, err)
	assert.Equal(t, "approve", v.Gate)
	assert.Equal(t, "block", v.Verdict)
	found := false
	for _, c := range v.Checks {
		if c.ID == "has_tasks" {
			found = true
			assert.False(t, c.OK)
			assert.Equal(t, "split_tasks", c.FixAction)
		}
	}
	assert.True(t, found, "has_tasks check missing")
}

func TestFlowEvaluateGateBuildActiveJobBlocks(t *testing.T) {
	boardID, rootID, repo := flowGateBoard(t)
	task, err := CreateThought(boardID, ThoughtInput{Kind: "task", Title: "Task", Body: "Do it"})
	require.NoError(t, err)
	_, err = CreateEdge(boardID, rootID, task.ID, "leads_to", false, 1)
	require.NoError(t, err)
	_, err = SchedulerEnqueue(boardID, canvasstore.QueueJobInput{
		RepoPath:  repo,
		ThoughtID: rootID,
		Kind:      "build",
		Lane:      "sequential",
	})
	require.NoError(t, err)

	v, err := FlowEvaluateGate(FlowGateInput{BoardID: boardID, RootID: rootID, Gate: "build"})
	require.NoError(t, err)
	assert.Equal(t, "block", v.Verdict)
	found := false
	for _, c := range v.Checks {
		if c.ID == "no_active_run" {
			found = true
			assert.False(t, c.OK)
		}
	}
	assert.True(t, found, "no_active_run check missing")
}

func TestFlowEvaluateGateApproveClassifies(t *testing.T) {
	boardID, rootID, _ := flowGateBoard(t)
	task, err := CreateThought(boardID, ThoughtInput{Kind: "task", Title: "Task", Body: "Acceptance: it works"})
	require.NoError(t, err)
	_, err = CreateEdge(boardID, rootID, task.ID, "leads_to", false, 1)
	require.NoError(t, err)

	v, err := FlowEvaluateGate(FlowGateInput{BoardID: boardID, RootID: rootID, Gate: "approve"})
	require.NoError(t, err)
	assert.Equal(t, "approve", v.Gate)
	assert.Contains(t, []string{"auto", "ask"}, v.Verdict)
	assert.Contains(t, []string{"type1", "type2", ""}, v.Reversibility)
	assert.NotEmpty(t, v.Checks)
	// Classification ran (or failed with a reason): reversibility is set or a reason explains it.
	assert.True(t, v.Reversibility != "" || len(v.Reasons) > 0)
}

func TestFlowEvaluateGateEmptyRootNoRoot(t *testing.T) {
	boardID, _, _ := flowGateBoard(t)

	v, err := FlowEvaluateGate(FlowGateInput{BoardID: boardID, RootID: "", Gate: "plan"})
	require.NoError(t, err)
	assert.Equal(t, "block", v.Verdict)
	require.Len(t, v.Checks, 1)
	assert.Equal(t, "has_root", v.Checks[0].ID)
	assert.Equal(t, "draft_plan", v.Checks[0].FixAction)
}

func TestFlowEvaluateGateRequiresBoard(t *testing.T) {
	_, err := FlowEvaluateGate(FlowGateInput{Gate: "plan"})
	require.Error(t, err)
}

func flowCheckOK(v canvasflow.Verdict, id string) (found, ok bool) {
	for _, c := range v.Checks {
		if c.ID == id {
			return true, c.OK
		}
	}
	return false, false
}

func TestFlowEvaluateGateVerifyJobDoesNotBlockBuildGate(t *testing.T) {
	boardID, rootID, repo := flowGateBoard(t)
	task, err := CreateThought(boardID, ThoughtInput{Kind: "task", Title: "Task", Body: "Do it"})
	require.NoError(t, err)
	_, err = CreateEdge(boardID, rootID, task.ID, "leads_to", false, 1)
	require.NoError(t, err)
	_, err = SchedulerEnqueue(boardID, canvasstore.QueueJobInput{
		RepoPath:  repo,
		ThoughtID: rootID,
		Kind:      "verify",
		Lane:      "sequential",
	})
	require.NoError(t, err)

	build, err := FlowEvaluateGate(FlowGateInput{BoardID: boardID, RootID: rootID, Gate: "build"})
	require.NoError(t, err)
	found, ok := flowCheckOK(build, "no_active_run")
	require.True(t, found, "no_active_run check missing")
	assert.True(t, ok, "a running verify job must not block the build gate")

	verify, err := FlowEvaluateGate(FlowGateInput{BoardID: boardID, RootID: rootID, Gate: "verify"})
	require.NoError(t, err)
	found, ok = flowCheckOK(verify, "builds_finished")
	require.True(t, found, "builds_finished check missing")
	assert.False(t, ok, "a running verify job must block the verify gate's builds_finished")
	assert.Equal(t, "block", verify.Verdict)
}
