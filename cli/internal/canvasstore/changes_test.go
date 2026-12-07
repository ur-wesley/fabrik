package canvasstore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChangesAppendListAndLatest(t *testing.T) {
	ctx, board := setupBoard(t)

	latest, err := LatestChangeSeq(ctx)
	require.NoError(t, err)

	c1, err := AppendChange(ctx, board.ID, "thought", "t-1", "create", `{"title":"a"}`)
	require.NoError(t, err)
	assert.Greater(t, c1.Seq, latest)
	assert.Equal(t, board.ID, c1.BoardID)

	c2, err := AppendChange(ctx, board.ID, "queue_job", "q-1", "update", "")
	require.NoError(t, err)
	assert.Equal(t, "{}", c2.PayloadJSON)
	assert.Greater(t, c2.Seq, c1.Seq)

	latest, err = LatestChangeSeq(ctx)
	require.NoError(t, err)
	assert.Equal(t, c2.Seq, latest)

	listed, err := ListChangesSince(ctx, board.ID, c1.Seq, 10)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, c2.Seq, listed[0].Seq)

	all, err := ListChangesSince(ctx, board.ID, 0, 10)
	require.NoError(t, err)
	require.Len(t, all, 2)
}

func TestChangesPrunePast5000(t *testing.T) {
	ctx, board := setupBoard(t)
	orig := maxChangesPerBoard
	maxChangesPerBoard = 20
	t.Cleanup(func() { maxChangesPerBoard = orig })

	for i := 0; i < 30; i++ {
		_, err := AppendChange(ctx, board.ID, "thought", "t-x", "update", "{}")
		require.NoError(t, err)
	}
	remaining, err := ListChangesSince(ctx, board.ID, 0, 10)
	require.NoError(t, err)
	assert.Len(t, remaining, 10, "list caps at limit")

	db, err := ensureDB(ctx)
	require.NoError(t, err)
	defer releaseDB(db)
	var n int
	require.NoError(t, db.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM canvas_changes WHERE board_id = ?`, board.ID).Scan(&n))
	assert.Equal(t, 20, n)
}

func TestChangesScopedPerBoard(t *testing.T) {
	ctx, board := setupBoard(t)
	p, err := CreateProject(ctx, "Canvas G02 second", "")
	require.NoError(t, err)
	other, err := CreateBoard(ctx, p.ID, "Board B")
	require.NoError(t, err)

	_, err = AppendChange(ctx, board.ID, "thought", "t-1", "create", "{}")
	require.NoError(t, err)

	listed, err := ListChangesSince(ctx, other.ID, 0, 10)
	require.NoError(t, err)
	assert.Empty(t, listed)
}

func TestThoughtMutationsRecordChanges(t *testing.T) {
	ctx, board := setupBoard(t)
	th, err := CreateThought(ctx, board.ID, ThoughtInput{Kind: "idea", Title: "A"})
	require.NoError(t, err)

	changes, err := ListChangesSince(ctx, board.ID, 0, 100)
	require.NoError(t, err)
	require.NotEmpty(t, changes)
	assert.Equal(t, "thought", changes[0].Entity)
	assert.Equal(t, th.ID, changes[0].EntityID)
}
