package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func TestBuildFeatureGantt_PastLiveFutureAndOrphanRecovery(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	repoDir := t.TempDir()

	proj, err := canvasstore.CreateProject(ctx, "GanttProj", repoDir)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, proj.ID, "Main")
	require.NoError(t, err)

	// Root -> Feature -> Task A, Task B, Task C (archived), Task D (unqueued)
	root, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindRoot,
		Title: "Auth Feature Root",
	})
	require.NoError(t, err)
	taskA, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindTask,
		Title: "Task A (done)",
	})
	require.NoError(t, err)
	taskB, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindTask,
		Title: "Task B (running)",
	})
	require.NoError(t, err)
	taskC, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindTask,
		Title: "Task C (archived past)",
	})
	require.NoError(t, err)
	taskD, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindTask,
		Title: "Task D (planned)",
	})
	require.NoError(t, err)
	discuss, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindDiscuss,
		Title: "Auth Scope Discuss",
	})
	require.NoError(t, err)

	for _, pair := range [][3]string{
		{root.ID, taskA.ID, canvasstore.EdgeKindLeadsTo},
		{root.ID, taskB.ID, canvasstore.EdgeKindLeadsTo},
		{root.ID, taskC.ID, canvasstore.EdgeKindLeadsTo},
		{root.ID, taskD.ID, canvasstore.EdgeKindLeadsTo},
		{taskB.ID, taskD.ID, canvasstore.EdgeKindBlocks},
		{discuss.ID, root.ID, canvasstore.EdgeKindRollup},
	} {
		_, err = canvasstore.CreateEdge(ctx, board.ID, pair[0], pair[1], pair[2], false, 1)
		require.NoError(t, err)
	}

	// Archive Task C so we verify archived historical trees are still included.
	_, err = canvasstore.SetThoughtArchived(ctx, taskC.ID, true, true)
	require.NoError(t, err)

	// Add an outcome and ACP session for lifecycle milestones.
	sess, err := canvasstore.CreateACPSession(ctx, board.ID, "opencode", "mock-model", `{"thought_ids":["`+root.ID+`"]}`)
	require.NoError(t, err)
	_, err = canvasstore.CreateOutcome(ctx, board.ID, canvasstore.OutcomeInput{
		ThoughtID:       discuss.ID,
		TargetThoughtID: root.ID,
		SessionID:       sess.ID,
		Summary:         "Use JWT + refresh rotation",
		Status:          canvasstore.OutcomeStatusRolledUp,
	})
	require.NoError(t, err)

	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)

	// Historical done job on Task A (120s duration -> sets build median to 120s)
	jDone, err := Enqueue(ctx, board.ID, canvasstore.QueueJobInput{
		RepoPath:  repoDir,
		ThoughtID: taskA.ID,
		Title:     "Build Task A",
		Kind:      canvasstore.QueueKindBuild,
		Lane:      canvasstore.QueueLaneSequential,
		Provider:  "opencode",
		Model:     "mock",
		Status:    canvasstore.QueueStatusQueued,
		RunID:     "cqr-past",
		StepIndex: 0,
	})
	require.NoError(t, err)
	_, err = canvasstore.UpdateQueueJob(ctx, jDone.ID, canvasstore.QueueJobUpdate{
		Status:     canvasstore.QueueStatusDone,
		StartedAt:  now.Add(-10 * time.Minute).Format(time.RFC3339),
		FinishedAt: now.Add(-8 * time.Minute).Format(time.RFC3339),
		HasTokens:  true,
		TokensIn:   100,
		TokensOut:  50,
	})
	require.NoError(t, err)

	// Historical archived job on Task C + orphan verify job sharing RunID whose build node gets deleted.
	jArch, err := Enqueue(ctx, board.ID, canvasstore.QueueJobInput{
		RepoPath:  repoDir,
		ThoughtID: taskC.ID,
		Title:     "Build Task C",
		Kind:      canvasstore.QueueKindBuild,
		Lane:      canvasstore.QueueLaneSequential,
		Provider:  "opencode",
		Model:     "mock",
		Status:    canvasstore.QueueStatusQueued,
		RunID:     "cqr-arch",
		StepIndex: 0,
	})
	require.NoError(t, err)
	_, err = canvasstore.UpdateQueueJob(ctx, jArch.ID, canvasstore.QueueJobUpdate{
		Status:     canvasstore.QueueStatusDone,
		StartedAt:  now.Add(-20 * time.Minute).Format(time.RFC3339),
		FinishedAt: now.Add(-18 * time.Minute).Format(time.RFC3339),
	})
	require.NoError(t, err)

	jOrphanVerify, err := canvasstore.CreateQueueJob(ctx, board.ID, canvasstore.QueueJobInput{
		RepoPath:       repoDir,
		Title:          "Orphan Verify in cqr-arch",
		Kind:           canvasstore.QueueKindVerify,
		Lane:           canvasstore.QueueLaneSequential,
		Provider:       "opencode",
		Model:          "mock",
		Status:         canvasstore.QueueStatusQueued,
		RunID:          "cqr-arch",
		DependsOnJobID: jArch.ID,
		StepIndex:      1,
	})
	require.NoError(t, err)
	_, err = canvasstore.UpdateQueueJob(ctx, jOrphanVerify.ID, canvasstore.QueueJobUpdate{
		Status:     canvasstore.QueueStatusDone,
		StartedAt:  now.Add(-18 * time.Minute).Format(time.RFC3339),
		FinishedAt: now.Add(-17*time.Minute - 15*time.Second).Format(time.RFC3339),
	})
	require.NoError(t, err)

	// Unrelated queued job on another root ahead in queue (adds queue wait!)
	otherRoot, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindRoot,
		Title: "Other Feature",
	})
	require.NoError(t, err)
	_, err = Enqueue(ctx, board.ID, canvasstore.QueueJobInput{
		RepoPath:  repoDir,
		ThoughtID: otherRoot.ID,
		Title:     "Other Feature Job",
		Kind:      canvasstore.QueueKindBuild,
		Lane:      canvasstore.QueueLaneSequential,
		Provider:  "opencode",
		Model:     "mock",
		Status:    canvasstore.QueueStatusQueued,
		Position:  1,
	})
	require.NoError(t, err)

	// Active running job on Task B
	jRun, err := Enqueue(ctx, board.ID, canvasstore.QueueJobInput{
		RepoPath:  repoDir,
		ThoughtID: taskB.ID,
		Title:     "Build Task B",
		Kind:      canvasstore.QueueKindBuild,
		Lane:      canvasstore.QueueLaneSequential,
		Provider:  "opencode",
		Model:     "mock",
		Status:    canvasstore.QueueStatusQueued,
		RunID:     "cqr-live",
		StepIndex: 0,
	})
	require.NoError(t, err)
	_, err = canvasstore.UpdateQueueJob(ctx, jRun.ID, canvasstore.QueueJobUpdate{
		Status:    canvasstore.QueueStatusRunning,
		StartedAt: now.Add(-30 * time.Second).Format(time.RFC3339),
	})
	require.NoError(t, err)

	// Queued verify job depending on Task B
	jQueuedVerify, err := Enqueue(ctx, board.ID, canvasstore.QueueJobInput{
		RepoPath:       repoDir,
		ThoughtID:      root.ID,
		Title:          "Verify Auth",
		Kind:           canvasstore.QueueKindVerify,
		Lane:           canvasstore.QueueLaneSequential,
		Provider:       "opencode",
		Model:          "mock",
		Status:         canvasstore.QueueStatusQueued,
		RunID:          "cqr-live",
		DependsOnJobID: jRun.ID,
		StepIndex:      1,
		Position:       99,
	})
	require.NoError(t, err)

	snap, err := buildFeatureGanttAt(ctx, board.ID, root.ID, now)
	require.NoError(t, err)

	assert.Equal(t, board.ID, snap.BoardID)
	assert.Equal(t, root.ID, snap.RootThought.ID)
	assert.Equal(t, 120, snap.EstimatedBuildSec)
	assert.Equal(t, 45, snap.EstimatedVerifySec)
	assert.Equal(t, 1, snap.AheadInQueueCount)
	assert.Equal(t, 120, snap.AheadEstimatedSec)
	assert.False(t, snap.HasDependencyCycle)

	barByID := map[string]FeatureGanttBar{}
	var plannedCount int
	for _, b := range snap.Bars {
		barByID[b.ID] = b
		if b.Status == "planned" {
			plannedCount++
		}
	}

	// Done, archived done, orphan verify, running, queued verify, and planned Task D + Verify must all exist
	assert.Contains(t, barByID, jDone.ID)
	assert.Contains(t, barByID, jArch.ID)
	assert.Contains(t, barByID, jOrphanVerify.ID)
	assert.Contains(t, barByID, jRun.ID)
	assert.Contains(t, barByID, jQueuedVerify.ID)
	assert.True(t, barByID[jArch.ID].Archived)
	assert.True(t, barByID[jRun.ID].IsLive)
	assert.False(t, barByID[jRun.ID].IsProjected)
	assert.True(t, barByID[jQueuedVerify.ID].IsProjected)
	assert.GreaterOrEqual(t, plannedCount, 1) // Task D planned

	// Verify queued verify starts after running end + ahead-of-feature queue job!
	qStart, ok := parseTimeAny(barByID[jQueuedVerify.ID].StartAt)
	require.True(t, ok)
	// Running started at now-30s, estimated build=120s => runningEnd = now+90s; +120s ahead job => >= now+210s
	assert.False(t, qStart.Before(now.Add(209*time.Second)))

	// Milestones must include root creation, discuss rollup outcome, chat session
	var kinds []string
	for _, m := range snap.Milestones {
		kinds = append(kinds, m.Kind)
	}
	assert.Contains(t, kinds, "thought_created")
	assert.Contains(t, kinds, "chat_session")
	assert.Contains(t, kinds, "outcome")
	assert.Greater(t, snap.CriticalPathSec, 0)
	assert.NotEmpty(t, snap.ProjectedFinishAt)
}

func TestBuildFeatureGantt_CascadeFailClockSkewCycleAndVirtualProject(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	// Virtual project (empty repo_path)
	proj, err := canvasstore.CreateProject(ctx, "VirtualProj", "")
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, proj.ID, "Virtual Board")
	require.NoError(t, err)

	root, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindFeature,
		Title: "Feature Root",
	})
	require.NoError(t, err)
	t1, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindTask,
		Title: "Cycle Task 1",
	})
	require.NoError(t, err)
	t2, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindTask,
		Title: "Cycle Task 2",
	})
	require.NoError(t, err)

	// Create structural edges + a blocks cycle between t1 and t2
	_, err = canvasstore.CreateEdge(ctx, board.ID, root.ID, t1.ID, canvasstore.EdgeKindLeadsTo, false, 1)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, root.ID, t2.ID, canvasstore.EdgeKindLeadsTo, false, 1)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, t1.ID, t2.ID, canvasstore.EdgeKindBlocks, false, 1)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, t2.ID, t1.ID, canvasstore.EdgeKindBlocks, false, 1)
	require.NoError(t, err)

	now := time.Date(2026, 11, 24, 15, 0, 0, 0, time.UTC)

	// Job with clock skew (finished_at < started_at)
	j1, err := Enqueue(ctx, board.ID, canvasstore.QueueJobInput{
		ThoughtID: t1.ID,
		Title:     "Skewed failed job",
		Kind:      canvasstore.QueueKindBuild,
		Lane:      canvasstore.QueueLaneSequential,
		Provider:  "opencode",
		Model:     "mock",
		Status:    canvasstore.QueueStatusQueued,
		RunID:     "cqr-skew",
		StepIndex: 0,
	})
	require.NoError(t, err)
	_, err = canvasstore.UpdateQueueJob(ctx, j1.ID, canvasstore.QueueJobUpdate{
		Status:     canvasstore.QueueStatusFailed,
		ErrorText:  "compile error",
		StartedAt:  now.Add(-5 * time.Minute).Format(time.RFC3339),
		FinishedAt: now.Add(-6 * time.Minute).Format(time.RFC3339),
	})
	require.NoError(t, err)

	// Cascade-failed downstream job (started_at == nil, finished_at != nil)
	j2, err := Enqueue(ctx, board.ID, canvasstore.QueueJobInput{
		ThoughtID:      t2.ID,
		Title:          "Cascade blocked job",
		Kind:           canvasstore.QueueKindBuild,
		Lane:           canvasstore.QueueLaneSequential,
		Provider:       "opencode",
		Model:          "mock",
		Status:         canvasstore.QueueStatusQueued,
		RunID:          "cqr-skew",
		DependsOnJobID: j1.ID,
		StepIndex:      1,
	})
	require.NoError(t, err)
	_, err = canvasstore.UpdateQueueJob(ctx, j2.ID, canvasstore.QueueJobUpdate{
		Status:     canvasstore.QueueStatusFailed,
		ErrorText:  "blocked: upstream failed",
		FinishedAt: now.Add(-4 * time.Minute).Format(time.RFC3339),
	})
	require.NoError(t, err)

	snap, err := buildFeatureGanttAt(ctx, board.ID, root.ID, now)
	require.NoError(t, err)
	assert.True(t, snap.HasDependencyCycle)
	assert.NotEmpty(t, snap.CycleWarning)

	byID := map[string]FeatureGanttBar{}
	for _, b := range snap.Bars {
		byID[b.ID] = b
	}

	// Clock skew clamped to >= 1s
	assert.GreaterOrEqual(t, byID[j1.ID].DurationSec, 1)
	s1, ok1 := parseTimeAny(byID[j1.ID].StartAt)
	e1, ok2 := parseTimeAny(byID[j1.ID].EndAt)
	require.True(t, ok1 && ok2)
	assert.True(t, e1.After(s1))

	// Cascade-failed job without started_at is a blocked_instant milestone
	assert.Equal(t, "blocked_instant", byID[j2.ID].Status)
	assert.True(t, byID[j2.ID].IsMilestone)
	assert.Equal(t, j1.ID, byID[j2.ID].DependsOnJobID)
}

func TestBuildFeatureGantt_IssueLifecycleMilestones(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	repoDir := t.TempDir()

	st, err := issuestore.Open(ctx, repoDir)
	require.NoError(t, err)
	iss, err := st.Create(ctx, issuestore.CreateInput{
		Title: "CLI tracked issue",
		Kind:  "task",
	})
	require.NoError(t, err)
	_, err = st.Claim(ctx, iss.ID, "tester")
	require.NoError(t, err)
	_, err = st.CloseIssueBy(ctx, iss.ID, "done", "tester", false)
	require.NoError(t, err)
	closeQuiet(st)

	proj, err := canvasstore.CreateProject(ctx, "IssueProj", repoDir)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, proj.ID, "Main")
	require.NoError(t, err)
	root, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindRoot,
		Title: "Root",
	})
	require.NoError(t, err)
	task, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindTask,
		Title: "Task with issue",
	})
	require.NoError(t, err)
	_, err = canvasstore.LinkThoughtIssue(ctx, task.ID, iss.ID, repoDir)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, root.ID, task.ID, canvasstore.EdgeKindLeadsTo, false, 1)
	require.NoError(t, err)

	snap, err := buildFeatureGanttAt(ctx, board.ID, root.ID, time.Now().UTC())
	require.NoError(t, err)

	var mKinds []string
	for _, m := range snap.Milestones {
		mKinds = append(mKinds, m.Kind)
	}
	assert.Contains(t, mKinds, "issue_created")
	assert.Contains(t, mKinds, "issue_claimed")
	assert.Contains(t, mKinds, "issue_closed")
}
