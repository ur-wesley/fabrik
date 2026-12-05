package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasdecide"
	"github.com/ur-wesley/fabrik/cli/internal/canvaspromote"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// setupCanvasBoard creates a temp canvas DB with one project+board+branch+
// two thoughts (one with layout) and returns ctx + ids.
func setupCanvasBoard(t *testing.T) (context.Context, string, string, canvasstore.Thought, canvasstore.Thought) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", dir)
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
	defaultMCPChat.reset()

	ctx := context.Background()
	p, err := canvasstore.CreateProject(ctx, "Parity", "")
	require.NoError(t, err)
	b, err := canvasstore.CreateBoard(ctx, p.ID, "Board")
	require.NoError(t, err)
	br, err := canvasstore.CreateBranch(ctx, b.ID, "main", "", "")
	require.NoError(t, err)
	a, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		BranchID: br.ID, Kind: "idea", Title: "Alpha", Body: "first",
	})
	require.NoError(t, err)
	bb, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		BranchID: br.ID, Kind: "decision", Title: "Beta", Body: "second",
	})
	require.NoError(t, err)
	_, err = canvasstore.SetPosition(ctx, a.ID, 10, 20)
	require.NoError(t, err)
	return ctx, b.ID, br.ID, a, bb
}

// canvasJSONRoundtrip marshals via encoding/json exactly like CLI --json
// printers do and returns the canonical string.
func canvasJSONRoundtrip(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	var canon any
	require.NoError(t, json.Unmarshal(b, &canon))
	out, err := json.Marshal(canon)
	require.NoError(t, err)
	return string(out)
}

func TestCanvasToolsRegistered(t *testing.T) {
	t.Setenv("FABRIK_MCP_TOOLS", "all")
	names := EnabledToolNames()
	for _, want := range []string{
		"canvas_state", "canvas_patch", "canvas_decide", "canvas_promote", "canvas_chat", "canvas_think",
		"canvas_autolink", "canvas_handoff", "canvas_sync_status",
	} {
		assert.Contains(t, names, want)
	}
}

func TestCanvasHandoffParity(t *testing.T) {
	ctx, boardID, branchID, _, _ := setupCanvasBoard(t)
	_ = branchID // unused in this test; kept for fixture arity.
	todo, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTodoDraft, Title: "Do parity", Body: "build",
	})
	require.NoError(t, err)

	out, err := CanvasHandoff(ctx, canvasHandoffIn{ThoughtID: todo.ID})
	require.NoError(t, err)
	m, ok := out.(map[string]any)
	require.True(t, ok)
	require.Contains(t, m, "markdown")
	require.Contains(t, m, "packet")

	syncOut, err := CanvasSyncStatus(ctx, canvasSyncStatusIn{BoardID: boardID})
	require.NoError(t, err)
	assert.NotNil(t, syncOut.ByThought)
}

func TestCanvasStateParity(t *testing.T) {
	ctx, boardID, _, a, _ := setupCanvasBoard(t)

	out, err := CanvasState(ctx, boardID)
	require.NoError(t, err)

	// Same entry points the CLI surface uses (canvas.go calls these stores).
	board, err := canvasstore.GetBoard(ctx, boardID)
	require.NoError(t, err)
	assert.Equal(t, board, out.Board)
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	require.NoError(t, err)
	require.Len(t, out.Thoughts, len(thoughts))

	byID := map[string]CanvasThoughtView{}
	for _, v := range out.Thoughts {
		byID[v.ID] = v
	}
	// Position joined; missing pos defaults to 0,0 + flag.
	assert.False(t, byID[a.ID].PositionDefault)
	assert.Equal(t, 10.0, byID[a.ID].X)
	assert.Equal(t, 20.0, byID[a.ID].Y)
	for _, th := range thoughts {
		pos, perr := canvasstore.GetPosition(ctx, th.ID)
		if perr != nil {
			assert.True(t, byID[th.ID].PositionDefault)
			continue
		}
		assert.Equal(t, byID[th.ID].X, pos.X)
		assert.Equal(t, byID[th.ID].Y, pos.Y)
	}
	assert.NotNil(t, out.Branches)
	assert.NotNil(t, out.Edges)
	assert.NotNil(t, out.ACPSessions)
	assert.NotNil(t, out.Decisions)

	// JSON shape: no null lists, position_default present.
	raw := canvasJSONRoundtrip(t, out)
	var m map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &m))
	for _, k := range []string{"project", "board", "branches", "thoughts", "edges", "decisions", "acp_sessions"} {
		assert.Contains(t, m, k)
	}
	assert.Contains(t, raw, "position_default")

	// Handler == shared function (CLI logic) byte-identical.
	_, hout, err := handleCanvasState(ctx, nil, canvasStateIn{BoardID: boardID})
	require.NoError(t, err)
	assert.Equal(t, canvasJSONRoundtrip(t, out), canvasJSONRoundtrip(t, hout))

	_, _, err = handleCanvasState(ctx, nil, canvasStateIn{BoardID: "missing"})
	require.Error(t, err)
}

func TestCanvasPatchParity(t *testing.T) {
	ctx, boardID, branchID, a, b := setupCanvasBoard(t)

	events := []CanvasPatchEventIn{
		{Op: "create", Payload: map[string]any{"kind": "idea", "title": "Patch child", "branch_id": branchID}},
		{Op: "move", Payload: map[string]any{"thought_id": a.ID, "x": 5, "y": 6}},
		{Op: "link", Payload: map[string]any{"from": a.ID, "to": b.ID, "kind": "relates"}},
	}
	out, err := CanvasApplyPatch(ctx, boardID, events)
	require.NoError(t, err)
	require.Len(t, out.Applied, 3)
	assert.Empty(t, out.Skipped)
	assert.Equal(t, 0, out.Applied[0].Index)
	assert.Equal(t, "create", out.Applied[0].Op)

	// CLI parity: created thought readable via the same store call the CLI
	// would use; moved position matches.
	created, err := canvasstore.GetThought(ctx, out.Applied[0].ID)
	require.NoError(t, err)
	assert.Equal(t, "Patch child", created.Title)
	pos, err := canvasstore.GetPosition(ctx, a.ID)
	require.NoError(t, err)
	assert.Equal(t, 5.0, pos.X)
	assert.Equal(t, 6.0, pos.Y)
	edges, err := canvasstore.ListEdges(ctx, boardID)
	require.NoError(t, err)
	require.Len(t, edges, 1)

	// JSON shape.
	raw := canvasJSONRoundtrip(t, out)
	assert.Contains(t, raw, "applied")
	assert.Contains(t, raw, "skipped")

	// Handler delegates to the same shared function.
	_, hout, err := handleCanvasPatch(ctx, nil, canvasPatchIn{BoardID: boardID, Events: []CanvasPatchEventIn{
		{Op: "create", Payload: map[string]any{"title": "Second", "kind": "idea"}},
	}})
	require.NoError(t, err)
	require.Len(t, hout.Applied, 1)

	// Validation-first: bad second event writes nothing new.
	before, err := canvasstore.ListThoughts(ctx, boardID)
	require.NoError(t, err)
	_, err = CanvasApplyPatch(ctx, boardID, []CanvasPatchEventIn{
		{Op: "create", Payload: map[string]any{"title": "Doomed", "kind": "idea"}},
		{Op: "bogus", Payload: map[string]any{}},
	})
	require.Error(t, err)
	after, err := canvasstore.ListThoughts(ctx, boardID)
	require.NoError(t, err)
	assert.Len(t, after, len(before), "validation failure must write nothing")

	// Split + merge through the same think entry points the CLI uses.
	splitOut, err := CanvasApplyPatch(ctx, boardID, []CanvasPatchEventIn{
		{Op: "split", Payload: map[string]any{
			"thought_id": a.ID,
			"parts":      []any{map[string]any{"kind": "idea", "title": "S1"}, map[string]any{"kind": "idea", "title": "S2"}},
		}},
	})
	require.NoError(t, err)
	require.Len(t, splitOut.Applied, 1)

	br2, err := canvasstore.CreateBranch(ctx, boardID, "other", "", "")
	require.NoError(t, err)
	mergeOut, err := CanvasApplyPatch(ctx, boardID, []CanvasPatchEventIn{
		{Op: "merge", Payload: map[string]any{"winner_id": branchID, "loser_id": br2.ID, "rationale": "keep main"}},
	})
	require.NoError(t, err)
	require.Len(t, mergeOut.Applied, 1)

	// Idempotent replay: create with client_event_id skips the second time.
	eid := "evt-1"
	first, err := CanvasApplyPatch(ctx, boardID, []CanvasPatchEventIn{
		{Op: "create", Payload: map[string]any{"title": "Replay", "kind": "idea"}, ClientEventID: &eid},
	})
	require.NoError(t, err)
	require.Len(t, first.Applied, 1)
	second, err := CanvasApplyPatch(ctx, boardID, []CanvasPatchEventIn{
		{Op: "create", Payload: map[string]any{"title": "Replay", "kind": "idea"}, ClientEventID: &eid},
	})
	require.NoError(t, err)
	assert.Empty(t, second.Applied)
	require.Len(t, second.Skipped, 1)

	// Cross-board endpoint rejected.
	otherDir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", otherDir)
	canvasstore.ResetSharedPoolForTest()
	p2, err := canvasstore.CreateProject(ctx, "Other", "")
	require.NoError(t, err)
	b2, err := canvasstore.CreateBoard(ctx, p2.ID, "B2")
	require.NoError(t, err)
	foreign, err := canvasstore.CreateThought(ctx, b2.ID, canvasstore.ThoughtInput{Kind: "idea", Title: "F"})
	require.NoError(t, err)
	_, err = CanvasApplyPatch(ctx, boardID, []CanvasPatchEventIn{
		{Op: "link", Payload: map[string]any{"from": a.ID, "to": foreign.ID}},
	})
	require.Error(t, err)
}

func TestCanvasDecideParity(t *testing.T) {
	ctx, _, branchID, _, b := setupCanvasBoard(t)

	// Classify-only: same entry point the CLI classify command uses.
	out, err := CanvasDecide(ctx, canvasDecideIn{ThoughtID: b.ID})
	require.NoError(t, err)
	require.NotEmpty(t, out.Classification.Reversibility)
	assert.Nil(t, out.Decision)

	_, hout, err := handleCanvasDecide(ctx, nil, canvasDecideIn{ThoughtID: b.ID})
	require.NoError(t, err)
	assert.Equal(t, canvasJSONRoundtrip(t, out), canvasJSONRoundtrip(t, hout))

	// Upsert: handler input maps 1:1 onto canvasdecide.UpsertDecision args.
	criteria := []canvasdecide.Criterion{{Name: "cost", Weight: 1}}
	options := []canvasdecide.OptionInput{{BranchID: branchID, Label: "main", Scores: map[string]float64{"cost": 4}}}
	up, err := CanvasDecide(ctx, canvasDecideIn{
		ThoughtID: b.ID, Reversibility: strPtr("type2"),
		Criteria: criteria, Options: options,
	})
	require.NoError(t, err)
	require.NotNil(t, up.Decision)
	assert.Equal(t, branchID, up.WinnerBranchID)

	direct, err := canvasdecide.UpsertDecision(ctx, canvasdecide.UpsertInput{
		ThoughtID: b.ID, Reversibility: "type2", Criteria: criteria, Options: options,
	})
	require.NoError(t, err)
	assert.Equal(t, direct.WinnerBranchID, up.WinnerBranchID)
	assert.Equal(t, canvasJSONRoundtrip(t, direct.Totals), canvasJSONRoundtrip(t, up.Totals))

	// Commit: same gate + side-effect path as the CLI commit command.
	commit, err := CanvasDecide(ctx, canvasDecideIn{ThoughtID: b.ID, SelectedBranchID: &branchID})
	require.NoError(t, err)
	require.NotNil(t, commit.Commit)
	require.NotNil(t, commit.Decision.SelectedBranchID)

	_, _, err = handleCanvasDecide(ctx, nil, canvasDecideIn{ThoughtID: "missing"})
	require.Error(t, err)
}

func TestCanvasDecideUsesHostedModelOverride(t *testing.T) {
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	ctx, _, branchID, _, b := setupCanvasBoard(t)
	_ = branchID // unused in this test; kept for fixture arity.

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewEncoder(w).Encode(map[string]any{
			"answers": map[string]any{
				"is_type1":  map[string]any{"noul": 0.92},
				"door_type": map[string]any{"choice": "type1", "confidence": 0.94},
			},
		}); err != nil {
			t.Logf("encode test response: %v", err)
		}
	}))
	defer srv.Close()

	cfg := canvasstore.DefaultCanvasConfig()
	jev := cfg.Decision.Models[canvasstore.DecisionModelJev]
	jev.Enabled = true
	jev.Endpoint = srv.URL
	jev.APIKey = "test-jev"
	cfg.Decision.Models[canvasstore.DecisionModelJev] = jev
	_, err := canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	model := "jev"
	out, err := CanvasDecide(ctx, canvasDecideIn{ThoughtID: b.ID, Model: &model})
	require.NoError(t, err)
	assert.Equal(t, canvasdecide.Type1, out.Classification.Reversibility)
	assert.Equal(t, "jev", out.Classification.Signals["model_used"])
}

func TestCanvasPromoteParity(t *testing.T) {
	ctx, boardID, branchID, _, _ := setupCanvasBoard(t)

	// Virtual guard: no repo, no promote (same guard the CLI run path hits).
	_, err := CanvasPromote(ctx, canvasPromoteIn{BoardID: boardID, BranchID: &branchID})
	require.Error(t, err)
	assert.Contains(t, strings.ToLower(err.Error()), "virtual")

	// Link the project to a real temp repo (issuestore init).
	repoDir := t.TempDir()
	st, err := issuestore.Open(ctx, repoDir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	board, err := canvasstore.GetBoard(ctx, boardID)
	require.NoError(t, err)
	_, err = canvasstore.LinkRepo(ctx, board.ProjectID, repoDir)
	require.NoError(t, err)

	// Dry-run: plan only, writes nothing (same PromoteBranch CLI calls).
	dry := true
	plan, err := CanvasPromote(ctx, canvasPromoteIn{BoardID: boardID, BranchID: &branchID, DryRun: &dry})
	require.NoError(t, err)
	assert.True(t, plan.DryRun)
	assert.NotEmpty(t, plan.Features)
	_, hout, err := handleCanvasPromote(ctx, nil, canvasPromoteIn{BoardID: boardID, BranchID: &branchID, DryRun: &dry})
	require.NoError(t, err)
	assert.Equal(t, canvasJSONRoundtrip(t, plan), canvasJSONRoundtrip(t, hout))

	issuesBefore := countIssues(t, ctx, repoDir)
	commitRes, err := CanvasPromote(ctx, canvasPromoteIn{BoardID: boardID, BranchID: &branchID, DryRun: boolPtr(false)})
	require.NoError(t, err)
	assert.False(t, commitRes.DryRun)
	assert.NotEmpty(t, commitRes.EpicIssueID)
	assert.Greater(t, countIssues(t, ctx, repoDir), issuesBefore)

	// Explicit spec path mirrors CLI --epic/--features flags.
	customDry := true
	custom, err := CanvasPromote(ctx, canvasPromoteIn{
		BoardID: boardID, BranchID: &branchID, DryRun: &customDry,
		EpicTitle: strPtr("Custom epic"),
		Features: []canvaspromote.FeatureSpec{
			{Title: "F1", Tasks: []canvaspromote.TaskSpec{{Title: "T1"}}},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "Custom epic", custom.EpicTitle)
}

func TestCanvasChatFakeParity(t *testing.T) {
	ctx, boardID, branchID, _, _ := setupCanvasBoard(t)
	_ = branchID // unused in this test; kept for fixture arity.

	// start persists the session row (same store call as CLI chat send).
	start, err := CanvasChat(ctx, canvasChatIn{
		Action: "start", BoardID: strPtr(boardID), Provider: strPtr("opencode"), Model: strPtr("fake-default"),
	})
	require.NoError(t, err)
	require.NotNil(t, start.Session)
	sid := start.Session.ID
	_, err = canvasstore.GetACPSession(ctx, sid)
	require.NoError(t, err)

	// send persists user + assistant history rows.
	send, err := CanvasChat(ctx, canvasChatIn{Action: "send", SessionID: &sid, Message: strPtr("hello")})
	require.NoError(t, err)
	assert.NotEmpty(t, send.Events)
	assert.NotEmpty(t, send.Replies)

	msgs, err := canvasstore.ListChatMessages(ctx, sid)
	require.NoError(t, err)
	require.Len(t, msgs, 2)
	assert.Equal(t, "user", msgs[0].Role)
	assert.Equal(t, "assistant", msgs[1].Role)

	// history trims to limit, same order the CLI would print.
	lim := 1
	hist, err := CanvasChat(ctx, canvasChatIn{Action: "history", SessionID: &sid, Limit: &lim})
	require.NoError(t, err)
	require.Len(t, hist.Messages, 1)

	// cancel + close mirror the provider lifecycle.
	_, err = CanvasChat(ctx, canvasChatIn{Action: "cancel", SessionID: &sid})
	require.NoError(t, err)
	_, err = CanvasChat(ctx, canvasChatIn{Action: "close", SessionID: &sid})
	require.NoError(t, err)
	_, err = canvasstore.GetACPSession(ctx, sid)
	require.Error(t, err)

	_, _, err = handleCanvasChat(ctx, nil, canvasChatIn{Action: "bogus"})
	require.Error(t, err)
}

func countIssues(t *testing.T, ctx context.Context, repoDir string) int {
	t.Helper()
	st, err := issuestore.Open(ctx, repoDir)
	require.NoError(t, err)
	defer closeQuiet(st)
	list, err := st.List(ctx, "")
	require.NoError(t, err)
	return len(list)
}

func strPtr(s string) *string { return &s }

func boolPtr(b bool) *bool { return &b }
