package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/homeapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

func newResolverCore(t *testing.T) *coreServices {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	hub := events.NewHub(events.NewMulti())
	core := newCoreServices(ctx, hub, "test")
	attachTestT3Core(t, core, hub)
	t.Cleanup(core.shutdown)
	return core
}

func TestAccessResolverResolvesOwningRepo(t *testing.T) {
	useTempCanvasDir(t)
	core := newResolverCore(t)
	r := newAccessResolver(core)

	repo := filepath.Join(t.TempDir(), "a")
	if err := os.MkdirAll(repo, 0o750); err != nil {
		t.Fatal(err)
	}
	p, err := canvasapi.CreateProject("Resolve A", repo)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := canvasapi.CreateBoard(p.ID, "board")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	th, err := canvasapi.CreateThought(b.ID, canvasapi.ThoughtInput{Kind: canvasapi.ThoughtKindIdea, Title: "idea"})
	if err != nil {
		t.Fatalf("CreateThought: %v", err)
	}
	th2, err := canvasapi.CreateThought(b.ID, canvasapi.ThoughtInput{Kind: canvasapi.ThoughtKindIdea, Title: "idea 2"})
	if err != nil {
		t.Fatalf("CreateThought 2: %v", err)
	}
	br, err := canvasapi.CreateBranch(b.ID, "candidate", "", canvasapi.BranchStatusDraft)
	if err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	edge, err := canvasapi.CreateEdge(b.ID, th.ID, th2.ID, canvasapi.EdgeKindRelates, false, 0)
	if err != nil {
		t.Fatalf("CreateEdge: %v", err)
	}
	sess, err := core.Chat.Start(b.ID, "opencode", "fake-default", "{}")
	if err != nil {
		t.Fatalf("Chat.Start: %v", err)
	}
	job, err := canvasapi.CreateQueueJob(b.ID, canvasapi.QueueJobInput{Title: "job", Kind: "verify"})
	if err != nil {
		t.Fatalf("CreateQueueJob: %v", err)
	}
	drop, err := canvasapi.CreateDropItem(p.ID, canvasapi.DropItemInput{Body: "drop", Kind: "idea"})
	if err != nil {
		t.Fatalf("CreateDropItem: %v", err)
	}
	outcome, err := canvasapi.CreateOutcome(b.ID, canvasapi.OutcomeInput{Summary: "done"})
	if err != nil {
		t.Fatalf("CreateOutcome: %v", err)
	}
	improve, err := canvasapi.CreateImproveItem(b.ID, canvasapi.ImproveItemInput{Title: "improve", RepoPath: repo})
	if err != nil {
		t.Fatalf("CreateImproveItem: %v", err)
	}

	wf, err := canvasapi.CanvasSaveWorkflow(p.ID, repo, noopWorkflowDefinition(t, "run-wf"), "project")
	if err != nil {
		t.Fatalf("CanvasSaveWorkflow: %v", err)
	}

	cases := []struct {
		kind remoteserver.ResourceKind
		id   string
		want string
	}{
		{remoteserver.ResProject, p.ID, repo},
		{remoteserver.ResBoard, b.ID, repo},
		{remoteserver.ResThought, th.ID, repo},
		{remoteserver.ResBranch, br.ID, repo},
		{remoteserver.ResEdge, edge.ID, repo},
		{remoteserver.ResChatSession, sess.ID, repo},
		{remoteserver.ResQueueJob, job.ID, repo},
		{remoteserver.ResDropItem, drop.ID, repo},
		{remoteserver.ResOutcome, outcome.ID, repo},
		{remoteserver.ResImproveItem, improve.ID, repo},
		{remoteserver.ResWorkflow, wf.ID, repo},
	}
	for _, c := range cases {
		got, err := r.RepoFor(c.kind, c.id)
		if err != nil {
			t.Errorf("RepoFor(%s, %s): %v", c.kind, c.id, err)
			continue
		}
		if got != c.want {
			t.Errorf("RepoFor(%s, %s) = %q, want %q", c.kind, c.id, got, c.want)
		}
	}
}

func TestAccessResolverPathIsItself(t *testing.T) {
	useTempCanvasDir(t)
	r := newAccessResolver(newResolverCore(t))
	dir := t.TempDir()
	got, err := r.RepoFor(remoteserver.ResPath, filepath.Join(dir, "x", "..", "y"))
	if err != nil {
		t.Fatalf("RepoFor path: %v", err)
	}
	if want := filepath.Join(dir, "y"); got != want {
		t.Fatalf("RepoFor path = %q, want %q", got, want)
	}
	if _, err := r.RepoFor(remoteserver.ResPath, "relative/dir"); err == nil {
		t.Fatal("relative path must fail closed")
	}
}

func TestAccessResolverUnknownIDFails(t *testing.T) {
	useTempCanvasDir(t)
	r := newAccessResolver(newResolverCore(t))
	kinds := []remoteserver.ResourceKind{
		remoteserver.ResProject, remoteserver.ResBoard, remoteserver.ResThought,
		remoteserver.ResBranch, remoteserver.ResEdge, remoteserver.ResChatSession,
		remoteserver.ResTerminalSession, remoteserver.ResWorkflow, remoteserver.ResWorkflowRun,
		remoteserver.ResQueueJob, remoteserver.ResDropItem, remoteserver.ResOutcome,
		remoteserver.ResImproveItem, remoteserver.ResChangeSet,
	}
	for _, k := range kinds {
		if _, err := r.RepoFor(k, "does-not-exist"); err == nil {
			t.Errorf("RepoFor(%s, unknown) returned no error", k)
		}
	}
}

func TestAccessResolverProjectWithoutRepoFails(t *testing.T) {
	useTempCanvasDir(t)
	r := newAccessResolver(newResolverCore(t))
	p, err := canvasapi.CreateProject("Virtual", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := canvasapi.CreateBoard(p.ID, "board")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	if _, err := r.RepoFor(remoteserver.ResProject, p.ID); !errors.Is(err, errNoRepo) {
		t.Fatalf("project without repo: got %v, want errNoRepo", err)
	}
	if _, err := r.RepoFor(remoteserver.ResBoard, b.ID); !errors.Is(err, errNoRepo) {
		t.Fatalf("board of project without repo: got %v, want errNoRepo", err)
	}
}

func TestAccessResolverGlobalWorkflowFails(t *testing.T) {
	useTempCanvasDir(t)
	r := newAccessResolver(newResolverCore(t))
	w, err := canvasapi.CanvasSaveWorkflow("", "", canvasapi.FlowPresetDefinition{Slug: "global-wf"}, "global")
	if err != nil {
		t.Fatalf("CanvasSaveWorkflow: %v", err)
	}
	got, err := r.RepoFor(remoteserver.ResWorkflow, w.ID)
	if !errors.Is(err, errGlobalWorkflow) || got != "" {
		t.Fatalf("global workflow: got %q, %v; want empty path and errGlobalWorkflow", got, err)
	}
}

func TestAccessResolverChangeSetWithoutRepoFails(t *testing.T) {
	useTempCanvasDir(t)
	t.Setenv("FABRIK_HOME_DIR", t.TempDir())
	r := newAccessResolver(newResolverCore(t))
	cs := &homeapi.ChangeSet{
		ID:        "cs_resolve_test_1",
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Changes:   []homeapi.Change{{Op: "noop", Summary: "no repo"}},
	}
	if err := homeapi.SaveChangeSet(cs); err != nil {
		t.Fatalf("SaveChangeSet: %v", err)
	}
	if _, err := canvasapi.GetChangeSet(cs.ID); err != nil {
		t.Fatalf("GetChangeSet: %v", err)
	}
	_, err := r.RepoFor(remoteserver.ResChangeSet, cs.ID)
	if err == nil || !strings.Contains(err.Error(), "carries no repo path or project") {
		t.Fatalf("change set without repo: got %v, want fail-closed no-repo error", err)
	}
}

// An unknown or finished wiki run has no repo, so it is denied (fail-closed).
func TestAccessResolverWikiRunFailsClosed(t *testing.T) {
	useTempCanvasDir(t)
	r := newAccessResolver(newResolverCore(t))
	if _, err := r.RepoFor(remoteserver.ResWikiRun, "wiki-missing"); err == nil {
		t.Fatal("unknown wiki run must fail closed")
	}
}

// TestAccessResolverKnownWikiRunResolvesToItsRepo starts a real deterministic build and holds it at its first
// progress event. The run is registered by then, so it resolves to its repo while it runs.
func TestAccessResolverKnownWikiRunResolvesToItsRepo(t *testing.T) {
	useTempCanvasDir(t)
	repo := t.TempDir()
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	canvasapi.SetWikiProgressEmitter(func(string, any) {
		once.Do(func() {
			close(started)
			<-release
		})
	})
	t.Cleanup(func() { canvasapi.SetWikiProgressEmitter(nil) })
	runID, err := canvasapi.WikiStartBuild(canvasapi.WikiBuildOpts{RepoPath: repo, Mode: "deterministic"})
	if err != nil {
		t.Fatalf("WikiStartBuild: %v", err)
	}
	t.Cleanup(func() { _ = canvasapi.WikiCancelBuild(runID) })
	t.Cleanup(func() { close(release) })
	<-started

	want, err := cleanRepoPath(repo)
	if err != nil {
		t.Fatal(err)
	}
	r := newAccessResolver(newResolverCore(t))
	got, err := r.RepoFor(remoteserver.ResWikiRun, runID)
	if err != nil {
		t.Fatalf("running wiki run: %v", err)
	}
	if got != want {
		t.Fatalf("wiki run repo = %q, want %q", got, want)
	}
}

func TestAccessResolverTerminalUnknownSessionFails(t *testing.T) {
	useTempCanvasDir(t)
	r := newAccessResolver(newResolverCore(t))
	if _, err := r.RepoFor(remoteserver.ResTerminalSession, "term-missing"); err == nil {
		t.Fatal("unknown terminal session must fail closed")
	}
}

func TestAccessResolverQueueJobRepo(t *testing.T) {
	useTempCanvasDir(t)
	r := newAccessResolver(newResolverCore(t))
	base := t.TempDir()
	repoA := filepath.Join(base, "a")
	repoOther := filepath.Join(base, "other")
	p, err := canvasapi.CreateProject("Jobs", repoA)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := canvasapi.CreateBoard(p.ID, "board")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}

	noPath, err := canvasapi.CreateQueueJob(b.ID, canvasapi.QueueJobInput{Title: "no path", Kind: "verify"})
	if err != nil {
		t.Fatalf("CreateQueueJob no path: %v", err)
	}
	if got, err := r.RepoFor(remoteserver.ResQueueJob, noPath.ID); err != nil || got != filepath.Clean(repoA) {
		t.Fatalf("job without RepoPath = %q, %v; want board project repo %q", got, err, repoA)
	}

	samePath, err := canvasapi.CreateQueueJob(b.ID, canvasapi.QueueJobInput{Title: "same", Kind: "verify", RepoPath: repoA})
	if err != nil {
		t.Fatalf("CreateQueueJob same path: %v", err)
	}
	if got, err := r.RepoFor(remoteserver.ResQueueJob, samePath.ID); err != nil || got != filepath.Clean(repoA) {
		t.Fatalf("job RepoPath = board project = %q, %v; want %q", got, err, repoA)
	}

	differs, err := canvasapi.CreateQueueJob(b.ID, canvasapi.QueueJobInput{Title: "other", Kind: "verify", RepoPath: repoOther})
	if err != nil {
		t.Fatalf("CreateQueueJob differs: %v", err)
	}
	if got, err := r.RepoFor(remoteserver.ResQueueJob, differs.ID); err == nil {
		t.Fatalf("job whose RepoPath differs from its board project = %q, want error", got)
	}
}

func TestAccessResolverWorkflowRunRepo(t *testing.T) {
	useTempCanvasDir(t)
	r := newAccessResolver(newResolverCore(t))
	repo := filepath.Join(t.TempDir(), "wf")
	p, err := canvasapi.CreateProject("Runs", repo)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	wf, err := canvasapi.CanvasSaveWorkflow(p.ID, repo, noopWorkflowDefinition(t, "run-wf"), "project")
	if err != nil {
		t.Fatalf("CanvasSaveWorkflow: %v", err)
	}
	res, err := canvasapi.CanvasStartWorkflowRun(canvasapi.FlowStartInput{
		WorkflowID: wf.ID,
		ProjectID:  p.ID,
		RepoPath:   repo,
		Sync:       true,
	})
	if err != nil {
		t.Fatalf("CanvasStartWorkflowRun: %v", err)
	}
	got, err := r.RepoFor(remoteserver.ResWorkflowRun, res.Run.ID)
	if err != nil || got != filepath.Clean(res.Run.RepoPath) {
		t.Fatalf("RepoFor workflow run = %q, %v; want run repo %q", got, err, res.Run.RepoPath)
	}
	if got != filepath.Clean(repo) {
		t.Fatalf("workflow run repo = %q, want %q", got, filepath.Clean(repo))
	}
}

// noopWorkflowDefinition is a one-node workflow whose only node evaluates a constant condition.
func noopWorkflowDefinition(t *testing.T, slug string) canvasapi.FlowPresetDefinition {
	t.Helper()
	raw := `{"slug":"` + slug + `","title":"No-op","nodes":[{"id":"n1","kind":"control.condition","title":"noop","position":{},"config":{"expression":"true"}}],"edges":[]}`
	var def canvasapi.FlowPresetDefinition
	if err := json.Unmarshal([]byte(raw), &def); err != nil {
		t.Fatalf("decode workflow definition: %v", err)
	}
	return def
}

func TestAccessResolverImproveItemRepo(t *testing.T) {
	useTempCanvasDir(t)
	r := newAccessResolver(newResolverCore(t))
	base := t.TempDir()
	repoA := filepath.Join(base, "a")
	repoOther := filepath.Join(base, "other")
	p, err := canvasapi.CreateProject("Improve", repoA)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := canvasapi.CreateBoard(p.ID, "board")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}

	noPath, err := canvasapi.CreateImproveItem(b.ID, canvasapi.ImproveItemInput{Title: "no path"})
	if err != nil {
		t.Fatalf("CreateImproveItem no path: %v", err)
	}
	if got, err := r.RepoFor(remoteserver.ResImproveItem, noPath.ID); err != nil || got != filepath.Clean(repoA) {
		t.Fatalf("improve item without RepoPath = %q, %v; want board project repo %q", got, err, repoA)
	}

	same, err := canvasapi.CreateImproveItem(b.ID, canvasapi.ImproveItemInput{Title: "same", RepoPath: repoA})
	if err != nil {
		t.Fatalf("CreateImproveItem same: %v", err)
	}
	if got, err := r.RepoFor(remoteserver.ResImproveItem, same.ID); err != nil || got != filepath.Clean(repoA) {
		t.Fatalf("improve item RepoPath = board project = %q, %v; want %q", got, err, repoA)
	}

	differs, err := canvasapi.CreateImproveItem(b.ID, canvasapi.ImproveItemInput{Title: "other", RepoPath: repoOther})
	if err != nil {
		t.Fatalf("CreateImproveItem differs: %v", err)
	}
	if got, err := r.RepoFor(remoteserver.ResImproveItem, differs.ID); err == nil {
		t.Fatalf("improve item whose RepoPath differs from its board project = %q, want error", got)
	}
}
