package canvasstore

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func assertNoPositionCollisions(t *testing.T, positions []Position) {
	t.Helper()
	for i := 0; i < len(positions); i++ {
		for j := i + 1; j < len(positions); j++ {
			dx := math.Abs(positions[i].X - positions[j].X)
			dy := math.Abs(positions[i].Y - positions[j].Y)
			assert.True(t, dx >= MinClearanceX || dy >= MinClearanceY,
				"nodes %s (%v,%v) and %s (%v,%v) collide (dx=%v, dy=%v)",
				positions[i].ThoughtID, positions[i].X, positions[i].Y,
				positions[j].ThoughtID, positions[j].X, positions[j].Y, dx, dy)
		}
	}
}

func TestPlaceThoughtEmptyAndBatchUnanchored(t *testing.T) {
	ctx, _, b := setupLoopBoard(t)

	first, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "root", Title: "First"})
	require.NoError(t, err)
	pos0, err := PlaceThought(ctx, b.ID, first.ID, PlacementHint{})
	require.NoError(t, err)
	assert.Equal(t, PlacementOriginX, pos0.X)
	assert.Equal(t, PlacementOriginY, pos0.Y)

	for i := 1; i < 10; i++ {
		th, terr := CreateThought(ctx, b.ID, ThoughtInput{Kind: "idea", Title: "Card"})
		require.NoError(t, terr)
		_, terr = PlaceThought(ctx, b.ID, th.ID, PlacementHint{})
		require.NoError(t, terr)
	}

	layout, err := ListLayout(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, layout, 10)
	assertNoPositionCollisions(t, layout)
}

func TestPlaceThoughtAnchoredFansOutWithoutOverlap(t *testing.T) {
	ctx, _, b := setupLoopBoard(t)

	parent, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "spec", Title: "Spec"})
	require.NoError(t, err)
	pPos, err := PlaceThought(ctx, b.ID, parent.ID, PlacementHint{})
	require.NoError(t, err)

	var kids []Position
	for i := 0; i < 4; i++ {
		kid, kerr := CreateThought(ctx, b.ID, ThoughtInput{Kind: "task", Title: "Task"})
		require.NoError(t, kerr)
		pos, kerr := PlaceThought(ctx, b.ID, kid.ID, PlacementHint{AnchorThoughtID: parent.ID})
		require.NoError(t, kerr)
		kids = append(kids, pos)
		assert.Equal(t, pPos.X+PlacementStepX, pos.X)
	}
	assert.Equal(t, pPos.Y, kids[0].Y)
	assert.Equal(t, pPos.Y+PlacementStepY, kids[1].Y)

	layout, err := ListLayout(ctx, b.ID)
	require.NoError(t, err)
	assertNoPositionCollisions(t, layout)
}

func TestPlaceThoughtPreferredNudgesOnCollisionAndKeepsFree(t *testing.T) {
	ctx, _, b := setupLoopBoard(t)

	a, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "idea", Title: "Existing"})
	require.NoError(t, err)
	_, err = SetPosition(ctx, a.ID, 500, 300)
	require.NoError(t, err)

	// Colliding preferred coordinates must nudge cleanly off (520, 310).
	bTh, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "idea", Title: "Overlap"})
	require.NoError(t, err)
	px, py := 520.0, 310.0
	bPos, err := PlaceThought(ctx, b.ID, bTh.ID, PlacementHint{PreferredX: &px, PreferredY: &py})
	require.NoError(t, err)
	assert.True(t, bPos.X != px || bPos.Y != py, "colliding preferred position must nudge, got (%v,%v)", bPos.X, bPos.Y)

	// Non-colliding preferred coordinates are preserved verbatim.
	cTh, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "idea", Title: "Free"})
	require.NoError(t, err)
	fx, fy := 1600.0, 900.0
	cPos, err := PlaceThought(ctx, b.ID, cTh.ID, PlacementHint{PreferredX: &fx, PreferredY: &fy})
	require.NoError(t, err)
	assert.Equal(t, fx, cPos.X)
	assert.Equal(t, fy, cPos.Y)

	layout, err := ListLayout(ctx, b.ID)
	require.NoError(t, err)
	assertNoPositionCollisions(t, layout)
}

func TestPlaceThoughtRespectsLegacyFallbackAndIgnoresArchived(t *testing.T) {
	ctx, _, b := setupLoopBoard(t)

	// Legacy unpositioned active thought occupies fallback slot 0 -> (0, 0).
	legacy, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "idea", Title: "Legacy"})
	require.NoError(t, err)

	// Archived thought at (600, 600) must NOT block placement.
	archived, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "idea", Title: "Old"})
	require.NoError(t, err)
	_, err = SetPosition(ctx, archived.ID, 600, 600)
	require.NoError(t, err)
	_, err = SetThoughtArchived(ctx, archived.ID, false, true)
	require.NoError(t, err)

	// Requesting (600, 600) succeeds because the thought at (600, 600) is archived
	// and legacy's fallback slot is at (0, 0).
	reuseTh, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "idea", Title: "Reuses archived space"})
	require.NoError(t, err)
	ox, oy := 600.0, 600.0
	reusePos, err := PlaceThought(ctx, b.ID, reuseTh.ID, PlacementHint{PreferredX: &ox, PreferredY: &oy})
	require.NoError(t, err)
	assert.Equal(t, 600.0, reusePos.X)
	assert.Equal(t, 600.0, reusePos.Y)

	// Requesting (10, 10) collides with legacy's (0, 0) fallback slot and nudges.
	nudgeTh, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "idea", Title: "Avoids legacy"})
	require.NoError(t, err)
	px, py := 10.0, 10.0
	nudgePos, err := PlaceThought(ctx, b.ID, nudgeTh.ID, PlacementHint{PreferredX: &px, PreferredY: &py})
	require.NoError(t, err)
	assert.True(t, math.Abs(nudgePos.X-0) >= MinClearanceX || math.Abs(nudgePos.Y-0) >= MinClearanceY,
		"must avoid legacy fallback slot (0,0), got (%v,%v) for %s", nudgePos.X, nudgePos.Y, legacy.ID)
}

func TestBoardLayoutSummary(t *testing.T) {
	ctx, _, b := setupLoopBoard(t)

	emptySummary, err := BoardLayoutSummary(ctx, b.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, emptySummary.OccupiedCount)
	assert.Equal(t, DefaultCardWidth, emptySummary.CardWidth)
	assert.Equal(t, DefaultCardHeight, emptySummary.CardHeight)
	assert.Equal(t, PlacementOriginX, emptySummary.SuggestedNextX)
	assert.Equal(t, PlacementOriginY, emptySummary.SuggestedNextY)

	t1, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "root", Title: "One"})
	require.NoError(t, err)
	_, err = SetPosition(ctx, t1.ID, 48, 48)
	require.NoError(t, err)
	t2, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "task", Title: "Two"})
	require.NoError(t, err)
	_, err = SetPosition(ctx, t2.ID, 672, 264)
	require.NoError(t, err)

	summary, err := BoardLayoutSummary(ctx, b.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, summary.OccupiedCount)
	assert.Equal(t, 48.0, summary.MinX)
	assert.Equal(t, 672.0, summary.MaxX)
	assert.Equal(t, 48.0, summary.MinY)
	assert.Equal(t, 264.0, summary.MaxY)
	assert.False(t, collidesAny(summary.SuggestedNextX, summary.SuggestedNextY, []Position{
		{ThoughtID: t1.ID, X: 48, Y: 48},
		{ThoughtID: t2.ID, X: 672, Y: 264},
	}))
}
