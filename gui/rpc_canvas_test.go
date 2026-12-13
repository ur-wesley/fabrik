//go:build !headless

package main

import (
	"context"
	"os"
	"testing"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

func TestCanvasChatSetThinkingAndSaveConfig(t *testing.T) {
	useTempCanvasDir(t)
	app := NewApp(nil)
	p, err := app.Canvas.CreateProject("Thinking", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "b")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	sess, err := app.Chat.Start(b.ID, "opencode", "fake-default", `[]`)
	if err != nil {
		t.Fatalf("Chat.Start: %v", err)
	}
	updated, err := app.Chat.SetThinking(sess.ID, "high")
	if err != nil {
		t.Fatalf("Chat.SetThinking: %v", err)
	}
	if updated.ThinkingLevel != "high" {
		t.Fatalf("expected high, got %q", updated.ThinkingLevel)
	}
	got, err := app.Chat.GetSession(sess.ID)
	if err != nil {
		t.Fatalf("Chat.GetSession: %v", err)
	}
	if got.ThinkingLevel != "high" {
		t.Fatalf("expected persisted high, got %q", got.ThinkingLevel)
	}
	if _, stepErr := app.Chat.SetThinking(sess.ID, "bogus"); stepErr == nil {
		t.Error("expected bogus level to fail")
	}
	agentUpdated, err := app.Chat.SetAgent(sess.ID, "architect")
	if err != nil {
		t.Fatalf("Chat.SetAgent: %v", err)
	}
	if agentUpdated.Agent != "architect" {
		t.Fatalf("expected architect agent, got %q", agentUpdated.Agent)
	}
	if _, stepErr := app.Chat.SetAgent(sess.ID, "bogus-agent"); stepErr == nil {
		t.Error("expected bogus agent to fail")
	}

	cfgFull, err := canvasapi.GetCanvasConfigFull()
	if err != nil {
		t.Fatalf("GetCanvasConfigFull: %v", err)
	}
	op := cfgFull.ACP.Providers["opencode"]
	op.ThinkingEnabled = true
	op.ThinkingLevel = "medium"
	op.ModelAccess = "allowlist"
	op.EnabledModels = []string{"fake-default"}
	cfgFull.ACP.Providers["opencode"] = op
	saved, err := app.Canvas.SaveConfig(CanvasSaveConfigRequest{Config: cfgFull})
	if err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if saved.ACP.Providers["opencode"].ThinkingLevel != "medium" {
		t.Fatalf("expected medium, got %q", saved.ACP.Providers["opencode"].ThinkingLevel)
	}
	models, err := app.Chat.ListModels("opencode")
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(models) != 1 || models[0].ID != "fake-default" {
		t.Fatalf("expected allowlisted fake-default, got %+v", models)
	}
	cards, err := app.Chat.ACPDiscovery()
	if err != nil {
		t.Fatalf("ACPDiscovery: %v", err)
	}
	for _, c := range cards {
		if c.AvailableModels == nil {
			t.Fatalf("AvailableModels nil for %s", c.Provider)
		}
	}
}

func TestCanvasProjectLifecycle(t *testing.T) {
	useTempCanvasDir(t)
	app := NewApp(nil)

	p, opErr := app.Canvas.CreateProject("W1 Service", "")
	if opErr != nil {
		t.Fatalf("CreateProject: %v", opErr)
	}
	if p.RepoPath != nil {
		t.Fatalf("expected virtual project, got repo %v", *p.RepoPath)
	}
	if _, err := app.Canvas.CreateProject("  ", ""); err == nil {
		t.Error("expected empty title to fail")
	}

	linked, opErr := app.Canvas.LinkRepo(p.ID, t.TempDir())
	if opErr != nil {
		t.Fatalf("LinkRepo: %v", opErr)
	}
	if linked.RepoPath == nil || *linked.RepoPath == "" {
		t.Fatalf("expected linked repo path, got %+v", linked)
	}
	if _, err := app.Canvas.LinkRepo(p.ID, "/no/such/dir-xyz-123"); err == nil {
		t.Error("expected bad repo link to fail")
	}

	got, opErr := app.Canvas.GetProject(p.ID)
	if opErr != nil || got.Title != "W1 Service" {
		t.Fatalf("GetProject: %v, %+v", opErr, got)
	}
	list, opErr := app.Canvas.ListProjects()
	if opErr != nil || len(list) != 1 {
		t.Fatalf("ListProjects: %v, len=%d", opErr, len(list))
	}
	renamed, opErr := app.Canvas.RenameProject(p.ID, "W1 Renamed")
	if opErr != nil || renamed.Title != "W1 Renamed" {
		t.Fatalf("RenameProject: %v", opErr)
	}
	touched, opErr := app.Canvas.TouchProject(p.ID)
	if opErr != nil || touched.ID != p.ID {
		t.Fatalf("TouchProject: %v", opErr)
	}
	most, opErr := app.Canvas.MostRecentProject()
	if opErr != nil || most == nil || most.ID != p.ID {
		t.Fatalf("MostRecentProject: %v", opErr)
	}
	unlinked, opErr := app.Canvas.UnlinkRepo(p.ID)
	if opErr != nil || unlinked.RepoPath != nil {
		t.Fatalf("UnlinkRepo: %v", opErr)
	}
}

func TestCanvasBoardLifecycle(t *testing.T) {
	fx := newCanvasW1Fixture(t)
	app, p := fx.app, fx.p

	b, opErr := app.Canvas.CreateBoard(p.ID, "Board A")
	if opErr != nil {
		t.Fatalf("CreateBoard: %v", opErr)
	}
	if _, err := app.Canvas.CreateBoard("missing", "X"); err == nil {
		t.Error("expected board create on missing project to fail")
	}
	if boards, err := app.Canvas.ListBoards(p.ID); err != nil || len(boards) != 2 {
		t.Fatalf("ListBoards: %v, len=%d", err, len(boards))
	}
	if _, err := app.Canvas.RenameBoard(b.ID, "Board B"); err != nil {
		t.Fatalf("RenameBoard: %v", err)
	}
	if _, err := app.Canvas.TouchBoard(b.ID); err != nil {
		t.Fatalf("TouchBoard: %v", err)
	}
	if _, err := app.Canvas.GetBoard(b.ID); err != nil {
		t.Fatalf("GetBoard: %v", err)
	}
}

func TestCanvasBranchLifecycle(t *testing.T) {
	fx := newCanvasW1Fixture(t)
	app, b := fx.app, fx.b

	child, opErr := app.Canvas.CreateBranch(b.ID, "child2", fx.br.ID, "candidate")
	if opErr != nil {
		t.Fatalf("CreateBranch child2: %v", opErr)
	}
	if branches, err := app.Canvas.ListBranches(b.ID); err != nil || len(branches) != 3 {
		t.Fatalf("ListBranches: %v", err)
	}
	if updated, err := app.Canvas.UpdateBranch(child.ID, "child2 v2", "promoted", "ok"); err != nil ||
		updated.Status != "promoted" {
		t.Fatalf("UpdateBranch: %v", err)
	}
	if _, err := app.Canvas.GetBranch(fx.br.ID); err != nil {
		t.Fatalf("GetBranch: %v", err)
	}
	if _, err := app.Canvas.SetBranchStatus(fx.br.ID, "archived"); err != nil {
		t.Fatalf("SetBranchStatus: %v", err)
	}
}

func TestCanvasThoughtLifecycle(t *testing.T) {
	fx := newCanvasW1Fixture(t)
	app, b, br := fx.app, fx.b, fx.br

	th, opErr := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{Kind: "idea", Title: "A2", Body: "alpha2"})
	if opErr != nil || th.Kind != "idea" {
		t.Fatalf("CreateThought: %v", opErr)
	}
	if _, err := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{Kind: "done", Title: "X"}); err == nil {
		t.Error("expected kind done to be rejected")
	}

	if _, err := app.Canvas.GetThought(th.ID); err != nil {
		t.Fatalf("GetThought: %v", err)
	}
	if upd, err := app.Canvas.UpdateThought(th.ID, CanvasThoughtInput{
		Kind: "decision", Title: "A2b", Body: "alpha2b",
	}); err != nil || upd.Title != "A2b" {
		t.Fatalf("UpdateThought: %v", err)
	}
	if moved, err := app.Canvas.MoveThoughtToBranch(th.ID, br.ID); err != nil || moved.BranchID == nil {
		t.Fatalf("MoveThoughtToBranch: %v", err)
	}
	if byBranch, err := app.Canvas.ListThoughtsByBranch(b.ID, br.ID); err != nil || len(byBranch) != 2 {
		t.Fatalf("ListThoughtsByBranch: %v", err)
	}
	if all, err := app.Canvas.ListThoughts(b.ID); err != nil || len(all) != 3 {
		t.Fatalf("ListThoughts: %v", err)
	}
	if _, err := app.Canvas.LinkThoughtIssue(th.ID, "f-1", ""); err != nil {
		t.Fatalf("LinkThoughtIssue: %v", err)
	}
}

func TestCanvasPositionLifecycle(t *testing.T) {
	fx := newCanvasW1Fixture(t)
	app, b, th, bt := fx.app, fx.b, fx.th, fx.bt

	if pos, err := app.Canvas.SetPosition(th.ID, 10.5, 20.25); err != nil || pos.X != 10.5 || pos.Y != 20.25 {
		t.Fatalf("SetPosition: %v", err)
	}
	if _, err := app.Canvas.GetPosition(th.ID); err != nil {
		t.Fatalf("GetPosition: %v", err)
	}
	if layout, err := app.Canvas.ListLayout(b.ID); err != nil || len(layout) != 1 {
		t.Fatalf("ListLayout: %v", err)
	}
	if batch, err := app.Canvas.SetPositions([]CanvasPosition{
		{ThoughtID: th.ID, X: 48, Y: 72}, {ThoughtID: bt.ID, X: 384, Y: 72},
	}); err != nil || len(batch) != 2 {
		t.Fatalf("SetPositions: %v", err)
	}
	if err := app.Canvas.DeletePosition(th.ID); err != nil {
		t.Fatalf("DeletePosition: %v", err)
	}
	if _, err := app.Canvas.GetPosition(th.ID); err == nil {
		t.Error("expected position gone after delete")
	}
}

func TestCanvasEdgeLifecycle(t *testing.T) {
	fx := newCanvasW1Fixture(t)
	app, b, th, bt := fx.app, fx.b, fx.th, fx.bt

	e, opErr := app.Canvas.CreateEdge(b.ID, th.ID, bt.ID, "relates", false, 0.5)
	if opErr != nil {
		t.Fatalf("CreateEdge: %v", opErr)
	}
	if _, err := app.Canvas.GetEdge(e.ID); err != nil {
		t.Fatalf("GetEdge: %v", err)
	}
	if _, err := app.Canvas.UpdateEdge(e.ID, "blocks", true, 0.9); err != nil {
		t.Fatalf("UpdateEdge: %v", err)
	}
	if forThought, err := app.Canvas.ListEdgesForThought(th.ID); err != nil || len(forThought) != 1 {
		t.Fatalf("ListEdgesForThought: %v", err)
	}
	if allEdges, err := app.Canvas.ListEdges(b.ID); err != nil || len(allEdges) != 1 {
		t.Fatalf("ListEdges: %v", err)
	}
	if _, err := app.Canvas.CreateEdge(b.ID, th.ID, th.ID, "relates", false, 0); err == nil {
		t.Error("expected self-loop to be rejected")
	}
	if err := app.Canvas.DeleteEdge(e.ID); err != nil {
		t.Fatalf("DeleteEdge: %v", err)
	}
}

func TestCanvasDecisionLifecycle(t *testing.T) {
	fx := newCanvasW1Fixture(t)
	app, th, br := fx.app, fx.th, fx.br

	if _, err := app.Canvas.UpsertDecision(th.ID, CanvasDecisionInput{
		Reversibility: "type-2", InfoConfidence: 70,
		WorkingBackwardsJSON: `{"press":"x"}`, CriteriaJSON: `[]`, OptionsJSON: `[]`,
		SelectedBranchID: br.ID, DecidedBy: "w1",
	}); err != nil {
		t.Fatalf("UpsertDecision: %v", err)
	}
	if _, err := app.Canvas.GetDecision(th.ID); err != nil {
		t.Fatalf("GetDecision: %v", err)
	}
	if _, err := app.Canvas.UpsertDecision(th.ID, CanvasDecisionInput{InfoConfidence: 101}); err == nil {
		t.Error("expected confidence 101 to fail")
	}
	if err := app.Canvas.DeleteDecision(th.ID); err != nil {
		t.Fatalf("DeleteDecision: %v", err)
	}
	if _, err := app.Canvas.GetDecision(th.ID); err == nil {
		t.Error("expected decision gone after delete")
	}
}

func TestCanvasCleanupDeletesEntities(t *testing.T) {
	fx := newCanvasW1Fixture(t)
	app := fx.app

	for _, fn := range []func() error{
		func() error { return app.Canvas.DeleteThought(fx.th.ID) },
		func() error { return app.Canvas.DeleteThought(fx.bt.ID) },
		func() error { return app.Canvas.DeleteBranch(fx.child.ID) },
		func() error { return app.Canvas.DeleteBranch(fx.br.ID) },
		func() error { return app.Canvas.DeleteBoard(fx.b.ID) },
		func() error { return app.Canvas.DeleteProject(fx.p.ID) },
	} {
		if err := fn(); err != nil {
			t.Fatalf("cleanup delete failed: %v", err)
		}
	}
	if rest, err := app.Canvas.ListProjects(); err != nil || len(rest) != 0 {
		t.Fatalf("expected 0 projects, got %d (%v)", len(rest), err)
	}
}

// canvasW1Fixture holds an isolated project, board, branches, and thoughts for subtests.
type canvasW1Fixture struct {
	app   *App
	p     *CanvasProject
	b     *CanvasBoard
	br    *CanvasBranch
	child *CanvasBranch
	th    *CanvasThought
	bt    *CanvasThought
}

// newCanvasW1Fixture creates an isolated project, board, branches, and thoughts.
func newCanvasW1Fixture(t *testing.T) *canvasW1Fixture {
	t.Helper()
	useTempCanvasDir(t)
	app := NewApp(nil)
	p, err := app.Canvas.CreateProject("W1 Service", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "Board A")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	br, err := app.Canvas.CreateBranch(b.ID, "root", "", "")
	if err != nil || br.Status != canvasapi.BranchStatusDraft {
		t.Fatalf("CreateBranch: %v", err)
	}
	child, err := app.Canvas.CreateBranch(b.ID, "child", br.ID, "candidate")
	if err != nil {
		t.Fatalf("CreateBranch child: %v", err)
	}
	th, err := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{Kind: "idea", Title: "A", Body: "alpha"})
	if err != nil || th.Kind != "idea" {
		t.Fatalf("CreateThought: %v", err)
	}
	bt, err := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{BranchID: br.ID, Kind: "feature", Title: "B"})
	if err != nil {
		t.Fatalf("CreateThought branch: %v", err)
	}
	return &canvasW1Fixture{app: app, p: p, b: b, br: br, child: child, th: th, bt: bt}
}

func TestCanvasACPDiscovery(t *testing.T) {
	useTempCanvasDir(t)
	app := NewApp(nil)

	cards, opErr := app.Chat.ACPDiscovery()
	if opErr != nil || len(cards) != 5 {
		t.Fatalf("ACPDiscovery: %v, len=%d", opErr, len(cards))
	}
	for _, c := range cards {
		if c.Provider != "opencode" && c.Provider != "cursor" && c.Provider != "antigravity" && c.Provider != "claude" && c.Provider != "acp" {
			t.Errorf("unexpected provider %q", c.Provider)
		}
		if c.Provider != "acp" && c.Binary == "" {
			t.Error("expected binary name on card")
		}
	}

	models, opErr := app.Chat.ListModels("opencode")
	if opErr != nil || len(models) == 0 || models[0].ID == "" {
		t.Fatalf("ListModels: %v, %+v", opErr, models)
	}
	if _, err := app.Chat.ListModels("bogus"); err == nil {
		t.Error("expected bogus provider to fail")
	}
}

func TestCanvasChatSessionLifecycle(t *testing.T) {
	fx := newCanvasChatFixture(t)
	app, b := fx.app, fx.b

	autoSess, opErr := app.Chat.Start(b.ID, "opencode", "", "")
	if opErr != nil || autoSess.Model == "" {
		t.Fatalf("Chat.Start empty model: %v", opErr)
	}
	if _, err := app.Chat.Close(autoSess.ID); err != nil {
		t.Fatalf("Chat.Close auto: %v", err)
	}
	if sessions, err := app.Chat.ListSessions(b.ID); err != nil || len(sessions) != 1 {
		t.Fatalf("ListSessions: %v", err)
	}
	if _, err := app.Chat.GetSession(fx.sess.ID); err != nil {
		t.Fatalf("GetSession: %v", err)
	}
}

func TestCanvasChatSendHistory(t *testing.T) {
	fx := newCanvasChatFixture(t)
	app, sess := fx.app, fx.sess

	if _, err := app.Chat.Send(context.Background(), sess.ID, "   "); err == nil {
		t.Error("expected empty message to fail")
	}
	send, opErr := app.Chat.Send(context.Background(), sess.ID, "hello board")
	if opErr != nil || len(send.Events) == 0 || len(send.Replies) == 0 {
		t.Fatalf("Chat.Send: %v", opErr)
	}

	hist, opErr := app.Chat.History(sess.ID, -1)
	if opErr != nil || len(hist) != 2 || hist[0].Role != "user" || hist[1].Role != "assistant" {
		t.Fatalf("Chat.History: %v, %+v", opErr, hist)
	}
	if tail, err := app.Chat.History(sess.ID, 1); err != nil || len(tail) != 1 || tail[0].Role != "assistant" {
		t.Fatalf("Chat.History tail: %v", err)
	}
}

func TestCanvasChatCancelClose(t *testing.T) {
	fx := newCanvasChatFixture(t)
	app, b, sess := fx.app, fx.b, fx.sess

	if _, err := app.Chat.Send(context.Background(), sess.ID, "hello board"); err != nil {
		t.Fatalf("Chat.Send: %v", err)
	}
	if err := app.Chat.Cancel(sess.ID); err != nil {
		t.Fatalf("Chat.Cancel: %v", err)
	}
	if err := app.Chat.Cancel(sess.ID); err == nil {
		t.Error("expected double-cancel to fail")
	}
	if _, err := app.Chat.Send(context.Background(), sess.ID, "after cancel"); err == nil {
		t.Error("expected send after cancel to fail")
	}
	if _, err := app.Chat.Send(context.Background(), "cas-missing", "hi"); err == nil {
		t.Error("expected unknown session send to fail")
	}
	if err := app.Chat.Interrupt(sess.ID); err != nil {
		t.Fatalf("Chat.Interrupt idle session: %v", err)
	}
	activeTurn, err := app.Chat.ActiveTurn(sess.ID)
	if err != nil {
		t.Fatalf("Chat.ActiveTurn: %v", err)
	}
	if activeTurn == nil || activeTurn.Active || len(activeTurn.Events) != 0 {
		t.Fatalf("expected inactive empty ActiveTurn, got %+v", activeTurn)
	}
	if closed, err := app.Chat.Close(sess.ID); err != nil || closed.ID != sess.ID {
		t.Fatalf("Chat.Close: %v", err)
	}
	if gone, err := app.Chat.ListSessions(b.ID); err != nil || len(gone) != 0 {
		t.Fatalf("ListSessions after close: %v, len=%d", err, len(gone))
	}
}

func TestCanvasDBPath(t *testing.T) {
	useTempCanvasDir(t)
	app := NewApp(nil)
	if _, err := app.Canvas.CreateProject("W1 DB", ""); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	dbPath, opErr := canvasapi.DBPath()
	if opErr != nil {
		t.Fatalf("DBPath: %v", opErr)
	}
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("expected canvas.db at %s: %v", dbPath, err)
	}
}

// canvasChatFixture holds an isolated project, board, and chat session for subtests.
type canvasChatFixture struct {
	app  *App
	b    *CanvasBoard
	sess *CanvasACPSession
}

// newCanvasChatFixture creates an isolated project, board, and chat session.
func newCanvasChatFixture(t *testing.T) *canvasChatFixture {
	t.Helper()
	useTempCanvasDir(t)
	app := NewApp(nil)
	p, err := app.Canvas.CreateProject("W1 Chat", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "Chat Board")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	sess, err := app.Chat.Start(b.ID, "opencode", "fake-default", `["thought-a"]`)
	if err != nil || sess.BoardID != b.ID {
		t.Fatalf("Chat.Start: %v", err)
	}
	return &canvasChatFixture{app: app, b: b, sess: sess}
}

func TestCanvasChatArchive(t *testing.T) {
	useTempCanvasDir(t)
	app := NewApp(nil)
	p, err := app.Canvas.CreateProject("Archive", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "b")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	sess, err := app.Chat.Start(b.ID, "opencode", "fake-default", `[]`)
	if err != nil || sess.ArchivedAt != "" {
		t.Fatalf("Chat.Start: %v", err)
	}
	archived, err := app.Chat.Archive(sess.ID, true)
	if err != nil || archived.ArchivedAt == "" {
		t.Fatalf("Chat.Archive true: %v", err)
	}
	restored, err := app.Chat.Archive(sess.ID, false)
	if err != nil || restored.ArchivedAt != "" {
		t.Fatalf("Chat.Archive false: %v", err)
	}
	if _, err := app.Chat.Archive("cas-missing", true); err == nil {
		t.Error("expected missing session archive to fail")
	}
	if _, err := app.Chat.Archive("   ", true); err == nil {
		t.Error("expected blank session archive to fail")
	}
}

func TestCanvasChatRename(t *testing.T) {
	useTempCanvasDir(t)
	app := NewApp(nil)
	p, err := app.Canvas.CreateProject("Rename", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "b")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	sess, err := app.Chat.Start(b.ID, "opencode", "fake-default", `[]`)
	if err != nil || sess.Title != "" {
		t.Fatalf("Chat.Start: %v", err)
	}
	renamed, err := app.Chat.Rename(sess.ID, "  hello  ")
	if err != nil || renamed.Title != "hello" {
		t.Fatalf("Chat.Rename: %v", err)
	}
	cleared, err := app.Chat.Rename(sess.ID, "")
	if err != nil || cleared.Title != "" {
		t.Fatalf("Chat.Rename clear: %v", err)
	}
	if _, err := app.Chat.Rename("cas-missing", "x"); err == nil {
		t.Error("expected missing session rename to fail")
	}
	if _, err := app.Chat.Rename("   ", "x"); err == nil {
		t.Error("expected blank session rename to fail")
	}
}

func TestCanvasChatStartWithOptionsAndAccessMode(t *testing.T) {
	useTempCanvasDir(t)
	app := NewApp(nil)
	p, err := app.Canvas.CreateProject("Access", t.TempDir())
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "b")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	app.Chat.Warmup(b.ID, "opencode")

	sess, err := app.Chat.StartWithOptions(b.ID, "opencode", "fake-default", `[]`, "dispatch", "high", "ask")
	if err != nil || sess.Agent != "dispatch" || sess.ThinkingLevel != "high" || sess.AccessMode != "ask" {
		t.Fatalf("Chat.StartWithOptions: %v, %+v", err, sess)
	}
	upd, err := app.Chat.SetAccessMode(sess.ID, "read-only")
	if err != nil || upd.AccessMode != "read-only" {
		t.Fatalf("Chat.SetAccessMode: %v", err)
	}
	if _, err := app.Chat.SetAccessMode(sess.ID, "bogus"); err == nil {
		t.Error("expected invalid access mode to fail")
	}
}
