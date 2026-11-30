package canvasstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetPositionsBatch(t *testing.T) {
	ctx, _, b := setupLoopBoard(t)
	t1, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "root", Title: "Root"})
	require.NoError(t, err)
	t2, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "discuss", Title: "Child"})
	require.NoError(t, err)

	saved, err := SetPositions(ctx, []Position{
		{ThoughtID: t1.ID, X: 48, Y: 96},
		{ThoughtID: t2.ID, X: 384, Y: 96},
		{ThoughtID: "ct-missing", X: 0, Y: 0},
	})
	require.NoError(t, err)
	assert.Len(t, saved, 2)

	layout, err := ListLayout(ctx, b.ID)
	require.NoError(t, err)
	assert.Len(t, layout, 2)
}
