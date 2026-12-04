package canvasstore

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupLoopBoard(t *testing.T) (context.Context, string, Board) {
	t.Helper()
	useTempCanvas(t)
	ctx := context.Background()
	p, err := CreateProject(ctx, "Loop Factory", "")
	require.NoError(t, err)
	b, err := CreateBoard(ctx, p.ID, "Loop Board")
	require.NoError(t, err)
	return ctx, p.ID, b
}

func TestLoopThoughtEdgeKinds(t *testing.T) {
	loopKinds := []string{
		"root", "thread", "discuss", "task", "build", "spec", "verify",
		"context", "constraint", "note", "idea", "decision", "feature", "todo-draft",
	}
	for _, k := range loopKinds {
		got, err := NormalizeThoughtKind(k)
		require.NoError(t, err, "kind %q", k)
		assert.Equal(t, k, got)
	}
	for _, k := range []string{"open", "active", "done", "bogus"} {
		_, err := NormalizeThoughtKind(k)
		require.Error(t, err, "kind %q must be rejected", k)
	}
	for _, k := range []string{"rollup", "context", "relates", "blocks"} {
		got, err := NormalizeEdgeKind(k)
		require.NoError(t, err, "edge %q", k)
		assert.Equal(t, k, got)
	}
	_, err := NormalizeEdgeKind("bogus")
	require.Error(t, err)
}

func TestLoopNormalizeHelpers(t *testing.T) {
	_, err := NormalizeDropStatus("bogus")
	require.Error(t, err)
	_, err = NormalizeOutcomeStatus("bogus")
	require.Error(t, err)
	_, err = NormalizeQueueKind("bogus")
	require.Error(t, err)
	_, err = NormalizeQueueLane("bogus")
	require.Error(t, err)
	_, err = NormalizeQueueStatus("bogus")
	require.Error(t, err)
	_, err = NormalizeImproveCategory("bogus")
	require.Error(t, err)
	_, err = NormalizeImproveStatus("bogus")
	require.Error(t, err)

	d, err := NormalizeDropStatus("")
	require.NoError(t, err)
	assert.Equal(t, DropStatusUnsorted, d)
	o, err := NormalizeOutcomeStatus("")
	require.NoError(t, err)
	assert.Equal(t, OutcomeStatusPending, o)
	qk, err := NormalizeQueueKind("")
	require.NoError(t, err)
	assert.Equal(t, QueueKindBuild, qk)
	ql, err := NormalizeQueueLane("")
	require.NoError(t, err)
	assert.Equal(t, QueueLaneSequential, ql)
	assert.Equal(t, QueueLaneSequential, DefaultLaneForKind(""))
	assert.Equal(t, QueueLaneSequential, DefaultLaneForKind(QueueKindBuild))
	assert.Equal(t, QueueLaneSequential, DefaultLaneForKind(QueueKindVerify))
	assert.Equal(t, QueueLaneParallel, DefaultLaneForKind(QueueKindDiscuss))
	assert.Equal(t, QueueLaneParallel, DefaultLaneForKind(QueueKindThread))
	assert.Equal(t, QueueLaneParallel, DefaultLaneForKind(QueueKindImprove))
	assert.Equal(t, QueueLaneParallel, DefaultLaneForKind(QueueKindDropTriage))
	assert.Equal(t, QueueLaneSequential, DefaultLaneForKind("bogus"))

	fp, err := NormalizeQueueFailPolicy("")
	require.NoError(t, err)
	assert.Equal(t, QueueFailPolicyDAG, fp)
	fp, err = NormalizeQueueFailPolicy("fail_fast")
	require.NoError(t, err)
	assert.Equal(t, QueueFailPolicyFailFast, fp)
	_, err = NormalizeQueueFailPolicy("bogus")
	require.Error(t, err)

	iso, err := NormalizeQueueIsolation("")
	require.NoError(t, err)
	assert.Equal(t, QueueIsolationShared, iso)
	iso, err = NormalizeQueueIsolation("worktree")
	require.NoError(t, err)
	assert.Equal(t, QueueIsolationWorktree, iso)
	_, err = NormalizeQueueIsolation("bogus")
	require.Error(t, err)

	ic, err := NormalizeImproveCategory("")
	require.NoError(t, err)
	assert.Equal(t, ImproveCategoryTechDebt, ic)
}

func TestLoopDropItemsRoundtrip(t *testing.T) {
	ctx, projectID, b := setupLoopBoard(t)

	d, err := CreateDropItem(ctx, projectID, DropItemInput{
		Body: "raw idea", Kind: "note", Source: "hotkey", TagsJSON: `["a"]`,
	})
	require.NoError(t, err)
	assert.Equal(t, DropStatusUnsorted, d.Status)
	require.NotNil(t, d.ID)

	got, err := GetDropItem(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, "raw idea", got.Body)

	list, err := ListDropItems(ctx, projectID)
	require.NoError(t, err)
	require.Len(t, list, 1)

	byBoard, err := ListDropItemsByBoard(ctx, b.ID)
	require.NoError(t, err)
	assert.Empty(t, byBoard, "board-less drop must not show under a board")

	upd, err := UpdateDropItem(ctx, d.ID, DropItemInput{
		BoardID: b.ID, Body: "triaged idea", Status: "triaged", TagsJSON: `[]`,
	})
	require.NoError(t, err)
	assert.Equal(t, DropStatusTriaged, upd.Status)
	require.NotNil(t, upd.BoardID)

	byBoard, err = ListDropItemsByBoard(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, byBoard, 1)

	_, err = UpdateDropItem(ctx, d.ID, DropItemInput{Body: "x", Status: "bogus"})
	require.Error(t, err)
	_, err = CreateDropItem(ctx, projectID, DropItemInput{Body: "  "})
	require.Error(t, err)
	_, err = CreateDropItem(ctx, "missing", DropItemInput{Body: "x"})
	require.Error(t, err)

	require.NoError(t, DeleteDropItem(ctx, d.ID))
	_, err = GetDropItem(ctx, d.ID)
	require.Error(t, err)
	require.Error(t, DeleteDropItem(ctx, d.ID))
}

func TestLoopDropItemsOptionalProjectScoping(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	projectA, err := CreateProject(ctx, "Project A", "")
	require.NoError(t, err)
	projectB, err := CreateProject(ctx, "Project B", "")
	require.NoError(t, err)

	global, err := CreateDropItem(ctx, "", DropItemInput{Body: "global thought"})
	require.NoError(t, err)
	assert.Equal(t, "", global.ProjectID)

	dropA, err := CreateDropItem(ctx, projectA.ID, DropItemInput{Body: "a thought"})
	require.NoError(t, err)
	assert.Equal(t, projectA.ID, dropA.ProjectID)

	dropB, err := CreateDropItem(ctx, projectB.ID, DropItemInput{Body: "b thought"})
	require.NoError(t, err)
	assert.Equal(t, projectB.ID, dropB.ProjectID)

	unscoped, err := ListDropItems(ctx, "")
	require.NoError(t, err)
	require.Len(t, unscoped, 1)
	assert.Equal(t, global.ID, unscoped[0].ID)

	listA, err := ListDropItems(ctx, projectA.ID)
	require.NoError(t, err)
	require.Len(t, listA, 2)
	ids := []string{listA[0].ID, listA[1].ID}
	assert.Contains(t, ids, global.ID)
	assert.Contains(t, ids, dropA.ID)
	assert.NotContains(t, ids, dropB.ID)

	scoped, err := UpdateDropItem(ctx, global.ID, DropItemInput{ProjectID: projectA.ID, Body: "now scoped"})
	require.NoError(t, err)
	assert.Equal(t, projectA.ID, scoped.ProjectID)

	cleared, err := UpdateDropItem(ctx, global.ID, DropItemInput{ClearProject: true, Body: "back to global"})
	require.NoError(t, err)
	assert.Equal(t, "", cleared.ProjectID)
}

func TestLoopOutcomesRoundtrip(t *testing.T) {
	ctx, _, b := setupLoopBoard(t)
	th, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "discuss", Title: "D"})
	require.NoError(t, err)
	sess, err := CreateACPSession(ctx, b.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	o, err := CreateOutcome(ctx, b.ID, OutcomeInput{ThoughtID: th.ID, SessionID: sess.ID, Summary: "decision: x"})
	require.NoError(t, err)
	assert.Equal(t, OutcomeStatusPending, o.Status)
	require.NotNil(t, o.ThoughtID)

	got, err := GetOutcome(ctx, o.ID)
	require.NoError(t, err)
	assert.Equal(t, "decision: x", got.Summary)

	list, err := ListOutcomes(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, list, 1)

	upd, err := UpdateOutcome(ctx, o.ID, OutcomeInput{Summary: "decision: y", Status: "rolled_up", TargetThoughtID: th.ID})
	require.NoError(t, err)
	assert.Equal(t, OutcomeStatusRolledUp, upd.Status)

	_, err = UpdateOutcome(ctx, o.ID, OutcomeInput{Summary: "z", Status: "bogus"})
	require.Error(t, err)
	_, err = CreateOutcome(ctx, "missing", OutcomeInput{Summary: "x"})
	require.Error(t, err)

	require.NoError(t, DeleteOutcome(ctx, o.ID))
	_, err = GetOutcome(ctx, o.ID)
	require.Error(t, err)
}

func TestLoopQueueJobsRoundtripAndReorder(t *testing.T) {
	ctx, projectID, b := setupLoopBoard(t)
	otherBoard, err := CreateBoard(ctx, projectID, "Other Board")
	require.NoError(t, err)
	th, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "task", Title: "T"})
	require.NoError(t, err)

	j1, err := CreateQueueJob(ctx, b.ID, QueueJobInput{
		ThoughtID: th.ID, Kind: "build", Lane: "sequential", Status: "queued",
	})
	require.NoError(t, err)
	j2, err := CreateQueueJob(ctx, b.ID, QueueJobInput{ThoughtID: th.ID, Kind: "verify", Status: "queued"})
	require.NoError(t, err)
	j3, err := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: "drop-triage"})
	require.NoError(t, err)
	otherJob, err := CreateQueueJob(ctx, otherBoard.ID, QueueJobInput{Kind: "build"})
	require.NoError(t, err)

	assert.Equal(t, QueueLaneSequential, j2.Lane)
	assert.Equal(t, QueueLaneParallel, j3.Lane)
	assert.Equal(t, QueueFailPolicyDAG, j1.FailPolicy)
	assert.Equal(t, QueueIsolationShared, j1.Isolation)

	list, err := ListQueueJobs(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, list, 3)

	got, err := GetQueueJob(ctx, j1.ID)
	require.NoError(t, err)
	assert.Equal(t, QueueKindBuild, got.Kind)

	// Reordering while queued succeeds and preserves subset slots.
	reordered, err := ReorderQueueJobs(ctx, b.ID, []string{j2.ID, j1.ID})
	require.NoError(t, err)
	require.Len(t, reordered, 3)
	assert.Equal(t, j2.ID, reordered[0].ID)
	assert.Equal(t, j1.ID, reordered[1].ID)
	assert.Equal(t, j3.ID, reordered[2].ID)

	// Empty, duplicate, missing, and cross-board IDs must fail.
	_, err = ReorderQueueJobs(ctx, b.ID, []string{})
	require.Error(t, err)
	_, err = ReorderQueueJobs(ctx, b.ID, []string{j2.ID, j2.ID})
	require.Error(t, err)
	_, err = ReorderQueueJobs(ctx, b.ID, []string{"missing"})
	require.Error(t, err)
	_, err = ReorderQueueJobs(ctx, b.ID, []string{otherJob.ID})
	require.Error(t, err)

	// Queued job allows switching provider + model.
	modelUpd, err := UpdateQueueJob(ctx, j1.ID, QueueJobUpdate{Provider: "cursor", Model: "sonnet-4"})
	require.NoError(t, err)
	assert.Equal(t, "cursor", modelUpd.Provider)
	assert.Equal(t, "sonnet-4", modelUpd.Model)

	upd, err := UpdateQueueJob(ctx, j1.ID, QueueJobUpdate{
		Status: "running", LogText: "start", HasTokens: true, TokensIn: 10, TokensOut: 20,
	})
	require.NoError(t, err)
	assert.Equal(t, QueueStatusRunning, upd.Status)
	require.NotNil(t, upd.StartedAt)

	// Running job rejects provider/model changes and reordering.
	_, err = UpdateQueueJob(ctx, j1.ID, QueueJobUpdate{Provider: "opencode", Model: "gpt-5"})
	require.Error(t, err)
	_, err = ReorderQueueJobs(ctx, b.ID, []string{j1.ID, j2.ID})
	require.Error(t, err)

	done, err := UpdateQueueJob(ctx, j1.ID, QueueJobUpdate{Status: "done", DiffText: "diff"})
	require.NoError(t, err)
	require.NotNil(t, done.FinishedAt)

	// Terminal job rejects updates and reordering.
	_, err = UpdateQueueJob(ctx, j1.ID, QueueJobUpdate{Model: "gpt-5"})
	require.Error(t, err)
	_, err = UpdateQueueJob(ctx, j1.ID, QueueJobUpdate{Status: "bogus"})
	require.Error(t, err)
	_, err = ReorderQueueJobs(ctx, b.ID, []string{j2.ID, j1.ID})
	require.Error(t, err)

	require.NoError(t, DeleteQueueJob(ctx, j1.ID))
	_, err = GetQueueJob(ctx, j1.ID)
	require.Error(t, err)
}

func TestLoopImproveItemsRoundtrip(t *testing.T) {
	ctx, _, b := setupLoopBoard(t)
	th, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "root", Title: "R"})
	require.NoError(t, err)

	it, err := CreateImproveItem(ctx, b.ID, ImproveItemInput{
		Category: "tests", Title: "add tests", Rationale: "no coverage",
		FilePath: "a.go", LineStart: 1, LineEnd: 10, CodeSnippet: "func x() {}",
	})
	require.NoError(t, err)
	assert.Equal(t, ImproveStatusOpen, it.Status)

	got, err := GetImproveItem(ctx, it.ID)
	require.NoError(t, err)
	assert.Equal(t, "add tests", got.Title)

	list, err := ListImproveItems(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, list, 1)

	upd, err := UpdateImproveItem(ctx, it.ID, ImproveItemInput{
		Category: "security", Title: "harden", Status: "imported",
		RootThoughtID: th.ID, IssueID: "f-1",
	})
	require.NoError(t, err)
	assert.Equal(t, ImproveCategorySecurity, upd.Category)
	assert.Equal(t, ImproveStatusImported, upd.Status)

	_, err = UpdateImproveItem(ctx, it.ID, ImproveItemInput{Title: "x", Category: "bogus"})
	require.Error(t, err)
	_, err = CreateImproveItem(ctx, b.ID, ImproveItemInput{Title: "  "})
	require.Error(t, err)

	require.NoError(t, DeleteImproveItem(ctx, it.ID))
	_, err = GetImproveItem(ctx, it.ID)
	require.Error(t, err)
}

func TestLoopQueueKindLanePolicyAndStatusGuards(t *testing.T) {
	ctx, _, b := setupLoopBoard(t)

	// Parallel kinds default to parallel when Lane is empty, and reject sequential lane.
	for _, kind := range []string{QueueKindDiscuss, QueueKindThread, QueueKindImprove, QueueKindDropTriage} {
		j, err := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: kind, Title: "p-" + kind})
		require.NoError(t, err)
		assert.Equal(t, QueueLaneParallel, j.Lane)

		_, err = CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: kind, Lane: QueueLaneSequential})
		require.Error(t, err, "kind %s must reject sequential lane", kind)
	}

	// Sequential kinds reject parallel lane when isolation is shared, but permit it when isolation is worktree.
	_, err := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, Lane: QueueLaneParallel})
	require.Error(t, err)
	_, err = CreateQueueJob(ctx, b.ID, QueueJobInput{
		Kind: QueueKindVerify, Lane: QueueLaneParallel, Isolation: QueueIsolationShared,
	})
	require.Error(t, err)

	wtJob, err := CreateQueueJob(ctx, b.ID, QueueJobInput{
		Kind:       QueueKindBuild,
		Lane:       QueueLaneParallel,
		Isolation:  QueueIsolationWorktree,
		FailPolicy: QueueFailPolicyFailFast,
		Wave:       2,
	})
	require.NoError(t, err)
	assert.Equal(t, QueueIsolationWorktree, wtJob.Isolation)
	assert.Equal(t, QueueFailPolicyFailFast, wtJob.FailPolicy)
	assert.Equal(t, 2, wtJob.Wave)

	// Invalid fail policy or isolation rejected.
	_, err = CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, FailPolicy: "bogus"})
	require.Error(t, err)
	_, err = CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, Isolation: "bogus"})
	require.Error(t, err)

	// Direct queued -> done|failed|cancelled transitions allowed (gantt/cancel compatibility).
	qDone, err := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, Title: "direct-done"})
	require.NoError(t, err)
	doneUpd, err := UpdateQueueJob(ctx, qDone.ID, QueueJobUpdate{Status: QueueStatusDone})
	require.NoError(t, err)
	assert.Equal(t, QueueStatusDone, doneUpd.Status)
	require.NotNil(t, doneUpd.FinishedAt)

	// Terminal job rejects any further UpdateQueueJob transitions or edits.
	_, err = UpdateQueueJob(ctx, qDone.ID, QueueJobUpdate{Status: QueueStatusCancelled})
	require.Error(t, err)
	_, err = UpdateQueueJob(ctx, qDone.ID, QueueJobUpdate{LogText: "late"})
	require.Error(t, err)

	qFail, err := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, Title: "direct-fail"})
	require.NoError(t, err)
	_, err = UpdateQueueJob(ctx, qFail.ID, QueueJobUpdate{Status: QueueStatusFailed, ErrorText: "boom"})
	require.NoError(t, err)
	_, err = UpdateQueueJob(ctx, qFail.ID, QueueJobUpdate{Status: QueueStatusRunning})
	require.Error(t, err)

	// Running job rejects reverting to queued and rejects queued-only config mutations,
	// while allowing Status == "" log/diff/monotonic token checkpoints.
	qRun, err := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, Title: "running-guards"})
	require.NoError(t, err)
	_, err = UpdateQueueJob(ctx, qRun.ID, QueueJobUpdate{
		Status: QueueStatusRunning, HasTokens: true, TokensIn: 50, TokensOut: 25,
	})
	require.NoError(t, err)

	_, err = UpdateQueueJob(ctx, qRun.ID, QueueJobUpdate{Status: QueueStatusQueued})
	require.Error(t, err)
	_, err = UpdateQueueJob(ctx, qRun.ID, QueueJobUpdate{Kind: QueueKindVerify})
	require.Error(t, err)
	_, err = UpdateQueueJob(ctx, qRun.ID, QueueJobUpdate{Lane: QueueLaneParallel})
	require.Error(t, err)
	_, err = UpdateQueueJob(ctx, qRun.ID, QueueJobUpdate{HasPos: true, Position: 0})
	require.Error(t, err)
	_, err = UpdateQueueJob(ctx, qRun.ID, QueueJobUpdate{HasDependsOn: true, DependsOnJobIDs: []string{qDone.ID}})
	require.Error(t, err)
	_, err = UpdateQueueJob(ctx, qRun.ID, QueueJobUpdate{HasWave: true, Wave: 3})
	require.Error(t, err)
	_, err = UpdateQueueJob(ctx, qRun.ID, QueueJobUpdate{FailPolicy: QueueFailPolicyFailFast})
	require.Error(t, err)
	_, err = UpdateQueueJob(ctx, qRun.ID, QueueJobUpdate{Isolation: QueueIsolationWorktree})
	require.Error(t, err)

	// Log/diff/tokens checkpoint with Status == "" succeeds and tokens are monotonic.
	chk, err := UpdateQueueJob(ctx, qRun.ID, QueueJobUpdate{
		LogText: "chunk-1", DiffText: "diff-1", HasTokens: true, TokensIn: 10, TokensOut: 40,
	})
	require.NoError(t, err)
	assert.Equal(t, QueueStatusRunning, chk.Status)
	assert.Equal(t, "chunk-1", chk.LogText)
	assert.Equal(t, "diff-1", chk.DiffText)
	assert.Equal(t, 50, chk.TokensIn)
	assert.Equal(t, 40, chk.TokensOut)
}

func TestLoopQueueDAGValidationAndSync(t *testing.T) {
	ctx, projectID, b := setupLoopBoard(t)
	otherBoard, err := CreateBoard(ctx, projectID, "Other")
	require.NoError(t, err)

	a, err := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, Title: "A"})
	require.NoError(t, err)
	bJob, err := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, Title: "B"})
	require.NoError(t, err)
	foreign, err := CreateQueueJob(ctx, otherBoard.ID, QueueJobInput{Kind: QueueKindBuild, Title: "Foreign"})
	require.NoError(t, err)

	// Multi-parent join syncs DependsOnJobID and deduplicates preserving order.
	c, err := CreateQueueJob(ctx, b.ID, QueueJobInput{
		Kind:            QueueKindBuild,
		Title:           "C",
		DependsOnJobIDs: []string{a.ID, bJob.ID, a.ID},
		Wave:            1,
	})
	require.NoError(t, err)
	assert.Equal(t, a.ID, c.DependsOnJobID)
	assert.Equal(t, []string{a.ID, bJob.ID}, c.DependsOnJobIDs)

	gotC, err := GetQueueJob(ctx, c.ID)
	require.NoError(t, err)
	assert.Equal(t, a.ID, gotC.DependsOnJobID)
	assert.Equal(t, []string{a.ID, bJob.ID}, gotC.DependsOnJobIDs)

	// Legacy scalar DependsOnJobID syncs into DependsOnJobIDs.
	d, err := CreateQueueJob(ctx, b.ID, QueueJobInput{
		Kind:           QueueKindVerify,
		Title:          "D",
		DependsOnJobID: c.ID,
		Wave:           2,
	})
	require.NoError(t, err)
	assert.Equal(t, c.ID, d.DependsOnJobID)
	assert.Equal(t, []string{c.ID}, d.DependsOnJobIDs)

	// Reject missing and cross-board dependencies on create.
	_, err = CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, DependsOnJobIDs: []string{"cq-missing"}})
	require.Error(t, err)
	_, err = CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, DependsOnJobIDs: []string{foreign.ID}})
	require.Error(t, err)

	// Reject self-dependency, missing, cross-board, direct cycle, and 3-node cycle on update.
	_, err = UpdateQueueJob(ctx, a.ID, QueueJobUpdate{HasDependsOn: true, DependsOnJobIDs: []string{a.ID}})
	require.Error(t, err)
	_, err = UpdateQueueJob(ctx, a.ID, QueueJobUpdate{HasDependsOn: true, DependsOnJobIDs: []string{"cq-missing"}})
	require.Error(t, err)
	_, err = UpdateQueueJob(ctx, a.ID, QueueJobUpdate{HasDependsOn: true, DependsOnJobIDs: []string{foreign.ID}})
	require.Error(t, err)
	_, err = UpdateQueueJob(ctx, a.ID, QueueJobUpdate{HasDependsOn: true, DependsOnJobIDs: []string{c.ID}})
	require.Error(t, err, "direct 2-cycle a -> c -> a must fail")
	_, err = UpdateQueueJob(ctx, a.ID, QueueJobUpdate{HasDependsOn: true, DependsOnJobIDs: []string{d.ID}})
	require.Error(t, err, "transitive 3-cycle a -> d -> c -> a must fail")

	// Zero-value update preserves existing dependencies; HasDependsOn: true with empty clears them.
	stillD, err := UpdateQueueJob(ctx, d.ID, QueueJobUpdate{Title: "D-renamed"})
	require.NoError(t, err)
	assert.Equal(t, c.ID, stillD.DependsOnJobID)
	assert.Equal(t, []string{c.ID}, stillD.DependsOnJobIDs)

	clearedD, err := UpdateQueueJob(ctx, d.ID, QueueJobUpdate{HasDependsOn: true})
	require.NoError(t, err)
	assert.Equal(t, "", clearedD.DependsOnJobID)
	assert.Empty(t, clearedD.DependsOnJobIDs)
}

func TestLoopQueueReorderDependencyGuardAndSubsetSlots(t *testing.T) {
	ctx, _, b := setupLoopBoard(t)

	a, err := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, Title: "A"})
	require.NoError(t, err)
	par, err := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindDiscuss, Title: "Parallel"})
	require.NoError(t, err)
	bJob, err := CreateQueueJob(ctx, b.ID, QueueJobInput{
		Kind: QueueKindBuild, Title: "B", DependsOnJobIDs: []string{a.ID},
	})
	require.NoError(t, err)
	indep, err := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, Title: "Independent"})
	require.NoError(t, err)

	// Cannot place queued bJob before queued dependency a.
	_, err = ReorderQueueJobs(ctx, b.ID, []string{bJob.ID, a.ID})
	require.Error(t, err)
	_, err = ReorderQueueJobs(ctx, b.ID, []string{bJob.ID, indep.ID, a.ID})
	require.Error(t, err)

	// Valid reorder keeps a before bJob and preserves parallel non-subset slot (pos 1).
	reordered, err := ReorderQueueJobs(ctx, b.ID, []string{a.ID, indep.ID, bJob.ID})
	require.NoError(t, err)
	posByID := make(map[string]int, len(reordered))
	for _, j := range reordered {
		posByID[j.ID] = j.Position
	}
	assert.Equal(t, par.Position, posByID[par.ID])
	assert.Less(t, posByID[a.ID], posByID[indep.ID])
	assert.Less(t, posByID[indep.ID], posByID[bJob.ID])

	// Once a is done, bJob can move ahead of indep.
	_, err = UpdateQueueJob(ctx, a.ID, QueueJobUpdate{Status: QueueStatusDone})
	require.NoError(t, err)
	reordered2, err := ReorderQueueJobs(ctx, b.ID, []string{bJob.ID, indep.ID})
	require.NoError(t, err)
	posByID2 := make(map[string]int, len(reordered2))
	for _, j := range reordered2 {
		posByID2[j.ID] = j.Position
	}
	assert.Less(t, posByID2[bJob.ID], posByID2[indep.ID])
}

func TestLoopQueueReorderPreservesMultiStepAndWaveOrder(t *testing.T) {
	ctx, _, b := setupLoopBoard(t)

	first, err := CreateQueueJob(ctx, b.ID, QueueJobInput{
		Kind: QueueKindBuild, Title: "Step 0", RunID: "run-1", StepIndex: 0, Wave: 0, Position: 0,
	})
	require.NoError(t, err)
	second, err := CreateQueueJob(ctx, b.ID, QueueJobInput{
		Kind: QueueKindBuild, Title: "Step 1", RunID: "run-1", StepIndex: 1, Wave: 1, Position: 1,
	})
	require.NoError(t, err)

	reordered, err := ReorderQueueJobs(ctx, b.ID, []string{second.ID, first.ID})
	require.NoError(t, err)
	require.Len(t, reordered, 2)
	assert.Equal(t, second.ID, reordered[0].ID)
	assert.Equal(t, first.ID, reordered[1].ID)

	listed, err := ListQueueJobs(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, listed, 2)
	assert.Equal(t, second.ID, listed[0].ID)
	assert.Equal(t, first.ID, listed[1].ID)
}

func TestLoopQueueDeleteDependencySafe(t *testing.T) {
	ctx, _, b := setupLoopBoard(t)

	// Case 1: deleting a done parent prunes its ID from dependents while keeping other parents intact.
	p1, err := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, Title: "P1"})
	require.NoError(t, err)
	p2, err := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, Title: "P2"})
	require.NoError(t, err)
	_, err = UpdateQueueJob(ctx, p1.ID, QueueJobUpdate{Status: QueueStatusDone})
	require.NoError(t, err)

	child, err := CreateQueueJob(ctx, b.ID, QueueJobInput{
		Kind: QueueKindVerify, Title: "Child", DependsOnJobIDs: []string{p1.ID, p2.ID},
	})
	require.NoError(t, err)

	require.NoError(t, DeleteQueueJob(ctx, p1.ID))
	gotChild, err := GetQueueJob(ctx, child.ID)
	require.NoError(t, err)
	assert.Equal(t, QueueStatusQueued, gotChild.Status)
	assert.Equal(t, p2.ID, gotChild.DependsOnJobID)
	assert.Equal(t, []string{p2.ID}, gotChild.DependsOnJobIDs)

	// Case 2: deleting a non-done parent fails if a running dependent exists.
	_, err = UpdateQueueJob(ctx, child.ID, QueueJobUpdate{Status: QueueStatusRunning})
	require.NoError(t, err)
	err = DeleteQueueJob(ctx, p2.ID)
	require.Error(t, err)
	_, err = UpdateQueueJob(ctx, child.ID, QueueJobUpdate{Status: QueueStatusFailed})
	require.NoError(t, err)

	// Case 3: deleting a failed parent prunes terminal dependent (Clear finished) and marks queued dependent failed.
	queuedDep, err := CreateQueueJob(ctx, b.ID, QueueJobInput{
		Kind: QueueKindBuild, Title: "QueuedDep", DependsOnJobIDs: []string{p2.ID},
	})
	require.NoError(t, err)
	_, err = UpdateQueueJob(ctx, p2.ID, QueueJobUpdate{Status: QueueStatusFailed, ErrorText: "err"})
	require.NoError(t, err)

	require.NoError(t, DeleteQueueJob(ctx, p2.ID))
	gotTerm, err := GetQueueJob(ctx, child.ID)
	require.NoError(t, err)
	assert.Empty(t, gotTerm.DependsOnJobIDs)
	assert.Equal(t, "", gotTerm.DependsOnJobID)

	gotBlocked, err := GetQueueJob(ctx, queuedDep.ID)
	require.NoError(t, err)
	assert.Equal(t, QueueStatusFailed, gotBlocked.Status)
	assert.Equal(t, p2.ID, gotBlocked.BlockedByJobID)
	assert.NotEmpty(t, gotBlocked.ErrorText)
	require.NotNil(t, gotBlocked.FinishedAt)
	assert.Empty(t, gotBlocked.DependsOnJobIDs)

	// Case 4: deleting a cancelled parent marks queued dependent cancelled.
	cParent, err := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, Title: "CancelledParent"})
	require.NoError(t, err)
	cChild, err := CreateQueueJob(ctx, b.ID, QueueJobInput{
		Kind: QueueKindVerify, Title: "CancelledChild", DependsOnJobIDs: []string{cParent.ID},
	})
	require.NoError(t, err)
	_, err = UpdateQueueJob(ctx, cParent.ID, QueueJobUpdate{Status: QueueStatusCancelled})
	require.NoError(t, err)
	require.NoError(t, DeleteQueueJob(ctx, cParent.ID))

	gotCChild, err := GetQueueJob(ctx, cChild.ID)
	require.NoError(t, err)
	assert.Equal(t, QueueStatusCancelled, gotCChild.Status)
	assert.Equal(t, cParent.ID, gotCChild.BlockedByJobID)
	assert.Empty(t, gotCChild.DependsOnJobIDs)
}

func TestLoopQueueAtomicPrimitives(t *testing.T) {
	ctx, _, b := setupLoopBoard(t)

	j, err := CreateQueueJob(ctx, b.ID, QueueJobInput{
		Kind: QueueKindBuild, Title: "Atomic", Isolation: QueueIsolationWorktree,
	})
	require.NoError(t, err)

	// ClaimQueueJobForRun: first succeeds, second loses race cleanly.
	claimed, ok, err := ClaimQueueJobForRun(ctx, j.ID, "/tmp/wt-1")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, QueueStatusRunning, claimed.Status)
	assert.Equal(t, "/tmp/wt-1", claimed.WorktreePath)
	require.NotNil(t, claimed.StartedAt)

	_, ok2, err := ClaimQueueJobForRun(ctx, j.ID, "/tmp/wt-2")
	require.NoError(t, err)
	assert.False(t, ok2)

	_, _, err = ClaimQueueJobForRun(ctx, "cq-missing", "")
	require.Error(t, err)

	// CheckpointQueueJob: preserves non-empty logs/diffs when blank passed, monotonic tokens.
	require.NoError(t, CheckpointQueueJob(ctx, j.ID, CheckpointInput{
		LogText: "log-1", DiffText: "diff-1", TokensIn: 100, TokensOut: 50,
	}))
	require.NoError(t, CheckpointQueueJob(ctx, j.ID, CheckpointInput{TokensIn: 40, TokensOut: 80}))
	got, err := GetQueueJob(ctx, j.ID)
	require.NoError(t, err)
	assert.Equal(t, "log-1", got.LogText)
	assert.Equal(t, "diff-1", got.DiffText)
	assert.Equal(t, 100, got.TokensIn)
	assert.Equal(t, 80, got.TokensOut)
	require.Error(t, CheckpointQueueJob(ctx, "cq-missing", CheckpointInput{
		LogText: "x", TokensIn: 1, TokensOut: 1,
	}))

	// CancelQueueJobIfActive: cancels running job, then becomes no-op without clobbering done/cancelled.
	cancelled, didCancel, err := CancelQueueJobIfActive(ctx, j.ID, "user cancelled")
	require.NoError(t, err)
	require.True(t, didCancel)
	assert.Equal(t, QueueStatusCancelled, cancelled.Status)
	assert.Equal(t, "user cancelled", cancelled.ErrorText)
	require.NotNil(t, cancelled.FinishedAt)

	// Checkpoint on terminal job is a safe no-op.
	require.NoError(t, CheckpointQueueJob(ctx, j.ID, CheckpointInput{
		LogText: "late-log", DiffText: "late-diff", TokensIn: 999, TokensOut: 999,
	}))
	gotAfter, err := GetQueueJob(ctx, j.ID)
	require.NoError(t, err)
	assert.Equal(t, "log-1", gotAfter.LogText)
	assert.Equal(t, 100, gotAfter.TokensIn)

	// CancelQueueJobIfActive does not overwrite already-done job.
	jDone, err := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, Title: "DoneJob"})
	require.NoError(t, err)
	_, err = UpdateQueueJob(ctx, jDone.ID, QueueJobUpdate{Status: QueueStatusDone})
	require.NoError(t, err)
	stillDone, didCancelDone, err := CancelQueueJobIfActive(ctx, jDone.ID, "late cancel")
	require.NoError(t, err)
	assert.False(t, didCancelDone)
	assert.Equal(t, QueueStatusDone, stillDone.Status)
	assert.Equal(t, "", stillDone.ErrorText)

	_, _, err = CancelQueueJobIfActive(ctx, "cq-missing", "x")
	require.Error(t, err)
}

func TestLoopQueueSharedPoolConcurrencyAndNoDeadlock(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	useTempCanvas(t)
	EnableSharedPool(true)
	defer ResetSharedPoolForTest()

	p, err := CreateProject(ctx, "Shared Pool", "")
	require.NoError(t, err)
	b, err := CreateBoard(ctx, p.ID, "Shared Board")
	require.NoError(t, err)

	// Also exercise UpdateDropItem, UpdateOutcome, UpdateImproveItem under shared pool (SetMaxOpenConns(1)).
	drop, err := CreateDropItem(ctx, p.ID, DropItemInput{Body: "initial"})
	require.NoError(t, err)
	drop, err = UpdateDropItem(ctx, drop.ID, DropItemInput{
		BoardID: b.ID, Body: "updated", Status: DropStatusTriaged,
	})
	require.NoError(t, err)
	assert.Equal(t, DropStatusTriaged, drop.Status)

	outc, err := CreateOutcome(ctx, b.ID, OutcomeInput{Summary: "s1"})
	require.NoError(t, err)
	outc, err = UpdateOutcome(ctx, outc.ID, OutcomeInput{
		Summary: "s2", Status: OutcomeStatusRolledUp,
	})
	require.NoError(t, err)
	assert.Equal(t, OutcomeStatusRolledUp, outc.Status)

	imp, err := CreateImproveItem(ctx, b.ID, ImproveItemInput{Title: "i1"})
	require.NoError(t, err)
	imp, err = UpdateImproveItem(ctx, imp.ID, ImproveItemInput{
		Title: "i2", Category: ImproveCategoryTests, Status: ImproveStatusImported,
	})
	require.NoError(t, err)
	assert.Equal(t, ImproveStatusImported, imp.Status)

	// Concurrent queue claims, checkpoints, updates, reorders, and deletes under SetMaxOpenConns(1).
	const workers = 6
	jobs := make([]QueueJob, workers)
	for i := 0; i < workers; i++ {
		j, cerr := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, Title: fmt.Sprintf("job-%d", i)})
		require.NoError(t, cerr)
		jobs[i] = j
	}

	var wg sync.WaitGroup
	errs := make(chan error, workers*3)
	for i := 0; i < workers; i++ {
		idx := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			j := jobs[idx]
			if _, ok, cerr := ClaimQueueJobForRun(ctx, j.ID, ""); cerr != nil {
				errs <- cerr
				return
			} else if ok {
				if cerr := CheckpointQueueJob(ctx, j.ID, CheckpointInput{
					LogText: "log", DiffText: "diff", TokensIn: 10 + idx, TokensOut: 5 + idx,
				}); cerr != nil {
					errs <- cerr
					return
				}
				if _, cerr := UpdateQueueJob(ctx, j.ID, QueueJobUpdate{Status: QueueStatusDone}); cerr != nil {
					errs <- cerr
					return
				}
			}
		}()
	}
	// Concurrent readers and queued job reorders.
	q1, err := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, Title: "q1"})
	require.NoError(t, err)
	q2, err := CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, Title: "q2"})
	require.NoError(t, err)

	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 5; i++ {
			if _, lerr := ListQueueJobs(ctx, b.ID); lerr != nil {
				errs <- lerr
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		if _, rerr := ReorderQueueJobs(ctx, b.ID, []string{q2.ID, q1.ID}); rerr != nil {
			errs <- rerr
			return
		}
		if _, _, cerr := CancelQueueJobIfActive(ctx, q1.ID, "done"); cerr != nil {
			errs <- cerr
			return
		}
		if derr := DeleteQueueJob(ctx, q1.ID); derr != nil {
			errs <- derr
		}
	}()

	wg.Wait()
	close(errs)
	for e := range errs {
		require.NoError(t, e)
	}
}

func TestQueueJobOrchestrationAndSubagentsCRUD(t *testing.T) {
	ctx, _, b := setupLoopBoard(t)

	job, err := CreateQueueJob(ctx, b.ID, QueueJobInput{
		Kind:             QueueKindBuild,
		Title:            "Orchestrated build",
		Agent:            BuildAgentOrchestrator,
		AllowedSubagents: []string{"Explore", "builder", "explore", "tester"},
		SubagentModels: map[string]string{
			"Explore": "Fast", "builder": "anthropic/claude-sonnet-4-5", "tester": "  ",
		},
	})
	require.NoError(t, err)
	assert.Equal(t, BuildAgentOrchestrator, job.Agent)
	assert.Equal(t, []string{"explore", "builder", "tester"}, job.AllowedSubagents)
	assert.Equal(t, map[string]string{"explore": "fast", "builder": "anthropic/claude-sonnet-4-5"}, job.SubagentModels)

	got, err := GetQueueJob(ctx, job.ID)
	require.NoError(t, err)
	assert.Equal(t, BuildAgentOrchestrator, got.Agent)
	assert.Equal(t, []string{"explore", "builder", "tester"}, got.AllowedSubagents)
	assert.Equal(t, map[string]string{"explore": "fast", "builder": "anthropic/claude-sonnet-4-5"}, got.SubagentModels)

	// Invalid agent or subagent fails.
	_, err = CreateQueueJob(ctx, b.ID, QueueJobInput{Kind: QueueKindBuild, Agent: "bogus"})
	require.Error(t, err)
	_, err = CreateQueueJob(ctx, b.ID, QueueJobInput{
		Kind: QueueKindBuild, AllowedSubagents: []string{"not-real"},
	})
	require.Error(t, err)
	_, err = CreateQueueJob(ctx, b.ID, QueueJobInput{
		Kind: QueueKindBuild, SubagentModels: map[string]string{"not-real": "m1"},
	})
	require.Error(t, err)

	// Update while queued allows changing agent, subagents, and subagent models.
	upd, err := UpdateQueueJob(ctx, job.ID, QueueJobUpdate{
		Agent:               BuildAgentQueueBuild,
		HasAgent:            true,
		AllowedSubagents:    []string{},
		HasAllowedSubagents: true,
		SubagentModels:      map[string]string{"reviewer": "google/gemini-2.5-flash"},
		HasSubagentModels:   true,
	})
	require.NoError(t, err)
	assert.Equal(t, BuildAgentQueueBuild, upd.Agent)
	assert.Empty(t, upd.AllowedSubagents)
	assert.Equal(t, map[string]string{"reviewer": "google/gemini-2.5-flash"}, upd.SubagentModels)

	// Transition to running blocks changing agent/subagents/subagent models.
	_, err = UpdateQueueJob(ctx, job.ID, QueueJobUpdate{Status: QueueStatusRunning})
	require.NoError(t, err)
	_, err = UpdateQueueJob(ctx, job.ID, QueueJobUpdate{Agent: BuildAgentOrchestrator, HasAgent: true})
	require.Error(t, err)
	_, err = UpdateQueueJob(ctx, job.ID, QueueJobUpdate{
		AllowedSubagents: []string{"builder"}, HasAllowedSubagents: true,
	})
	require.Error(t, err)
	_, err = UpdateQueueJob(ctx, job.ID, QueueJobUpdate{
		SubagentModels: map[string]string{"builder": "m2"}, HasSubagentModels: true,
	})
	require.Error(t, err)
}
