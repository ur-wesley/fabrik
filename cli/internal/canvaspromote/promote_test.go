package canvaspromote

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func setupPromoteBoard(t *testing.T, repo string) (context.Context, string, string, string) {
	t.Helper()
	canvasDir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", canvasDir)
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
	ctx := context.Background()
	p, err := canvasstore.CreateProject(ctx, "P01 promote", "")
	require.NoError(t, err)
	_, err = canvasstore.LinkRepo(ctx, p.ID, repo)
	require.NoError(t, err)
	b, err := canvasstore.CreateBoard(ctx, p.ID, "Board P01")
	require.NoError(t, err)
	winner, err := canvasstore.CreateBranch(ctx, b.ID, "winner", "", "")
	require.NoError(t, err)
	loser, err := canvasstore.CreateBranch(ctx, b.ID, "loser", "", "")
	require.NoError(t, err)
	return ctx, b.ID, winner.ID, loser.ID
}

func mkThought(t *testing.T, ctx context.Context, boardID, title string) canvasstore.Thought {
	t.Helper()
	th, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		Kind: "feature", Title: title, Body: title + " body",
	})
	require.NoError(t, err)
	return th
}

func TestPromoteVirtualRefuses(t *testing.T) {
	canvasDir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", canvasDir)
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
	ctx := context.Background()

	p, err := canvasstore.CreateProject(ctx, "virtual brainstorm", "")
	require.NoError(t, err)
	require.True(t, canvasstore.IsVirtual(p))
	b, err := canvasstore.CreateBoard(ctx, p.ID, "Board V")
	require.NoError(t, err)
	br, err := canvasstore.CreateBranch(ctx, b.ID, "winner", "", "")
	require.NoError(t, err)

	_, err = PromoteBranch(ctx, b.ID, br.ID, PromoteSpec{
		EpicTitle: "Epic V",
		Features:  []FeatureSpec{{Title: "F1", Tasks: []TaskSpec{{Title: "T1"}}}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "virtual project - link repo first")
}

func TestPromoteCreatesEpicFeatureTaskChain(t *testing.T) {
	repo := t.TempDir()
	ctx, boardID, winnerID, loserID := setupPromoteBoard(t, repo)

	epicTh := mkThought(t, ctx, boardID, "Epic thought")
	featTh := mkThought(t, ctx, boardID, "Feature thought")
	task1Th := mkThought(t, ctx, boardID, "Task one thought")
	task2Th := mkThought(t, ctx, boardID, "Task two thought")

	res, err := PromoteBranch(ctx, boardID, winnerID, PromoteSpec{
		EpicTitle:         "Ship canvas",
		EpicBody:          "epic body",
		EpicThoughtID:     epicTh.ID,
		DisagreeAndCommit: "winner takes it",
		Features: []FeatureSpec{
			{Title: "Boards", Body: "boards body", ThoughtID: featTh.ID, Tasks: []TaskSpec{
				{Title: "Create board", ThoughtID: task1Th.ID},
				{Title: "Delete board", ThoughtID: task2Th.ID},
			}},
		},
	})
	require.NoError(t, err)
	assert.False(t, res.DryRun)
	require.NotEmpty(t, res.EpicIssueID)
	require.Len(t, res.Features, 1)
	require.Len(t, res.Features[0].Tasks, 2)
	assert.False(t, res.EpicReused)
	assert.Equal(t, 3, res.PlannedBlocks, "epic->feature + feature->task x2")

	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	defer closeQuiet(st)

	epic := mustShow(t, ctx, st, res.EpicIssueID)
	assert.Equal(t, "epic", epic.Kind)
	assert.Empty(t, epic.Blockers, "epic has no blockers")

	feat := mustShow(t, ctx, st, res.Features[0].IssueID)
	assert.Equal(t, "feature", feat.Kind)
	require.Len(t, feat.Blockers, 1, "feature has exactly ONE blocks edge (no f-baf435c0 deadlock)")
	assert.Equal(t, res.EpicIssueID, feat.Blockers[0].ID)

	for _, pt := range res.Features[0].Tasks {
		tsk := mustShow(t, ctx, st, pt.IssueID)
		assert.Equal(t, "task", tsk.Kind)
		require.Len(t, tsk.Blockers, 1, "task %q has exactly ONE blocks edge", pt.Title)
		assert.Equal(t, res.Features[0].IssueID, tsk.Blockers[0].ID)
	}

	// Backlinks written (thought.issue_id + issue_repo).
	for _, tid := range []string{epicTh.ID, featTh.ID, task1Th.ID, task2Th.ID} {
		th, terr := canvasstore.GetThought(ctx, tid)
		require.NoError(t, terr)
		require.NotNil(t, th.IssueID, "thought %s backlink set", tid)
		assert.NotEmpty(t, strings.TrimSpace(*th.IssueID))
		require.NotNil(t, th.IssueRepo, "thought %s issue_repo set", tid)
		assert.NotEmpty(t, strings.TrimSpace(*th.IssueRepo))
	}

	// Branch settlement: winner promoted, loser archived with rationale.
	winner, err := canvasstore.GetBranch(ctx, winnerID)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.BranchStatusPromoted, winner.Status)
	loser, err := canvasstore.GetBranch(ctx, loserID)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.BranchStatusArchived, loser.Status)
	assert.Equal(t, "winner takes it", loser.CommitRationale)

	// Retry is idempotent: same ids, reused flags, no new issues.
	res2, err := PromoteBranch(ctx, boardID, winnerID, PromoteSpec{
		EpicTitle:     "Ship canvas",
		EpicThoughtID: epicTh.ID,
		Features: []FeatureSpec{
			{Title: "Boards", ThoughtID: featTh.ID, Tasks: []TaskSpec{
				{Title: "Create board", ThoughtID: task1Th.ID},
				{Title: "Delete board", ThoughtID: task2Th.ID},
			}},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, res.EpicIssueID, res2.EpicIssueID)
	assert.True(t, res2.EpicReused)
	assert.True(t, res2.Features[0].Reused)
	assert.True(t, res2.Features[0].Tasks[0].Reused)

	all, err := st.List(ctx, "")
	require.NoError(t, err)
	assert.Len(t, all, 4, "retry must not create duplicates")
}

func TestPromoteType1WithoutWBRefused(t *testing.T) {
	repo := t.TempDir()
	ctx, boardID, winnerID, _ := setupPromoteBoard(t, repo)

	decTh := mkThought(t, ctx, boardID, "One-way door")
	_, err := canvasstore.UpsertDecision(ctx, decTh.ID, canvasstore.DecisionInput{
		Reversibility:        "type1",
		InfoConfidence:       80,
		WorkingBackwardsJSON: `{}`,
		CriteriaJSON:         `[{"name":"cost","weight":1}]`,
		OptionsJSON:          `[{"branch_id":"` + winnerID + `","label":"W","scores":{"cost":5},"total":5}]`,
		SelectedBranchID:     winnerID,
	})
	require.NoError(t, err)

	_, err = PromoteBranch(ctx, boardID, winnerID, PromoteSpec{
		EpicTitle: "Epic gate",
		Features:  []FeatureSpec{{Title: "F1", Tasks: []TaskSpec{{Title: "T1"}}}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Working Backwards")
}

func TestPromoteDryRunWritesNothing(t *testing.T) {
	repo := t.TempDir()
	ctx, boardID, winnerID, _ := setupPromoteBoard(t, repo)

	res, err := PromoteBranch(ctx, boardID, winnerID, PromoteSpec{
		EpicTitle: "Dry epic",
		Features:  []FeatureSpec{{Title: "F1", Tasks: []TaskSpec{{Title: "T1"}, {Title: "T2"}}}},
		DryRun:    true,
	})
	require.NoError(t, err)
	assert.True(t, res.DryRun)
	assert.Equal(t, 3, res.PlannedBlocks)

	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	defer closeQuiet(st)
	all, err := st.List(ctx, "")
	require.NoError(t, err)
	assert.Empty(t, all, "dry-run writes nothing")
}

func mustShow(t *testing.T, ctx context.Context, st *issuestore.Store, id string) issuestore.Issue {
	t.Helper()
	iss, err := st.Show(ctx, id)
	require.NoError(t, err)
	return iss
}
