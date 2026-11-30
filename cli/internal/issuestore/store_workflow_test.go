package issuestore

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTwoTierReadyAndHierarchy(t *testing.T) {
	st, ctx := openTestStore(t)

	epic, err := st.Create(ctx, CreateInput{
		Title:    "Auth overhaul",
		Kind:     "epic",
		Status:   "open",
		Labels:   []string{"Auth", "security", "auth"},
		Reporter: "alice",
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"auth", "security"}, epic.Labels)
	assert.False(t, epic.Ready, "epics must never surface in ready queue")

	feat, err := st.Create(ctx, CreateInput{
		Title:    "OAuth login button",
		Kind:     "feature",
		Status:   "backlog",
		ParentID: epic.ID,
		Labels:   []string{"frontend"},
	})
	require.NoError(t, err)
	assert.Equal(t, "backlog", feat.Status)
	assert.False(t, feat.Ready, "backlog tickets must not be ready")

	task, err := st.Create(ctx, CreateInput{
		Title:      "Wire OAuth callback handler",
		Kind:       "task",
		ParentID:   feat.ID,
		Acceptance: "go test ./...",
	})
	require.NoError(t, err)
	assert.True(t, task.Ready)

	ready, err := st.Ready(ctx)
	require.NoError(t, err)
	require.Len(t, ready, 1)
	assert.Equal(t, task.ID, ready[0].ID)

	shownFeat, err := st.Show(ctx, feat.ID)
	require.NoError(t, err)
	require.Len(t, shownFeat.Children, 1)
	assert.Equal(t, task.ID, shownFeat.Children[0].ID)

	humanList, err := st.ListFiltered(ctx, ListFilter{Tier: "human"})
	require.NoError(t, err)
	require.Len(t, humanList, 2)

	agentList, err := st.ListFiltered(ctx, ListFilter{Tier: "agent"})
	require.NoError(t, err)
	require.Len(t, agentList, 1)
	assert.Equal(t, task.ID, agentList[0].ID)

	authFiltered, err := st.ListFiltered(ctx, ListFilter{Label: "AUTH"})
	require.NoError(t, err)
	require.Len(t, authFiltered, 1)
	assert.Equal(t, epic.ID, authFiltered[0].ID)
}

func TestWorkflowTransitionsAndStaleProtection(t *testing.T) {
	st, ctx := openTestStore(t)

	task, err := st.Create(ctx, CreateInput{Title: "Implement retry", Kind: "task"})
	require.NoError(t, err)

	dependent, err := st.Create(ctx, CreateInput{Title: "Integration test", Kind: "task"})
	require.NoError(t, err)
	_, err = st.Dep(ctx, dependent.ID, task.ID, "blocks")
	require.NoError(t, err)

	claimed, err := st.Claim(ctx, task.ID, "builder-1")
	require.NoError(t, err)
	assert.Equal(t, "active", claimed.Status)
	assert.NotNil(t, claimed.StartedAt)

	// Transitioning active -> in_review enforces assignee guard unless forced.
	_, err = st.Transition(ctx, task.ID, "in_review", "other-agent", "pr", false)
	var notAssignee *ErrNotAssignee
	require.ErrorAs(t, err, &notAssignee)

	rev, err := st.Transition(ctx, task.ID, "in_review", "builder-1", "PR #42 ready", false)
	require.NoError(t, err)
	assert.Equal(t, "in_review", rev.Issue.Status)
	assert.NotEmpty(t, rev.NoteID)
	assert.Nil(t, rev.Issue.ClosedAt)

	// Backdate updated_at and ensure ReclaimStaleActive does NOT touch in_review.
	old := time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339)
	_, err = st.DB.ExecContext(ctx, `UPDATE issues SET updated_at = ? WHERE id = ?`, old, task.ID)
	require.NoError(t, err)
	require.NoError(t, st.ReclaimStaleActive(ctx, time.Hour))
	stillReview, err := st.Get(ctx, task.ID)
	require.NoError(t, err)
	assert.Equal(t, "in_review", stillReview.Status)

	// Transition in_review -> needs_testing -> done unblocks dependent.
	qa, err := st.Transition(ctx, task.ID, "needs_testing", "reviewer", "LGTM", false)
	require.NoError(t, err)
	assert.Equal(t, "needs_testing", qa.Issue.Status)

	// Cannot claim an issue that is in_review / needs_testing.
	_, err = st.Claim(ctx, task.ID, "builder-2")
	var statusErr *ErrIssueStatus
	require.ErrorAs(t, err, &statusErr)
	assert.Equal(t, "needs_testing", statusErr.Status)

	doneRes, err := st.Transition(ctx, task.ID, "done", "tester", "All green", false)
	require.NoError(t, err)
	assert.Equal(t, "done", doneRes.Issue.Status)
	assert.NotNil(t, doneRes.Issue.ClosedAt)

	depAfter, err := st.Get(ctx, dependent.ID)
	require.NoError(t, err)
	assert.Equal(t, "open", depAfter.Status)
	assert.True(t, depAfter.Ready)

	// Reopening clears closed_at.
	reopened, err := st.Transition(ctx, task.ID, "open", "human", "regression", false)
	require.NoError(t, err)
	assert.Equal(t, "open", reopened.Issue.Status)
	assert.Nil(t, reopened.Issue.ClosedAt)
}

func TestCancelledDoesNotAutoUnblockDependents(t *testing.T) {
	st, ctx := openTestStore(t)
	a, err := st.Create(ctx, CreateInput{Title: "Prereq", Kind: "task"})
	require.NoError(t, err)
	b, err := st.Create(ctx, CreateInput{Title: "Dependent", Kind: "task"})
	require.NoError(t, err)
	_, err = st.Dep(ctx, b.ID, a.ID, "blocks")
	require.NoError(t, err)

	_, err = st.Transition(ctx, a.ID, "cancelled", "human", "won't fix", false)
	require.NoError(t, err)

	bAfter, err := st.Get(ctx, b.ID)
	require.NoError(t, err)
	assert.Equal(t, "blocked", bAfter.Status)

	unfinished, finished, err := st.CountIssues(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, unfinished)
	assert.Equal(t, 1, finished)
}

func TestUpdatePartialAndParentCycleValidation(t *testing.T) {
	st, ctx := openTestStore(t)
	p, err := st.Create(ctx, CreateInput{Title: "Parent", Kind: "epic"})
	require.NoError(t, err)
	c, err := st.Create(ctx, CreateInput{Title: "Child", Kind: "task", ParentID: p.ID})
	require.NoError(t, err)

	// Setting parent to a descendant must fail.
	_, err = st.Update(ctx, p.ID, UpdateInput{ParentID: &c.ID})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cycle")

	newTitle := "Child updated"
	newPrio := 0
	newLabels := []string{"urgent", "api"}
	newStatus := "in_review"
	updated, err := st.Update(ctx, c.ID, UpdateInput{
		Title:    &newTitle,
		Priority: &newPrio,
		Labels:   &newLabels,
		Status:   &newStatus,
	})
	require.NoError(t, err)
	assert.Equal(t, "Child updated", updated.Title)
	assert.Equal(t, 0, updated.Priority)
	assert.Equal(t, []string{"urgent", "api"}, updated.Labels)
	assert.Equal(t, "in_review", updated.Status)

	cleared, err := st.Update(ctx, c.ID, UpdateInput{ClearParent: true})
	require.NoError(t, err)
	assert.Nil(t, cleared.ParentID)
}

func TestExportImportRoundtripAndLegacyV2JSONL(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := Open(ctx, dir)
	require.NoError(t, err)
	defer closeQuiet(st)

	epic, err := st.Create(ctx, CreateInput{
		Title:    "Epic A",
		Kind:     "epic",
		Status:   "backlog",
		Labels:   []string{"platform"},
		Reporter: "wes",
	})
	require.NoError(t, err)
	task, err := st.Create(ctx, CreateInput{
		Title:    "Task A",
		Kind:     "task",
		ParentID: epic.ID,
		Labels:   []string{"backend", "db"},
	})
	require.NoError(t, err)

	n, err := st.ExportIssues(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, n)

	// Import into fresh store preserves parent_id, labels, reporter, status.
	dir2 := t.TempDir()
	st2, err := Open(ctx, dir2)
	require.NoError(t, err)
	defer closeQuiet(st2)
	res, err := st2.ImportFile(ctx, st.ExportPath())
	require.NoError(t, err)
	assert.Equal(t, 2, res.Issues)

	gotTask, err := st2.Get(ctx, task.ID)
	require.NoError(t, err)
	require.NotNil(t, gotTask.ParentID)
	assert.Equal(t, epic.ID, *gotTask.ParentID)
	assert.Equal(t, []string{"backend", "db"}, gotTask.Labels)

	// Legacy v2 record without parent_id/labels/reporter imports cleanly.
	legacyPath := filepath.Join(t.TempDir(), "legacy.jsonl")
	legacyRec := map[string]any{
		"id":         "f-12345678",
		"title":      "Legacy v2 issue",
		"body":       "body",
		"acceptance": "",
		"status":     "open",
		"priority":   2,
		"kind":       "task",
		"assignee":   nil,
		"created_at": "2026-01-01T00:00:00Z",
		"updated_at": "2026-01-01T00:00:00Z",
		"started_at": nil,
		"closed_at":  nil,
		"deps":       []any{},
		"notes":      []any{},
	}
	b, err := json.Marshal(legacyRec)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(legacyPath, append(b, '\n'), 0o644))

	dir3 := t.TempDir()
	st3, err := Open(ctx, dir3)
	require.NoError(t, err)
	defer closeQuiet(st3)
	resLegacy, err := st3.ImportFile(ctx, legacyPath)
	require.NoError(t, err)
	assert.Equal(t, 1, resLegacy.Issues)
	gotLeg, err := st3.Get(ctx, "f-12345678")
	require.NoError(t, err)
	assert.Empty(t, gotLeg.Labels)
	assert.Nil(t, gotLeg.ParentID)
}
