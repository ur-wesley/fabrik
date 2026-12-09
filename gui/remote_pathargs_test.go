package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// remoteServiceNames must match the generator's hardcoded list and the keys of remoteServiceMap(true).
var remoteServiceNames = []string{
	"CanvasService",
	"FilesService",
	"ChatService",
	"GitService",
	"GraphService",
	"HomeService",
	"IssueService",
	"MemoryService",
	"ProjectConfigService",
	"SchedulerService",
	"SyncService",
	"TeamService",
	"TerminalService",
	"WorkflowService",
	"WorkspaceService",
}

func TestRemotePathArgsGeneratedFileIsCurrent(t *testing.T) {
	out := filepath.Join(t.TempDir(), "remote_pathargs_gen.go")
	// A scratch access table too: the generator always writes both, and a test must never rewrite the committed one.
	accessOut := filepath.Join(t.TempDir(), "remote_access_gen.go")
	cmd := exec.Command("go", "run", "./cmd/gen-remote-pathargs", "-out", out, "-access-out", accessOut)
	cmd.Dir = "."
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generator failed: %v\n%s", err, msg)
	}

	fresh, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	committed, err := os.ReadFile("remote_pathargs_gen.go")
	if err != nil {
		t.Fatalf("read committed table (run `go run ./cmd/gen-remote-pathargs` in gui/): %v", err)
	}
	if !bytes.Equal(fresh, committed) {
		t.Fatal("remote_pathargs_gen.go is stale; run `go run ./cmd/gen-remote-pathargs` in gui/")
	}
}

func TestRemotePathArgsContainsProjectOverview(t *testing.T) {
	idx, ok := remotePathArgs["WorkspaceService.ProjectOverview"]
	if !ok {
		t.Fatal("WorkspaceService.ProjectOverview missing from remotePathArgs")
	}
	if !containsPathArg(idx, remoteserver.PathArg{Index: 0}) {
		t.Fatalf("WorkspaceService.ProjectOverview = %v, want {Index: 0}", idx)
	}
}

func TestRemotePathArgsKindsAreVerified(t *testing.T) {
	// SchedulerService.ImportImprove(boardID, improveID, createIssue, repoPath): repoPath is index 3.
	if idx := remotePathArgs["SchedulerService.ImportImprove"]; !containsPathArg(idx, remoteserver.PathArg{Index: 3}) {
		t.Errorf("SchedulerService.ImportImprove = %v, want {Index: 3}", idx)
	}
	// GitService.StageFile(repoPath, filePath): filePath is index 1 and relative.
	if idx := remotePathArgs["GitService.StageFile"]; !containsPathArg(idx, remoteserver.PathArg{Index: 1, Relative: true}) {
		t.Errorf("GitService.StageFile = %v, want {Index: 1, Relative: true}", idx)
	}
}

func TestRemotePathArgsServiceListMatchesRemoteServiceMap(t *testing.T) {
	m := (&coreServices{}).remoteServiceMap(true)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	want := append([]string(nil), remoteServiceNames...)
	sort.Strings(want)
	if !reflect.DeepEqual(keys, want) {
		t.Fatalf("remoteServiceMap(true) keys = %v, want %v", keys, want)
	}

	src, err := os.ReadFile(filepath.Join("cmd", "gen-remote-pathargs", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range remoteServiceNames {
		if !strings.Contains(string(src), `"`+name+`"`) {
			t.Errorf("generator source does not list %s", name)
		}
	}
}

func containsPathArg(xs []remoteserver.PathArg, v remoteserver.PathArg) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}
