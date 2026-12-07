package scheduler

import (
	"testing"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestCreateWakeupValidation(t *testing.T) {
	ctx := t.Context()
	mk := func(kind, cfg string) canvasstore.IssueWakeupInput {
		return canvasstore.IssueWakeupInput{RepoPath: "/tmp", IssueID: "f-1", Kind: kind, TriggerConfigJSON: cfg}
	}
	if _, err := CreateWakeup(ctx, mk("bogus", "{}")); err == nil {
		t.Fatal("expected error for bogus kind")
	}
	if _, err := CreateWakeup(ctx, mk("every", `{"every":"30s"}`)); err == nil {
		t.Fatal("expected error for sub-minute every")
	}
	if _, err := CreateWakeup(ctx, mk("cron", `{"cron":"not a cron"}`)); err == nil {
		t.Fatal("expected error for bad cron")
	}
	if _, err := CreateWakeup(ctx, mk("event", `{"event":"bogus"}`)); err == nil {
		t.Fatal("expected error for bad event")
	}
	if _, err := CreateWakeup(ctx, mk("at", `{}`)); err == nil {
		t.Fatal("expected error for at without at/after")
	}
}
