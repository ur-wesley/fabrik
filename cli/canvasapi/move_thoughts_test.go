package canvasapi

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func TestMoveThoughtsToBoardReparentsCluster(t *testing.T) {
	ResetForTest()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Cleanup(ResetForTest)

	srcProj, err := CreateProject("MoveSource", t.TempDir())
	require.NoError(t, err)
	srcBoard, err := CreateBoard(srcProj.ID, "Main")
	require.NoError(t, err)
	dstProj, err := CreateProject("MoveDest", t.TempDir())
	require.NoError(t, err)
	dstBoard, err := CreateBoard(dstProj.ID, "Main")
	require.NoError(t, err)

	a, err := CreateThought(srcBoard.ID, ThoughtInput{Kind: "spec", Title: "A"})
	require.NoError(t, err)
	b, err := CreateThought(srcBoard.ID, ThoughtInput{Kind: "task", Title: "B"})
	require.NoError(t, err)
	c, err := CreateThought(srcBoard.ID, ThoughtInput{Kind: "task", Title: "C"})
	require.NoError(t, err)
	_, err = CreateEdge(srcBoard.ID, a.ID, b.ID, "leads_to", false, 1)
	require.NoError(t, err)
	_, err = CreateEdge(srcBoard.ID, b.ID, c.ID, "leads_to", false, 1)
	require.NoError(t, err)

	moved, err := MoveThoughtsToBoard([]string{a.ID, b.ID, c.ID}, dstBoard.ID)
	require.NoError(t, err)
	require.Len(t, moved, 3)
	for _, th := range moved {
		assert.Equal(t, dstBoard.ID, th.BoardID)
	}

	srcLeft, err := ListThoughts(srcBoard.ID)
	require.NoError(t, err)
	assert.Empty(t, srcLeft)
}

func TestMoveThoughtsToBoardRefusesIssueLinked(t *testing.T) {
	ResetForTest()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Cleanup(ResetForTest)

	repo := t.TempDir()
	st, err := issuestore.Open(background(), repo)
	require.NoError(t, err)
	iss, err := st.Create(background(), issuestore.CreateInput{Title: "Linked", Kind: "task"})
	require.NoError(t, err)
	require.NoError(t, st.Close())

	srcProj, err := CreateProject("MoveSourceLinked", t.TempDir())
	require.NoError(t, err)
	srcBoard, err := CreateBoard(srcProj.ID, "Main")
	require.NoError(t, err)
	dstProj, err := CreateProject("MoveDestLinked", t.TempDir())
	require.NoError(t, err)
	dstBoard, err := CreateBoard(dstProj.ID, "Main")
	require.NoError(t, err)

	th, err := CreateThought(srcBoard.ID, ThoughtInput{Kind: "task", Title: "Linked"})
	require.NoError(t, err)
	_, err = LinkThoughtIssue(th.ID, iss.ID, repo)
	require.NoError(t, err)

	_, err = MoveThoughtsToBoard([]string{th.ID}, dstBoard.ID)
	require.Error(t, err)

	stillThere, err := ListThoughts(srcBoard.ID)
	require.NoError(t, err)
	require.Len(t, stillThere, 1)
	assert.Equal(t, srcBoard.ID, stillThere[0].BoardID)
}
