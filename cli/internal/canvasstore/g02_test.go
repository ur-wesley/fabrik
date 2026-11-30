package canvasstore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupBoard(t *testing.T) (context.Context, Board) {
	t.Helper()
	useTempCanvas(t)
	ctx := context.Background()
	p, err := CreateProject(ctx, "Canvas G02", "")
	require.NoError(t, err)
	b, err := CreateBoard(ctx, p.ID, "Board A")
	require.NoError(t, err)
	return ctx, b
}

func TestBoardsCRUDRoundtrip(t *testing.T) {
	ctx, b := setupBoard(t)
	assert.True(t, len(b.ID) > 3 && b.ID[:3] == "cb-")

	got, err := GetBoard(ctx, b.ID)
	require.NoError(t, err)
	assert.Equal(t, "Board A", got.Title)

	renamed, err := RenameBoard(ctx, b.ID, "Board B")
	require.NoError(t, err)
	assert.Equal(t, "Board B", renamed.Title)

	touched, err := TouchBoard(ctx, b.ID)
	require.NoError(t, err)
	assert.Equal(t, b.ID, touched.ID)

	list, err := ListBoards(ctx, got.ProjectID)
	require.NoError(t, err)
	require.Len(t, list, 1)

	require.NoError(t, DeleteBoard(ctx, b.ID))
	_, err = GetBoard(ctx, b.ID)
	require.Error(t, err)

	_, err = CreateBoard(ctx, "missing-project", "X")
	require.Error(t, err)
	require.Error(t, DeleteBoard(ctx, "missing"))
}

func TestBranchesCRUDRoundtrip(t *testing.T) {
	ctx, b := setupBoard(t)

	root, err := CreateBranch(ctx, b.ID, "root", "", "")
	require.NoError(t, err)
	assert.Equal(t, BranchStatusDraft, root.Status)
	assert.Nil(t, root.ParentBranchID)

	child, err := CreateBranch(ctx, b.ID, "child", root.ID, "candidate")
	require.NoError(t, err)
	require.NotNil(t, child.ParentBranchID)
	assert.Equal(t, root.ID, *child.ParentBranchID)

	got, err := GetBranch(ctx, child.ID)
	require.NoError(t, err)
	assert.Equal(t, "candidate", got.Status)

	updated, err := UpdateBranch(ctx, child.ID, "child v2", "promoted", "looks good")
	require.NoError(t, err)
	assert.Equal(t, "child v2", updated.Name)
	assert.Equal(t, "promoted", updated.Status)
	assert.Equal(t, "looks good", updated.CommitRationale)

	list, err := ListBranches(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, list, 2)

	set, err := SetBranchStatus(ctx, root.ID, "archived")
	require.NoError(t, err)
	assert.Equal(t, "archived", set.Status)

	require.NoError(t, DeleteBranch(ctx, child.ID))
	_, err = GetBranch(ctx, child.ID)
	require.Error(t, err)

	_, err = CreateBranch(ctx, b.ID, "bad", "", "nope")
	require.Error(t, err)
	_, err = CreateBranch(ctx, b.ID, "bad", "missing", "")
	require.Error(t, err)
	_, err = SetBranchStatus(ctx, root.ID, "nope")
	require.Error(t, err)
}

func TestThoughtsKindValidation(t *testing.T) {
	for _, k := range []string{"idea", "decision", "feature", "todo-draft", "", "  Idea "} {
		got, err := NormalizeThoughtKind(k)
		require.NoError(t, err, "kind %q", k)
		assert.NotEmpty(t, got)
	}
	for _, k := range []string{"open", "active", "done", "OPEN", "bogus"} {
		_, err := NormalizeThoughtKind(k)
		require.Error(t, err, "kind %q must be rejected", k)
	}
	_, err := NormalizeEdgeKind("bogus")
	require.Error(t, err)
	_, err = NormalizeBranchStatus("bogus")
	require.Error(t, err)
	for _, p := range []string{"opencode", "cursor", "antigravity", "Claude"} {
		got, perr := NormalizeACPProvider(p)
		require.NoError(t, perr)
		assert.NotEmpty(t, got)
	}
	_, err = NormalizeACPProvider("bogus")
	require.Error(t, err)
}

func TestThoughtsLayoutEdgesRoundtrip(t *testing.T) {
	ctx, b := setupBoard(t)
	br, err := CreateBranch(ctx, b.ID, "root", "", "")
	require.NoError(t, err)

	a, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "idea", Title: "A", Body: "alpha"})
	require.NoError(t, err)
	assert.Equal(t, "idea", a.Kind)
	assert.Nil(t, a.BranchID)

	bt, err := CreateThought(ctx, b.ID, ThoughtInput{BranchID: br.ID, Kind: "feature", Title: "B", Body: "beta"})
	require.NoError(t, err)
	require.NotNil(t, bt.BranchID)

	// Rejected kinds never reach the DB.
	_, err = CreateThought(ctx, b.ID, ThoughtInput{Kind: "done", Title: "X"})
	require.Error(t, err)
	_, err = CreateThought(ctx, b.ID, ThoughtInput{Kind: "open", Title: "X"})
	require.Error(t, err)

	got, err := GetThought(ctx, a.ID)
	require.NoError(t, err)
	assert.Equal(t, "A", got.Title)

	upd, err := UpdateThought(ctx, a.ID, ThoughtInput{Kind: "decision", Title: "A2", Body: "alpha2"})
	require.NoError(t, err)
	assert.Equal(t, "decision", upd.Kind)
	assert.Equal(t, "A2", upd.Title)

	moved, err := MoveThoughtToBranch(ctx, a.ID, br.ID)
	require.NoError(t, err)
	require.NotNil(t, moved.BranchID)

	byBranch, err := ListThoughtsByBranch(ctx, b.ID, br.ID)
	require.NoError(t, err)
	require.Len(t, byBranch, 2)

	linked, err := LinkThoughtIssue(ctx, a.ID, "f-123", "repo")
	require.NoError(t, err)
	require.NotNil(t, linked.IssueID)
	assert.Equal(t, "f-123", *linked.IssueID)

	// Layout: moves never rewrite thought content.
	pos, err := SetPosition(ctx, a.ID, 10.5, 20.25)
	require.NoError(t, err)
	assert.Equal(t, 10.5, pos.X)

	gotPos, err := GetPosition(ctx, a.ID)
	require.NoError(t, err)
	assert.Equal(t, 20.25, gotPos.Y)

	before, err := GetThought(ctx, a.ID)
	require.NoError(t, err)
	_, err = SetPosition(ctx, a.ID, 99, 99)
	require.NoError(t, err)
	after, err := GetThought(ctx, a.ID)
	require.NoError(t, err)
	assert.Equal(t, before.Title, after.Title)
	assert.Equal(t, before.Body, after.Body)
	assert.Equal(t, before.UpdatedAt, after.UpdatedAt, "layout move must not touch thought updated_at")

	layout, err := ListLayout(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, layout, 1)

	require.NoError(t, DeletePosition(ctx, a.ID))
	_, err = GetPosition(ctx, a.ID)
	require.Error(t, err)

	// Edges.
	e, err := CreateEdge(ctx, b.ID, a.ID, bt.ID, "relates", false, 0.5)
	require.NoError(t, err)
	assert.Equal(t, "relates", e.Kind)

	gotE, err := GetEdge(ctx, e.ID)
	require.NoError(t, err)
	assert.Equal(t, a.ID, gotE.FromID)

	updE, err := UpdateEdge(ctx, e.ID, "blocks", true, 0.9)
	require.NoError(t, err)
	assert.Equal(t, "blocks", updE.Kind)
	assert.True(t, updE.AutoLinked)

	forThought, err := ListEdgesForThought(ctx, a.ID)
	require.NoError(t, err)
	require.Len(t, forThought, 1)

	allEdges, err := ListEdges(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, allEdges, 1)

	// Deduplication: exact duplicate and reverse auto-link/relates reuse the existing edge.
	dupSame, err := CreateEdge(ctx, b.ID, a.ID, bt.ID, "blocks", false, 0.9)
	require.NoError(t, err)
	assert.Equal(t, e.ID, dupSame.ID)

	dupAutoRev, err := CreateEdge(ctx, b.ID, bt.ID, a.ID, "relates", true, 0.8)
	require.NoError(t, err)
	assert.Equal(t, e.ID, dupAutoRev.ID)

	allEdges, err = ListEdges(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, allEdges, 1)

	_, err = CreateEdge(ctx, b.ID, a.ID, a.ID, "relates", false, 0)
	require.Error(t, err, "self-loops rejected")
	_, err = CreateEdge(ctx, b.ID, a.ID, "missing", "relates", false, 0)
	require.Error(t, err)

	require.NoError(t, DeleteEdge(ctx, e.ID))
	_, err = GetEdge(ctx, e.ID)
	require.Error(t, err)

	require.NoError(t, DeleteThought(ctx, a.ID))
	_, err = GetThought(ctx, a.ID)
	require.Error(t, err)
}

func TestDecisionsChatRoundtrip(t *testing.T) {
	ctx, b := setupBoard(t)
	br, err := CreateBranch(ctx, b.ID, "opt-1", "", "")
	require.NoError(t, err)
	th, err := CreateThought(ctx, b.ID, ThoughtInput{Kind: "decision", Title: "Decide X", Body: "?"})
	require.NoError(t, err)

	d, err := UpsertDecision(ctx, th.ID, DecisionInput{
		Reversibility:        "type-2",
		InfoConfidence:       70,
		WorkingBackwardsJSON: `{"press":"release"}`,
		CriteriaJSON:         `[{"name":"cost"}]`,
		OptionsJSON:          `[{"name":"a"}]`,
		SelectedBranchID:     br.ID,
		DecidedBy:            "human",
	})
	require.NoError(t, err)
	assert.Equal(t, "type-2", d.Reversibility)
	require.NotNil(t, d.SelectedBranchID)

	got, err := GetDecision(ctx, th.ID)
	require.NoError(t, err)
	assert.Equal(t, 70, got.InfoConfidence)

	_, err = UpsertDecision(ctx, th.ID, DecisionInput{InfoConfidence: 101})
	require.Error(t, err)
	_, err = UpsertDecision(ctx, "missing", DecisionInput{})
	require.Error(t, err)

	// ACP session + chat.
	sess, err := CreateACPSession(ctx, b.ID, "opencode", "gpt-test", `{"files":[]}`)
	require.NoError(t, err)
	assert.Equal(t, "opencode", sess.Provider)

	gotS, err := GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, "gpt-test", gotS.Model)

	sessions, err := ListACPSessions(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, sessions, 1)

	_, err = CreateACPSession(ctx, b.ID, "bogus", "m", "")
	require.Error(t, err)
	_, err = CreateACPSession(ctx, b.ID, "cursor", "", "")
	require.Error(t, err)

	m1, err := AppendChatMessage(ctx, sess.ID, "user", "hello", "", "")
	require.NoError(t, err)
	assert.Nil(t, m1.PatchJSON)
	m2, err := AppendChatMessage(ctx, sess.ID, "assistant", "hi", `{"ops":[]}`, `[{"kind":"text"}]`)
	require.NoError(t, err)
	require.NotNil(t, m2.PatchJSON)

	require.NotNil(t, m2.ActivityJSON)
	_, err = AppendChatMessage(ctx, sess.ID, "assistant", "bad", "{nope", "")
	require.Error(t, err)
	_, err = AppendChatMessage(ctx, sess.ID, "", "no role", "", "")
	require.Error(t, err)

	msgs, err := ListChatMessages(ctx, sess.ID)
	require.NoError(t, err)
	require.Len(t, msgs, 2)
	assert.Equal(t, "user", msgs[0].Role)

	require.NoError(t, DeleteChatMessage(ctx, m1.ID))
	rest, err := ListChatMessages(ctx, sess.ID)
	require.NoError(t, err)
	require.Len(t, rest, 1)

	// Cascades: deleting the thought drops its decision; deleting the
	// session drops messages; deleting the board drops everything.
	require.NoError(t, DeleteDecision(ctx, th.ID))
	_, err = GetDecision(ctx, th.ID)
	require.Error(t, err)

	require.NoError(t, DeleteACPSession(ctx, sess.ID))
	empty, err := ListChatMessages(ctx, sess.ID)
	require.NoError(t, err)
	assert.Empty(t, empty)

	require.NoError(t, DeleteBoard(ctx, b.ID))
	_, err = GetThought(ctx, th.ID)
	require.Error(t, err)
}

func TestACPSessionArchiveRoundtrip(t *testing.T) {
	ctx, b := setupBoard(t)

	sess, err := CreateACPSession(ctx, b.ID, "opencode", "gpt-test", `{"files":[]}`)
	require.NoError(t, err)
	assert.Equal(t, "", sess.ArchivedAt)

	got, err := GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, "", got.ArchivedAt)

	listed, err := ListACPSessions(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, "", listed[0].ArchivedAt)

	archived, err := SetACPSessionArchived(ctx, sess.ID, true)
	require.NoError(t, err)
	assert.NotEmpty(t, archived.ArchivedAt)

	got, err = GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.NotEmpty(t, got.ArchivedAt)

	listed, err = ListACPSessions(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.NotEmpty(t, listed[0].ArchivedAt)

	restored, err := SetACPSessionArchived(ctx, sess.ID, false)
	require.NoError(t, err)
	assert.Equal(t, "", restored.ArchivedAt)

	got, err = GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, "", got.ArchivedAt)

	_, err = SetACPSessionArchived(ctx, "missing", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")

	_, err = SetACPSessionArchived(ctx, "   ", true)
	require.Error(t, err)
}

func TestACPSessionRenameRoundtrip(t *testing.T) {
	ctx, b := setupBoard(t)

	sess, err := CreateACPSession(ctx, b.ID, "opencode", "gpt-test", `{"files":[]}`)
	require.NoError(t, err)
	assert.Equal(t, "", sess.Title)

	got, err := GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, "", got.Title)

	listed, err := ListACPSessions(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, "", listed[0].Title)

	renamed, err := RenameACPSession(ctx, sess.ID, "  hello  ")
	require.NoError(t, err)
	assert.Equal(t, "hello", renamed.Title)
	assert.Equal(t, "", renamed.ArchivedAt)

	got, err = GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, "hello", got.Title)

	listed, err = ListACPSessions(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, "hello", listed[0].Title)

	cleared, err := RenameACPSession(ctx, sess.ID, "")
	require.NoError(t, err)
	assert.Equal(t, "", cleared.Title)

	_, err = RenameACPSession(ctx, "missing", "x")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")

	_, err = RenameACPSession(ctx, "   ", "x")
	require.Error(t, err)
}

func TestACPSessionWithOptionsAndAccessMode(t *testing.T) {
	ctx, b := setupBoard(t)

	sess, err := CreateACPSessionWithOptions(ctx, b.ID, "opencode", "gpt-test", `[]`, CreateACPSessionOptions{
		Agent:         "dispatch",
		ThinkingLevel: "high",
		AccessMode:    "ask",
	})
	require.NoError(t, err)
	assert.Equal(t, "dispatch", sess.Agent)
	assert.Equal(t, "high", sess.ThinkingLevel)
	assert.Equal(t, "ask", sess.AccessMode)

	got, err := GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, "ask", got.AccessMode)

	upd, err := SetACPSessionAccessMode(ctx, sess.ID, "read-only")
	require.NoError(t, err)
	assert.Equal(t, "read-only", upd.AccessMode)

	// Empty clears override (inherit global default).
	upd, err = SetACPSessionAccessMode(ctx, sess.ID, "")
	require.NoError(t, err)
	assert.Equal(t, "", upd.AccessMode)

	_, err = SetACPSessionAccessMode(ctx, sess.ID, "invalid")
	require.Error(t, err)
	_, err = SetACPSessionAccessMode(ctx, "missing", "full")
	require.Error(t, err)

	// Default session creates with agent="agent" and access_mode="".
	defSess, err := CreateACPSession(ctx, b.ID, "opencode", "gpt-test", `[]`)
	require.NoError(t, err)
	assert.Equal(t, DefaultCanvasAgent, defSess.Agent)
	assert.Equal(t, "", defSess.AccessMode)
}
