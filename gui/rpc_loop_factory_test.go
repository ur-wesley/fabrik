//go:build !headless

package main

import (
	"testing"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

func TestLoopFactoryThoughtKinds(t *testing.T) {
	fx := newLoopFixture(t)
	app, b := fx.app, fx.b

	for _, k := range []string{"thread", "discuss", "task", "build", "spec", "verify", "context", "note"} {
		if _, err := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{Kind: k, Title: k}); err != nil {
			t.Fatalf("CreateThought %s: %v", k, err)
		}
	}
	if _, err := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{Kind: "done", Title: "X"}); err == nil {
		t.Error("expected kind done to be rejected")
	}
	if _, err := app.Canvas.CreateEdge(b.ID, fx.discuss.ID, fx.th.ID, "rollup", false, 1); err != nil {
		t.Fatalf("CreateEdge rollup: %v", err)
	}
	if _, err := app.Canvas.CreateEdge(b.ID, fx.discuss.ID, fx.th.ID, "context", false, 0); err != nil {
		t.Fatalf("CreateEdge context: %v", err)
	}
}

func TestLoopFactoryDropItems(t *testing.T) {
	fx := newLoopFixture(t)
	app, p, b := fx.app, fx.p, fx.b

	d, opErr := app.Scheduler.CreateDropItem(p.ID, CanvasDropItemInput{Body: "raw", Kind: "note", TagsJSON: `["x"]`})
	if opErr != nil {
		t.Fatalf("CreateDropItem: %v", opErr)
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
	if upd, err := app.Scheduler.UpdateDropItem(d.ID, CanvasDropItemInput{
		BoardID: b.ID, Body: "raw2", Status: "triaged",
	}); err != nil || upd.Status != canvasapi.DropStatusTriaged {
		t.Fatalf("UpdateDropItem: %v", err)
	}
	if byBoard, err := app.Scheduler.ListDropItemsByBoard(b.ID); err != nil || len(byBoard) != 1 {
		t.Fatalf("ListDropItemsByBoard: %v", err)
	}
	if err := app.Scheduler.DeleteDropItem(d.ID); err != nil {
		t.Fatalf("DeleteDropItem: %v", err)
	}
	if rest, err := app.Scheduler.ListDropItems(p.ID); err != nil || len(rest) != 0 {
		t.Fatalf("expected 0 drops, got %d (%v)", len(rest), err)
	}
}

func TestLoopFactoryOutcomeLifecycle(t *testing.T) {
	fx := newLoopFixture(t)
	app, b := fx.app, fx.b

	sess, opErr := app.Chat.Start(b.ID, "opencode", "fake-default", `[]`)
	if opErr != nil {
		t.Fatalf("Chat.Start: %v", opErr)
	}
	o, opErr := app.Scheduler.CreateOutcome(b.ID, CanvasOutcomeInput{
		ThoughtID: fx.discuss.ID, SessionID: sess.ID, Summary: "sum",
	})
	if opErr != nil {
		t.Fatalf("CreateOutcome: %v", opErr)
	}
	if _, err := app.Scheduler.GetOutcome(o.ID); err != nil {
		t.Fatalf("GetOutcome: %v", err)
	}
	if outs, err := app.Scheduler.ListOutcomes(b.ID); err != nil || len(outs) != 1 {
		t.Fatalf("ListOutcomes: %v", err)
	}
	if rolled, err := app.Scheduler.UpdateOutcome(o.ID, CanvasOutcomeInput{
		Summary: "sum2", Status: "rolled_up", TargetThoughtID: fx.th.ID,
	}); err != nil || rolled.Status != canvasapi.OutcomeStatusRolledUp {
		t.Fatalf("UpdateOutcome: %v", err)
	}
	if err := app.Scheduler.DeleteOutcome(o.ID); err != nil {
		t.Fatalf("DeleteOutcome: %v", err)
	}
}

func TestLoopFactoryQueueLifecycle(t *testing.T) {
	fx := newLoopFixture(t)
	app, b := fx.app, fx.b

	j1, opErr := app.Scheduler.CreateQueueJob(b.ID, CanvasQueueJobInput{
		ThoughtID: fx.th.ID, Kind: "build", Lane: "sequential",
	})
	if opErr != nil {
		t.Fatalf("CreateQueueJob: %v", opErr)
	}
	j2, opErr := app.Scheduler.CreateQueueJob(b.ID, CanvasQueueJobInput{ThoughtID: fx.th.ID, Kind: "verify"})
	if opErr != nil {
		t.Fatalf("CreateQueueJob j2: %v", opErr)
	}
	if _, err := app.Scheduler.GetQueueJob(j1.ID); err != nil {
		t.Fatalf("GetQueueJob: %v", err)
	}
	if jobs, err := app.Scheduler.ListQueueJobs(b.ID); err != nil || len(jobs) != 2 {
		t.Fatalf("ListQueueJobs: %v", err)
	}
	if reordered, err := app.Scheduler.ReorderQueueJobs(b.ID, []string{j2.ID, j1.ID}); err != nil ||
		len(reordered) != 2 || reordered[0].ID != j2.ID {
		t.Fatalf("ReorderQueueJobs: %v", err)
	}
	if running, err := app.Scheduler.UpdateQueueJob(j1.ID, CanvasQueueUpdate{
		Status: "running", LogText: "go",
	}); err != nil || running.Status != canvasapi.QueueStatusRunning {
		t.Fatalf("UpdateQueueJob: %v", err)
	}
	if _, err := app.Scheduler.ReorderQueueJobs(b.ID, []string{j1.ID, j2.ID}); err == nil {
		t.Errorf("expected ReorderQueueJobs to reject running job")
	}
	if err := app.Scheduler.DeleteQueueJob(j1.ID); err != nil {
		t.Fatalf("DeleteQueueJob j1: %v", err)
	}
	if err := app.Scheduler.DeleteQueueJob(j2.ID); err != nil {
		t.Fatalf("DeleteQueueJob j2: %v", err)
	}
}

func TestLoopFactoryImproveLifecycle(t *testing.T) {
	fx := newLoopFixture(t)
	app, b := fx.app, fx.b

	im, opErr := app.Scheduler.CreateImproveItem(b.ID, CanvasImproveInput{
		Category: "tests", Title: "cover", Rationale: "why", FilePath: "f.go", LineStart: 1, LineEnd: 5,
	})
	if opErr != nil {
		t.Fatalf("CreateImproveItem: %v", opErr)
	}
	if _, err := app.Scheduler.GetImproveItem(im.ID); err != nil {
		t.Fatalf("GetImproveItem: %v", err)
	}
	if ims, err := app.Scheduler.ListImproveItems(b.ID); err != nil || len(ims) != 1 {
		t.Fatalf("ListImproveItems: %v", err)
	}
	if _, err := app.Scheduler.UpdateImproveItem(im.ID, CanvasImproveInput{
		Category: "security", Title: "harden", Status: "imported",
	}); err != nil {
		t.Fatalf("UpdateImproveItem: %v", err)
	}
	if err := app.Scheduler.DeleteImproveItem(im.ID); err != nil {
		t.Fatalf("DeleteImproveItem: %v", err)
	}
}

func TestLoopFactoryUnscopedDrop(t *testing.T) {
	fx := newLoopFixture(t)
	app, p := fx.app, fx.p

	g, opErr := app.Scheduler.CreateDropItem("", CanvasDropItemInput{Body: "global thought"})
	if opErr != nil || g.ProjectID != "" {
		t.Fatalf("CreateDropItem unscoped: %v", opErr)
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

// loopFixture holds an isolated project, board, and root/discuss thoughts.
type loopFixture struct {
	app     *App
	p       *CanvasProject
	b       *CanvasBoard
	th      *CanvasThought
	discuss *CanvasThought
}

// newLoopFixture creates an isolated project, board, and root/discuss thoughts.
func newLoopFixture(t *testing.T) *loopFixture {
	t.Helper()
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
	discuss, err := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{Kind: "discuss", Title: "D"})
	if err != nil {
		t.Fatalf("CreateThought discuss: %v", err)
	}
	return &loopFixture{app: app, p: p, b: b, th: th, discuss: discuss}
}
