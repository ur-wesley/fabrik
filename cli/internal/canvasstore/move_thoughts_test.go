package canvasstore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTwoBoards(t *testing.T) (context.Context, Board, Board) {
	t.Helper()
	useTempCanvas(t)
	ctx := context.Background()
	p1, err := CreateProject(ctx, "Source project", "")
	require.NoError(t, err)
	p2, err := CreateProject(ctx, "Dest project", "")
	require.NoError(t, err)
	src, err := CreateBoard(ctx, p1.ID, "Source")
	require.NoError(t, err)
	dst, err := CreateBoard(ctx, p2.ID, "Dest")
	require.NoError(t, err)
	return ctx, src, dst
}

func TestMoveThoughtsToBoardMovesCluster(t *testing.T) {
	ctx, src, dst := setupTwoBoards(t)

	n1, err := CreateThought(ctx, src.ID, ThoughtInput{Kind: "idea", Title: "One"})
	require.NoError(t, err)
	n2, err := CreateThought(ctx, src.ID, ThoughtInput{Kind: "idea", Title: "Two"})
	require.NoError(t, err)
	n3, err := CreateThought(ctx, src.ID, ThoughtInput{Kind: "idea", Title: "Three"})
	require.NoError(t, err)
	outsider, err := CreateThought(ctx, src.ID, ThoughtInput{Kind: "idea", Title: "Stays"})
	require.NoError(t, err)

	_, err = CreateEdge(ctx, src.ID, n1.ID, n2.ID, EdgeKindLeadsTo, false, 1)
	require.NoError(t, err)
	_, err = CreateEdge(ctx, src.ID, n2.ID, n3.ID, EdgeKindLeadsTo, false, 1)
	require.NoError(t, err)
	_, err = CreateEdge(ctx, src.ID, n3.ID, outsider.ID, EdgeKindContext, false, 1)
	require.NoError(t, err)

	_, err = SetPosition(ctx, n1.ID, 48, 48)
	require.NoError(t, err)
	_, err = SetPosition(ctx, n2.ID, 48+PlacementStepX, 48)
	require.NoError(t, err)
	_, err = SetPosition(ctx, n3.ID, 48+2*PlacementStepX, 48)
	require.NoError(t, err)
	_, err = SetPosition(ctx, outsider.ID, 2000, 2000)
	require.NoError(t, err)

	sess, err := CreateACPSession(ctx, src.ID, "opencode", "model-x", "{}")
	require.NoError(t, err)

	moved, err := MoveThoughtsToBoard(ctx, []string{n1.ID, n2.ID, n3.ID}, dst.ID)
	require.NoError(t, err)
	require.Len(t, moved, 3)
	for _, th := range moved {
		assert.Equal(t, dst.ID, th.BoardID)
		assert.Nil(t, th.BranchID)
	}

	destThoughts, err := ListThoughts(ctx, dst.ID)
	require.NoError(t, err)
	assert.Len(t, destThoughts, 3)

	destEdges, err := ListEdges(ctx, dst.ID)
	require.NoError(t, err)
	require.Len(t, destEdges, 2)
	for _, e := range destEdges {
		assert.Equal(t, EdgeKindLeadsTo, e.Kind)
	}

	srcThoughts, err := ListThoughts(ctx, src.ID)
	require.NoError(t, err)
	require.Len(t, srcThoughts, 1)
	assert.Equal(t, outsider.ID, srcThoughts[0].ID)

	srcEdges, err := ListEdges(ctx, src.ID)
	require.NoError(t, err)
	assert.Empty(t, srcEdges, "crossing context edge must be deleted")

	// Outsider layout untouched; moved cluster placed without stacking.
	outPos, err := GetPosition(ctx, outsider.ID)
	require.NoError(t, err)
	assert.Equal(t, 2000.0, outPos.X)
	assert.Equal(t, 2000.0, outPos.Y)

	destLayout, err := ListLayout(ctx, dst.ID)
	require.NoError(t, err)
	require.Len(t, destLayout, 3)
	assertNoPositionCollisions(t, destLayout)
	byID := make(map[string]Position, len(destLayout))
	for _, p := range destLayout {
		byID[p.ThoughtID] = p
	}
	require.Contains(t, byID, n1.ID)
	require.Contains(t, byID, n2.ID)
	require.Contains(t, byID, n3.ID)
	assert.InDelta(t, PlacementStepX, byID[n2.ID].X-byID[n1.ID].X, 0.001)
	assert.InDelta(t, 2*PlacementStepX, byID[n3.ID].X-byID[n1.ID].X, 0.001)
	assert.InDelta(t, 0.0, byID[n2.ID].Y-byID[n1.ID].Y, 0.001)

	// ACP sessions untouched.
	sessions, err := ListACPSessions(ctx, src.ID)
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	assert.Equal(t, sess.ID, sessions[0].ID)
	assert.Equal(t, src.ID, sessions[0].BoardID)
	dstSessions, err := ListACPSessions(ctx, dst.ID)
	require.NoError(t, err)
	assert.Empty(t, dstSessions)
}

func TestMoveThoughtsToBoardRefusesIssueLinked(t *testing.T) {
	ctx, src, dst := setupTwoBoards(t)

	linked, err := CreateThought(ctx, src.ID, ThoughtInput{Kind: "idea", Title: "Linked"})
	require.NoError(t, err)
	_, err = LinkThoughtIssue(ctx, linked.ID, "f-1", "")
	require.NoError(t, err)

	_, err = MoveThoughtsToBoard(ctx, []string{linked.ID}, dst.ID)
	require.Error(t, err)

	still, err := GetThought(ctx, linked.ID)
	require.NoError(t, err)
	assert.Equal(t, src.ID, still.BoardID)

	assert.Empty(t, mustListThoughts(t, ctx, dst.ID))
}

func TestMoveThoughtsToBoardValidation(t *testing.T) {
	ctx, src, dst := setupTwoBoards(t)

	plain, err := CreateThought(ctx, src.ID, ThoughtInput{Kind: "idea", Title: "Plain"})
	require.NoError(t, err)

	_, err = MoveThoughtsToBoard(ctx, nil, dst.ID)
	require.Error(t, err)
	_, err = MoveThoughtsToBoard(ctx, []string{"   "}, dst.ID)
	require.Error(t, err)
	_, err = MoveThoughtsToBoard(ctx, []string{plain.ID}, "cb-missing")
	require.Error(t, err)
	_, err = MoveThoughtsToBoard(ctx, []string{"ct-missing"}, dst.ID)
	require.Error(t, err)

	still, err := GetThought(ctx, plain.ID)
	require.NoError(t, err)
	assert.Equal(t, src.ID, still.BoardID)
}

func TestMoveThoughtsToBoardRefusesQueueJobRef(t *testing.T) {
	ctx, src, dst := setupTwoBoards(t)

	queued, err := CreateThought(ctx, src.ID, ThoughtInput{Kind: "idea", Title: "Queued"})
	require.NoError(t, err)
	_, err = CreateQueueJob(ctx, src.ID, QueueJobInput{ThoughtID: queued.ID})
	require.NoError(t, err)

	_, err = MoveThoughtsToBoard(ctx, []string{queued.ID}, dst.ID)
	require.Error(t, err)

	still, err := GetThought(ctx, queued.ID)
	require.NoError(t, err)
	assert.Equal(t, src.ID, still.BoardID)
}

func mustListThoughts(t *testing.T, ctx context.Context, boardID string) []Thought {
	t.Helper()
	out, err := ListThoughts(ctx, boardID)
	require.NoError(t, err)
	return out
}
