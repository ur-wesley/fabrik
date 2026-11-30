package main

import (
	"testing"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

func TestCanvasLoopFactoryRoundtrip(t *testing.T) {
	useTempCanvasDir(t)
	app := NewApp(nil)

	p, err := app.Canvas.CreateProject("Loop Service", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "Loop Board")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}

	th, err := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{Kind: "root", Title: "R", Body: "root"})
	if err != nil {
		t.Fatalf("CreateThought root: %v", err)
	}
	for _, k := range []string{"thread", "discuss", "task", "build", "spec", "verify", "context", "note"} {
		if _, err := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{Kind: k, Title: k}); err != nil {
			t.Fatalf("CreateThought %s: %v", k, err)
		}
	}
	if _, err := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{Kind: "done", Title: "X"}); err == nil {
		t.Error("expected kind done to be rejected")
	}
	discuss, err := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{Kind: "discuss", Title: "D"})
	if err != nil {
		t.Fatalf("CreateThought discuss: %v", err)
	}
	if _, err := app.Canvas.CreateEdge(b.ID, discuss.ID, th.ID, "rollup", false, 1); err != nil {
		t.Fatalf("CreateEdge rollup: %v", err)
	}
	if _, err := app.Canvas.CreateEdge(b.ID, discuss.ID, th.ID, "context", false, 0); err != nil {
		t.Fatalf("CreateEdge context: %v", err)
	}

	d, err := app.Scheduler.CreateDropItem(p.ID, CanvasDropItemInput{Body: "raw", Kind: "note", TagsJSON: `["x"]`})
	if err != nil {
		t.Fatalf("CreateDropItem: %v", err)
	}
	if _, err := app.Scheduler.GetDropItem(d.ID); err != nil {
		t.Fatalf("GetDropItem: %v", err)
	}
	if drops, err := app.Scheduler.ListDropItems(p.ID); err != nil || len(drops) != 1 {
		t.Fatalf("ListDropItems: %v", err)
	}
	if empty, err := app.Scheduler.ListDropItemsByBoard(b.ID); err != nil || len(empty) != 0 {
		t.Fatalf("ListDropItemsByBoard: %v", err)
	}
	if upd, err := app.Scheduler.UpdateDropItem(d.ID, CanvasDropItemInput{BoardID: b.ID, Body: "raw2", Status: "triaged"}); err != nil || upd.Status != canvasapi.DropStatusTriaged {
		t.Fatalf("UpdateDropItem: %v", err)
	}
	if byBoard, err := app.Scheduler.ListDropItemsByBoard(b.ID); err != nil || len(byBoard) != 1 {
		t.Fatalf("ListDropItemsByBoard: %v", err)
	}

	sess, err := app.Chat.Start(b.ID, "opencode", "fake-default", `[]`)
	if err != nil {
		t.Fatalf("Chat.Start: %v", err)
	}
	o, err := app.Scheduler.CreateOutcome(b.ID, CanvasOutcomeInput{ThoughtID: discuss.ID, SessionID: sess.ID, Summary: "sum"})
	if err != nil {
		t.Fatalf("CreateOutcome: %v", err)
	}
	if _, err := app.Scheduler.GetOutcome(o.ID); err != nil {
		t.Fatalf("GetOutcome: %v", err)
	}
	if outs, err := app.Scheduler.ListOutcomes(b.ID); err != nil || len(outs) != 1 {
		t.Fatalf("ListOutcomes: %v", err)
	}
	if rolled, err := app.Scheduler.UpdateOutcome(o.ID, CanvasOutcomeInput{Summary: "sum2", Status: "rolled_up", TargetThoughtID: th.ID}); err != nil || rolled.Status != canvasapi.OutcomeStatusRolledUp {
		t.Fatalf("UpdateOutcome: %v", err)
	}

	j1, err := app.Scheduler.CreateQueueJob(b.ID, CanvasQueueJobInput{ThoughtID: th.ID, Kind: "build", Lane: "sequential"})
	if err != nil {
		t.Fatalf("CreateQueueJob: %v", err)
	}
	j2, err := app.Scheduler.CreateQueueJob(b.ID, CanvasQueueJobInput{ThoughtID: th.ID, Kind: "verify"})
	if err != nil {
		t.Fatalf("CreateQueueJob j2: %v", err)
	}
	if _, err := app.Scheduler.GetQueueJob(j1.ID); err != nil {
		t.Fatalf("GetQueueJob: %v", err)
	}
	if jobs, err := app.Scheduler.ListQueueJobs(b.ID); err != nil || len(jobs) != 2 {
		t.Fatalf("ListQueueJobs: %v", err)
	}
	if reordered, err := app.Scheduler.ReorderQueueJobs(b.ID, []string{j2.ID, j1.ID}); err != nil || len(reordered) != 2 || reordered[0].ID != j2.ID {
		t.Fatalf("ReorderQueueJobs: %v", err)
	}
	if running, err := app.Scheduler.UpdateQueueJob(j1.ID, CanvasQueueUpdate{Status: "running", LogText: "go"}); err != nil || running.Status != canvasapi.QueueStatusRunning {
		t.Fatalf("UpdateQueueJob: %v", err)
	}
	if _, err := app.Scheduler.ReorderQueueJobs(b.ID, []string{j1.ID, j2.ID}); err == nil {
		t.Errorf("expected ReorderQueueJobs to reject running job")
	}

	im, err := app.Scheduler.CreateImproveItem(b.ID, CanvasImproveInput{Category: "tests", Title: "cover", Rationale: "why", FilePath: "f.go", LineStart: 1, LineEnd: 5})
	if err != nil {
		t.Fatalf("CreateImproveItem: %v", err)
	}
	if _, err := app.Scheduler.GetImproveItem(im.ID); err != nil {
		t.Fatalf("GetImproveItem: %v", err)
	}
	if ims, err := app.Scheduler.ListImproveItems(b.ID); err != nil || len(ims) != 1 {
		t.Fatalf("ListImproveItems: %v", err)
	}
	if _, err := app.Scheduler.UpdateImproveItem(im.ID, CanvasImproveInput{Category: "security", Title: "harden", Status: "imported"}); err != nil {
		t.Fatalf("UpdateImproveItem: %v", err)
	}

	for _, fn := range []func() error{
		func() error { return app.Scheduler.DeleteQueueJob(j1.ID) },
		func() error { return app.Scheduler.DeleteQueueJob(j2.ID) },
		func() error { return app.Scheduler.DeleteOutcome(o.ID) },
		func() error { return app.Scheduler.DeleteImproveItem(im.ID) },
		func() error { return app.Scheduler.DeleteDropItem(d.ID) },
	} {
		if err := fn(); err != nil {
			t.Fatalf("delete failed: %v", err)
		}
	}
	if rest, err := app.Scheduler.ListDropItems(p.ID); err != nil || len(rest) != 0 {
		t.Fatalf("expected 0 drops, got %d (%v)", len(rest), err)
	}

	g, err := app.Scheduler.CreateDropItem("", CanvasDropItemInput{Body: "global thought"})
	if err != nil || g.ProjectID != "" {
		t.Fatalf("CreateDropItem unscoped: %v", err)
	}
	if globals, err := app.Scheduler.ListDropItems(""); err != nil || len(globals) != 1 {
		t.Fatalf("ListDropItems unscoped: %v", err)
	}
	if scopedPlus, err := app.Scheduler.ListDropItems(p.ID); err != nil || len(scopedPlus) != 1 {
		t.Fatalf("ListDropItems scoped: %v", err)
	}
	if err := app.Scheduler.DeleteDropItem(g.ID); err != nil {
		t.Fatalf("DeleteDropItem unscoped: %v", err)
	}
}
