package canvasdecide

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

func setupDecisionBoard(t *testing.T) (ctx context.Context, boardID, brA, brB string, th canvasstore.Thought) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	ctx = t.Context()

	proj, err := canvasstore.CreateProject(ctx, "P", "")
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, proj.ID, "B")
	require.NoError(t, err)
	a, err := canvasstore.CreateBranch(ctx, board.ID, "opt-a", "", "")
	require.NoError(t, err)
	b, err := canvasstore.CreateBranch(ctx, board.ID, "opt-b", "", "")
	require.NoError(t, err)
	th, err = canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: "decision", Title: "Pick cache", Body: "Redis vs SQLite",
	})
	require.NoError(t, err)
	return ctx, board.ID, a.ID, b.ID, th
}

func branchID(t *testing.T, ctx context.Context, boardID, name string) string {
	t.Helper()
	brs, err := canvasstore.ListBranches(ctx, boardID)
	require.NoError(t, err)
	for _, b := range brs {
		if b.Name == name {
			return b.ID
		}
	}
	t.Fatalf("branch %s not found", name)
	return ""
}

func twoCriteria() []Criterion {
	return []Criterion{
		{Name: "cost", Weight: 2},
		{Name: "speed", Weight: 1},
	}
}

func TestDefaultCriteria(t *testing.T) {
	crit := DefaultCriteria()
	require.Len(t, crit, 5)
	assert.Equal(t, CritSimplicity, crit[0].Name)
	assert.Equal(t, 1.0, crit[0].Weight)
}

func TestUpsertWeightedScoring(t *testing.T) {
	ctx, _, brA, brB, th := setupDecisionBoard(t)

	res, err := UpsertDecision(ctx, UpsertInput{
		ThoughtID:      th.ID,
		Reversibility:  "type2",
		InfoConfidence: 70,
		Criteria:       twoCriteria(),
		Options: []OptionInput{
			{BranchID: brA, Label: "A", Scores: map[string]float64{"cost": 5, "speed": 1}},
			{BranchID: brB, Label: "B", Scores: map[string]float64{"cost": 1, "speed": 5}},
		},
	})
	require.NoError(t, err)
	require.Len(t, res.Totals, 2)
	assert.InDelta(t, 11.0/3.0, res.Totals[0].Total, 1e-9)
	assert.InDelta(t, 7.0/3.0, res.Totals[1].Total, 1e-9)
	assert.Equal(t, brA, res.WinnerBranchID)

	var stored []StoredOption
	require.NoError(t, json.Unmarshal([]byte(res.Decision.OptionsJSON), &stored))
	require.Len(t, stored, 2)
	assert.InDelta(t, 11.0/3.0, stored[0].Total, 1e-9)
	got, err := canvasstore.GetDecision(ctx, th.ID)
	require.NoError(t, err)
	assert.Equal(t, "type2", got.Reversibility)
	assert.Equal(t, 70, got.InfoConfidence)
}

func TestUpsertValidation(t *testing.T) {
	ctx, _, brA, brB, th := setupDecisionBoard(t)
	wb := WorkingBackwards{CustomerProblem: "p", PressRelease: "pr", FAQRisks: "r", ReversalCost: "c"}

	_, err := UpsertDecision(ctx, UpsertInput{
		ThoughtID: th.ID, Reversibility: "type1", InfoConfidence: 80, Criteria: twoCriteria(),
		Options: []OptionInput{{BranchID: brA, Scores: map[string]float64{"cost": 5, "speed": 5}}},
	})
	require.Error(t, err, "type1 without WB must be rejected")
	assert.Contains(t, err.Error(), "Working Backwards")

	_, err = UpsertDecision(ctx, UpsertInput{
		ThoughtID: th.ID, Reversibility: "type1", InfoConfidence: 80,
		WorkingBackwards: WorkingBackwards{CustomerProblem: "p"}, Criteria: twoCriteria(),
		Options: []OptionInput{{BranchID: brA, Scores: map[string]float64{"cost": 5, "speed": 5}}},
	})
	require.Error(t, err)

	res, err := UpsertDecision(ctx, UpsertInput{
		ThoughtID: th.ID, Reversibility: "type1", InfoConfidence: 80,
		WorkingBackwards: wb, Criteria: twoCriteria(),
		Options: []OptionInput{{BranchID: brA, Scores: map[string]float64{"cost": 5, "speed": 5}}},
	})
	require.NoError(t, err)
	assert.Equal(t, "type1", res.Decision.Reversibility)

	_, err = UpsertDecision(ctx, UpsertInput{
		ThoughtID: th.ID, Reversibility: "bogus", InfoConfidence: 70, Criteria: twoCriteria(),
		Options: []OptionInput{{BranchID: brA, Scores: map[string]float64{"cost": 5, "speed": 5}}},
	})
	require.Error(t, err, "bad reversibility rejected")

	_, err = UpsertDecision(ctx, UpsertInput{
		ThoughtID: th.ID, Reversibility: "type2", InfoConfidence: 101, Criteria: twoCriteria(),
		Options: []OptionInput{{BranchID: brA, Scores: map[string]float64{"cost": 5, "speed": 5}}},
	})
	require.Error(t, err, "confidence > 100 rejected")

	_, err = UpsertDecision(ctx, UpsertInput{
		ThoughtID: th.ID, Reversibility: "type2", InfoConfidence: 70,
		Options: []OptionInput{{BranchID: brA, Scores: map[string]float64{"cost": 5, "speed": 5}}},
	})
	require.Error(t, err, "empty criteria rejected")

	_, err = UpsertDecision(ctx, UpsertInput{
		ThoughtID: th.ID, Reversibility: "type2", InfoConfidence: 70,
		Criteria: []Criterion{{Name: "cost", Weight: 1}, {Name: " Cost ", Weight: 1}},
		Options:  []OptionInput{{BranchID: brA, Scores: map[string]float64{"cost": 5}}},
	})
	require.Error(t, err, "duplicate criterion rejected")

	_, err = UpsertDecision(ctx, UpsertInput{
		ThoughtID: th.ID, Reversibility: "type2", InfoConfidence: 70,
		Criteria: []Criterion{{Name: "cost", Weight: 0}},
		Options:  []OptionInput{{BranchID: brA, Scores: map[string]float64{"cost": 5}}},
	})
	require.Error(t, err, "zero weight rejected")

	_, err = UpsertDecision(ctx, UpsertInput{
		ThoughtID: th.ID, Reversibility: "type2", InfoConfidence: 70, Criteria: twoCriteria(),
	})
	require.Error(t, err, "no options rejected")

	_, err = UpsertDecision(ctx, UpsertInput{
		ThoughtID: th.ID, Reversibility: "type2", InfoConfidence: 70, Criteria: twoCriteria(),
		Options: []OptionInput{{BranchID: brA, Scores: map[string]float64{"cost": 5}}},
	})
	require.Error(t, err, "missing score rejected")

	_, err = UpsertDecision(ctx, UpsertInput{
		ThoughtID: th.ID, Reversibility: "type2", InfoConfidence: 70, Criteria: twoCriteria(),
		Options: []OptionInput{{BranchID: brA, Scores: map[string]float64{"cost": 5, "speed": 5, "bogus": 1}}},
	})
	require.Error(t, err, "unknown score key rejected")

	_, err = UpsertDecision(ctx, UpsertInput{
		ThoughtID: th.ID, Reversibility: "type2", InfoConfidence: 70, Criteria: twoCriteria(),
		Options: []OptionInput{{BranchID: brA, Scores: map[string]float64{"cost": 6, "speed": 5}}},
	})
	require.Error(t, err, "score > 5 rejected")

	_, err = UpsertDecision(ctx, UpsertInput{
		ThoughtID: "missing", Reversibility: "type2", InfoConfidence: 70, Criteria: twoCriteria(),
		Options: []OptionInput{{BranchID: brA, Scores: map[string]float64{"cost": 5, "speed": 5}}},
	})
	require.Error(t, err, "missing thought rejected")

	_, err = UpsertDecision(ctx, UpsertInput{
		ThoughtID: th.ID, Reversibility: "type2", InfoConfidence: 70, Criteria: twoCriteria(),
		Options: []OptionInput{{BranchID: "missing-branch", Scores: map[string]float64{"cost": 5, "speed": 5}}},
	})
	require.Error(t, err, "missing branch rejected")

	_ = brB
}

func TestCommitType1WithoutWBRejected(t *testing.T) {
	ctx, _, brA, _, th := setupDecisionBoard(t)
	_, err := canvasstore.UpsertDecision(ctx, th.ID, canvasstore.DecisionInput{
		Reversibility:        "type1",
		InfoConfidence:       80,
		WorkingBackwardsJSON: `{}`,
		CriteriaJSON:         `[{"name":"cost","weight":1}]`,
		OptionsJSON:          `[{"branch_id":"` + brA + `","label":"A","scores":{"cost":5},"total":5}]`,
	})
	require.NoError(t, err)

	_, err = CommitDecision(ctx, CommitInput{ThoughtID: th.ID, SelectedBranchID: brA, DecidedBy: "human"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Working Backwards")
}

func TestCommitWritesDecisionNoteAndMemory(t *testing.T) {
	ctx, _, brA, brB, th := setupDecisionBoard(t)

	repo := t.TempDir()
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	iss, err := st.Create(ctx, issuestore.CreateInput{Title: "Linked", Body: "b", Kind: "task"})
	require.NoError(t, err)
	require.NoError(t, st.Close())
	th, err = canvasstore.LinkThoughtIssue(ctx, th.ID, iss.ID, repo)
	require.NoError(t, err)
	require.NotNil(t, th.IssueID)

	_, err = UpsertDecision(ctx, UpsertInput{
		ThoughtID: th.ID, Reversibility: "type2", InfoConfidence: 70, Criteria: twoCriteria(),
		Options: []OptionInput{
			{BranchID: brA, Label: "A", Scores: map[string]float64{"cost": 5, "speed": 4}},
			{BranchID: brB, Label: "B", Scores: map[string]float64{"cost": 2, "speed": 5}},
		},
	})
	require.NoError(t, err)

	res, err := CommitDecision(ctx, CommitInput{
		ThoughtID: th.ID, SelectedBranchID: brB, DisagreeAndCommit: "going with B", DecidedBy: "tester",
	})
	require.NoError(t, err)
	require.NotNil(t, res.Decision.SelectedBranchID)
	assert.Equal(t, brB, *res.Decision.SelectedBranchID)
	assert.Equal(t, "going with B", res.Decision.DisagreeAndCommit)
	assert.Equal(t, "tester", res.Decision.DecidedBy)
	require.NotNil(t, res.Decision.DecidedAt)
	assert.NotEmpty(t, res.Totals)

	require.NotNil(t, res.NoteID, "commit must append an issue note")
	st2, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	notes, err := st2.IssueNotes(ctx, iss.ID)
	require.NoError(t, err)
	require.NoError(t, st2.Close())
	require.NotEmpty(t, notes)
	assert.Contains(t, notes[len(notes)-1].Body, "Canvas decision")
	assert.Contains(t, notes[len(notes)-1].Body, brB)

	require.NotNil(t, res.MemoryID, "commit must save decision memory")
	found, err := memory.Search(ctx, memory.SearchOptions{Query: "Canvas decision", Limit: 10})
	require.NoError(t, err)
	require.NotEmpty(t, found)
	assert.Equal(t, "decision", found[0].Kind)
}

func TestCommitValidation(t *testing.T) {
	ctx, boardID, brA, _, th := setupDecisionBoard(t)
	_, err := UpsertDecision(ctx, UpsertInput{
		ThoughtID: th.ID, Reversibility: "type2", InfoConfidence: 70, Criteria: twoCriteria(),
		Options: []OptionInput{{BranchID: brA, Scores: map[string]float64{"cost": 5, "speed": 5}}},
	})
	require.NoError(t, err)

	_, err = CommitDecision(ctx, CommitInput{ThoughtID: th.ID, SelectedBranchID: "missing-branch", DecidedBy: "human"})
	require.Error(t, err)

	p2, err := canvasstore.CreateProject(ctx, "other", "")
	require.NoError(t, err)
	b2, err := canvasstore.CreateBoard(ctx, p2.ID, "B2")
	require.NoError(t, err)
	other, err := canvasstore.CreateBranch(ctx, b2.ID, "far", "", "")
	require.NoError(t, err)
	_, err = CommitDecision(ctx, CommitInput{ThoughtID: th.ID, SelectedBranchID: other.ID, DecidedBy: "human"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "another board")

	brB := branchID(t, ctx, boardID, "opt-b")
	_, err = CommitDecision(ctx, CommitInput{ThoughtID: th.ID, SelectedBranchID: brB, DecidedBy: "human"})
	require.Error(t, err, "unscored branch must be rejected")

	th2, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		Kind: "decision", Title: "No matrix", Body: "?",
	})
	require.NoError(t, err)
	_, err = CommitDecision(ctx, CommitInput{ThoughtID: th2.ID, SelectedBranchID: brA, DecidedBy: "human"})
	require.Error(t, err)

	_, err = CommitDecision(ctx, CommitInput{ThoughtID: "missing", SelectedBranchID: brA, DecidedBy: "human"})
	require.Error(t, err)
}
