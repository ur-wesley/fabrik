package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// cvThought creates a thought on the board in the given branch.
func cvThought(t *testing.T, ctx context.Context, boardID, branchID, title, body string) canvasstore.Thought {
	t.Helper()
	th, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		BranchID: branchID, Kind: "idea", Title: title, Body: body,
	})
	require.NoError(t, err)
	return th
}

// cvIDs returns the thought ids in a view as a set.
func cvIDs(out CanvasStateOut) map[string]bool {
	ids := map[string]bool{}
	for _, v := range out.Thoughts {
		ids[v.ID] = true
	}
	return ids
}

func TestCanvasStateViewExcludesArchivedByDefault(t *testing.T) {
	ctx, boardID, branchID, a, _ := setupCanvasBoard(t)
	gone := cvThought(t, ctx, boardID, branchID, "Gone", "old")
	_, err := canvasstore.CreateEdge(ctx, boardID, a.ID, gone.ID, "relates", false, 0)
	require.NoError(t, err)
	_, err = canvasstore.SetThoughtArchived(ctx, gone.ID, false, true)
	require.NoError(t, err)

	def, err := CanvasStateView(ctx, canvasStateIn{BoardID: boardID})
	require.NoError(t, err)
	assert.False(t, cvIDs(def)[gone.ID], "archived card must be excluded by default")
	for _, e := range def.Edges {
		assert.NotEqual(t, gone.ID, e.ToID, "edge touching archived card must be dropped")
		assert.NotEqual(t, gone.ID, e.FromID, "edge touching archived card must be dropped")
	}
	assert.Equal(t, 3, def.TotalThoughts, "total counts every card on the board")

	withArchived, err := CanvasStateView(ctx, canvasStateIn{BoardID: boardID, IncludeArchived: true})
	require.NoError(t, err)
	assert.True(t, cvIDs(withArchived)[gone.ID], "include_archived must return archived card")
	assert.Len(t, withArchived.Edges, 1)
}

func TestCanvasStateViewFocusDepth(t *testing.T) {
	ctx, boardID, branchID, _, _ := setupCanvasBoard(t)
	A := cvThought(t, ctx, boardID, branchID, "A", "")
	B := cvThought(t, ctx, boardID, branchID, "B", "")
	C := cvThought(t, ctx, boardID, branchID, "C", "")
	D := cvThought(t, ctx, boardID, branchID, "D", "")
	for _, pair := range [][2]string{{A.ID, B.ID}, {B.ID, C.ID}, {C.ID, D.ID}} {
		_, err := canvasstore.CreateEdge(ctx, boardID, pair[0], pair[1], "relates", false, 0)
		require.NoError(t, err)
	}

	d1, err := CanvasStateView(ctx, canvasStateIn{BoardID: boardID, FocusIDs: []string{A.ID}, Depth: 1})
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{A.ID: true, B.ID: true}, cvIDs(d1))
	assert.Len(t, d1.Edges, 1)

	d2, err := CanvasStateView(ctx, canvasStateIn{BoardID: boardID, FocusIDs: []string{A.ID}, Depth: 2})
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{A.ID: true, B.ID: true, C.ID: true}, cvIDs(d2))
	assert.Len(t, d2.Edges, 2)

	// Edges are walked in both directions: focusing the tail reaches back.
	back, err := CanvasStateView(ctx, canvasStateIn{BoardID: boardID, FocusIDs: []string{D.ID}, Depth: 1})
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{C.ID: true, D.ID: true}, cvIDs(back))

	// Default depth is 2.
	def, err := CanvasStateView(ctx, canvasStateIn{BoardID: boardID, FocusIDs: []string{A.ID}})
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{A.ID: true, B.ID: true, C.ID: true}, cvIDs(def))
}

func TestCanvasStateViewUnknownFocusErrors(t *testing.T) {
	ctx, boardID, branchID, _, _ := setupCanvasBoard(t)
	_ = branchID // unused in this test; kept for fixture arity.
	_, err := CanvasStateView(ctx, canvasStateIn{BoardID: boardID, FocusIDs: []string{"no-such-card"}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "none of focus_ids found on board "+boardID)
}

func TestCanvasStateViewBudgetTrimsLargeBoard(t *testing.T) {
	ctx, boardID, branchID, _, _ := setupCanvasBoard(t)
	body := strings.Repeat("x", 2000)
	for i := 0; i < 200; i++ {
		cvThought(t, ctx, boardID, branchID, "Card", body)
	}

	out, err := CanvasStateView(ctx, canvasStateIn{BoardID: boardID})
	require.NoError(t, err)
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	assert.LessOrEqual(t, len(raw), maxCanvasStateChars)
	assert.True(t, out.Truncated)
	require.NotEmpty(t, out.Notes)
	assert.Equal(t, canvasStateFinalNote, out.Notes[len(out.Notes)-1])
	assert.Equal(t, 202, out.TotalThoughts)
}

func TestCanvasStateViewFullSkipsTrimming(t *testing.T) {
	ctx, boardID, branchID, _, _ := setupCanvasBoard(t)
	body := strings.Repeat("y", 2000)
	for i := 0; i < 200; i++ {
		cvThought(t, ctx, boardID, branchID, "Card", body)
	}

	out, err := CanvasStateView(ctx, canvasStateIn{BoardID: boardID, Full: true})
	require.NoError(t, err)
	assert.False(t, out.Truncated)
	assert.Empty(t, out.Notes)
	assert.Len(t, out.Thoughts, 202)
	full := 0
	for _, v := range out.Thoughts {
		if len(v.Body) == 2000 {
			full++
		}
	}
	assert.Equal(t, 200, full, "untrimmed bodies must be kept intact")
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	assert.Greater(t, len(raw), maxCanvasStateChars)
}

func TestCanvasStateViewArchivedFocusStaysVisibleWithNote(t *testing.T) {
	ctx, boardID, branchID, _, _ := setupCanvasBoard(t)
	gone := cvThought(t, ctx, boardID, branchID, "Gone", "old")
	next := cvThought(t, ctx, boardID, branchID, "Next", "live")
	_, err := canvasstore.CreateEdge(ctx, boardID, gone.ID, next.ID, "relates", false, 0)
	require.NoError(t, err)
	_, err = canvasstore.SetThoughtArchived(ctx, gone.ID, false, true)
	require.NoError(t, err)

	out, err := CanvasStateView(ctx, canvasStateIn{BoardID: boardID, FocusIDs: []string{gone.ID}})
	require.NoError(t, err)
	assert.True(t, cvIDs(out)[gone.ID], "archived focus card must stay in the snapshot")
	assert.True(t, cvIDs(out)[next.ID], "neighbors of an archived focus card are still in the neighborhood")
	assert.Contains(t, out.Notes, "focus card "+gone.ID+" is archived")
}

func TestCanvasStateViewIncludesActiveQueueJobs(t *testing.T) {
	ctx, boardID, branchID, a, _ := setupCanvasBoard(t)
	_ = branchID // unused in this test; kept for fixture arity.
	queued, err := canvasstore.CreateQueueJob(ctx, boardID, canvasstore.QueueJobInput{
		Title: "build", Kind: canvasstore.QueueKindBuild, Agent: "agent:builder",
		ThoughtID: a.ID, IssueID: "f-abc12345", AgentProfileID: "agent-1",
		SquadID: "squad-1", RunID: "run-1",
	})
	require.NoError(t, err)
	running, err := canvasstore.CreateQueueJob(ctx, boardID, canvasstore.QueueJobInput{
		Title: "verify", Kind: canvasstore.QueueKindVerify, Status: canvasstore.QueueStatusRunning,
	})
	require.NoError(t, err)
	_, err = canvasstore.CreateQueueJob(ctx, boardID, canvasstore.QueueJobInput{
		Title: "old", Kind: canvasstore.QueueKindBuild, Status: canvasstore.QueueStatusDone,
	})
	require.NoError(t, err)

	out, err := CanvasStateView(ctx, canvasStateIn{BoardID: boardID})
	require.NoError(t, err)
	require.Len(t, out.ActiveJobs, 2)
	byID := map[string]CanvasQueueSummary{}
	for _, j := range out.ActiveJobs {
		byID[j.ID] = j
	}
	assert.Equal(t, canvasstore.QueueStatusQueued, byID[queued.ID].Status)
	assert.Equal(t, a.ID, byID[queued.ID].ThoughtID)
	assert.Equal(t, "f-abc12345", byID[queued.ID].IssueID)
	assert.Equal(t, canvasstore.QueueKindBuild, byID[queued.ID].Kind)
	assert.Equal(t, "agent:builder", byID[queued.ID].Agent)
	assert.Equal(t, "agent-1", byID[queued.ID].AgentProfileID)
	assert.Equal(t, "squad-1", byID[queued.ID].SquadID)
	assert.Equal(t, "run-1", byID[queued.ID].RunID)
	assert.Equal(t, canvasstore.QueueStatusRunning, byID[running.ID].Status)

	raw, err := json.Marshal(out)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"active_jobs"`)
}

func TestCanvasStateViewActiveJobsAreBounded(t *testing.T) {
	ctx, boardID, _, _, _ := setupCanvasBoard(t)
	for i := 0; i < maxCanvasActiveJobs+15; i++ {
		_, err := canvasstore.CreateQueueJob(ctx, boardID, canvasstore.QueueJobInput{
			Title: "job", Kind: canvasstore.QueueKindBuild, Agent: "agent:builder",
			AgentProfileID: "agent-1", SquadID: "squad-1", RunID: "run-1",
		})
		require.NoError(t, err)
	}
	out, err := CanvasStateView(ctx, canvasStateIn{BoardID: boardID})
	require.NoError(t, err)
	assert.Len(t, out.ActiveJobs, maxCanvasActiveJobs)
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	assert.LessOrEqual(t, len(raw), maxCanvasStateChars)
}

func TestCanvasStateViewManyLongBranchesFitBudget(t *testing.T) {
	ctx, boardID, branchID, _, _ := setupCanvasBoard(t)
	_ = branchID // unused in this test; kept for fixture arity.
	long := strings.Repeat("b", 1000)
	for i := 0; i < 300; i++ {
		_, err := canvasstore.CreateBranch(ctx, boardID, fmt.Sprintf("%03d-%s", i, long), "", "")
		require.NoError(t, err)
	}

	out, err := CanvasStateView(ctx, canvasStateIn{BoardID: boardID})
	require.NoError(t, err)
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	assert.LessOrEqual(t, len(raw), maxCanvasStateChars)
	assert.True(t, out.Truncated)
	assert.Contains(t, out.Notes, "branches trimmed")
	assert.Equal(t, canvasStateFinalNote, out.Notes[len(out.Notes)-1])
	assert.Len(t, out.Branches, canvasBranchKeep)
	// Thoughts survive a branch-only overflow.
	assert.Len(t, out.Thoughts, 2)
}
