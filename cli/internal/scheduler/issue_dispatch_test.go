package scheduler

import (
	"context"
	"testing"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func TestPreviewCommentTriggersNoteSuppresses(t *testing.T) {
	p, err := PreviewCommentTriggers(context.Background(), t.TempDir(), "f-00000001", "hello", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Targets) != 0 {
		t.Fatalf("expected no targets for note, got %d", len(p.Targets))
	}
}

func TestDispatchBacklogNeverStarts(t *testing.T) {
	ctx := context.Background()
	repo := t.TempDir()
	canvasstore.ResetSharedPoolForTest()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	st, err := issuestore.Open(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	//nolint:errcheck // store handle close on a best-effort path.
	defer st.Close()
	p := 2
	iss, err := st.Create(ctx, issuestore.CreateInput{Title: "parked", Priority: &p, Kind: "task", Status: "backlog"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DispatchIssueAssigned(ctx, repo, iss.ID); err == nil {
		t.Fatal("expected backlog guard error")
	}
}

func TestCoalesceOrEnqueueKeepsSingleQueued(t *testing.T) {
	ctx := context.Background()
	canvasstore.ResetSharedPoolForTest()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	proj, err := canvasstore.CreateProject(ctx, "p", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	board, err := canvasstore.CreateBoard(ctx, proj.ID, "b")
	if err != nil {
		t.Fatal(err)
	}
	mk := func() (canvasstore.QueueJob, error) {
		return canvasstore.CreateQueueJob(ctx, board.ID, canvasstore.QueueJobInput{
			Title: "j", RepoPath: "/tmp/r", Kind: canvasstore.QueueKindBuild,
			Status: canvasstore.QueueStatusQueued, IssueID: "f-00000001", AgentProfileID: "ag-1",
		})
	}
	first, err := mk()
	if err != nil {
		t.Fatal(err)
	}
	second, coalesced, err := canvasstore.CoalesceOrEnqueueIssueJob(ctx, "/tmp/r", "f-00000001", "ag-1", "c-1", mk)
	if err != nil {
		t.Fatal(err)
	}
	if !coalesced || second.ID != first.ID {
		t.Fatalf("expected coalesce onto %s, got %s coalesced=%v", first.ID, second.ID, coalesced)
	}
	got, err := canvasstore.GetQueueJob(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.CoalescedCommentIDs) != 1 || got.CoalescedCommentIDs[0] != "c-1" {
		t.Fatalf("expected coalesced ids [c-1], got %+v", got.CoalescedCommentIDs)
	}
}
