package issuestore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpdateInvalidStatusLeavesNoPartialState(t *testing.T) {
	st, ctx := openTestStore(t)
	iss, err := st.Create(ctx, CreateInput{Title: "Original", Kind: "task"})
	require.NoError(t, err)

	newTitle := "Changed"
	badStatus := "bogus"
	_, err = st.Update(ctx, iss.ID, UpdateInput{Title: &newTitle, Status: &badStatus})
	require.Error(t, err)
	assert.True(t, IsValidation(err), "invalid status should be a validation error: %v", err)

	got, err := st.Get(ctx, iss.ID)
	require.NoError(t, err)
	assert.Equal(t, "Original", got.Title)
	assert.Equal(t, "open", got.Status)
}

func TestUpdateGuardFailureLeavesNoPartialState(t *testing.T) {
	st, ctx := openTestStore(t)
	iss, err := st.Create(ctx, CreateInput{Title: "Original", Kind: "task"})
	require.NoError(t, err)
	_, err = st.Claim(ctx, iss.ID, "alice")
	require.NoError(t, err)

	newTitle := "Changed"
	done := "done"
	_, err = st.Update(ctx, iss.ID, UpdateInput{Title: &newTitle, Status: &done, By: "bob"})
	var notAssignee *ErrNotAssignee
	require.ErrorAs(t, err, &notAssignee)

	got, err := st.Get(ctx, iss.ID)
	require.NoError(t, err)
	assert.Equal(t, "Original", got.Title)
	assert.Equal(t, "active", got.Status)
}

func TestActiveToOpenClearsAssigneeAndStartedAt(t *testing.T) {
	st, ctx := openTestStore(t)
	iss, err := st.Create(ctx, CreateInput{Title: "Cycle", Kind: "task"})
	require.NoError(t, err)
	_, err = st.Claim(ctx, iss.ID, "alice")
	require.NoError(t, err)

	reopened, err := st.Transition(ctx, iss.ID, "open", "alice", "", false)
	require.NoError(t, err)
	assert.Equal(t, "open", reopened.Issue.Status)
	assert.Nil(t, reopened.Issue.Assignee)
	assert.Nil(t, reopened.Issue.StartedAt)
}

func TestCloseCancelledIssueRejected(t *testing.T) {
	st, ctx := openTestStore(t)
	iss, err := st.Create(ctx, CreateInput{Title: "Cancelled", Kind: "task"})
	require.NoError(t, err)
	_, err = st.Transition(ctx, iss.ID, "cancelled", "human", "won't fix", false)
	require.NoError(t, err)

	_, err = st.CloseIssueBy(ctx, iss.ID, "done", "human", true)
	var statusErr *ErrIssueStatus
	require.ErrorAs(t, err, &statusErr)
	assert.Equal(t, "cancelled", statusErr.Status)
}

func TestUpdateClearAssigneeClearsAssigneeType(t *testing.T) {
	st, ctx := openTestStore(t)
	iss, err := st.Create(ctx, CreateInput{Title: "Assigned", Kind: "task"})
	require.NoError(t, err)
	_, err = st.Assign(ctx, iss.ID, "agent", "builder", "human")
	require.NoError(t, err)

	cleared, err := st.Update(ctx, iss.ID, UpdateInput{ClearAssignee: true})
	require.NoError(t, err)
	assert.Nil(t, cleared.Assignee)
	assert.Empty(t, cleared.AssigneeType)
}

func TestCreateWithActiveStatusSetsStartedAt(t *testing.T) {
	st, ctx := openTestStore(t)
	iss, err := st.Create(ctx, CreateInput{Title: "Already active", Kind: "task", Status: "active"})
	require.NoError(t, err)
	assert.Equal(t, "active", iss.Status)
	require.NotNil(t, iss.StartedAt)
	assert.NotEmpty(t, *iss.StartedAt)

	stored, err := st.Get(ctx, iss.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.StartedAt)
	assert.Equal(t, *iss.StartedAt, *stored.StartedAt)
}

func TestCreateRequestKeyConflict(t *testing.T) {
	st, ctx := openTestStore(t)
	first, err := st.Create(ctx, CreateInput{Title: "Original title", Kind: "task", RequestKey: "key-1"})
	require.NoError(t, err)

	_, err = st.Create(ctx, CreateInput{Title: "Different title", Kind: "task", RequestKey: "key-1"})
	var conflict *ErrRequestKeyConflict
	require.ErrorAs(t, err, &conflict)

	_, err = st.Create(ctx, CreateInput{Title: "Original title", Kind: "bug", RequestKey: "key-1"})
	require.ErrorAs(t, err, &conflict)

	again, err := st.Create(ctx, CreateInput{Title: "Original title", Kind: "task", RequestKey: "key-1"})
	require.NoError(t, err)
	assert.Equal(t, first.ID, again.ID)

	list, err := st.List(ctx, "")
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "Original title", list[0].Title)
}

func TestFieldLengthBounds(t *testing.T) {
	st, ctx := openTestStore(t)

	_, err := st.Create(ctx, CreateInput{Title: "Body", Body: strings.Repeat("a", 64001)})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "body is too long")
	assert.True(t, IsValidation(err))

	_, err = st.Create(ctx, CreateInput{Title: "Acceptance", Acceptance: strings.Repeat("a", 32001)})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "acceptance is too long")

	iss, err := st.Create(ctx, CreateInput{
		Title:      "Bounds",
		Body:       strings.Repeat("a", 64000),
		Acceptance: strings.Repeat("b", 32000),
	})
	require.NoError(t, err)

	_, err = st.AddComment(ctx, iss.ID, CommentInput{Body: strings.Repeat("c", 32001)})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "comment body is too long")

	_, err = st.AddComment(ctx, iss.ID, CommentInput{Body: strings.Repeat("c", 32000)})
	require.NoError(t, err)

	big := strings.Repeat("d", 64001)
	_, err = st.Update(ctx, iss.ID, UpdateInput{Body: &big})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "body is too long")
}

func TestImportRecordsRollsBackOnFailure(t *testing.T) {
	st, ctx := openTestStore(t)
	_, err := st.DB.ExecContext(ctx, `
		CREATE TRIGGER fail_second BEFORE INSERT ON issues
		WHEN NEW.id = 'f-22222222' BEGIN SELECT RAISE(ABORT, 'boom'); END;
	`)
	require.NoError(t, err)

	recs := []Record{
		{ExportIssue: ExportIssue{ID: "f-11111111", Title: "First", Status: "open", Priority: 2, Kind: "task",
			CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-01T00:00:00Z"}},
		{ExportIssue: ExportIssue{ID: "f-22222222", Title: "Second", Status: "open", Priority: 2, Kind: "task",
			CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-01T00:00:00Z"}},
	}
	_, err = st.ImportRecords(ctx, recs)
	require.Error(t, err)

	var n int
	require.NoError(t, st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM issues`).Scan(&n))
	assert.Equal(t, 0, n, "failed import must roll back earlier issue inserts")
}

func TestImportCommentCountsAndMutableMerge(t *testing.T) {
	st, ctx := openTestStore(t)
	rec := Record{
		ExportIssue: ExportIssue{ID: "f-12345678", Title: "Issue", Status: "open", Priority: 2, Kind: "task",
			CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-01T00:00:00Z"},
		Comments: []Comment{{
			ID: "c-12345678", IssueID: "f-12345678", Body: "hello", CreatedAt: "2026-01-01T00:00:00Z",
		}},
	}
	res, err := st.ImportRecords(ctx, []Record{rec})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Comments)
	assert.Equal(t, 0, res.CommentsPresent)
	assert.Equal(t, 0, res.Notes)
	assert.Equal(t, 0, res.NotesPresent)

	rec.Comments[0].SteerStatus = "read"
	rec.Comments[0].DeliveryMode = "steer_active"
	res, err = st.ImportRecords(ctx, []Record{rec})
	require.NoError(t, err)
	assert.Equal(t, 0, res.Comments)
	assert.Equal(t, 1, res.CommentsPresent)
	assert.Equal(t, 0, res.Notes)
	assert.Equal(t, 0, res.NotesPresent)

	comments, err := st.ListComments(ctx, "f-12345678")
	require.NoError(t, err)
	require.Len(t, comments, 1)
	assert.Equal(t, "read", comments[0].SteerStatus)
	assert.Equal(t, "steer_active", comments[0].DeliveryMode)
}

func TestImportEnforcesDepCycleAndPreservesUpdatedAt(t *testing.T) {
	st, ctx := openTestStore(t)
	const updatedAt = "2026-02-03T04:05:06Z"
	recs := []Record{
		{
			ExportIssue: ExportIssue{ID: "f-11111111", Title: "A", Status: "open", Priority: 2, Kind: "task",
				CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: updatedAt},
			Deps: []Dep{{BlockerID: "f-22222222", BlockedID: "f-11111111", Kind: "blocks"}},
		},
		{
			ExportIssue: ExportIssue{ID: "f-22222222", Title: "B", Status: "open", Priority: 2, Kind: "task",
				CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-01T00:00:00Z"},
			Deps: []Dep{{BlockerID: "f-11111111", BlockedID: "f-22222222", Kind: "blocks"}},
		},
	}
	_, err := st.ImportRecords(ctx, recs)
	require.NoError(t, err)

	gotA, err := st.Get(ctx, "f-11111111")
	require.NoError(t, err)
	assert.Equal(t, "blocked", gotA.Status)
	assert.Equal(t, updatedAt, gotA.UpdatedAt, "import blocking must not overwrite updated_at")

	deps, err := st.IssueDeps(ctx)
	require.NoError(t, err)
	require.Len(t, deps, 1, "cyclic imported blocks edge must be rejected")
}

func TestExportSnapshotAtomicAndPropagatesCommentErrors(t *testing.T) {
	st, ctx := openTestStore(t)
	iss, err := st.Create(ctx, CreateInput{Title: "Snapshot", Kind: "task"})
	require.NoError(t, err)
	_, err = st.AddComment(ctx, iss.ID, CommentInput{Body: "a comment"})
	require.NoError(t, err)

	n, err := st.ExportIssues(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	snapshotPath := st.ExportPath()
	before, err := os.ReadFile(snapshotPath)
	require.NoError(t, err)
	entries, err := os.ReadDir(filepath.Dir(snapshotPath))
	require.NoError(t, err)
	for _, e := range entries {
		assert.NotContains(t, e.Name(), ".tmp", "temp snapshot must be renamed away")
	}

	// Break the comments table so ListComments fails; export must propagate the
	// error and leave the existing snapshot untouched.
	_, err = st.DB.ExecContext(ctx, `DROP TABLE issue_comments`)
	require.NoError(t, err)
	_, err = st.DB.ExecContext(ctx, `CREATE VIEW issue_comments AS SELECT 'x' AS id`)
	require.NoError(t, err)

	_, err = st.ExportIssues(ctx)
	require.Error(t, err)

	after, err := os.ReadFile(snapshotPath)
	require.NoError(t, err)
	assert.Equal(t, before, after, "failed export must not truncate the live snapshot")

	_, err = st.Show(ctx, iss.ID)
	require.Error(t, err, "Show must propagate ListComments errors")
}

func TestImportFileAcceptsLinesOverOneMiB(t *testing.T) {
	st, ctx := openTestStore(t)
	bigBody := strings.Repeat("x", 2*1024*1024)
	rec := Record{ExportIssue: ExportIssue{
		ID: "f-12345678", Title: "Big", Body: bigBody, Status: "open", Priority: 2, Kind: "task",
		CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-01T00:00:00Z",
	}}
	raw, err := json.Marshal(rec)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "big.jsonl")
	require.NoError(t, os.WriteFile(path, append(raw, '\n'), 0o644))

	res, err := st.ImportFile(ctx, path)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Issues)
	got, err := st.Get(ctx, "f-12345678")
	require.NoError(t, err)
	assert.Equal(t, len(bigBody), len(got.Body))
}

func TestRemoveDepReopensBlockedTransactionally(t *testing.T) {
	st, ctx := openTestStore(t)
	blocker, err := st.Create(ctx, CreateInput{Title: "Blocker", Kind: "task"})
	require.NoError(t, err)
	blocked, err := st.Create(ctx, CreateInput{Title: "Blocked", Kind: "task"})
	require.NoError(t, err)
	_, err = st.Dep(ctx, blocked.ID, blocker.ID, "blocks")
	require.NoError(t, err)

	// Failure after delete must roll back the edge removal.
	_, err = st.DB.ExecContext(ctx, `
		CREATE TRIGGER fail_unblock BEFORE UPDATE ON issues
		WHEN NEW.id = '`+blocked.ID+`' AND NEW.status = 'open'
		BEGIN SELECT RAISE(ABORT, 'boom'); END;
	`)
	require.NoError(t, err)
	_, err = st.RemoveDep(ctx, blocked.ID, blocker.ID, "blocks")
	require.Error(t, err)
	deps, err := st.IssueDeps(ctx)
	require.NoError(t, err)
	require.Len(t, deps, 1)

	_, err = st.DB.ExecContext(ctx, `DROP TRIGGER fail_unblock`)
	require.NoError(t, err)

	res, err := st.RemoveDep(ctx, blocked.ID, blocker.ID, "blocks")
	require.NoError(t, err)
	assert.Equal(t, "open", res.Issue.Status)
	deps, err = st.IssueDeps(ctx)
	require.NoError(t, err)
	assert.Empty(t, deps)

	_, err = st.RemoveDep(ctx, blocked.ID, blocker.ID, "blocks")
	var notFound *ErrDepNotFound
	require.ErrorAs(t, err, &notFound)
}

func TestIssueRefDepKindAndShowTextSections(t *testing.T) {
	st, ctx := openTestStore(t)
	blocker, err := st.Create(ctx, CreateInput{Title: "Blocker", Kind: "task"})
	require.NoError(t, err)
	blocked, err := st.Create(ctx, CreateInput{Title: "Blocked", Kind: "task"})
	require.NoError(t, err)
	related, err := st.Create(ctx, CreateInput{Title: "Related", Kind: "task"})
	require.NoError(t, err)

	_, err = st.Dep(ctx, blocked.ID, blocker.ID, "blocks")
	require.NoError(t, err)
	_, err = st.Dep(ctx, blocked.ID, related.ID, "relates")
	require.NoError(t, err)
	_, err = st.Claim(ctx, blocker.ID, "alice")
	require.NoError(t, err)
	_, err = st.AddComment(ctx, blocker.ID, CommentInput{Body: "hello comment"})
	require.NoError(t, err)
	_, err = st.CloseIssueBy(ctx, blocker.ID, "done", "alice", false)
	require.NoError(t, err)

	shownBlocked, err := st.Show(ctx, blocked.ID)
	require.NoError(t, err)
	require.Len(t, shownBlocked.Blockers, 2)
	kinds := map[string]string{}
	for _, ref := range shownBlocked.Blockers {
		kinds[ref.ID] = ref.DepKind
	}
	assert.Equal(t, "blocks", kinds[blocker.ID])
	assert.Equal(t, "relates", kinds[related.ID])

	shownBlocker, err := st.Show(ctx, blocker.ID)
	require.NoError(t, err)
	var sb strings.Builder
	PrintShowText(&sb, shownBlocker)
	out := sb.String()
	assert.Contains(t, out, "Assignee: alice")
	assert.Contains(t, out, "StartedAt: ")
	assert.Contains(t, out, "ClosedAt: ")
	assert.Contains(t, out, "Comments:")
	assert.Contains(t, out, "hello comment")

	var sbBlocked strings.Builder
	PrintShowText(&sbBlocked, shownBlocked)
	blockedOut := sbBlocked.String()
	idxBlockedBy := strings.Index(blockedOut, "Blocked by:")
	idxBlocks := strings.Index(blockedOut, "Blocks:")
	idxRelates := strings.Index(blockedOut, "Relates:")
	require.True(t, idxBlockedBy >= 0 && idxBlocks > idxBlockedBy && idxRelates > idxBlocks)
	blockedBySection := blockedOut[idxBlockedBy:idxBlocks]
	relatesSection := blockedOut[idxRelates:]
	assert.Contains(t, blockedBySection, blocker.ID)
	assert.NotContains(t, blockedBySection, related.ID)
	assert.Contains(t, relatesSection, related.ID)
}

func TestAssignAndCommentDelivery(t *testing.T) {
	st, ctx := openTestStore(t)
	iss, err := st.Create(ctx, CreateInput{Title: "Delivery", Kind: "task"})
	require.NoError(t, err)

	assigned, err := st.Assign(ctx, iss.ID, "agent", "bot", "human")
	require.NoError(t, err)
	require.NotNil(t, assigned.Assignee)
	assert.Equal(t, "bot", *assigned.Assignee)
	assert.Equal(t, "agent", assigned.AssigneeType)

	cleared, err := st.Assign(ctx, iss.ID, "agent", "", "human")
	require.NoError(t, err)
	assert.Nil(t, cleared.Assignee)
	assert.Empty(t, cleared.AssigneeType)

	c, err := st.AddComment(ctx, iss.ID, CommentInput{Body: "steer me", DeliveryMode: "steer_active"})
	require.NoError(t, err)
	assert.Equal(t, "steer_active", c.DeliveryMode)
	comments, err := st.ListComments(ctx, iss.ID)
	require.NoError(t, err)
	require.Len(t, comments, 1)
	assert.Equal(t, "steer_active", comments[0].DeliveryMode)

	_, err = st.AddComment(ctx, iss.ID, CommentInput{Body: "bad", DeliveryMode: "sideways"})
	require.Error(t, err)
	assert.True(t, IsValidation(err))
}

func TestNoteAndAddCommentAtomicOnFailure(t *testing.T) {
	st, ctx := openTestStore(t)
	iss, err := st.Create(ctx, CreateInput{Title: "Atomic", Kind: "task"})
	require.NoError(t, err)
	_, err = st.DB.ExecContext(ctx, `
		CREATE TRIGGER fail_touch BEFORE UPDATE OF updated_at ON issues
		BEGIN SELECT RAISE(ABORT, 'boom'); END;
	`)
	require.NoError(t, err)

	_, err = st.Note(ctx, iss.ID, "note body")
	require.Error(t, err)
	notes, err := st.IssueNotes(ctx, iss.ID)
	require.NoError(t, err)
	assert.Empty(t, notes, "failed note must not leave an orphan note row")

	_, err = st.AddComment(ctx, iss.ID, CommentInput{Body: "comment body"})
	require.Error(t, err)
	comments, err := st.ListComments(ctx, iss.ID)
	require.NoError(t, err)
	assert.Empty(t, comments, "failed comment must not leave an orphan comment row")
}

func TestUnassignedActiveIssueCanTransitionAndClose(t *testing.T) {
	st, ctx := openTestStore(t)
	iss, err := st.Create(ctx, CreateInput{Title: "Unassigned active", Kind: "task"})
	require.NoError(t, err)
	_, err = st.Transition(ctx, iss.ID, "active", "alice", "started", false)
	require.NoError(t, err)

	// Clear the assignee to model create --status active / move active without an assignee.
	_, err = st.DB.ExecContext(ctx, `UPDATE issues SET assignee = NULL, assignee_type = '' WHERE id = ?`, iss.ID)
	require.NoError(t, err)

	closed, err := st.CloseIssueBy(ctx, iss.ID, "done", "bob", false)
	require.NoError(t, err)
	assert.Equal(t, "done", closed.Issue.Status)
}

func TestCloseIssueByTerminalCheckRunsInsideTransaction(t *testing.T) {
	st, ctx := openTestStore(t)
	iss, err := st.Create(ctx, CreateInput{Title: "Cancelled", Kind: "task"})
	require.NoError(t, err)
	_, err = st.Transition(ctx, iss.ID, "cancelled", "human", "won't fix", false)
	require.NoError(t, err)
	before, err := st.IssueNotes(ctx, iss.ID)
	require.NoError(t, err)

	_, err = st.CloseIssueBy(ctx, iss.ID, "should not be written", "human", true)
	var statusErr *ErrIssueStatus
	require.ErrorAs(t, err, &statusErr)
	assert.Equal(t, "cancelled", statusErr.Status)

	after, err := st.IssueNotes(ctx, iss.ID)
	require.NoError(t, err)
	assert.Len(t, after, len(before), "terminal rejection must not insert an audit note")
}

func TestUnclaimRollsBackOnUpdateFailure(t *testing.T) {
	st, ctx := openTestStore(t)
	iss, err := st.Create(ctx, CreateInput{Title: "Unclaim atomic", Kind: "task"})
	require.NoError(t, err)
	_, err = st.Claim(ctx, iss.ID, "alice")
	require.NoError(t, err)
	_, err = st.DB.ExecContext(ctx, `
		CREATE TRIGGER fail_unclaim BEFORE UPDATE ON issues
		WHEN NEW.id = '`+iss.ID+`' AND NEW.status = 'open'
		BEGIN SELECT RAISE(ABORT, 'boom'); END;
	`)
	require.NoError(t, err)

	_, err = st.Unclaim(ctx, iss.ID, "alice", false)
	require.Error(t, err)
	got, err := st.Get(ctx, iss.ID)
	require.NoError(t, err)
	assert.Equal(t, "active", got.Status)
	require.NotNil(t, got.Assignee)
	assert.Equal(t, "alice", *got.Assignee)
}

func TestClaimClearsStaleAssigneeType(t *testing.T) {
	st, ctx := openTestStore(t)
	iss, err := st.Create(ctx, CreateInput{
		Title: "Stale type", Kind: "task", Assignee: "old", AssigneeType: "agent",
	})
	require.NoError(t, err)
	_, err = st.DB.ExecContext(ctx,
		`UPDATE issues SET status = 'open', assignee = NULL, assignee_type = 'squad' WHERE id = ?`, iss.ID)
	require.NoError(t, err)

	claimed, err := st.Claim(ctx, iss.ID, "new")
	require.NoError(t, err)
	require.NotNil(t, claimed.Assignee)
	assert.Equal(t, "new", *claimed.Assignee)
	assert.Empty(t, claimed.AssigneeType, "claim must not leave a stale assignee_type behind")
}

func TestRelatesSectionDeduplicatesBidirectionalLinks(t *testing.T) {
	st, ctx := openTestStore(t)
	a, err := st.Create(ctx, CreateInput{Title: "A", Kind: "task"})
	require.NoError(t, err)
	b, err := st.Create(ctx, CreateInput{Title: "B", Kind: "task"})
	require.NoError(t, err)
	_, err = st.Dep(ctx, a.ID, b.ID, "relates")
	require.NoError(t, err)
	_, err = st.Dep(ctx, b.ID, a.ID, "relates")
	require.NoError(t, err)

	shown, err := st.Show(ctx, a.ID)
	require.NoError(t, err)
	var sb strings.Builder
	PrintShowText(&sb, shown)
	out := sb.String()
	idx := strings.Index(out, "Relates:")
	require.GreaterOrEqual(t, idx, 0)
	assert.Equal(t, 1, strings.Count(out[idx:], b.ID), "bidirectional relates should print once")
}

func TestNoteTooLongIsValidationError(t *testing.T) {
	st, ctx := openTestStore(t)
	iss, err := st.Create(ctx, CreateInput{Title: "Notes", Kind: "task"})
	require.NoError(t, err)
	_, err = st.Note(ctx, iss.ID, strings.Repeat("n", 8001))
	require.Error(t, err)
	assert.True(t, IsValidation(err))
	var tooLong *ErrNoteTooLong
	assert.ErrorAs(t, err, &tooLong)
}

func TestImportSelfRelatesSkipped(t *testing.T) {
	st, ctx := openTestStore(t)
	rec := Record{
		ExportIssue: ExportIssue{ID: "f-12345678", Title: "Self", Status: "open", Priority: 2, Kind: "task",
			CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-01T00:00:00Z"},
		Deps: []Dep{{BlockerID: "f-12345678", BlockedID: "f-12345678", Kind: "relates"}},
	}
	res, err := st.ImportRecords(ctx, []Record{rec})
	require.NoError(t, err)
	assert.Equal(t, 0, res.Deps)
	deps, err := st.IssueDeps(ctx)
	require.NoError(t, err)
	assert.Empty(t, deps)
}

func TestImportNoteQueryErrorsPropagate(t *testing.T) {
	st, ctx := openTestStore(t)
	_, err := st.DB.ExecContext(ctx, `DROP TABLE issue_notes`)
	require.NoError(t, err)
	rec := Record{
		ExportIssue: ExportIssue{ID: "f-12345678", Title: "Issue", Status: "open", Priority: 2, Kind: "task",
			CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-01T00:00:00Z"},
		Notes: []Note{{ID: "n-12345678", Body: "body"}},
	}
	_, err = st.ImportRecords(ctx, []Record{rec})
	require.Error(t, err)
}

func TestImportAssigneeColumnsAndMonotonicSteerStatus(t *testing.T) {
	st, ctx := openTestStore(t)
	rec := Record{
		ExportIssue: ExportIssue{ID: "f-12345678", Title: "Issue", Status: "open", Priority: 2, Kind: "task",
			AssigneeType: "agent", CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-01T00:00:00Z"},
		Comments: []Comment{{
			ID: "c-12345678", IssueID: "f-12345678", Body: "hello", SteerStatus: "read",
			CreatedAt: "2026-01-01T00:00:00Z",
		}},
	}
	_, err := st.ImportRecords(ctx, []Record{rec})
	require.NoError(t, err)

	got, err := st.Get(ctx, "f-12345678")
	require.NoError(t, err)
	assert.Nil(t, got.Assignee)
	assert.Empty(t, got.AssigneeType, "import with no assignee must not keep a stray assignee_type")

	rec.Comments[0].SteerStatus = "queued"
	_, err = st.ImportRecords(ctx, []Record{rec})
	require.NoError(t, err)
	comments, err := st.ListComments(ctx, "f-12345678")
	require.NoError(t, err)
	require.Len(t, comments, 1)
	assert.Equal(t, "read", comments[0].SteerStatus, "older steer status must not regress a progressed comment")

	rec.Comments[0].SteerStatus = "delivered"
	_, err = st.ImportRecords(ctx, []Record{rec})
	require.NoError(t, err)
	comments, err = st.ListComments(ctx, "f-12345678")
	require.NoError(t, err)
	assert.Equal(t, "read", comments[0].SteerStatus)
}
