package issuestore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// No CGO gate here: the SQLite store works in every build, which is the
// point of cli-x3a (issue CRUD with no SQLite dependency).

func openTestStore(t *testing.T) (*Store, context.Context) {
	t.Helper()
	ctx := context.Background()
	st, err := Open(ctx, t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { closeQuiet(st) })
	return st, ctx
}

func TestCreateRejectsEmptyTitle(t *testing.T) {
	st, ctx := openTestStore(t)
	_, err := st.Create(ctx, CreateInput{Title: "   ", Kind: "task"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "title is required")
}

// TestCreateWithRequestKeyIsIdempotent: a retried chat create with the same
// request key resolves to the same deterministic f- id and never adds a second
// issue, while a different key stays a distinct ticket.
func TestCreateWithRequestKeyIsIdempotent(t *testing.T) {
	st, ctx := openTestStore(t)

	first, err := st.Create(ctx, CreateInput{Title: "Step one", RequestKey: "session/msg/step-one"})
	require.NoError(t, err)
	assert.Regexp(t, `^f-[0-9a-f]{20}$`, first.ID)

	again, err := st.Create(ctx, CreateInput{Title: "Step one", RequestKey: "session/msg/step-one"})
	require.NoError(t, err)
	assert.Equal(t, first.ID, again.ID)

	other, err := st.Create(ctx, CreateInput{Title: "Step one", RequestKey: "session/msg/step-two"})
	require.NoError(t, err)
	assert.NotEqual(t, first.ID, other.ID)

	list, err := st.List(ctx, "")
	require.NoError(t, err)
	assert.Len(t, list, 2)
}

func TestCreateDefaultPriority(t *testing.T) {
	st, ctx := openTestStore(t)
	iss, err := st.Create(ctx, CreateInput{Title: "Default priority", Kind: "task"})
	require.NoError(t, err)
	assert.Equal(t, 2, iss.Priority)
}

func TestOpenListCreateShow(t *testing.T) {
	st, ctx := openTestStore(t)

	list, err := st.List(ctx, "")
	require.NoError(t, err)
	assert.Empty(t, list)

	p2 := 2
	iss, err := st.Create(ctx, CreateInput{
		Title: "Add issue store", Acceptance: "list works", Priority: &p2, Kind: "task",
	})
	require.NoError(t, err)
	assert.True(t, iss.Ready)
	assert.Regexp(t, `^f-[0-9a-f]{8,32}$`, iss.ID)

	list, err = st.List(ctx, "")
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.True(t, list[0].Ready)

	shown, err := st.Show(ctx, iss.ID)
	require.NoError(t, err)
	assert.Equal(t, iss.Title, shown.Title)
	assert.Empty(t, shown.Blockers)

	// Schema 001+002+003+005 applied: meta + seq + workflow + assignee/stage/comments present.
	var ver string
	require.NoError(t, st.DB.QueryRowContext(ctx, `SELECT value FROM meta WHERE name='schema_version'`).Scan(&ver))
	assert.Equal(t, "5", ver)
	var seqName string
	require.NoError(t, st.DB.QueryRowContext(ctx,
		`SELECT name FROM pragma_table_info('issue_notes') WHERE name='seq'`).Scan(&seqName))
	assert.Equal(t, "seq", seqName)
}

func TestReadyClaimCloseDepNote(t *testing.T) {
	st, ctx := openTestStore(t)

	p2, p1 := 2, 1
	blocker, err := st.Create(ctx, CreateInput{Title: "Blocker", Priority: &p2, Kind: "task"})
	require.NoError(t, err)
	blocked, err := st.Create(ctx, CreateInput{Title: "Blocked", Priority: &p1, Kind: "bug"})
	require.NoError(t, err)

	ready, err := st.Ready(ctx)
	require.NoError(t, err)
	require.Len(t, ready, 2)

	dep, err := st.Dep(ctx, blocked.ID, blocker.ID, "blocks")
	require.NoError(t, err)
	assert.Equal(t, "blocked", dep.Issue.Status)
	assert.False(t, dep.Issue.Ready)

	ready, err = st.Ready(ctx)
	require.NoError(t, err)
	require.Len(t, ready, 1)
	assert.Equal(t, blocker.ID, ready[0].ID)

	_, err = st.Claim(ctx, blocked.ID, "agent")
	var blk *ErrIssueBlocked
	require.ErrorAs(t, err, &blk)
	assert.Equal(t, blocker.ID, blk.BlockerID)

	claimed, err := st.Claim(ctx, blocker.ID, "agent")
	require.NoError(t, err)
	assert.Equal(t, "active", claimed.Status)

	p3 := 3
	relates, err := st.Create(ctx, CreateInput{Title: "Related", Priority: &p3, Kind: "task"})
	require.NoError(t, err)
	_, err = st.Dep(ctx, relates.ID, blocked.ID, "relates")
	require.NoError(t, err)
	ready, err = st.Ready(ctx)
	require.NoError(t, err)
	require.Len(t, ready, 1)
	assert.Equal(t, relates.ID, ready[0].ID)

	res, err := st.CloseIssueBy(ctx, blocker.ID, "done", "agent", false)
	require.NoError(t, err)
	assert.Equal(t, "done", res.Issue.Status)
	assert.NotEmpty(t, res.NoteID)

	unblocked, err := st.Get(ctx, blocked.ID)
	require.NoError(t, err)
	assert.Equal(t, "open", unblocked.Status)
	assert.True(t, unblocked.Ready)

	note, err := st.Note(ctx, blocked.ID, "progress")
	require.NoError(t, err)
	assert.Regexp(t, `^n-[0-9a-f]{8,32}$`, note.ID)

	shown, err := st.Show(ctx, blocked.ID)
	require.NoError(t, err)
	require.Len(t, shown.Notes, 1)
	assert.Equal(t, "progress", shown.Notes[0].Body)

	blockerShown, err := st.Show(ctx, blocker.ID)
	require.NoError(t, err)
	require.Len(t, blockerShown.Notes, 1)
	assert.Equal(t, "done", blockerShown.Notes[0].Body)
}

func TestClaimUnclaimCycle(t *testing.T) {
	st, ctx := openTestStore(t)
	p2 := 2
	iss, err := st.Create(ctx, CreateInput{Title: "Cycle", Priority: &p2, Kind: "task"})
	require.NoError(t, err)

	claimed, err := st.Claim(ctx, iss.ID, "agent")
	require.NoError(t, err)
	assert.Equal(t, "active", claimed.Status)

	_, err = st.Unclaim(ctx, iss.ID, "other", false)
	var notAssignee *ErrNotAssignee
	require.ErrorAs(t, err, &notAssignee)

	back, err := st.Unclaim(ctx, iss.ID, "agent", false)
	require.NoError(t, err)
	assert.Equal(t, "open", back.Status)
	assert.True(t, back.Ready)
}

func TestCloseByAssignee(t *testing.T) {
	st, ctx := openTestStore(t)
	p2 := 2
	iss, err := st.Create(ctx, CreateInput{Title: "Guard", Priority: &p2, Kind: "task"})
	require.NoError(t, err)
	_, err = st.Claim(ctx, iss.ID, "alice")
	require.NoError(t, err)
	_, err = st.CloseIssueBy(ctx, iss.ID, "x", "bob", false)
	require.Error(t, err)
	res, err := st.CloseIssueBy(ctx, iss.ID, "ok", "bob", true)
	require.NoError(t, err)
	assert.Equal(t, "done", res.Issue.Status)
}

func TestHistoryCurrentRow(t *testing.T) {
	st, ctx := openTestStore(t)
	p2 := 2
	iss, err := st.Create(ctx, CreateInput{Title: "Hist", Priority: &p2, Kind: "task"})
	require.NoError(t, err)

	hist, err := st.History(ctx, iss.ID)
	require.NoError(t, err)
	assert.Equal(t, "issues", hist.Table)
	require.Len(t, hist.Versions, 1)
	assert.Equal(t, "Hist", hist.Versions[0]["title"])

	note, err := st.Note(ctx, iss.ID, "hello")
	require.NoError(t, err)
	nhist, err := st.History(ctx, note.ID)
	require.NoError(t, err)
	assert.Equal(t, "issue_notes", nhist.Table)

	_, err = st.History(ctx, "o-bad00001")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "expects f- or n-")
}

func TestReopenPersists(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	st, err := Open(ctx, dir)
	require.NoError(t, err)
	p2 := 2
	iss, err := st.Create(ctx, CreateInput{Title: "Persist", Priority: &p2, Kind: "task"})
	require.NoError(t, err)
	require.NoError(t, st.Close())

	st2, err := Open(ctx, dir)
	require.NoError(t, err)
	defer closeQuiet(st2)
	got, err := st2.Get(ctx, iss.ID)
	require.NoError(t, err)
	assert.Equal(t, "Persist", got.Title)
}

func TestDepMultipleBlockersDiamondAndCycle(t *testing.T) {
	st, ctx := openTestStore(t)
	p2 := 2

	e, err := st.Create(ctx, CreateInput{Title: "Epic", Priority: &p2, Kind: "epic"})
	require.NoError(t, err)
	a, err := st.Create(ctx, CreateInput{Title: "A", Priority: &p2, Kind: "task"})
	require.NoError(t, err)
	b, err := st.Create(ctx, CreateInput{Title: "B", Priority: &p2, Kind: "task"})
	require.NoError(t, err)
	c, err := st.Create(ctx, CreateInput{Title: "C", Priority: &p2, Kind: "task"})
	require.NoError(t, err)

	// Multiple blockers on the same issue must not deadlock on MaxOpenConns(1).
	_, err = st.Dep(ctx, e.ID, a.ID, "blocks")
	require.NoError(t, err)
	_, err = st.Dep(ctx, e.ID, b.ID, "blocks")
	require.NoError(t, err)

	// Diamond DAG (E <- A, E <- B, B <- A) must not false-positive as a cycle.
	_, err = st.Dep(ctx, b.ID, a.ID, "blocks")
	require.NoError(t, err)

	// Adding another blocker onto E after diamond links must also succeed.
	_, err = st.Dep(ctx, e.ID, c.ID, "blocks")
	require.NoError(t, err)

	// Real 2-hop cycle (c1 <- c2, c2 <- c3, c3 <- c1) must return *ErrDepCycle.
	c1, err := st.Create(ctx, CreateInput{Title: "C1", Priority: &p2, Kind: "task"})
	require.NoError(t, err)
	c2, err := st.Create(ctx, CreateInput{Title: "C2", Priority: &p2, Kind: "task"})
	require.NoError(t, err)
	c3, err := st.Create(ctx, CreateInput{Title: "C3", Priority: &p2, Kind: "task"})
	require.NoError(t, err)
	_, err = st.Dep(ctx, c1.ID, c2.ID, "blocks")
	require.NoError(t, err)
	_, err = st.Dep(ctx, c2.ID, c3.ID, "blocks")
	require.NoError(t, err)
	_, err = st.Dep(ctx, c3.ID, c1.ID, "blocks")
	var cycleErr *ErrDepCycle
	require.ErrorAs(t, err, &cycleErr)
}
