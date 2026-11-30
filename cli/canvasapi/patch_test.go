package canvasapi

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestApplyPatchEventUpdatePreservesOmittedFields(t *testing.T) {
	ResetForTest()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Cleanup(ResetForTest)

	proj, err := CreateProject("PatchProj", t.TempDir())
	require.NoError(t, err)
	board, err := CreateBoard(proj.ID, "Main")
	require.NoError(t, err)

	th, err := CreateThought(board.ID, ThoughtInput{
		Kind:         "idea",
		Title:        "Original title",
		Body:         "Original body",
		FileRefsJSON: `["a.go"]`,
		MetaJSON:     `{"k":"v"}`,
	})
	require.NoError(t, err)

	applyUpdate := func(payload map[string]any) error {
		raw, merr := json.Marshal(map[string]any{
			"op":      "update",
			"payload": payload,
		})
		require.NoError(t, merr)
		_, merr = ApplyPatchEvent(board.ID, string(raw))
		return merr
	}

	// Body-only update must succeed and preserve title, kind, file_refs, meta.
	require.NoError(t, applyUpdate(map[string]any{
		"thought_id": th.ID,
		"body":       "Updated body",
	}))
	got, err := GetThought(th.ID)
	require.NoError(t, err)
	assert.Equal(t, "Original title", got.Title)
	assert.Equal(t, "Updated body", got.Body)
	assert.Equal(t, "idea", got.Kind)
	assert.Equal(t, `["a.go"]`, got.FileRefsJSON)
	assert.Equal(t, `{"k":"v"}`, got.MetaJSON)

	// Title-only update must preserve body.
	require.NoError(t, applyUpdate(map[string]any{
		"thought_id": th.ID,
		"title":      "Renamed title",
	}))
	got, err = GetThought(th.ID)
	require.NoError(t, err)
	assert.Equal(t, "Renamed title", got.Title)
	assert.Equal(t, "Updated body", got.Body)

	// Kind-only update must preserve title and body.
	require.NoError(t, applyUpdate(map[string]any{
		"thought_id": th.ID,
		"kind":       "spec",
	}))
	got, err = GetThought(th.ID)
	require.NoError(t, err)
	assert.Equal(t, "spec", got.Kind)
	assert.Equal(t, "Renamed title", got.Title)
	assert.Equal(t, "Updated body", got.Body)

	// Explicit empty body clears body.
	require.NoError(t, applyUpdate(map[string]any{
		"thought_id": th.ID,
		"body":       "",
	}))
	got, err = GetThought(th.ID)
	require.NoError(t, err)
	assert.Equal(t, "", got.Body)

	// Explicit empty title must fail.
	err = applyUpdate(map[string]any{
		"thought_id": th.ID,
		"title":      "   ",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "title must not be empty")
}

func TestApplyPatchEventCreatePlacesWithoutStacking(t *testing.T) {
	ResetForTest()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Cleanup(ResetForTest)

	proj, err := CreateProject("PatchPlace", t.TempDir())
	require.NoError(t, err)
	board, err := CreateBoard(proj.ID, "Main")
	require.NoError(t, err)

	parent, err := CreateThought(board.ID, ThoughtInput{Kind: "spec", Title: "Spec"})
	require.NoError(t, err)
	_, err = SetPosition(parent.ID, 100, 100)
	require.NoError(t, err)

	createPayloads := []map[string]any{
		{"kind": "task", "title": "A", "parent_id": parent.ID},
		{"kind": "task", "title": "B", "parent_id": parent.ID},
		{"kind": "idea", "title": "C", "x": 100, "y": 100},
		{"kind": "idea", "title": "D"},
	}
	for _, payload := range createPayloads {
		raw, lerr := json.Marshal(map[string]any{"op": "create", "payload": payload})
		require.NoError(t, lerr)
		id, lerr := ApplyPatchEvent(board.ID, string(raw))
		require.NoError(t, lerr)
		require.NotEmpty(t, id)
	}

	layout, err := ListLayout(board.ID)
	require.NoError(t, err)
	require.Len(t, layout, 5)
	for i := 0; i < len(layout); i++ {
		for j := i + 1; j < len(layout); j++ {
			dx := math.Abs(layout[i].X - layout[j].X)
			dy := math.Abs(layout[i].Y - layout[j].Y)
			assert.True(t, dx >= canvasstore.MinClearanceX || dy >= canvasstore.MinClearanceY,
				"nodes %s (%v,%v) and %s (%v,%v) collide",
				layout[i].ThoughtID, layout[i].X, layout[i].Y,
				layout[j].ThoughtID, layout[j].X, layout[j].Y)
		}
	}
}
