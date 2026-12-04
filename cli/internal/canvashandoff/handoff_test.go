package canvashandoff

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func setupHandoffBoard(t *testing.T, repo string) (context.Context, string, canvasstore.Thought) {
	t.Helper()
	canvasDir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", canvasDir)
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
	ctx := context.Background()

	p, err := canvasstore.CreateProject(ctx, "handoff", "")
	require.NoError(t, err)
	if repo != "" {
		_, err = canvasstore.LinkRepo(ctx, p.ID, repo)
		require.NoError(t, err)
	}
	b, err := canvasstore.CreateBoard(ctx, p.ID, "Board")
	require.NoError(t, err)
	winner, err := canvasstore.CreateBranch(ctx, b.ID, "winner", "", canvasstore.BranchStatusPromoted)
	require.NoError(t, err)
	loser, err := canvasstore.CreateBranch(ctx, b.ID, "loser", "", canvasstore.BranchStatusDraft)
	require.NoError(t, err)
	_, err = canvasstore.UpdateBranch(ctx, loser.ID, loser.Name, canvasstore.BranchStatusArchived, "rejected alternative")
	require.NoError(t, err)
	_, err = canvasstore.SetBranchStatus(ctx, winner.ID, canvasstore.BranchStatusPromoted)
	require.NoError(t, err)

	idea, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindIdea, Title: "Root idea", Body: "why we exist",
	})
	require.NoError(t, err)
	dec, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindDecision, Title: "Pick stack", Body: "decide stack",
	})
	require.NoError(t, err)
	feat, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindFeature, Title: "API layer", Body: "feature body",
	})
	require.NoError(t, err)
	todo, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTodoDraft, Title: "Wire handoff", Body: "build packet",
		FileRefsJSON: `["cli/internal/canvashandoff/handoff.go:CompileContextPacket"]`,
	})
	require.NoError(t, err)

	_, err = canvasstore.CreateEdge(ctx, b.ID, idea.ID, dec.ID, canvasstore.EdgeKindLeadsTo, false, 0)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, b.ID, dec.ID, feat.ID, canvasstore.EdgeKindLeadsTo, false, 0)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, b.ID, feat.ID, todo.ID, canvasstore.EdgeKindImplements, false, 0)
	require.NoError(t, err)

	_, err = canvasstore.UpsertDecision(ctx, dec.ID, canvasstore.DecisionInput{
		Reversibility: "type2", InfoConfidence: 80,
		SelectedBranchID: winner.ID, DisagreeAndCommit: "loser archived on purpose",
	})
	require.NoError(t, err)

	return ctx, b.ID, todo
}

func TestCompileContextPacketLineageAndGuards(t *testing.T) {
	ctx, _, todo := setupHandoffBoard(t, "")
	md, pkt, err := CompileContextPacket(ctx, todo.ID)
	require.NoError(t, err)
	assert.Contains(t, md, "Wire handoff")
	assert.Contains(t, md, "Root idea")
	assert.Contains(t, md, "loser archived")
	require.NotNil(t, pkt.Decision)
	assert.Equal(t, "Pick stack", pkt.Decision.Title)
	require.NotNil(t, pkt.ParentFeature)
	assert.Equal(t, "API layer", pkt.ParentFeature.Title)
	assert.GreaterOrEqual(t, len(pkt.Lineage), 3)
	assert.GreaterOrEqual(t, len(pkt.ArchivedBranches), 1)
}

func TestExecuteHandoffDryRun(t *testing.T) {
	ctx, _, todo := setupHandoffBoard(t, "")
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	res, err := ExecuteHandoff(ctx, todo.ID, "opencode", "fake-model", true)
	require.NoError(t, err)
	assert.False(t, res.Dispatched)
	assert.Contains(t, res.SuggestedCommand, "fabrik canvas handoff")
	assert.NotEmpty(t, res.Markdown)
}

func TestExecuteHandoffFakeDispatch(t *testing.T) {
	ctx, _, todo := setupHandoffBoard(t, "")
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	res, err := ExecuteHandoff(ctx, todo.ID, "opencode", "fake-model", false)
	require.NoError(t, err)
	assert.True(t, res.Dispatched)
	assert.NotEmpty(t, res.SessionID)
}

func TestSyncBoardIssueStatus(t *testing.T) {
	repo := t.TempDir()
	ctx, boardID, todo := setupHandoffBoard(t, repo)

	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	defer closeQuiet(st)
	iss, err := st.Create(ctx, issuestore.CreateInput{
		Title: "Wire handoff task", Kind: "task", Acceptance: "packet builds",
	})
	require.NoError(t, err)

	_, err = canvasstore.LinkThoughtIssue(ctx, todo.ID, iss.ID, repo)
	require.NoError(t, err)

	statuses, err := SyncBoardIssueStatus(ctx, boardID)
	require.NoError(t, err)
	assert.Equal(t, "open", statuses[todo.ID])
}
