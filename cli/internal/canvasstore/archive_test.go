package canvasstore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCollectSubtreeThoughtIDsSkipsRollupAndCycles(t *testing.T) {
	edges := []Edge{
		{FromID: "root", ToID: "feat", Kind: EdgeKindLeadsTo},
		{FromID: "feat", ToID: "task1", Kind: EdgeKindImplements},
		{FromID: "task1", ToID: "feat", Kind: EdgeKindBlocks}, // cycle back
		{FromID: "ctx1", ToID: "feat", Kind: EdgeKindContext},
		{FromID: "task1", ToID: "parent", Kind: EdgeKindRollup},
		{FromID: "feat", ToID: "task2", Kind: EdgeKindBranchOf},
	}

	ids := CollectSubtreeThoughtIDs(edges, "feat")
	assert.Equal(t, []string{"feat", "task1", "task2"}, ids)
	assert.Nil(t, CollectSubtreeThoughtIDs(edges, "  "))
}

func TestSetThoughtArchivedSingleSubtreeAndRestore(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	p, err := CreateProject(ctx, "ArchiveTest", "")
	require.NoError(t, err)
	b, err := CreateBoard(ctx, p.ID, "Board")
	require.NoError(t, err)

	root, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: ThoughtKindSpec, Title: "Spec"})
	require.NoError(t, err)
	child, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: ThoughtKindTask, Title: "Task"})
	require.NoError(t, err)
	grandchild, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: ThoughtKindBuild, Title: "Build"})
	require.NoError(t, err)
	unrelated, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: ThoughtKindNote, Title: "Unrelated"})
	require.NoError(t, err)

	_, err = CreateEdge(ctx, b.ID, root.ID, child.ID, EdgeKindLeadsTo, false, 1)
	require.NoError(t, err)
	_, err = CreateEdge(ctx, b.ID, child.ID, grandchild.ID, EdgeKindLeadsTo, false, 1)
	require.NoError(t, err)
	_, err = CreateEdge(ctx, b.ID, child.ID, unrelated.ID, EdgeKindRollup, false, 1)
	require.NoError(t, err)

	// Single-node archive only touches target.
	single, err := SetThoughtArchived(ctx, child.ID, false, true)
	require.NoError(t, err)
	require.Len(t, single, 1)
	assert.NotEmpty(t, single[0].ArchivedAt)

	gCheck, err := GetThought(ctx, grandchild.ID)
	require.NoError(t, err)
	assert.Empty(t, gCheck.ArchivedAt)

	// Subtree archive from root archives root, preserves child's existing
	// timestamp, and archives grandchild; skips rollup target.
	tree, err := SetThoughtArchived(ctx, root.ID, true, true)
	require.NoError(t, err)
	require.Len(t, tree, 3)
	assert.Equal(t, single[0].ArchivedAt, tree[1].ArchivedAt)
	assert.NotEmpty(t, tree[0].ArchivedAt)
	assert.NotEmpty(t, tree[2].ArchivedAt)

	unrelCheck, err := GetThought(ctx, unrelated.ID)
	require.NoError(t, err)
	assert.Empty(t, unrelCheck.ArchivedAt)

	// Restore subtree clears archived_at across all three nodes.
	restored, err := SetThoughtArchived(ctx, root.ID, true, false)
	require.NoError(t, err)
	require.Len(t, restored, 3)
	for _, th := range restored {
		assert.Empty(t, th.ArchivedAt)
	}
}
