package canvasapi

import (
	"context"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func setupSchedulerAPITest(t *testing.T) (string, canvasstore.Board) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	ResetForTest()
	t.Cleanup(ResetForTest)

	p, err := CreateProject("SchedAPI", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := CreateBoard(p.ID, "Main")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	return p.ID, b
}

func TestSchedulerEnqueueResolvesDefaultsAndPreview(t *testing.T) {
	_, b := setupSchedulerAPITest(t)
	repo := t.TempDir()
	st, err := issuestore.Open(background(), repo)
	if err != nil {
		t.Fatalf("issuestore.Open: %v", err)
	}
	iss, err := st.Create(background(), issuestore.CreateInput{
		Title:      "Wire queue preview",
		Body:       "Show issue acceptance before running",
		Acceptance: "Preview includes acceptance text",
		Kind:       "feature",
	})
	if cerr := st.Close(); cerr != nil {
		t.Fatalf("issuestore.Close: %v", cerr)
	}
	if err != nil {
		t.Fatalf("issuestore.Create: %v", err)
	}

	job, err := SchedulerEnqueue(b.ID, canvasstore.QueueJobInput{
		RepoPath: repo,
		IssueID:  iss.ID,
		Kind:     "build",
	})
	if err != nil {
		t.Fatalf("SchedulerEnqueue: %v", err)
	}
	if job.Provider != "opencode" {
		t.Fatalf("expected default provider opencode, got %q", job.Provider)
	}
	if job.Model == "" {
		t.Fatalf("expected resolved default model, got empty")
	}
	if job.Title != "Wire queue preview" {
		t.Fatalf("expected resolved job title %q, got %q", "Wire queue preview", job.Title)
	}

	prev, err := SchedulerPreviewJob(job.ID)
	if err != nil {
		t.Fatalf("SchedulerPreviewJob: %v", err)
	}
	if prev.IssueID != iss.ID || prev.IssueTitle != "Wire queue preview" {
		t.Fatalf("unexpected issue preview: %+v", prev)
	}
	if prev.PromptMarkdown == "" {
		t.Fatal("expected non-empty PromptMarkdown")
	}
}

func TestSchedulerProcessBoardStreamsFakeACPAndCancel(t *testing.T) {
	_, b := setupSchedulerAPITest(t)
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "hello.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	th, err := CreateThought(b.ID, ThoughtInput{Kind: "task", Title: "Implement feature", Body: "Write code"})
	if err != nil {
		t.Fatalf("CreateThought: %v", err)
	}
	j1, err := SchedulerEnqueue(b.ID, canvasstore.QueueJobInput{
		RepoPath:  repo,
		ThoughtID: th.ID,
		Kind:      "build",
		Provider:  "opencode",
		Model:     "fake-reasoner",
	})
	if err != nil {
		t.Fatalf("SchedulerEnqueue: %v", err)
	}
	j2, err := SchedulerEnqueue(b.ID, canvasstore.QueueJobInput{
		RepoPath:  repo,
		ThoughtID: th.ID,
		Kind:      "verify",
		Provider:  "cursor",
		Model:     "fake-default",
	})
	if err != nil {
		t.Fatalf("SchedulerEnqueue j2: %v", err)
	}
	if cerr := SchedulerCancelJob(j2.ID); cerr != nil {
		t.Fatalf("SchedulerCancelJob queued: %v", cerr)
	}
	got2, err := GetQueueJob(j2.ID)
	if err != nil {
		t.Fatalf("GetQueueJob j2: %v", err)
	}
	if got2.Status != canvasstore.QueueStatusCancelled {
		t.Fatalf("expected j2 cancelled, got %q", got2.Status)
	}

	var mu sync.Mutex
	var events []SchedulerQueueEvent
	if perr := SchedulerProcessBoard(b.ID, func(ev SchedulerQueueEvent) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	}); perr != nil {
		t.Fatalf("SchedulerProcessBoard: %v", perr)
	}

	got1, err := GetQueueJob(j1.ID)
	if err != nil {
		t.Fatalf("GetQueueJob j1: %v", err)
	}
	if got1.Status != canvasstore.QueueStatusDone {
		t.Fatalf("expected j1 done, got %q (err=%q)", got1.Status, got1.ErrorText)
	}
	if got1.LogText == "" {
		t.Fatal("expected non-empty LogText from FakeProvider stream")
	}
	if got1.Title != "Implement feature" {
		t.Fatalf("expected thought title %q, got %q", "Implement feature", got1.Title)
	}
	if got1.TokensIn <= 0 || got1.TokensOut <= 0 {
		t.Fatalf("expected non-zero persisted tokens, got in=%d out=%d", got1.TokensIn, got1.TokensOut)
	}

	mu.Lock()
	defer mu.Unlock()
	sawStream := false
	sawTokens := false
	for _, ev := range events {
		if ev.Event == SchedulerEventStream && ev.StreamEvent != nil {
			sawStream = true
			if ev.TokensIn > 0 || ev.TokensOut > 0 {
				sawTokens = true
			}
		}
	}
	if !sawStream {
		t.Fatalf("expected at least one %q event with StreamEvent", SchedulerEventStream)
	}
	if !sawTokens {
		t.Fatal("expected live stream events to carry non-zero token counts")
	}
}

func TestSchedulerStartBoardReportsProcessError(t *testing.T) {
	_, _ = setupSchedulerAPITest(t)
	done := make(chan SchedulerQueueEvent, 1)
	SchedulerStartBoard("cb-nonexistent", func(ev SchedulerQueueEvent) {
		select {
		case done <- ev:
		default:
		}
	})
	select {
	case ev := <-done:
		if strings.TrimSpace(ev.Message) == "" {
			t.Fatalf("expected non-empty error message, got %+v", ev)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timeout waiting for SchedulerStartBoard process error")
	}
}

func TestCaptureRepoDiffIncludesTrackedAndUntracked(t *testing.T) {
	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := osexec.CommandContext(context.Background(), "git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	runGit("init")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("line1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "tracked.txt")
	runGit("commit", "-m", "init")

	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("line1\nline2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	brandCode := []byte("package main\nfunc main() {}\n")
	if err := os.WriteFile(filepath.Join(repo, "brand_new.go"), brandCode, 0o644); err != nil {
		t.Fatal(err)
	}

	diff := captureRepoDiff(background(), repo)
	if !strings.Contains(diff, "diff --git a/tracked.txt b/tracked.txt") {
		t.Fatalf("expected tracked.txt diff, got:\n%s", diff)
	}
	if !strings.Contains(diff, "diff --git a/brand_new.go b/brand_new.go") || !strings.Contains(diff, "+package main") {
		t.Fatalf("expected untracked brand_new.go diff, got:\n%s", diff)
	}
}

func TestSchedulerEnqueueAndPrepareHandleOrchestration(t *testing.T) {
	_, b := setupSchedulerAPITest(t)
	cfg, err := GetCanvasConfigFull()
	if err != nil {
		t.Fatalf("GetCanvasConfigFull: %v", err)
	}
	cfg.Build.DefaultOrchestrator = canvasstore.BuildAgentOrchestrator
	cfg.Build.DefaultSubagents = []string{"explore", "builder", "tester", "reviewer"}
	cfg.Build.FastSubagentModel = "fast-scout-1"
	cfg.Build.SubagentModels = map[string]string{"builder": "sonnet-builder"}
	cfg.Build.MaxRetries = 3
	if _, serr := canvasstore.SaveCanvasConfig(background(), canvasstore.SaveCanvasConfigInput{Config: cfg}); serr != nil {
		t.Fatalf("SaveCanvasConfig: %v", serr)
	}

	job, err := SchedulerEnqueue(b.ID, canvasstore.QueueJobInput{
		RepoPath: t.TempDir(),
		Kind:     canvasstore.QueueKindBuild,
		Title:    "Build with orchestrator",
	})
	if err != nil {
		t.Fatalf("SchedulerEnqueue: %v", err)
	}
	if job.Agent != canvasstore.BuildAgentOrchestrator {
		t.Fatalf("expected agent %q, got %q", canvasstore.BuildAgentOrchestrator, job.Agent)
	}
	if len(job.AllowedSubagents) != 4 {
		t.Fatalf("expected 4 default subagents, got %v", job.AllowedSubagents)
	}
	if job.SubagentModels["builder"] != "sonnet-builder" {
		t.Fatalf("expected snapshotted builder subagent model, got %+v", job.SubagentModels)
	}
	prev, err := SchedulerPreviewJob(job.ID)
	if err != nil {
		t.Fatalf("SchedulerPreviewJob: %v", err)
	}
	if prev.Agent != canvasstore.BuildAgentOrchestrator ||
		prev.FastSubagentModel != "fast-scout-1" ||
		prev.MaxRetries != 3 ||
		prev.SubagentModels["builder"] != "sonnet-builder" {
		t.Fatalf("unexpected preview orchestration: %+v", prev)
	}
	if !strings.Contains(prev.PromptMarkdown, "Orchestrator") {
		t.Fatalf("expected Orchestrator guidance in PromptMarkdown, got:\n%s", prev.PromptMarkdown)
	}
	prov, err := providerFor(background(), prev.Provider, prev.Model)
	if err != nil {
		t.Fatalf("providerFor: %v", err)
	}
	handle, isPar, err := prepareQueueExecutionHandle(background(), queueHandleInput{
		prov: prov, job: job, prev: prev, provider: prev.Provider, model: prev.Model,
	})
	if err != nil {
		t.Fatalf("prepareQueueExecutionHandle: %v", err)
	}
	if isPar {
		t.Fatal("build job must not be parallel read-only")
	}
	if handle.Agent != canvasstore.BuildAgentOrchestrator ||
		!handle.HasAllowedSubagents ||
		handle.FastModel != "fast-scout-1" ||
		handle.MaxRetries != 3 ||
		handle.SubagentModels["builder"] != "sonnet-builder" {
		t.Fatalf("unexpected SessionHandle orchestration fields: %+v", handle)
	}
	if !handle.Headless {
		t.Fatalf("queue job handle must be headless: %+v", handle)
	}
}

func TestSchedulerDiscussHandleAllowsCanvasAccess(t *testing.T) {
	_, b := setupSchedulerAPITest(t)
	job, err := SchedulerEnqueue(b.ID, canvasstore.QueueJobInput{
		RepoPath: t.TempDir(),
		Kind:     canvasstore.QueueKindDiscuss,
		Title:    "Explore cache strategy",
	})
	if err != nil {
		t.Fatalf("SchedulerEnqueue discuss: %v", err)
	}
	prev, err := SchedulerPreviewJob(job.ID)
	if err != nil {
		t.Fatalf("SchedulerPreviewJob discuss: %v", err)
	}
	prov, err := providerFor(background(), prev.Provider, prev.Model)
	if err != nil {
		t.Fatalf("providerFor: %v", err)
	}
	handle, isPar, err := prepareQueueExecutionHandle(background(), queueHandleInput{
		prov: prov, job: job, prev: prev, provider: prev.Provider, model: prev.Model,
	})
	if err != nil {
		t.Fatalf("prepareQueueExecutionHandle discuss: %v", err)
	}
	if !isPar {
		t.Fatal("discuss job must remain parallel read-only for repo diffs")
	}
	if handle.Agent != "discuss" {
		t.Fatalf("expected agent discuss, got %q", handle.Agent)
	}
	if handle.AccessMode != canvasstore.AccessModeFull {
		t.Fatalf("expected discuss AccessMode %q, got %q", canvasstore.AccessModeFull, handle.AccessMode)
	}
}
