package canvasthink

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// mkBranchThought creates a thought on a branch with a small sleep so
// created_at ordering stays deterministic.
func mkBranchThought(
	t *testing.T,
	ctx context.Context,
	boardID, branchID, kind, title, body string,
) canvasstore.Thought {
	t.Helper()
	th, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		BranchID: branchID, Kind: kind, Title: title, Body: body,
	})
	require.NoError(t, err)
	time.Sleep(2 * time.Millisecond)
	return th
}

func TestBranchCreate(t *testing.T) {
	ctx, boardID, canvasDir := setupBoard(t)
	issuesPath, before := issuesSnapshot(t)

	root, err := CreateBranch(ctx, boardID, "", "main")
	require.NoError(t, err)
	assert.Equal(t, boardID, root.BoardID)
	assert.Equal(t, "main", root.Name)
	assert.Equal(t, canvasstore.BranchStatusDraft, root.Status)
	assert.Nil(t, root.ParentBranchID, "root branch has no parent")

	child, err := CreateBranch(ctx, boardID, root.ID, "opt-a")
	require.NoError(t, err)
	require.NotNil(t, child.ParentBranchID)
	assert.Equal(t, root.ID, *child.ParentBranchID)
	assert.Equal(t, canvasstore.BranchStatusDraft, child.Status, "new branches always start as draft")

	_, err = CreateBranch(ctx, boardID, root.ID, "  ")
	require.Error(t, err, "empty name rejected")
	_, err = CreateBranch(ctx, "  ", "", "x")
	require.Error(t, err, "empty board rejected")
	_, err = CreateBranch(ctx, boardID, "missing-branch", "x")
	require.Error(t, err, "missing parent rejected")

	got, err := canvasstore.GetBranch(ctx, child.ID)
	require.NoError(t, err)
	assert.Equal(t, root.ID, *got.ParentBranchID, "lineage recorded on the child")

	assertIssuesUntouched(t, issuesPath, before)
	assertNoIssueDBInCanvas(t, canvasDir)
}

func TestCompareBranchesDiff(t *testing.T) {
	ctx, boardID, canvasDir := setupBoard(t)
	issuesPath, before := issuesSnapshot(t)

	brA, err := CreateBranch(ctx, boardID, "", "branch-a")
	require.NoError(t, err)
	brB, err := CreateBranch(ctx, boardID, "", "branch-b")
	require.NoError(t, err)

	sharedA := mkBranchThought(t, ctx, boardID, brA.ID, "idea", "Shared thought", "same body")
	sharedB := mkBranchThought(t, ctx, boardID, brB.ID, "idea", "  shared THOUGHT ", "same body")
	onlyA := mkBranchThought(t, ctx, boardID, brA.ID, "feature", "Only on A", "a-only")
	onlyB1 := mkBranchThought(t, ctx, boardID, brB.ID, "feature", "Only on B one", "b-only-1")
	onlyB2 := mkBranchThought(t, ctx, boardID, brB.ID, "todo-draft", "Only on B two", "b-only-2")

	layoutBefore, err := canvasstore.ListLayout(ctx, boardID)
	require.NoError(t, err)

	diff, err := CompareBranches(ctx, brA.ID, brB.ID)
	require.NoError(t, err)
	assert.Equal(t, boardID, diff.BoardID)
	assert.Equal(t, brA.ID, diff.BranchA.ID)
	assert.Equal(t, brB.ID, diff.BranchB.ID)
	require.Len(t, diff.Same, 1)
	assert.Equal(t, sharedA.ID, diff.Same[0].A.ID)
	assert.Equal(t, sharedB.ID, diff.Same[0].B.ID)
	require.Len(t, diff.Removed, 1)
	assert.Equal(t, onlyA.ID, diff.Removed[0].ID)
	require.Len(t, diff.Added, 2)
	addedIDs := map[string]bool{diff.Added[0].ID: true, diff.Added[1].ID: true}
	assert.True(t, addedIDs[onlyB1.ID] && addedIDs[onlyB2.ID])

	// Read-only: no thoughts, edges or layout written.
	all, err := canvasstore.ListThoughts(ctx, boardID)
	require.NoError(t, err)
	require.Len(t, all, 5)
	edges, err := canvasstore.ListEdges(ctx, boardID)
	require.NoError(t, err)
	assert.Empty(t, edges)
	layoutAfter, err := canvasstore.ListLayout(ctx, boardID)
	require.NoError(t, err)
	assert.Equal(t, layoutBefore, layoutAfter, "compare must not write layout")

	// Rejections: self, missing, cross-board.
	_, err = CompareBranches(ctx, brA.ID, brA.ID)
	require.Error(t, err, "self-compare rejected")
	_, err = CompareBranches(ctx, brA.ID, "missing-branch")
	require.Error(t, err)
	_, err = CompareBranches(ctx, "  ", brB.ID)
	require.Error(t, err)

	otherCtx, otherBoard, _ := setupBoard(t)
	otherBr, err := CreateBranch(otherCtx, otherBoard, "", "other")
	require.NoError(t, err)
	_, err = CompareBranches(ctx, brA.ID, otherBr.ID)
	require.Error(t, err, "cross-board compare rejected")

	assertIssuesUntouched(t, issuesPath, before)
	assertNoIssueDBInCanvas(t, canvasDir)
}

func TestMergeBranchCopiesAndArchives(t *testing.T) {
	ctx, boardID, canvasDir := setupBoard(t)
	issuesPath, before := issuesSnapshot(t)

	parent, err := CreateBranch(ctx, boardID, "", "main")
	require.NoError(t, err)
	winner, err := CreateBranch(ctx, boardID, parent.ID, "opt-winner")
	require.NoError(t, err)
	loser, err := CreateBranch(ctx, boardID, parent.ID, "opt-loser")
	require.NoError(t, err)

	// Shared content on both sides is skipped, never duplicated.
	mkBranchThought(t, ctx, boardID, winner.ID, "idea", "Common", "both have it")
	mkBranchThought(t, ctx, boardID, loser.ID, "idea", "common", "both have it")
	unique, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		BranchID: loser.ID, Kind: "feature", Title: "Loser only",
		Body: "unique work", FileRefsJSON: `["a.go"]`, MetaJSON: `{"k":"v"}`,
	})
	require.NoError(t, err)
	time.Sleep(2 * time.Millisecond)
	plain := mkBranchThought(t, ctx, boardID, loser.ID, "todo-draft", "Plain loser", "p")
	_, err = canvasstore.SetPosition(ctx, unique.ID, 100, 200)
	require.NoError(t, err)

	res, err := MergeBranch(ctx, winner.ID, loser.ID, "winner is simpler")
	require.NoError(t, err)
	assert.Equal(t, winner.ID, res.Winner.ID)
	assert.Equal(t, canvasstore.BranchStatusDraft, res.Winner.Status, "winner status untouched")
	require.Len(t, res.Copied, 2, "only loser-only thoughts are copied")
	require.Len(t, res.Links, 2)

	// Every copy lands on the winner with faithful content and no issue link.
	origIDs := map[string]string{}
	for _, c := range res.Copied {
		assert.Equal(t, winner.ID, *c.BranchID)
		assert.Nil(t, c.IssueID, "copies must not link issues")
		assert.Nil(t, c.IssueRepo, "copies must not link issues")
	}
	for _, l := range res.Links {
		assert.Equal(t, boardID, l.BoardID)
		assert.Equal(t, canvasstore.EdgeKindRelates, l.Kind, "provenance edge is relates")
		origIDs[l.ToID] = l.FromID
	}
	require.Contains(t, origIDs, unique.ID)
	require.Contains(t, origIDs, plain.ID)
	gotUnique, err := canvasstore.GetThought(ctx, origIDs[unique.ID])
	require.NoError(t, err)
	assert.Equal(t, "Loser only", gotUnique.Title)
	assert.Equal(t, "unique work", gotUnique.Body)
	assert.Equal(t, "feature", gotUnique.Kind)
	assert.Equal(t, `["a.go"]`, gotUnique.FileRefsJSON)
	assert.Equal(t, `{"k":"v"}`, gotUnique.MetaJSON)
	pos, err := canvasstore.GetPosition(ctx, gotUnique.ID)
	require.NoError(t, err)
	assert.Equal(t, 140.0, pos.X, "layout carried over with offset")
	assert.Equal(t, 240.0, pos.Y, "layout carried over with offset")

	// Winner holds its original + common + 2 copies; loser keeps its rows.
	winnerThoughts, err := canvasstore.ListThoughtsByBranch(ctx, boardID, winner.ID)
	require.NoError(t, err)
	require.Len(t, winnerThoughts, 3)
	loserThoughts, err := canvasstore.ListThoughtsByBranch(ctx, boardID, loser.ID)
	require.NoError(t, err)
	require.Len(t, loserThoughts, 3, "loser rows are never moved or deleted")

	// Loser archived with rationale, lineage intact; winner untouched.
	assert.Equal(t, canvasstore.BranchStatusArchived, res.Loser.Status)
	assert.Equal(t, "winner is simpler", res.Loser.CommitRationale)
	assert.Equal(t, "opt-loser", res.Loser.Name)
	require.NotNil(t, res.Loser.ParentBranchID)
	assert.Equal(t, parent.ID, *res.Loser.ParentBranchID, "lineage survives the merge")
	freshWinner, err := canvasstore.GetBranch(ctx, winner.ID)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.BranchStatusDraft, freshWinner.Status)
	assert.Empty(t, freshWinner.CommitRationale)

	// Rejections: empty rationale, self-merge, archived sides, cross-board.
	_, err = MergeBranch(ctx, winner.ID, loser.ID, "again")
	require.Error(t, err, "already-archived loser rejected")
	freshLoser, err := CreateBranch(ctx, boardID, parent.ID, "opt-loser-2")
	require.NoError(t, err)
	_, err = MergeBranch(ctx, winner.ID, freshLoser.ID, "  ")
	require.Error(t, err, "empty rationale rejected")
	_, err = MergeBranch(ctx, winner.ID, winner.ID, "self")
	require.Error(t, err, "self-merge rejected")
	_, err = MergeBranch(ctx, "missing", freshLoser.ID, "r")
	require.Error(t, err)
	archived, err := canvasstore.SetBranchStatus(ctx, freshLoser.ID, "archived")
	require.NoError(t, err)
	_ = archived
	_, err = MergeBranch(ctx, freshLoser.ID, winner.ID, "into archived")
	require.Error(t, err, "merge into archived winner rejected")

	otherCtx, otherBoard, _ := setupBoard(t)
	otherBr, err := CreateBranch(otherCtx, otherBoard, "", "other")
	require.NoError(t, err)
	_, err = MergeBranch(ctx, winner.ID, otherBr.ID, "cross")
	require.Error(t, err, "cross-board merge rejected")

	assertIssuesUntouched(t, issuesPath, before)
	assertNoIssueDBInCanvas(t, canvasDir)
}
