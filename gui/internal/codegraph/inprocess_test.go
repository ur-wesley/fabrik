package codegraph

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ur-wesley/fabrik/cli/guiapi"
	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
)

// buildTestCLI compiles the fabrik CLI into a temp dir for the subprocess path.
func buildTestCLI(tb testing.TB) string {
	tb.Helper()
	bin := filepath.Join(tb.TempDir(), clirunner.BinBaseName())
	cmd := exec.CommandContext(context.Background(), "go", "build", "-o", bin, "./cmd/fabrik")
	cmd.Dir = filepath.Join("..", "..", "..", "cli")
	if out, err := cmd.CombinedOutput(); err != nil {
		tb.Fatalf("build cli: %v\n%s", err, string(out))
	}
	return bin
}

// requireInProcess skips when an explicit CLI binary override disables the
// in-process path on this machine.
func requireInProcess(t *testing.T) {
	t.Helper()
	if path := clirunner.LoadCustomBinPath(); path != "" {
		t.Skipf("custom CLI override configured (%s); in-process path disabled", path)
	}
}

// newGraphRepo initializes a throwaway Fabrik repo with one small Go file.
// The directory is removed best-effort because the shared graph pool keeps
// graph.db open for the process (the same trade-off the Wails host makes).
func newGraphRepo(tb testing.TB) string {
	tb.Helper()
	repo, err := os.MkdirTemp("", "fabrik-graph-test-")
	if err != nil {
		tb.Fatalf("mkdir repo: %v", err)
	}
	tb.Cleanup(func() {
		guiapi.ResetForTest()
		_ = os.RemoveAll(repo) //nolint:errcheck // best-effort: the pooled handle may hold graph.db.
	})
	//nolint:gosec // test helper writes into its own temp HOME.
	if err := os.MkdirAll(repo, 0o755); err != nil {
		tb.Fatalf("mkdir repo: %v", err)
	}
	fakeHome, err := os.MkdirTemp("", "fabrik-graph-home-")
	if err != nil {
		tb.Fatalf("mkdir home: %v", err)
	}
	tb.Cleanup(func() { _ = os.RemoveAll(fakeHome) }) //nolint:errcheck // best-effort temp cleanup.
	initCmd := exec.CommandContext(context.Background(), buildTestCLI(tb), "init", "--yes", "--skip-checks", "--apps", "cursor")
	initCmd.Dir = repo
	initCmd.Env = append(os.Environ(), "HOME="+fakeHome, "USERPROFILE="+fakeHome)
	if out, initErr := initCmd.CombinedOutput(); initErr != nil {
		tb.Fatalf("fabrik init: %v\n%s", initErr, string(out))
	}
	src := "package sample\n\nfunc Alpha() int { return Beta() }\n\nfunc Beta() int { return 1 }\n"
	if err := os.WriteFile(filepath.Join(repo, "sample.go"), []byte(src), 0o644); err != nil {
		tb.Fatalf("write sample.go: %v", err)
	}
	return repo
}

// TestInProcessParityWithSubprocessClient proves the in-process graph façade
// returns exactly the structs the subprocess path returns.
func TestInProcessParityWithSubprocessClient(t *testing.T) {
	requireInProcess(t)
	guiapi.ResetForTest()
	t.Cleanup(guiapi.ResetForTest)

	bin := buildTestCLI(t)
	repo := newGraphRepo(t)
	t.Setenv("FABRIK_BIN", bin)

	sub := NewClient(clirunner.New())
	if _, err := sub.Build(repo, false, 0); err != nil {
		t.Fatalf("subprocess Build: %v", err)
	}

	t.Setenv("FABRIK_BIN", "")
	ip := NewClient(clirunner.New())

	subStatus, err := sub.Status(repo)
	if err != nil {
		t.Fatalf("subprocess Status: %v", err)
	}
	ipStatus, err := ip.Status(repo)
	if err != nil {
		t.Fatalf("in-process Status: %v", err)
	}
	if !reflect.DeepEqual(subStatus, ipStatus) {
		t.Fatalf("Status parity mismatch\nsubprocess: %+v\nin-process: %+v", subStatus, ipStatus)
	}
	if !ipStatus.Indexed {
		t.Fatalf("expected indexed graph, got %+v", ipStatus)
	}

	subCheck, subStale, err := sub.BuildCheck(repo)
	if err != nil {
		t.Fatalf("subprocess BuildCheck: %v", err)
	}
	ipCheck, ipStale, err := ip.BuildCheck(repo)
	if err != nil {
		t.Fatalf("in-process BuildCheck: %v", err)
	}
	if subStale != ipStale || !reflect.DeepEqual(subCheck, ipCheck) {
		t.Fatalf("BuildCheck parity mismatch: %v/%v vs %v/%v", subStale, subCheck, ipStale, ipCheck)
	}

	subSnap, err := sub.Snapshot(repo, false)
	if err != nil {
		t.Fatalf("subprocess Snapshot: %v", err)
	}
	ipSnap, err := ip.Snapshot(repo, false)
	if err != nil {
		t.Fatalf("in-process Snapshot: %v", err)
	}
	// The time each call took is not part of the parity.
	subSnap.ElapsedMs, ipSnap.ElapsedMs = 0, 0
	if !reflect.DeepEqual(subSnap, ipSnap) {
		t.Fatalf("Snapshot parity mismatch\nsubprocess: %+v\nin-process: %+v", subSnap, ipSnap)
	}

	subSmart, err := sub.Smart(repo, "Alpha", 0, 0, false)
	if err != nil {
		t.Fatalf("subprocess Smart: %v", err)
	}
	ipSmart, err := ip.Smart(repo, "Alpha", 0, 0, false)
	if err != nil {
		t.Fatalf("in-process Smart: %v", err)
	}
	if !reflect.DeepEqual(subSmart, ipSmart) {
		t.Fatalf("Smart parity mismatch\nsubprocess: %+v\nin-process: %+v", subSmart, ipSmart)
	}

	subGods, err := sub.GodNodes(repo, 0, 0, 0)
	if err != nil {
		t.Fatalf("subprocess GodNodes: %v", err)
	}
	ipGods, err := ip.GodNodes(repo, 0, 0, 0)
	if err != nil {
		t.Fatalf("in-process GodNodes: %v", err)
	}
	if !reflect.DeepEqual(subGods, ipGods) {
		t.Fatalf("GodNodes parity mismatch\nsubprocess: %+v\nin-process: %+v", subGods, ipGods)
	}

	subC360, err := sub.Context360(repo, "Alpha", 0, 0, false)
	if err != nil {
		t.Fatalf("subprocess Context360: %v", err)
	}
	ipC360, err := ip.Context360(repo, "Alpha", 0, 0, false)
	if err != nil {
		t.Fatalf("in-process Context360: %v", err)
	}
	if !reflect.DeepEqual(subC360, ipC360) {
		t.Fatalf("Context360 parity mismatch\nsubprocess: %+v\nin-process: %+v", subC360, ipC360)
	}

	subImpact, err := sub.Impact(repo, "Beta", 2, 0, 0)
	if err != nil {
		t.Fatalf("subprocess Impact: %v", err)
	}
	ipImpact, err := ip.Impact(repo, "Beta", 2, 0, 0)
	if err != nil {
		t.Fatalf("in-process Impact: %v", err)
	}
	if !reflect.DeepEqual(subImpact, ipImpact) {
		t.Fatalf("Impact parity mismatch\nsubprocess: %+v\nin-process: %+v", subImpact, ipImpact)
	}

	subTrace, err := sub.Trace(repo, TraceOptions{From: "Alpha", To: "Beta"})
	if err != nil {
		t.Fatalf("subprocess Trace: %v", err)
	}
	ipTrace, err := ip.Trace(repo, TraceOptions{From: "Alpha", To: "Beta"})
	if err != nil {
		t.Fatalf("in-process Trace: %v", err)
	}
	if !reflect.DeepEqual(subTrace, ipTrace) {
		t.Fatalf("Trace parity mismatch\nsubprocess: %+v\nin-process: %+v", subTrace, ipTrace)
	}

	const cypher = `MATCH (a:function)-[e:calls]->(b) RETURN a,b LIMIT 10`
	subCypher, err := sub.Cypher(repo, cypher, 0, 0, 0)
	if err != nil {
		t.Fatalf("subprocess Cypher: %v", err)
	}
	ipCypher, err := ip.Cypher(repo, cypher, 0, 0, 0)
	if err != nil {
		t.Fatalf("in-process Cypher: %v", err)
	}
	if !reflect.DeepEqual(subCypher, ipCypher) {
		t.Fatalf("Cypher parity mismatch\nsubprocess: %+v\nin-process: %+v", subCypher, ipCypher)
	}

	subRoutes, err := sub.RouteMap(repo, "", 0, 0)
	if err != nil {
		t.Fatalf("subprocess RouteMap: %v", err)
	}
	ipRoutes, err := ip.RouteMap(repo, "", 0, 0)
	if err != nil {
		t.Fatalf("in-process RouteMap: %v", err)
	}
	if !reflect.DeepEqual(subRoutes, ipRoutes) {
		t.Fatalf("RouteMap parity mismatch\nsubprocess: %+v\nin-process: %+v", subRoutes, ipRoutes)
	}

	subRename, err := sub.Rename(repo, "Beta", true, 0, 0)
	if err != nil {
		t.Fatalf("subprocess Rename: %v", err)
	}
	ipRename, err := ip.Rename(repo, "Beta", true, 0, 0)
	if err != nil {
		t.Fatalf("in-process Rename: %v", err)
	}
	if !reflect.DeepEqual(subRename, ipRename) {
		t.Fatalf("Rename parity mismatch\nsubprocess: %+v\nin-process: %+v", subRename, ipRename)
	}

	subRepair, err := sub.RepairFTS(repo)
	if err != nil {
		t.Fatalf("subprocess RepairFTS: %v", err)
	}
	ipRepair, err := ip.RepairFTS(repo)
	if err != nil {
		t.Fatalf("in-process RepairFTS: %v", err)
	}
	if !reflect.DeepEqual(subRepair, ipRepair) {
		t.Fatalf("RepairFTS parity mismatch\nsubprocess: %+v\nin-process: %+v", subRepair, ipRepair)
	}
}

// TestInProcessBuildWritesVisibleToSubprocess covers the build path.
func TestInProcessBuildWritesVisibleToSubprocess(t *testing.T) {
	requireInProcess(t)
	guiapi.ResetForTest()
	t.Cleanup(guiapi.ResetForTest)

	bin := buildTestCLI(t)
	repo := newGraphRepo(t)

	t.Setenv("FABRIK_BIN", "")
	ip := NewClient(clirunner.New())
	built, err := ip.Build(repo, true, 0)
	if err != nil {
		t.Fatalf("in-process Build: %v", err)
	}
	if built.Nodes == 0 {
		t.Fatalf("expected parsed nodes, got %+v", built)
	}
	if built.Langs == nil || built.Warns == nil {
		t.Fatalf("expected normalised build result, got %+v", built)
	}

	t.Setenv("FABRIK_BIN", bin)
	sub := NewClient(clirunner.New())
	status, err := sub.Status(repo)
	if err != nil {
		t.Fatalf("subprocess Status: %v", err)
	}
	if !status.Indexed || status.Symbols == 0 {
		t.Fatalf("subprocess did not see in-process build: %+v", status)
	}
}
