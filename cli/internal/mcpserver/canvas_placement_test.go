package mcpserver

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestCanvasPatchCreateAutoPlacesWithoutStacking(t *testing.T) {
	ctx, boardID, _, a, _ := setupCanvasBoard(t)

	// Batch creates with no coordinates, parent_id anchoring, and colliding x/y.
	out, err := CanvasApplyPatch(ctx, boardID, []CanvasPatchEventIn{
		{Op: "create", Payload: map[string]any{"kind": "spec", "title": "Root Spec"}},
		{Op: "create", Payload: map[string]any{"kind": "task", "title": "Child 1", "parent_id": a.ID}},
		{Op: "create", Payload: map[string]any{"kind": "task", "title": "Child 2", "parent_id": a.ID}},
		{Op: "create", Payload: map[string]any{"kind": "idea", "title": "Colliding", "x": 10, "y": 20}},
		{Op: "create", Payload: map[string]any{"kind": "idea", "title": "Unanchored"}},
	})
	require.NoError(t, err)
	require.Len(t, out.Applied, 5)

	for _, item := range out.Applied {
		require.NotNil(t, item.X, "created item %s missing X", item.ID)
		require.NotNil(t, item.Y, "created item %s missing Y", item.ID)
		pos, perr := canvasstore.GetPosition(ctx, item.ID)
		require.NoError(t, perr)
		assert.Equal(t, *item.X, pos.X)
		assert.Equal(t, *item.Y, pos.Y)
	}

	layout, err := canvasstore.ListLayout(ctx, boardID)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(layout), 6)
	for i := 0; i < len(layout); i++ {
		for j := i + 1; j < len(layout); j++ {
			dx := math.Abs(layout[i].X - layout[j].X)
			dy := math.Abs(layout[i].Y - layout[j].Y)
			assert.True(t, dx >= canvasstore.MinClearanceX || dy >= canvasstore.MinClearanceY,
				"layout nodes %s (%v,%v) and %s (%v,%v) collide",
				layout[i].ThoughtID, layout[i].X, layout[i].Y,
				layout[j].ThoughtID, layout[j].X, layout[j].Y)
		}
	}

	state, err := CanvasState(ctx, boardID)
	require.NoError(t, err)
	assert.Equal(t, len(state.Thoughts), state.LayoutSummary.OccupiedCount)
	assert.Equal(t, canvasstore.DefaultCardWidth, state.LayoutSummary.CardWidth)
}

func TestCanvasPatchCreateRejectsBadParentAndNonNumericCoords(t *testing.T) {
	ctx, boardID, branchID, _, _ := setupCanvasBoard(t)
	_ = branchID // unused in this test; kept for fixture arity.

	otherDir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", otherDir)
	canvasstore.ResetSharedPoolForTest()
	p2, err := canvasstore.CreateProject(ctx, "Other", "")
	require.NoError(t, err)
	b2, err := canvasstore.CreateBoard(ctx, p2.ID, "B2")
	require.NoError(t, err)
	foreign, err := canvasstore.CreateThought(ctx, b2.ID, canvasstore.ThoughtInput{Kind: "idea", Title: "Foreign"})
	require.NoError(t, err)

	_, err = CanvasApplyPatch(ctx, boardID, []CanvasPatchEventIn{
		{Op: "create", Payload: map[string]any{"kind": "task", "title": "Bad parent", "parent_id": foreign.ID}},
	})
	require.Error(t, err)

	_, err = CanvasApplyPatch(ctx, boardID, []CanvasPatchEventIn{
		{Op: "create", Payload: map[string]any{"kind": "task", "title": "Bad x", "x": "oops", "y": 100}},
	})
	require.Error(t, err)
}
