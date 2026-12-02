//go:build !headless

package main

import "testing"

func TestCanvasFeatureGanttServiceRPC(t *testing.T) {
	useTempSchedulerDir(t)
	app := NewApp(nil)

	proj, err := app.Canvas.CreateProject("Gantt Svc", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	board, err := app.Canvas.CreateBoard(proj.ID, "Main")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	root, err := app.Canvas.CreateThought(board.ID, CanvasThoughtInput{
		Kind:  "root",
		Title: "Root Feature",
	})
	if err != nil {
		t.Fatalf("CreateThought root: %v", err)
	}
	task, err := app.Canvas.CreateThought(board.ID, CanvasThoughtInput{
		Kind:  "task",
		Title: "Task One",
	})
	if err != nil {
		t.Fatalf("CreateThought task: %v", err)
	}
	if _, stepErr := app.Canvas.CreateEdge(board.ID, root.ID, task.ID, "leads_to", false, 1); stepErr != nil {
		t.Fatalf("CreateEdge: %v", stepErr)
	}

	snap, err := app.Scheduler.FeatureGantt(board.ID, root.ID)
	if err != nil {
		t.Fatalf("FeatureGantt: %v", err)
	}
	if snap.RootThought.ID != root.ID {
		t.Fatalf("expected root %s, got %s", root.ID, snap.RootThought.ID)
	}
	if len(snap.Bars) < 2 {
		t.Fatalf("expected planned build+verify bars, got %d", len(snap.Bars))
	}
	if snap.Nodes == nil || snap.Milestones == nil || snap.Dependencies == nil ||
		snap.Runs == nil || snap.AvailableRoots == nil {
		t.Fatal("expected all snapshot slices to be non-nil")
	}
}
