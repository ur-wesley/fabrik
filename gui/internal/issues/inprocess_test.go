package issues

import (
	"os"
	"os/exec"
	"reflect"
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
)

// initTestRepo builds the CLI, initializes a throwaway repo and returns both.
func initTestRepo(t *testing.T) (bin, repo string) {
	t.Helper()
	bin = buildTestCLI(t)
	repo = t.TempDir()
	fakeHome := t.TempDir()
	initCmd := exec.CommandContext(t.Context(), bin, "init", "--yes", "--skip-checks", "--apps", "cursor")
	initCmd.Dir = repo
	initCmd.Env = append(os.Environ(), "HOME="+fakeHome, "USERPROFILE="+fakeHome)
	if out, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("fabrik init: %v\n%s", err, string(out))
	}
	return bin, repo
}

// requireInProcess skips a test when the machine pins an explicit CLI binary in
// the GUI config, because the client then (by design) keeps the subprocess path.
func requireInProcess(t *testing.T) {
	t.Helper()
	if path := clirunner.LoadCustomBinPath(); path != "" {
		t.Skipf("custom CLI override configured (%s); in-process path disabled", path)
	}
}

// TestInProcessParityWithSubprocessClient proves the in-process façade returns
// exactly the structs the subprocess path returns.
func TestInProcessParityWithSubprocessClient(t *testing.T) {
	requireInProcess(t)
	bin, repo := initTestRepo(t)

	t.Setenv("FABRIK_BIN", bin)
	sub := NewClient(clirunner.New())
	t.Setenv("FABRIK_BIN", "")
	ip := NewClient(clirunner.New())

	epic, err := sub.Create(repo, CreateInput{
		Title: "Board epic", Kind: "feature", Status: "backlog", Priority: 1,
		Body: "epic body", Acceptance: "- [ ] done", Labels: []string{"ux", "board"},
	})
	if err != nil {
		t.Fatalf("subprocess Create: %v", err)
	}
	child, err := sub.Create(repo, CreateInput{
		Title: "Agent task", Kind: "task", Priority: 2, ParentID: epic.ID, Body: "task body",
	})
	if err != nil {
		t.Fatalf("subprocess Create child: %v", err)
	}

	subList, err := sub.List(repo)
	if err != nil {
		t.Fatalf("subprocess List: %v", err)
	}
	ipList, err := ip.List(repo)
	if err != nil {
		t.Fatalf("in-process List: %v", err)
	}
	if !reflect.DeepEqual(subList, ipList) {
		t.Fatalf("List parity mismatch\nsubprocess: %+v\nin-process: %+v", subList, ipList)
	}

	subReady, err := sub.Ready(repo)
	if err != nil {
		t.Fatalf("subprocess Ready: %v", err)
	}
	ipReady, err := ip.Ready(repo)
	if err != nil {
		t.Fatalf("in-process Ready: %v", err)
	}
	if !reflect.DeepEqual(subReady, ipReady) {
		t.Fatalf("Ready parity mismatch: %v vs %v", subReady, ipReady)
	}

	subShow, err := sub.Show(repo, epic.ID)
	if err != nil {
		t.Fatalf("subprocess Show: %v", err)
	}
	ipShow, err := ip.Show(repo, epic.ID)
	if err != nil {
		t.Fatalf("in-process Show: %v", err)
	}
	if !reflect.DeepEqual(subShow, ipShow) {
		t.Fatalf("Show parity mismatch\nsubprocess: %+v\nin-process: %+v", subShow, ipShow)
	}

	if subShow.Body != "epic body" || subShow.Acceptance != "- [ ] done" {
		t.Fatalf("expected body+acceptance parsed, got %+v", subShow)
	}
	if len(subShow.Children) != 1 || subShow.Children[0].ID != child.ID {
		t.Fatalf("expected child %s, got %+v", child.ID, subShow.Children)
	}
}

// TestInProcessWritesVisibleToSubprocess covers the write path end to end.
func TestInProcessWritesVisibleToSubprocess(t *testing.T) {
	requireInProcess(t)
	bin, repo := initTestRepo(t)

	t.Setenv("FABRIK_BIN", bin)
	sub := NewClient(clirunner.New())
	t.Setenv("FABRIK_BIN", "")
	ip := NewClient(clirunner.New())

	created, err := ip.Create(repo, CreateInput{Title: "In-process issue", Kind: "task", Priority: 2})
	if err != nil {
		t.Fatalf("in-process Create: %v", err)
	}
	if created.ID == "" || created.Status != "open" {
		t.Fatalf("unexpected created issue: %+v", created)
	}

	detail, err := sub.Show(repo, created.ID)
	if err != nil {
		t.Fatalf("subprocess Show: %v", err)
	}
	if detail.Title != "In-process issue" {
		t.Fatalf("subprocess did not see in-process write: %+v", detail)
	}

	moved, err := ip.Transition(repo, created.ID, "active", "working", "", false)
	if err != nil {
		t.Fatalf("in-process Transition: %v", err)
	}
	if moved.Status != "active" {
		t.Fatalf("expected active, got %q", moved.Status)
	}

	if err := ip.AddComment(repo, created.ID, "first note"); err != nil {
		t.Fatalf("in-process AddComment: %v", err)
	}
	if _, err := ip.PostComment(repo, created.ID, "threaded", false, "agent", "a-1", "Worker"); err != nil {
		t.Fatalf("in-process PostComment: %v", err)
	}
	if err := ip.Close(repo, created.ID, "done", "worker", true); err != nil {
		t.Fatalf("in-process Close: %v", err)
	}
	closed, err := sub.Show(repo, created.ID)
	if err != nil {
		t.Fatalf("subprocess Show closed: %v", err)
	}
	if closed.Status != "done" {
		t.Fatalf("expected done, got %q", closed.Status)
	}

	// Not-found errors keep the UI-facing *clirunner.ServiceError shape.
	if _, err := ip.Show(repo, "f-doesnotexist"); err == nil {
		t.Fatal("expected error for unknown issue")
	} else if _, ok := err.(*clirunner.ServiceError); !ok {
		t.Fatalf("expected *clirunner.ServiceError, got %T", err)
	}
}
