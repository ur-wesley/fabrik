package memory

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

// isolateMemory points memory.db at a throwaway dir and clears the shared pool.
// The directory is removed best-effort: memory.Check opens its own connection
// that the shared-pool release path intentionally leaves to the pool, so on
// Windows the file stays locked and t.TempDir's strict cleanup would fail.
func isolateMemory(t *testing.T) {
	t.Helper()
	dir, err := os.MkdirTemp("", "fabrik-memory-test-")
	if err != nil {
		t.Fatalf("mkdir memory dir: %v", err)
	}
	t.Setenv("FABRIK_MEMORY_DIR", dir)
	guiapi.ResetForTest()
	t.Cleanup(func() {
		guiapi.ResetForTest()
		_ = os.RemoveAll(dir) //nolint:errcheck // best-effort: a stale handle may hold the file.
	})
}

// TestInProcessParityWithSubprocessClient proves the in-process façade returns
// exactly the structs the subprocess path returns for every read method.
func TestInProcessParityWithSubprocessClient(t *testing.T) {
	requireInProcess(t)
	isolateMemory(t)
	bin := buildTestCLI(t)
	repo := t.TempDir()

	t.Setenv("FABRIK_BIN", bin)
	sub := NewClient(clirunner.New())
	t.Setenv("FABRIK_BIN", "")
	ip := NewClient(clirunner.New())

	saved, err := sub.Save(repo, SaveInput{Title: "Decision one", Body: "use guiapi", Kind: "decision"})
	if err != nil {
		t.Fatalf("subprocess Save: %v", err)
	}
	if _, err := sub.Save(repo, SaveInput{Title: "Pattern one", Body: "stdlib first", Kind: "pattern"}); err != nil {
		t.Fatalf("subprocess Save pattern: %v", err)
	}

	subList, err := sub.List(repo, 20, 0, "", "")
	if err != nil {
		t.Fatalf("subprocess List: %v", err)
	}
	ipList, err := ip.List(repo, 20, 0, "", "")
	if err != nil {
		t.Fatalf("in-process List: %v", err)
	}
	if !reflect.DeepEqual(subList, ipList) {
		t.Fatalf("List parity mismatch\nsubprocess: %+v\nin-process: %+v", subList, ipList)
	}

	subSearch, err := sub.Search(repo, SearchOptions{Query: "guiapi", Limit: 20})
	if err != nil {
		t.Fatalf("subprocess Search: %v", err)
	}
	ipSearch, err := ip.Search(repo, SearchOptions{Query: "guiapi", Limit: 20})
	if err != nil {
		t.Fatalf("in-process Search: %v", err)
	}
	if !reflect.DeepEqual(subSearch, ipSearch) {
		t.Fatalf("Search parity mismatch\nsubprocess: %+v\nin-process: %+v", subSearch, ipSearch)
	}

	subCtx, err := sub.Context(repo)
	if err != nil {
		t.Fatalf("subprocess Context: %v", err)
	}
	ipCtx, err := ip.Context(repo)
	if err != nil {
		t.Fatalf("in-process Context: %v", err)
	}
	if !reflect.DeepEqual(subCtx, ipCtx) {
		t.Fatalf("Context parity mismatch\nsubprocess: %+v\nin-process: %+v", subCtx, ipCtx)
	}

	subObs, err := sub.Get(repo, saved.ID)
	if err != nil {
		t.Fatalf("subprocess Get: %v", err)
	}
	ipObs, err := ip.Get(repo, saved.ID)
	if err != nil {
		t.Fatalf("in-process Get: %v", err)
	}
	if !reflect.DeepEqual(subObs, ipObs) {
		t.Fatalf("Get parity mismatch\nsubprocess: %+v\nin-process: %+v", subObs, ipObs)
	}

	subStats, err := sub.Stats(repo)
	if err != nil {
		t.Fatalf("subprocess Stats: %v", err)
	}
	ipStats, err := ip.Stats(repo)
	if err != nil {
		t.Fatalf("in-process Stats: %v", err)
	}
	if !reflect.DeepEqual(subStats, ipStats) {
		t.Fatalf("Stats parity mismatch\nsubprocess: %+v\nin-process: %+v", subStats, ipStats)
	}

	subCheck, err := sub.Check(repo)
	if err != nil {
		t.Fatalf("subprocess Check: %v", err)
	}
	ipCheck, err := ip.Check(repo)
	if err != nil {
		t.Fatalf("in-process Check: %v", err)
	}
	if !reflect.DeepEqual(subCheck, ipCheck) {
		t.Fatalf("Check parity mismatch\nsubprocess: %+v\nin-process: %+v", subCheck, ipCheck)
	}

	subTL, err := sub.Timeline(repo, saved.ID, 5, "")
	if err != nil {
		t.Fatalf("subprocess Timeline: %v", err)
	}
	ipTL, err := ip.Timeline(repo, saved.ID, 5, "")
	if err != nil {
		t.Fatalf("in-process Timeline: %v", err)
	}
	if !reflect.DeepEqual(subTL, ipTL) {
		t.Fatalf("Timeline parity mismatch\nsubprocess: %+v\nin-process: %+v", subTL, ipTL)
	}

	subDiag, err := sub.Diagnostics(repo)
	if err != nil {
		t.Fatalf("subprocess Diagnostics: %v", err)
	}
	ipDiag, err := ip.Diagnostics(repo)
	if err != nil {
		t.Fatalf("in-process Diagnostics: %v", err)
	}
	if !reflect.DeepEqual(subDiag, ipDiag) {
		t.Fatalf("Diagnostics parity mismatch\nsubprocess: %+v\nin-process: %+v", subDiag, ipDiag)
	}
}

// TestInProcessWritesVisibleToSubprocess covers save/update/delete.
func TestInProcessWritesVisibleToSubprocess(t *testing.T) {
	requireInProcess(t)
	isolateMemory(t)
	bin := buildTestCLI(t)
	repo := t.TempDir()

	t.Setenv("FABRIK_BIN", bin)
	sub := NewClient(clirunner.New())
	t.Setenv("FABRIK_BIN", "")
	ip := NewClient(clirunner.New())

	saved, err := ip.Save(repo, SaveInput{Title: "In-process obs", Body: "body", Kind: "discovery"})
	if err != nil {
		t.Fatalf("in-process Save: %v", err)
	}
	if saved.ID == "" {
		t.Fatal("expected observation id")
	}
	seen, err := sub.Get(repo, saved.ID)
	if err != nil {
		t.Fatalf("subprocess Get after in-process save: %v", err)
	}
	if seen.Title != "In-process obs" {
		t.Fatalf("subprocess did not see in-process save: %+v", seen)
	}

	updated, err := ip.Update(repo, UpdateInput{ID: saved.ID, Title: "In-process obs v2"})
	if err != nil {
		t.Fatalf("in-process Update: %v", err)
	}
	if updated.Title != "In-process obs v2" {
		t.Fatalf("expected updated title, got %q", updated.Title)
	}

	if err := ip.Delete(repo, saved.ID); err != nil {
		t.Fatalf("in-process Delete: %v", err)
	}
	if _, err := sub.Get(repo, saved.ID); err == nil {
		t.Fatal("expected deleted observation to be gone for the subprocess path")
	}
}
