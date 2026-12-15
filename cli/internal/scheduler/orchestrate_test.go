package scheduler

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func TestTopoSortBuildableTasksBlocksAndCycle(t *testing.T) {
	tasks := []canvasstore.Thought{
		{ID: "t1", Kind: canvasstore.ThoughtKindTask, CreatedAt: "2020-01-01T00:00:00Z"},
		{ID: "t2", Kind: canvasstore.ThoughtKindTask, CreatedAt: "2020-01-02T00:00:00Z"},
		{ID: "t3", Kind: canvasstore.ThoughtKindTask, CreatedAt: "2020-01-03T00:00:00Z"},
	}
	edges := []canvasstore.Edge{
		{FromID: "t1", ToID: "t2", Kind: canvasstore.EdgeKindBlocks},
		{FromID: "t2", ToID: "t3", Kind: canvasstore.EdgeKindBlocks},
	}
	ordered, err := topoSortBuildableTasks(tasks, edges, nil, nil)
	require.NoError(t, err)
	require.Len(t, ordered, 3)
	assert.Equal(t, "t1", ordered[0].ID)
	assert.Equal(t, "t2", ordered[1].ID)
	assert.Equal(t, "t3", ordered[2].ID)

	cycleEdges := append(edges, canvasstore.Edge{FromID: "t3", ToID: "t1", Kind: canvasstore.EdgeKindBlocks})
	_, err = topoSortBuildableTasks(tasks, cycleEdges, nil, nil)
	require.Error(t, err)
}

func TestPlanAndEnqueueSubtreeBuildOrderAndVerify(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, board := setupBoard(t, ctx)

	spec, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindSpec,
		Title: "Feature",
	})
	require.NoError(t, err)
	t1, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindTask,
		Title: "Task A",
	})
	require.NoError(t, err)
	t2, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindTask,
		Title: "Task B",
	})
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, spec.ID, t1.ID, canvasstore.EdgeKindImplements, false, 1)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, spec.ID, t2.ID, canvasstore.EdgeKindImplements, false, 1)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, t1.ID, t2.ID, canvasstore.EdgeKindBlocks, false, 1)
	require.NoError(t, err)

	out, err := PlanAndEnqueueSubtreeBuild(ctx, board.ID, SubtreeBuildInput{
		RepoPath:  t.TempDir(),
		ThoughtID: spec.ID,
		Provider:  "opencode",
		Model:     "mock",
	})
	require.NoError(t, err)
	require.NotEmpty(t, out.RunID)
	require.Len(t, out.Jobs, 3)
	assert.Equal(t, canvasstore.QueueKindBuild, out.Jobs[0].Kind)
	assert.Equal(t, canvasstore.QueueKindBuild, out.Jobs[1].Kind)
	assert.Equal(t, canvasstore.QueueKindVerify, out.Jobs[2].Kind)
	assert.Equal(t, out.Jobs[0].RunID, out.RunID)
	assert.Equal(t, "", strings.TrimSpace(out.Jobs[0].DependsOnJobID))
	assert.Equal(t, out.Jobs[0].ID, out.Jobs[1].DependsOnJobID)
	assert.Equal(t, out.Jobs[1].ID, out.Jobs[2].DependsOnJobID)
}

func TestPlanAndEnqueueSubtreeBuildDiamondDAGAndFailurePolicies(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, board := setupBoard(t, ctx)

	spec, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindSpec, Title: "Diamond Feature",
	})
	require.NoError(t, err)
	tA, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "Task A",
	})
	require.NoError(t, err)
	tB, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "Task B",
	})
	require.NoError(t, err)
	tC, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "Task C",
	})
	require.NoError(t, err)
	tD, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "Task D",
	})
	require.NoError(t, err)

	for _, child := range []string{tA.ID, tB.ID, tC.ID, tD.ID} {
		_, err = canvasstore.CreateEdge(ctx, board.ID, spec.ID, child, canvasstore.EdgeKindImplements, false, 1)
		require.NoError(t, err)
	}
	_, err = canvasstore.CreateEdge(ctx, board.ID, tA.ID, tC.ID, canvasstore.EdgeKindBlocks, false, 1)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, tB.ID, tC.ID, canvasstore.EdgeKindBlocks, false, 1)
	require.NoError(t, err)

	out, err := PlanAndEnqueueSubtreeBuild(ctx, board.ID, SubtreeBuildInput{
		RepoPath:   t.TempDir(),
		ThoughtID:  spec.ID,
		Provider:   "opencode",
		Model:      "mock",
		FailPolicy: canvasstore.QueueFailPolicyDAG,
	})
	require.NoError(t, err)
	require.Len(t, out.Jobs, 5)

	byTitle := map[string]canvasstore.QueueJob{}
	var verifyJob canvasstore.QueueJob
	for _, j := range out.Jobs {
		if j.Kind == canvasstore.QueueKindVerify {
			verifyJob = j
			continue
		}
		byTitle[j.Title] = j
	}
	jA, jB, jC, jD := byTitle["Task A"], byTitle["Task B"], byTitle["Task C"], byTitle["Task D"]
	require.NotEmpty(t, jA.ID)
	require.NotEmpty(t, jB.ID)
	require.NotEmpty(t, jC.ID)
	require.NotEmpty(t, jD.ID)
	assert.Equal(t, 0, jA.Wave)
	assert.Equal(t, 0, jB.Wave)
	assert.Equal(t, 0, jD.Wave)
	assert.Equal(t, 1, jC.Wave)
	assert.ElementsMatch(t, []string{jA.ID, jB.ID}, jC.DependsOnJobIDs)
	assert.Equal(t, 2, verifyJob.Wave)
	assert.ElementsMatch(t, []string{jC.ID, jD.ID}, verifyJob.DependsOnJobIDs)

	// Under "dag" fail policy: failing Task A blocks C and Verify, while independent B & D complete!
	q := NewSequentialQueue(nil, func(_ context.Context, job canvasstore.QueueJob) (string, string, error) {
		if job.ID == jA.ID {
			return "", "", assert.AnError
		}
		return "ok", "", nil
	})
	require.Error(t, q.ProcessBoard(ctx, board.ID))

	gotA, gerrA := canvasstore.GetQueueJob(ctx, jA.ID)
	require.NoError(t, gerrA)
	gotB, gerrB := canvasstore.GetQueueJob(ctx, jB.ID)
	require.NoError(t, gerrB)
	gotC, gerrC := canvasstore.GetQueueJob(ctx, jC.ID)
	require.NoError(t, gerrC)
	gotD, gerrD := canvasstore.GetQueueJob(ctx, jD.ID)
	require.NoError(t, gerrD)
	gotV, gerrV := canvasstore.GetQueueJob(ctx, verifyJob.ID)
	require.NoError(t, gerrV)

	assert.Equal(t, canvasstore.QueueStatusFailed, gotA.Status)
	assert.Equal(t, canvasstore.QueueStatusDone, gotB.Status)
	assert.Equal(t, canvasstore.QueueStatusDone, gotD.Status)
	assert.Equal(t, canvasstore.QueueStatusFailed, gotC.Status)
	assert.Equal(t, jA.ID, gotC.BlockedByJobID)
	assert.Equal(t, canvasstore.QueueStatusFailed, gotV.Status)
	assert.Contains(t, gotV.ErrorText, "blocked:")

	// RetryRun preserves DAG without chaining independent failed steps.
	retried, err := RetryRun(ctx, board.ID, out.RunID)
	require.NoError(t, err)
	require.Len(t, retried.Jobs, 3) // A, C, Verify (B & D already done)
	rByTitle := map[string]canvasstore.QueueJob{}
	var rVerify canvasstore.QueueJob
	for _, rj := range retried.Jobs {
		if rj.Kind == canvasstore.QueueKindVerify {
			rVerify = rj
		} else {
			rByTitle[rj.Title] = rj
		}
	}
	rA, rC := rByTitle["Task A"], rByTitle["Task C"]
	assert.Empty(t, rA.DependsOnJobIDs)
	assert.Equal(t, []string{rA.ID}, rC.DependsOnJobIDs)
	assert.Equal(t, []string{rC.ID}, rVerify.DependsOnJobIDs)
}

func TestPlanAndEnqueueSubtreeBuildResumesSkippingDoneAndClosed(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	repo := t.TempDir()
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	issClosed, err := st.Create(ctx, issuestore.CreateInput{Title: "Closed Issue Task", Kind: "task"})
	require.NoError(t, err)
	_, err = st.CloseIssueBy(ctx, issClosed.ID, "already implemented", "tester", false)
	require.NoError(t, err)
	closeQuiet(st)

	p, err := canvasstore.CreateProject(ctx, "ResumeProj", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, p.ID, "Resume Board")
	require.NoError(t, err)

	spec, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindSpec, Title: "Sidebar",
	})
	require.NoError(t, err)
	tDone, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "General Sidebar component",
	})
	require.NoError(t, err)
	tClosed, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "Closed Issue Task",
	})
	require.NoError(t, err)
	_, err = canvasstore.LinkThoughtIssue(ctx, tClosed.ID, issClosed.ID, repo)
	require.NoError(t, err)
	tCancelled, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "Smooth open/close animation",
	})
	require.NoError(t, err)
	tNext, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "Keyboard shortcut",
	})
	require.NoError(t, err)

	for _, child := range []string{tDone.ID, tClosed.ID, tCancelled.ID, tNext.ID} {
		_, err = canvasstore.CreateEdge(ctx, board.ID, spec.ID, child, canvasstore.EdgeKindImplements, false, 1)
		require.NoError(t, err)
	}
	_, err = canvasstore.CreateEdge(ctx, board.ID, tDone.ID, tCancelled.ID, canvasstore.EdgeKindBlocks, false, 1)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, tCancelled.ID, tNext.ID, canvasstore.EdgeKindBlocks, false, 1)
	require.NoError(t, err)

	// Run 1: tDone succeeds, tCancelled is cancelled.
	jDone, err := Enqueue(ctx, board.ID, canvasstore.QueueJobInput{
		RepoPath: repo, ThoughtID: tDone.ID, Title: tDone.Title, Kind: canvasstore.QueueKindBuild,
		Status: canvasstore.QueueStatusQueued, RunID: "cqr-prev",
	})
	require.NoError(t, err)
	_, err = canvasstore.UpdateQueueJob(ctx, jDone.ID, canvasstore.QueueJobUpdate{Status: canvasstore.QueueStatusDone})
	require.NoError(t, err)

	jCancel, err := Enqueue(ctx, board.ID, canvasstore.QueueJobInput{
		RepoPath: repo, ThoughtID: tCancelled.ID, Title: tCancelled.Title, Kind: canvasstore.QueueKindBuild,
		Status: canvasstore.QueueStatusQueued, RunID: "cqr-prev",
	})
	require.NoError(t, err)
	_, err = canvasstore.UpdateQueueJob(ctx, jCancel.ID,
		canvasstore.QueueJobUpdate{Status: canvasstore.QueueStatusCancelled})
	require.NoError(t, err)

	// Re-building subtree from spec must skip tDone and tClosed, queuing only tCancelled -> tNext -> Verify.
	resumed, err := PlanAndEnqueueSubtreeBuild(ctx, board.ID, SubtreeBuildInput{
		RepoPath: repo, ThoughtID: spec.ID, Provider: "opencode", Model: "mock",
	})
	require.NoError(t, err)
	require.Len(t, resumed.Jobs, 3)
	assert.Equal(t, "Smooth open/close animation", resumed.Jobs[0].Title)
	assert.Equal(t, "Keyboard shortcut", resumed.Jobs[1].Title)
	assert.Equal(t, canvasstore.QueueKindVerify, resumed.Jobs[2].Kind)
	assert.Empty(t, resumed.Jobs[0].DependsOnJobIDs)
	assert.Equal(t, []string{resumed.Jobs[0].ID}, resumed.Jobs[1].DependsOnJobIDs)
	assert.Equal(t, []string{resumed.Jobs[1].ID}, resumed.Jobs[2].DependsOnJobIDs)
}

func TestPlanAndEnqueueSubtreeBuildAllTasksDoneRequeuesVerify(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, board := setupBoard(t, ctx)

	spec, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindSpec, Title: "Sidebar",
	})
	require.NoError(t, err)
	t1, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "Task 1",
	})
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, spec.ID, t1.ID, canvasstore.EdgeKindImplements, false, 1)
	require.NoError(t, err)

	j1, err := Enqueue(ctx, board.ID, canvasstore.QueueJobInput{
		ThoughtID: t1.ID, Title: t1.Title, Kind: canvasstore.QueueKindBuild,
		Status: canvasstore.QueueStatusQueued, RunID: "cqr-v1",
	})
	require.NoError(t, err)
	_, err = canvasstore.UpdateQueueJob(ctx, j1.ID, canvasstore.QueueJobUpdate{Status: canvasstore.QueueStatusDone})
	require.NoError(t, err)

	jV, err := Enqueue(ctx, board.ID, canvasstore.QueueJobInput{
		ThoughtID: spec.ID, Title: "Verify: Sidebar", Kind: canvasstore.QueueKindVerify,
		Status: canvasstore.QueueStatusQueued, RunID: "cqr-v1",
	})
	require.NoError(t, err)
	_, err = canvasstore.UpdateQueueJob(ctx, jV.ID,
		canvasstore.QueueJobUpdate{Status: canvasstore.QueueStatusCancelled})
	require.NoError(t, err)

	res, err := PlanAndEnqueueSubtreeBuild(ctx, board.ID, SubtreeBuildInput{
		RepoPath: t.TempDir(), ThoughtID: spec.ID, Provider: "opencode", Model: "mock",
	})
	require.NoError(t, err)
	require.Len(t, res.Jobs, 1)
	assert.Equal(t, canvasstore.QueueKindVerify, res.Jobs[0].Kind)
	assert.Empty(t, res.Jobs[0].DependsOnJobIDs)
}

func TestPlanAndEnqueueSubtreeBuildSkipsVerifyWithoutRepo(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, board := setupBoard(t, ctx)

	spec, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindSpec, Title: "Scratch feature",
	})
	require.NoError(t, err)
	t1, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "Scratch task",
	})
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, spec.ID, t1.ID, canvasstore.EdgeKindImplements, false, 1)
	require.NoError(t, err)

	out, err := PlanAndEnqueueSubtreeBuild(ctx, board.ID, SubtreeBuildInput{
		ThoughtID: spec.ID,
		Provider:  "opencode",
		Model:     "mock",
	})
	require.NoError(t, err)
	require.NotEmpty(t, out.RunID)
	require.Len(t, out.Jobs, 1, "repo-less boards must not append a verify job")
	assert.Equal(t, canvasstore.QueueKindBuild, out.Jobs[0].Kind)
	assert.Empty(t, out.Jobs[0].RepoPath)

	// Once the only build task is done, a repo-less board must error instead of
	// creating an orphan verify job.
	_, err = canvasstore.UpdateQueueJob(ctx, out.Jobs[0].ID,
		canvasstore.QueueJobUpdate{Status: canvasstore.QueueStatusDone})
	require.NoError(t, err)

	_, err = PlanAndEnqueueSubtreeBuild(ctx, board.ID, SubtreeBuildInput{
		ThoughtID: spec.ID,
		Provider:  "opencode",
		Model:     "mock",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "all subtree tasks are already done or active")
}

func TestRetryRunDeletedAndActiveDepsAndRetryFromJob(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, board := setupBoard(t, ctx)

	j1, err := canvasstore.CreateQueueJob(ctx, board.ID, canvasstore.QueueJobInput{
		Title: "Step 1", Kind: canvasstore.QueueKindBuild, Lane: canvasstore.QueueLaneSequential,
		Status: canvasstore.QueueStatusQueued, RunID: "cqr-r1", StepIndex: 0,
	})
	require.NoError(t, err)
	j2, err := canvasstore.CreateQueueJob(ctx, board.ID, canvasstore.QueueJobInput{
		Title: "Step 2", Kind: canvasstore.QueueKindBuild, Lane: canvasstore.QueueLaneSequential,
		Status: canvasstore.QueueStatusQueued, RunID: "cqr-r1", StepIndex: 1, DependsOnJobID: j1.ID,
	})
	require.NoError(t, err)
	j3, err := canvasstore.CreateQueueJob(ctx, board.ID, canvasstore.QueueJobInput{
		Title: "Verify", Kind: canvasstore.QueueKindVerify, Lane: canvasstore.QueueLaneSequential,
		Status: canvasstore.QueueStatusQueued, RunID: "cqr-r1", StepIndex: 2, DependsOnJobID: j2.ID,
	})
	require.NoError(t, err)

	_, err = canvasstore.UpdateQueueJob(ctx, j1.ID, canvasstore.QueueJobUpdate{Status: canvasstore.QueueStatusDone})
	require.NoError(t, err)
	_, err = canvasstore.UpdateQueueJob(ctx, j2.ID, canvasstore.QueueJobUpdate{Status: canvasstore.QueueStatusCancelled})
	require.NoError(t, err)
	_, err = canvasstore.UpdateQueueJob(ctx, j3.ID, canvasstore.QueueJobUpdate{
		Status: canvasstore.QueueStatusCancelled, BlockedByJobID: j2.ID, ErrorText: "blocked: upstream cancelled",
	})
	require.NoError(t, err)

	// 1. Skip j2 and continue downstream -> queues only Verify without dead blocker dep.
	cont, err := RetryFromJob(ctx, board.ID, j2.ID, true)
	require.NoError(t, err)
	require.Len(t, cont.Jobs, 1)
	assert.Equal(t, "Verify", cont.Jobs[0].Title)
	assert.Empty(t, cont.Jobs[0].DependsOnJobIDs)

	// 2. Retry directly from blocked j3 -> queues only Verify without re-running j2.
	fromJ3, err := RetryFromJob(ctx, board.ID, j3.ID, false)
	require.NoError(t, err)
	require.Len(t, fromJ3.Jobs, 1)
	assert.Equal(t, "Verify", fromJ3.Jobs[0].Title)
	assert.Empty(t, fromJ3.Jobs[0].DependsOnJobIDs)

	// 3. Retry from j2 (includeSelf=false) -> queues j2 -> Verify.
	fromJ2, err := RetryFromJob(ctx, board.ID, j2.ID, false)
	require.NoError(t, err)
	require.Len(t, fromJ2.Jobs, 2)
	assert.Equal(t, "Step 2", fromJ2.Jobs[0].Title)
	assert.Equal(t, "Verify", fromJ2.Jobs[1].Title)
	assert.Equal(t, []string{fromJ2.Jobs[0].ID}, fromJ2.Jobs[1].DependsOnJobIDs)

	// 4. Delete j2 and run RetryRun -> must succeed without "dependency queue job not found".
	require.NoError(t, canvasstore.DeleteQueueJob(ctx, j2.ID))
	retriedRun, err := RetryRun(ctx, board.ID, "cqr-r1")
	require.NoError(t, err)
	require.Len(t, retriedRun.Jobs, 1)
	assert.Equal(t, "Verify", retriedRun.Jobs[0].Title)
	assert.Empty(t, retriedRun.Jobs[0].DependsOnJobIDs)

	// 5. Retry a done job directly -> creates a new queued job instead of erroring.
	retriedDone, err := RetryFromJob(ctx, board.ID, j1.ID, false)
	require.NoError(t, err)
	require.Len(t, retriedDone.Jobs, 1)
	assert.Equal(t, "Step 1", retriedDone.Jobs[0].Title)
}

func TestPlanAndEnqueueSubtreeBuildAndRetryPreserveOrchestration(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, board := setupBoard(t, ctx)

	spec, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindSpec, Title: "Orch Feature",
	})
	require.NoError(t, err)
	t1, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "Task 1",
	})
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, spec.ID, t1.ID, canvasstore.EdgeKindImplements, false, 1)
	require.NoError(t, err)

	out, err := PlanAndEnqueueSubtreeBuild(ctx, board.ID, SubtreeBuildInput{
		RepoPath:         t.TempDir(),
		ThoughtID:        spec.ID,
		Provider:         "opencode",
		Model:            "mock",
		Agent:            canvasstore.BuildAgentOrchestrator,
		AllowedSubagents: []string{"explore", "builder", "security"},
		SubagentModels:   map[string]string{"explore": "fast", "security": "claude-opus-4-1"},
	})
	require.NoError(t, err)
	require.Len(t, out.Jobs, 2)
	assert.Equal(t, canvasstore.BuildAgentOrchestrator, out.Jobs[0].Agent)
	assert.Equal(t, []string{"explore", "builder", "security"}, out.Jobs[0].AllowedSubagents)
	assert.Equal(t, map[string]string{"explore": "fast", "security": "claude-opus-4-1"},
		out.Jobs[0].SubagentModels)
	assert.Equal(t, "", out.Jobs[1].Agent)

	_, err = canvasstore.UpdateQueueJob(ctx, out.Jobs[0].ID,
		canvasstore.QueueJobUpdate{Status: canvasstore.QueueStatusFailed, ErrorText: "boom"})
	require.NoError(t, err)
	retried, err := RetryFromJob(ctx, board.ID, out.Jobs[0].ID, false)
	require.NoError(t, err)
	require.Len(t, retried.Jobs, 1)
	assert.Equal(t, canvasstore.BuildAgentOrchestrator, retried.Jobs[0].Agent)
	assert.Equal(t, []string{"explore", "builder", "security"}, retried.Jobs[0].AllowedSubagents)
	assert.Equal(t, map[string]string{"explore": "fast", "security": "claude-opus-4-1"}, retried.Jobs[0].SubagentModels)
}

func TestPlanAndEnqueueSubtreeBuildTracksInPlaceWithoutBuildNodes(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	repo := initIssueRepo(t)
	p, err := canvasstore.CreateProject(ctx, "InPlaceProj", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, p.ID, "InPlace Board")
	require.NoError(t, err)

	spec, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindSpec, Title: "Checkout Flow", Body: "Feature spec body",
	})
	require.NoError(t, err)
	t1, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "Cart API", Body: "Build cart endpoint",
	})
	require.NoError(t, err)
	t2, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "Cart UI", Body: "Build cart drawer",
	})
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, spec.ID, t1.ID, canvasstore.EdgeKindImplements, false, 1)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, spec.ID, t2.ID, canvasstore.EdgeKindImplements, false, 1)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, t1.ID, t2.ID, canvasstore.EdgeKindBlocks, false, 1)
	require.NoError(t, err)

	out, err := PlanAndEnqueueSubtreeBuild(ctx, board.ID, SubtreeBuildInput{
		RepoPath: repo, ThoughtID: spec.ID, Provider: "opencode", Model: "mock",
	})
	require.NoError(t, err)
	require.Len(t, out.Jobs, 3)

	assert.Equal(t, t1.ID, derefStr(out.Jobs[0].ThoughtID))
	assert.Equal(t, t2.ID, derefStr(out.Jobs[1].ThoughtID))
	assert.Equal(t, spec.ID, derefStr(out.Jobs[2].ThoughtID))
	assert.Equal(t, canvasstore.QueueKindVerify, out.Jobs[2].Kind)
	assert.Nil(t, out.Jobs[2].IssueID, "verify job on unlinked spec must not spawn a Verify task issue")

	allThoughts, err := canvasstore.ListThoughts(ctx, board.ID)
	require.NoError(t, err)
	assert.Len(t, allThoughts, 3, "subtree build must not spawn extra build nodes")

	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	allIssues, err := st.List(ctx, "")
	closeQuiet(st)
	require.NoError(t, err)
	for _, iss := range allIssues {
		assert.NotContains(t, iss.Title, "Verify:", "verify must not create an issue")
		assert.NotContains(t, iss.Body, "Auto-tracked for", "issue body must come from thought body")
	}
}
