package main

import (
	"os"
	"testing"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

func useTempCanvasDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", dir)
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	canvasapi.ResetForTest()
	t.Cleanup(canvasapi.ResetForTest)
	return dir
}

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
	if _, err := app.Chat.SetThinking(sess.ID, "bogus"); err == nil {
		t.Error("expected bogus level to fail")
	}
	agentUpdated, err := app.Chat.SetAgent(sess.ID, "architect")
	if err != nil {
		t.Fatalf("Chat.SetAgent: %v", err)
	}
	if agentUpdated.Agent != "architect" {
		t.Fatalf("expected architect agent, got %q", agentUpdated.Agent)
	}
	if _, err := app.Chat.SetAgent(sess.ID, "bogus-agent"); err == nil {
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

func TestCanvasProjectBoardThoughtEdgeLayoutRoundtrip(t *testing.T) {
	useTempCanvasDir(t)
	app := NewApp(nil)

	p, err := app.Canvas.CreateProject("W1 Service", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if p.RepoPath != nil {
		t.Fatalf("expected virtual project, got repo %v", *p.RepoPath)
	}
	if _, err := app.Canvas.CreateProject("  ", ""); err == nil {
		t.Error("expected empty title to fail")
	}

	linked, err := app.Canvas.LinkRepo(p.ID, t.TempDir())
	if err != nil {
		t.Fatalf("LinkRepo: %v", err)
	}
	if linked.RepoPath == nil || *linked.RepoPath == "" {
		t.Fatalf("expected linked repo path, got %+v", linked)
	}
	if _, err := app.Canvas.LinkRepo(p.ID, "/no/such/dir-xyz-123"); err == nil {
		t.Error("expected bad repo link to fail")
	}

	got, err := app.Canvas.GetProject(p.ID)
	if err != nil || got.Title != "W1 Service" {
		t.Fatalf("GetProject: %v, %+v", err, got)
	}
	list, err := app.Canvas.ListProjects()
	if err != nil || len(list) != 1 {
		t.Fatalf("ListProjects: %v, len=%d", err, len(list))
	}
	renamed, err := app.Canvas.RenameProject(p.ID, "W1 Renamed")
	if err != nil || renamed.Title != "W1 Renamed" {
		t.Fatalf("RenameProject: %v", err)
	}
	touched, err := app.Canvas.TouchProject(p.ID)
	if err != nil || touched.ID != p.ID {
		t.Fatalf("TouchProject: %v", err)
	}
	most, err := app.Canvas.MostRecentProject()
	if err != nil || most == nil || most.ID != p.ID {
		t.Fatalf("MostRecentProject: %v", err)
	}
	unlinked, err := app.Canvas.UnlinkRepo(p.ID)
	if err != nil || unlinked.RepoPath != nil {
		t.Fatalf("UnlinkRepo: %v", err)
	}

	b, err := app.Canvas.CreateBoard(p.ID, "Board A")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	if _, err := app.Canvas.CreateBoard("missing", "X"); err == nil {
		t.Error("expected board create on missing project to fail")
	}
	if boards, err := app.Canvas.ListBoards(p.ID); err != nil || len(boards) != 1 {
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

	br, err := app.Canvas.CreateBranch(b.ID, "root", "", "")
	if err != nil || br.Status != canvasapi.BranchStatusDraft {
		t.Fatalf("CreateBranch: %v", err)
	}
	child, err := app.Canvas.CreateBranch(b.ID, "child", br.ID, "candidate")
	if err != nil {
		t.Fatalf("CreateBranch child: %v", err)
	}
	if branches, err := app.Canvas.ListBranches(b.ID); err != nil || len(branches) != 2 {
		t.Fatalf("ListBranches: %v", err)
	}
	if updated, err := app.Canvas.UpdateBranch(child.ID, "child v2", "promoted", "ok"); err != nil || updated.Status != "promoted" {
		t.Fatalf("UpdateBranch: %v", err)
	}
	if _, err := app.Canvas.GetBranch(br.ID); err != nil {
		t.Fatalf("GetBranch: %v", err)
	}
	if _, err := app.Canvas.SetBranchStatus(br.ID, "archived"); err != nil {
		t.Fatalf("SetBranchStatus: %v", err)
	}

	th, err := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{Kind: "idea", Title: "A", Body: "alpha"})
	if err != nil || th.Kind != "idea" {
		t.Fatalf("CreateThought: %v", err)
	}
	if _, err := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{Kind: "done", Title: "X"}); err == nil {
		t.Error("expected kind done to be rejected")
	}
	bt, err := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{BranchID: br.ID, Kind: "feature", Title: "B"})
	if err != nil {
		t.Fatalf("CreateThought branch: %v", err)
	}

	if _, err := app.Canvas.GetThought(th.ID); err != nil {
		t.Fatalf("GetThought: %v", err)
	}
	if upd, err := app.Canvas.UpdateThought(th.ID, CanvasThoughtInput{Kind: "decision", Title: "A2", Body: "alpha2"}); err != nil || upd.Title != "A2" {
		t.Fatalf("UpdateThought: %v", err)
	}
	if moved, err := app.Canvas.MoveThoughtToBranch(th.ID, br.ID); err != nil || moved.BranchID == nil {
		t.Fatalf("MoveThoughtToBranch: %v", err)
	}
	if byBranch, err := app.Canvas.ListThoughtsByBranch(b.ID, br.ID); err != nil || len(byBranch) != 2 {
		t.Fatalf("ListThoughtsByBranch: %v", err)
	}
	if all, err := app.Canvas.ListThoughts(b.ID); err != nil || len(all) != 2 {
		t.Fatalf("ListThoughts: %v", err)
	}
	if _, err := app.Canvas.LinkThoughtIssue(th.ID, "f-1", ""); err != nil {
		t.Fatalf("LinkThoughtIssue: %v", err)
	}

	if pos, err := app.Canvas.SetPosition(th.ID, 10.5, 20.25); err != nil || pos.X != 10.5 || pos.Y != 20.25 {
		t.Fatalf("SetPosition: %v", err)
	}
	if _, err := app.Canvas.GetPosition(th.ID); err != nil {
		t.Fatalf("GetPosition: %v", err)
	}
	if layout, err := app.Canvas.ListLayout(b.ID); err != nil || len(layout) != 1 {
		t.Fatalf("ListLayout: %v", err)
	}
	if batch, err := app.Canvas.SetPositions([]CanvasPosition{{ThoughtID: th.ID, X: 48, Y: 72}, {ThoughtID: bt.ID, X: 384, Y: 72}}); err != nil || len(batch) != 2 {
		t.Fatalf("SetPositions: %v", err)
	}
	if err := app.Canvas.DeletePosition(th.ID); err != nil {
		t.Fatalf("DeletePosition: %v", err)
	}
	if _, err := app.Canvas.GetPosition(th.ID); err == nil {
		t.Error("expected position gone after delete")
	}

	e, err := app.Canvas.CreateEdge(b.ID, th.ID, bt.ID, "relates", false, 0.5)
	if err != nil {
		t.Fatalf("CreateEdge: %v", err)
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

	for _, fn := range []func() error{
		func() error { return app.Canvas.DeleteThought(th.ID) },
		func() error { return app.Canvas.DeleteThought(bt.ID) },
		func() error { return app.Canvas.DeleteBranch(child.ID) },
		func() error { return app.Canvas.DeleteBranch(br.ID) },
		func() error { return app.Canvas.DeleteBoard(b.ID) },
		func() error { return app.Canvas.DeleteProject(p.ID) },
	} {
		if err := fn(); err != nil {
			t.Fatalf("cleanup delete failed: %v", err)
		}
	}
	if rest, err := app.Canvas.ListProjects(); err != nil || len(rest) != 0 {
		t.Fatalf("expected 0 projects, got %d (%v)", len(rest), err)
	}
}

func TestCanvasACPDiscoveryAndChatLifecycle(t *testing.T) {
	useTempCanvasDir(t)
	app := NewApp(nil)

	cards, err := app.Chat.ACPDiscovery()
	if err != nil || len(cards) != 4 {
		t.Fatalf("ACPDiscovery: %v, len=%d", err, len(cards))
	}
	for _, c := range cards {
		if c.Provider != "opencode" && c.Provider != "cursor" && c.Provider != "antigravity" && c.Provider != "claude" {
			t.Errorf("unexpected provider %q", c.Provider)
		}
		if c.Binary == "" {
			t.Error("expected binary name on card")
		}
	}

	models, err := app.Chat.ListModels("opencode")
	if err != nil || len(models) == 0 || models[0].ID == "" {
		t.Fatalf("ListModels: %v, %+v", err, models)
	}
	if _, err := app.Chat.ListModels("bogus"); err == nil {
		t.Error("expected bogus provider to fail")
	}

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
	autoSess, err := app.Chat.Start(b.ID, "opencode", "", "")
	if err != nil || autoSess.Model == "" {
		t.Fatalf("Chat.Start empty model: %v", err)
	}
	if _, err := app.Chat.Close(autoSess.ID); err != nil {
		t.Fatalf("Chat.Close auto: %v", err)
	}
	if sessions, err := app.Chat.ListSessions(b.ID); err != nil || len(sessions) != 1 {
		t.Fatalf("ListSessions: %v", err)
	}
	if _, err := app.Chat.GetSession(sess.ID); err != nil {
		t.Fatalf("GetSession: %v", err)
	}

	if _, err := app.Chat.Send(sess.ID, "   "); err == nil {
		t.Error("expected empty message to fail")
	}
	send, err := app.Chat.Send(sess.ID, "hello board")
	if err != nil || len(send.Events) == 0 || len(send.Replies) == 0 {
		t.Fatalf("Chat.Send: %v", err)
	}

	hist, err := app.Chat.History(sess.ID, -1)
	if err != nil || len(hist) != 2 || hist[0].Role != "user" || hist[1].Role != "assistant" {
		t.Fatalf("Chat.History: %v, %+v", err, hist)
	}
	if tail, err := app.Chat.History(sess.ID, 1); err != nil || len(tail) != 1 || tail[0].Role != "assistant" {
		t.Fatalf("Chat.History tail: %v", err)
	}

	if err := app.Chat.Cancel(sess.ID); err != nil {
		t.Fatalf("Chat.Cancel: %v", err)
	}
	if err := app.Chat.Cancel(sess.ID); err == nil {
		t.Error("expected double-cancel to fail")
	}
	if _, err := app.Chat.Send(sess.ID, "after cancel"); err == nil {
		t.Error("expected send after cancel to fail")
	}
	if _, err := app.Chat.Send("cas-missing", "hi"); err == nil {
		t.Error("expected unknown session send to fail")
	}
	if closed, err := app.Chat.Close(sess.ID); err != nil || closed.ID != sess.ID {
		t.Fatalf("Chat.Close: %v", err)
	}
	if gone, err := app.Chat.ListSessions(b.ID); err != nil || len(gone) != 0 {
		t.Fatalf("ListSessions after close: %v, len=%d", err, len(gone))
	}

	dbPath, err := canvasapi.DBPath()
	if err != nil {
		t.Fatalf("DBPath: %v", err)
	}
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("expected canvas.db at %s: %v", dbPath, err)
	}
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
