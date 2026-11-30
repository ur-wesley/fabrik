package canvasstore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func planThought(id, kind string) Thought {
	return Thought{ID: id, Kind: kind}
}

func TestCollectPlanSubtreeIDsFollowsForwardStructuralEdges(t *testing.T) {
	thoughts := []Thought{
		planThought("root", ThoughtKindFeature),
		planThought("a", ThoughtKindSpec),
		planThought("b", ThoughtKindNote),
		planThought("c", ThoughtKindNote),
	}
	edges := []Edge{
		{FromID: "root", ToID: "a", Kind: EdgeKindLeadsTo},
		{FromID: "a", ToID: "b", Kind: EdgeKindBlocks},
		{FromID: "b", ToID: "c", Kind: EdgeKindBranchOf},
	}
	assert.Equal(t, []string{"root", "a", "b", "c"}, CollectPlanSubtreeIDs(thoughts, edges, "root"))
}

func TestCollectPlanSubtreeIDsIncludesReverseImplementsFromTask(t *testing.T) {
	thoughts := []Thought{
		planThought("feat", ThoughtKindFeature),
		planThought("task1", ThoughtKindTask),
		planThought("draft1", ThoughtKindTodoDraft),
	}
	edges := []Edge{
		{FromID: "task1", ToID: "feat", Kind: EdgeKindImplements},
		{FromID: "draft1", ToID: "feat", Kind: EdgeKindImplements},
	}
	assert.Equal(t, []string{"feat", "task1", "draft1"}, CollectPlanSubtreeIDs(thoughts, edges, "feat"))
}

func TestCollectPlanSubtreeIDsSkipsReverseImplementsFromNonTask(t *testing.T) {
	thoughts := []Thought{
		planThought("root", ThoughtKindFeature),
		planThought("spec", ThoughtKindSpec),
	}
	edges := []Edge{
		{FromID: "spec", ToID: "root", Kind: EdgeKindImplements},
	}
	assert.Equal(t, []string{"root"}, CollectPlanSubtreeIDs(thoughts, edges, "root"))
}

func TestCollectPlanSubtreeIDsKindMatchIsCaseInsensitive(t *testing.T) {
	thoughts := []Thought{
		planThought("feat", ThoughtKindFeature),
		planThought("task1", "  Task "),
	}
	edges := []Edge{
		{FromID: "task1", ToID: "feat", Kind: EdgeKindImplements},
	}
	assert.Equal(t, []string{"feat", "task1"}, CollectPlanSubtreeIDs(thoughts, edges, "feat"))
}

func TestCollectPlanSubtreeIDsDoesNotFollowRelatesRollupOrContext(t *testing.T) {
	thoughts := []Thought{
		planThought("feat", ThoughtKindFeature),
		planThought("unrelated", ThoughtKindTask),
		planThought("parent", ThoughtKindThread),
		planThought("ctx", ThoughtKindContext),
	}
	edges := []Edge{
		{FromID: "feat", ToID: "unrelated", Kind: EdgeKindRelates},
		{FromID: "unrelated", ToID: "parent", Kind: EdgeKindRollup},
		{FromID: "feat", ToID: "ctx", Kind: EdgeKindContext},
	}
	assert.Equal(t, []string{"feat"}, CollectPlanSubtreeIDs(thoughts, edges, "feat"))
}

func siblingTaskPlan() ([]Thought, []Edge) {
	thoughts := []Thought{
		planThought("feat", ThoughtKindFeature),
		planThought("t1", ThoughtKindTask),
		planThought("t2", ThoughtKindTask),
		planThought("t3", ThoughtKindTask),
		planThought("n1", ThoughtKindNote),
	}
	edges := []Edge{
		{FromID: "t1", ToID: "feat", Kind: EdgeKindImplements},
		{FromID: "t2", ToID: "feat", Kind: EdgeKindImplements},
		{FromID: "t3", ToID: "feat", Kind: EdgeKindImplements},
		{FromID: "t1", ToID: "n1", Kind: EdgeKindLeadsTo},
	}
	return thoughts, edges
}

func TestCollectPlanSubtreeIDsFromTaskRootExcludesSiblings(t *testing.T) {
	thoughts, edges := siblingTaskPlan()
	assert.Equal(t, []string{"t1", "n1"}, CollectPlanSubtreeIDs(thoughts, edges, "t1"))
}

func TestCollectPlanSubtreeIDsFromFeatureRootIncludesAllTasks(t *testing.T) {
	thoughts, edges := siblingTaskPlan()
	assert.Equal(t, []string{"feat", "t1", "t2", "t3", "n1"}, CollectPlanSubtreeIDs(thoughts, edges, "feat"))
}

func TestSetThoughtArchivedSubtreeSkipsRelatesOnlyCard(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	p, err := CreateProject(ctx, "ArchivePlanTest", "")
	require.NoError(t, err)
	b, err := CreateBoard(ctx, p.ID, "Board")
	require.NoError(t, err)

	root, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: ThoughtKindSpec, Title: "Spec"})
	require.NoError(t, err)
	child, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: ThoughtKindTask, Title: "Task"})
	require.NoError(t, err)
	related, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: ThoughtKindTask, Title: "Related"})
	require.NoError(t, err)

	_, err = CreateEdge(ctx, b.ID, root.ID, child.ID, EdgeKindLeadsTo, false, 1)
	require.NoError(t, err)
	_, err = CreateEdge(ctx, b.ID, root.ID, related.ID, EdgeKindRelates, false, 1)
	require.NoError(t, err)

	tree, err := SetThoughtArchived(ctx, root.ID, true, true)
	require.NoError(t, err)
	require.Len(t, tree, 2)

	relCheck, err := GetThought(ctx, related.ID)
	require.NoError(t, err)
	assert.Empty(t, relCheck.ArchivedAt)
}

func TestCollectPlanSubtreeIDsCycleSafe(t *testing.T) {
	thoughts := []Thought{
		planThought("a", ThoughtKindFeature),
		planThought("b", ThoughtKindTask),
	}
	edges := []Edge{
		{FromID: "a", ToID: "b", Kind: EdgeKindLeadsTo},
		{FromID: "b", ToID: "a", Kind: EdgeKindBlocks},
		{FromID: "b", ToID: "a", Kind: EdgeKindImplements},
		{FromID: "a", ToID: "b", Kind: EdgeKindImplements},
	}
	assert.Equal(t, []string{"a", "b"}, CollectPlanSubtreeIDs(thoughts, edges, "a"))
	assert.Nil(t, CollectPlanSubtreeIDs(thoughts, edges, "  "))
}
