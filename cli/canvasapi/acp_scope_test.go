package canvasapi

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestBuildScopedContextIncludesTargetNeighborsAndOutcomes(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)

	ctx := context.Background()
	proj, err := canvasstore.CreateProject(ctx, "Scope test", "")
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, proj.ID, "Main")
	require.NoError(t, err)

	idea, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:         canvasstore.ThoughtKindIdea,
		Title:        "Offline sync",
		Body:         "Allow queued canvas notes when offline",
		FileRefsJSON: `["cli/canvasapi/acp.go"]`,
	})
	require.NoError(t, err)
	constraint, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindConstraint,
		Title: "Stdlib only",
		Body:  "Do not add external queue packages",
	})
	require.NoError(t, err)
	guardrail, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindConstraint,
		Title: "No panics",
		Body:  "Return typed errors everywhere",
	})
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, constraint.ID, idea.ID, canvasstore.EdgeKindContext, false, 1)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, idea.ID, guardrail.ID, canvasstore.EdgeKindContext, false, 1)
	require.NoError(t, err)
	_, err = canvasstore.CreateOutcome(ctx, board.ID, canvasstore.OutcomeInput{
		ThoughtID:       idea.ID,
		TargetThoughtID: idea.ID,
		Summary:         "Use local SQLite queue table",
		Status:          canvasstore.OutcomeStatusRolledUp,
	})
	require.NoError(t, err)
	_, err = canvasstore.SetPosition(ctx, idea.ID, 120, 240)
	require.NoError(t, err)
	_, err = canvasstore.SetPosition(ctx, constraint.ID, 440, 240)
	require.NoError(t, err)

	got := buildScopedContext(ctx, board.ID, []string{idea.ID})
	assert.Contains(t, got, "Offline sync")
	assert.Contains(t, got, "@ (120, 240)")
	assert.Contains(t, got, "@ (440, 240)")
	assert.NotContains(t, got, "next free slot")
	assert.Contains(t, got, "Allow queued canvas notes when offline")
	assert.Contains(t, got, "cli/canvasapi/acp.go")
	assert.Contains(t, got, "Stdlib only")
	assert.Contains(t, got, "Do not add external queue packages")
	assert.Contains(t, got, "No panics")
	assert.Contains(t, got, "Return typed errors everywhere")
	assert.Contains(t, got, "Use local SQLite queue table")

	assert.Empty(t, buildScopedContext(ctx, board.ID, nil))
	assert.Empty(t, buildScopedContext(ctx, board.ID, []string{"ct-missing"}))
}
