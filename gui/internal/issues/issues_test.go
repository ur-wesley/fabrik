package issues

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
)

func buildTestCLI(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "fabrik.exe")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "./cmd/fabrik")
	cmd.Dir = filepath.Join("..", "..", "..", "cli")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build cli: %v\n%s", err, string(out))
	}
	return bin
}

func TestClientCreateTransitionUpdateShow(t *testing.T) {
	bin := buildTestCLI(t)
	repo := t.TempDir()
	fakeHome := t.TempDir()
	initCmd := exec.CommandContext(t.Context(), bin, "init", "--yes", "--skip-checks", "--apps", "cursor")
	initCmd.Dir = repo
	initCmd.Env = append(os.Environ(), "HOME="+fakeHome, "USERPROFILE="+fakeHome)
	if out, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("fabrik init: %v\n%s", err, string(out))
	}

	t.Setenv("FABRIK_BIN", bin)
	runner := clirunner.New()
	client := NewClient(runner)

	epic, err := client.Create(repo, CreateInput{
		Title:    "Human feature",
		Kind:     "feature",
		Status:   "backlog",
		Priority: 1,
		Labels:   []string{"ux", "board"},
	})
	if err != nil {
		t.Fatalf("Create epic: %v", err)
	}
	if epic.Status != "backlog" {
		t.Fatalf("expected status backlog, got %q", epic.Status)
	}

	task, err := client.Create(repo, CreateInput{
		Title:    "Agent subtask",
		Kind:     "task",
		Status:   "open",
		Priority: 2,
		ParentID: epic.ID,
	})
	if err != nil {
		t.Fatalf("Create task: %v", err)
	}

	moved, err := client.Transition(repo, task.ID, "in_review", "ready for check", "", false)
	if err != nil {
		t.Fatalf("Transition: %v", err)
	}
	if moved.Status != "in_review" {
		t.Fatalf("expected in_review, got %q", moved.Status)
	}

	newTitle := "Agent subtask updated"
	newLabels := []string{"qa"}
	updated, err := client.Update(repo, task.ID, UpdateInput{
		Title:  &newTitle,
		Labels: &newLabels,
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Title != newTitle {
		t.Fatalf("expected %q, got %q", newTitle, updated.Title)
	}

	detail, err := client.Show(repo, epic.ID)
	if err != nil {
		t.Fatalf("Show: %v", err)
	}
	if len(detail.Children) != 1 || detail.Children[0].ID != task.ID {
		t.Fatalf("expected 1 child %s, got %+v", task.ID, detail.Children)
	}
}
