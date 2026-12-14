//go:build !headless

package main

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/guiapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

func useTempSchedulerDir(t *testing.T) {
	t.Helper()
	useTempCanvasDir(t)
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	t.Cleanup(guiapi.ResetForTest)
}

func collectSchedulerEvents() (events.Emitter, *sync.Mutex, map[string]int) {
	var mu sync.Mutex
	counts := map[string]int{}
	emitter := events.Func(func(name string, _ any) {
		mu.Lock()
		counts[name]++
		mu.Unlock()
	})
	return emitter, &mu, counts
}

func eventCount(mu *sync.Mutex, counts map[string]int, name string) int {
	mu.Lock()
	defer mu.Unlock()
	return counts[name]
}

func TestSchedulerRollupEmitsOutcomeReady(t *testing.T) {
	useTempSchedulerDir(t)
	emitter, mu, counts := collectSchedulerEvents()
	app := NewApp(emitter)

	p, err := app.Canvas.CreateProject("Sched Svc", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "Sched Board")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	discuss, err := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{Kind: "discuss", Title: "D", Body: "use JWT"})
	if err != nil {
		t.Fatalf("CreateThought discuss: %v", err)
	}
	target, err := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{Kind: "thread", Title: "T", Body: "base"})
	if err != nil {
		t.Fatalf("CreateThought target: %v", err)
	}

	out, err := app.Scheduler.Rollup(b.ID, discuss.ID, target.ID, "decided JWT", "", true, "Auth decision")
	if err != nil {
		t.Fatalf("Scheduler.Rollup: %v", err)
	}
	if out.ID == "" {
		t.Fatal("expected outcome id")
	}
	if eventCount(mu, counts, CanvasEventOutcomeReady) != 1 {
		t.Errorf("expected 1 %s, got %v", CanvasEventOutcomeReady, counts)
	}
	got, err := app.Canvas.GetThought(target.ID)
	if err != nil {
		t.Fatalf("GetThought: %v", err)
	}
	if got.Body == "base" {
		t.Error("expected target body to gain rollup block")
	}
}

func TestSchedulerTriageApplyEmitsDropUpdated(t *testing.T) {
	useTempSchedulerDir(t)
	emitter, mu, counts := collectSchedulerEvents()
	app := NewApp(emitter)

	p, opErr := app.Canvas.CreateProject("Triage Svc", "")
	if opErr != nil {
		t.Fatalf("CreateProject: %v", opErr)
	}
	b, opErr := app.Canvas.CreateBoard(p.ID, "Triage Board")
	if opErr != nil {
		t.Fatalf("CreateBoard: %v", opErr)
	}
	if _, err := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{
		Kind: "thread", Title: "Auth service", Body: "JWT redis",
	}); err != nil {
		t.Fatalf("CreateThought: %v", err)
	}
	if _, err := app.Scheduler.CreateDropItem(p.ID, CanvasDropItemInput{
		BoardID: b.ID, Body: "Auth must never log tokens",
	}); err != nil {
		t.Fatalf("CreateDropItem: %v", err)
	}
	if _, err := app.Scheduler.CreateDropItem(p.ID, CanvasDropItemInput{BoardID: b.ID, Body: "pasta recipe"}); err != nil {
		t.Fatalf("CreateDropItem: %v", err)
	}

	sugs, opErr := app.Scheduler.Triage(b.ID)
	if opErr != nil || len(sugs) != 2 {
		t.Fatalf("Triage: %v, len=%d", opErr, len(sugs))
	}
	if eventCount(mu, counts, CanvasEventDropUpdated) != 1 {
		t.Errorf("expected triage to emit %s", CanvasEventDropUpdated)
	}
	if err := app.Scheduler.ApplyTriage(b.ID, sugs); err != nil {
		t.Fatalf("ApplyTriage: %v", err)
	}
	if eventCount(mu, counts, CanvasEventDropUpdated) != 2 {
		t.Errorf("expected apply to emit %s again, got %v", CanvasEventDropUpdated, counts)
	}
	drops, opErr := app.Scheduler.ListDropItemsByBoard(b.ID)
	if opErr != nil {
		t.Fatalf("ListDropItemsByBoard: %v", opErr)
	}
	for _, d := range drops {
		if d.Status != "triaged" {
			t.Errorf("expected triaged, got %q", d.Status)
		}
	}
}

func TestSchedulerQueueEnqueueProcessEmitsQueueUpdated(t *testing.T) {
	useTempSchedulerDir(t)
	emitter, mu, counts := collectSchedulerEvents()
	app := NewApp(emitter)

	p, opErr := app.Canvas.CreateProject("Queue Svc", "")
	if opErr != nil {
		t.Fatalf("CreateProject: %v", opErr)
	}
	b, opErr := app.Canvas.CreateBoard(p.ID, "Queue Board")
	if opErr != nil {
		t.Fatalf("CreateBoard: %v", opErr)
	}
	th, opErr := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{Kind: "build", Title: "B"})
	if opErr != nil {
		t.Fatalf("CreateThought: %v", opErr)
	}

	j1, opErr := app.Scheduler.Enqueue(b.ID, CanvasQueueJobInput{ThoughtID: th.ID, Kind: "build", Lane: "sequential"})
	if opErr != nil {
		t.Fatalf("Enqueue: %v", opErr)
	}
	if _, err := app.Scheduler.Enqueue(b.ID, CanvasQueueJobInput{ThoughtID: th.ID, Kind: "verify"}); err != nil {
		t.Fatalf("Enqueue verify: %v", err)
	}
	if eventCount(mu, counts, CanvasEventQueueUpdated) != 2 {
		t.Fatalf("expected 2 queue events after enqueue, got %v", counts)
	}

	if err := app.Scheduler.ProcessBoard(b.ID); err != nil {
		t.Fatalf("ProcessBoard: %v", err)
	}
	if eventCount(mu, counts, CanvasEventQueueUpdated) < 4 {
		t.Errorf("expected process to emit queue events, got %v", counts)
	}
	got, opErr := app.Scheduler.GetQueueJob(j1.ID)
	if opErr != nil {
		t.Fatalf("GetQueueJob: %v", opErr)
	}
	if got.Status != "done" || got.LogText == "" {
		t.Errorf("expected done with LogText, got %+v", got)
	}
	if eventCount(mu, counts, CanvasEventQueueStream) == 0 {
		t.Errorf("expected stream events %s, got %v", CanvasEventQueueStream, counts)
	}
}

func TestSchedulerPreviewCancelAndModelUpdate(t *testing.T) {
	useTempSchedulerDir(t)
	emitter, mu, counts := collectSchedulerEvents()
	app := NewApp(emitter)

	p, opErr := app.Canvas.CreateProject("Preview Svc", "")
	if opErr != nil {
		t.Fatalf("CreateProject: %v", opErr)
	}
	b, opErr := app.Canvas.CreateBoard(p.ID, "Preview Board")
	if opErr != nil {
		t.Fatalf("CreateBoard: %v", opErr)
	}
	th, opErr := app.Canvas.CreateThought(b.ID, CanvasThoughtInput{
		Kind: "task", Title: "Build widget", Body: "Implement widget",
	})
	if opErr != nil {
		t.Fatalf("CreateThought: %v", opErr)
	}

	job, opErr := app.Scheduler.Enqueue(b.ID, CanvasQueueJobInput{ThoughtID: th.ID, Kind: "build"})
	if opErr != nil {
		t.Fatalf("Enqueue: %v", opErr)
	}
	if job.Provider != "opencode" || job.Model == "" {
		t.Fatalf("expected resolved default provider/model, got %q / %q", job.Provider, job.Model)
	}

	upd, opErr := app.Scheduler.UpdateQueueJob(job.ID, CanvasQueueUpdate{Provider: "cursor", Model: "fake-reasoner"})
	if opErr != nil || upd.Provider != "cursor" || upd.Model != "fake-reasoner" {
		t.Fatalf("UpdateQueueJob: %v", opErr)
	}

	prev, opErr := app.Scheduler.PreviewJob(job.ID)
	if opErr != nil || prev.Provider != "cursor" || prev.Model != "fake-reasoner" ||
		prev.PromptMarkdown == "" || prev.ThoughtTitle != "Build widget" {
		t.Fatalf("PreviewJob: %v, %+v", opErr, prev)
	}

	if err := app.Scheduler.CancelJob(job.ID); err != nil {
		t.Fatalf("CancelJob: %v", err)
	}
	got, opErr := app.Scheduler.GetQueueJob(job.ID)
	if opErr != nil || got.Status != "cancelled" {
		t.Fatalf("expected cancelled, got %+v (%v)", got, opErr)
	}
	if eventCount(mu, counts, CanvasEventQueueUpdated) == 0 {
		t.Errorf("expected queue updated event on cancel")
	}
}

func TestSchedulerScanImportEmitsImproveUpdated(t *testing.T) {
	useTempSchedulerDir(t)
	emitter, mu, counts := collectSchedulerEvents()
	app := NewApp(emitter)

	p, err := app.Canvas.CreateProject("Improve Svc", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "Improve Board")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	repo := t.TempDir()
	writeErr := os.WriteFile(
		filepath.Join(repo, "main.go"), []byte("package main\n// TODO: cleanup\nfunc main() {}\n"), 0o644,
	)
	if writeErr != nil {
		t.Fatalf("write go file: %v", writeErr)
	}

	items, err := app.Scheduler.ScanImprove(b.ID, repo)
	if err != nil || len(items) == 0 {
		t.Fatalf("ScanImprove: %v, len=%d", err, len(items))
	}
	if eventCount(mu, counts, CanvasEventImproveUpdated) != 1 {
		t.Errorf("expected 1 %s, got %v", CanvasEventImproveUpdated, counts)
	}

	th, err := app.Scheduler.ImportImprove(b.ID, items[0].ID, false, "")
	if err != nil || th.Kind != "root" {
		t.Fatalf("ImportImprove: %v", err)
	}
	if eventCount(mu, counts, CanvasEventImproveUpdated) != 2 {
		t.Errorf("expected import to emit %s again, got %v", CanvasEventImproveUpdated, counts)
	}
}

func TestSchedulerOpenIssueAsRootValidation(t *testing.T) {
	useTempSchedulerDir(t)
	app := NewApp(nil)

	p, err := app.Canvas.CreateProject("Open Svc", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := app.Canvas.CreateBoard(p.ID, "Open Board")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	if _, err := app.Scheduler.OpenIssueAsRoot(b.ID, t.TempDir(), "f-missing"); err == nil {
		t.Error("expected missing issue to fail")
	}
	if _, err := app.Scheduler.OpenIssueAsRoot(b.ID, "", "f-x"); err == nil {
		t.Error("expected empty repo to fail")
	}
}

func TestSchedulerParallelEnqueueAndBoardPauseResumeRPC(t *testing.T) {
	useTempSchedulerDir(t)
	emitter, mu, counts := collectSchedulerEvents()
	app := NewApp(emitter)

	p, opErr := app.Canvas.CreateProject("Par Svc", "")
	if opErr != nil {
		t.Fatalf("CreateProject: %v", opErr)
	}
	b, opErr := app.Canvas.CreateBoard(p.ID, "Par Board")
	if opErr != nil {
		t.Fatalf("CreateBoard: %v", opErr)
	}
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "app.go"), []byte("package main\n// TODO: harden\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	jPar, opErr := app.Scheduler.Enqueue(b.ID, CanvasQueueJobInput{RepoPath: repo, Kind: "improve"})
	if opErr != nil || jPar.Lane != "parallel" {
		t.Fatalf("Enqueue parallel improve: %v", opErr)
	}

	if st, err := app.Scheduler.PauseBoard(b.ID, false); err != nil || !st.Paused {
		t.Fatalf("PauseBoard: %v", err)
	}
	if st, err := app.Scheduler.ResumeBoard(b.ID); err != nil || st.Paused {
		t.Fatalf("ResumeBoard: %v", err)
	}
	if err := app.Scheduler.ProcessBoard(b.ID); err != nil {
		t.Fatalf("ProcessBoard: %v", err)
	}
	var got *CanvasQueueJob
	deadline := time.Now().Add(5 * time.Second)
	for {
		got, opErr = app.Scheduler.GetQueueJob(jPar.ID)
		if opErr == nil && got.Status == "done" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected parallel improve job done, got %+v (%v)", got, opErr)
		}
		time.Sleep(15 * time.Millisecond)
	}
	if eventCount(mu, counts, CanvasEventQueueUpdated) == 0 {
		t.Errorf("expected queue updated events")
	}
}
