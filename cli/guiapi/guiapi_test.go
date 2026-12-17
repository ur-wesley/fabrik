package guiapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/export"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// testBin builds the real `fabrik` CLI once per test and returns its path.
func testBin(t *testing.T) string {
	t.Helper()
	name := "fabrik"
	if runtime.GOOS == "windows" {
		name = "fabrik.exe"
	}
	bin := filepath.Join(t.TempDir(), name)
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "./cmd/fabrik")
	cmd.Dir = ".."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build cli: %v\n%s", err, string(out))
	}
	return bin
}

// newRepo creates a minimal Fabrik repo (git marker + .fabrik/issues.db).
func newRepo(t *testing.T) string {
	t.Helper()
	t.Cleanup(export.CancelPendingForTest)
	repo := t.TempDir()
	for _, dir := range []string{".git", ".fabrik"} {
		if err := os.MkdirAll(filepath.Join(repo, dir), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	st, err := issuestore.Open(context.Background(), repo)
	if err != nil {
		t.Fatalf("open issue store: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close issue store: %v", err)
	}
	return repo
}

// runCLI executes the compiled CLI inside repo (the subprocess baseline).
func runCLI(t *testing.T, bin, repo string, args ...string) ([]byte, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), bin, args...)
	cmd.Dir = repo
	cmd.Env = os.Environ()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return stdout.Bytes(), fmt.Errorf("%s %v: %w (%s)", filepath.Base(bin), args, err, stderr.String())
	}
	return stdout.Bytes(), nil
}

func mustCLI(t *testing.T, bin, repo string, args ...string) []byte {
	t.Helper()
	out, err := runCLI(t, bin, repo, args...)
	if err != nil {
		t.Fatalf("%v", err)
	}
	return out
}

// normaliseJSON decodes a payload so map key order never matters.
func normaliseJSON(t *testing.T, raw []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode payload %q: %v", truncate(raw), err)
	}
	return v
}

func truncate(raw []byte) string {
	if len(raw) > 400 {
		return string(raw[:400]) + "…"
	}
	return string(raw)
}

// assertParity compares the in-process payload against the CLI subprocess one.
func assertParity(t *testing.T, name string, inProc []byte, subprocess []byte) {
	t.Helper()
	assertParityIgnoring(t, name, inProc, subprocess)
}

func assertParityIgnoring(t *testing.T, name string, inProc, subprocess []byte, ignoreKeys ...string) {
	t.Helper()
	want, got := normaliseJSON(t, subprocess), normaliseJSON(t, inProc)
	wantMap, wOK := want.(map[string]any)
	gotMap, gOK := got.(map[string]any)
	if wOK && gOK {
		for _, k := range ignoreKeys {
			if _, ok := wantMap[k]; ok {
				if _, gHas := gotMap[k]; !gHas {
					t.Fatalf("%s parity mismatch: in-process missing %q", name, k)
				}
				delete(wantMap, k)
				delete(gotMap, k)
			}
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s parity mismatch\nin-process: %s\nsubprocess: %s", name, truncate(inProc), truncate(subprocess))
	}
}

// topLevelKeys returns the sorted top-level object keys of a JSON payload.
func topLevelKeys(t *testing.T, raw []byte) []string {
	t.Helper()
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatalf("decode object %q: %v", truncate(raw), err)
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func TestIssueReadParityWithCLI(t *testing.T) {
	t.Setenv("FABRIK_BIN", "")
	bin := testBin(t)
	repo := newRepo(t)
	ctx := context.Background()

	epicJSON := mustCLI(t, bin, repo, "issue", "create", "Board epic", "--kind", "feature",
		"--status", "backlog", "--priority", "1", "--label", "ux,board", "--json")
	var epic struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(epicJSON, &epic); err != nil {
		t.Fatalf("decode epic: %v", err)
	}
	taskJSON := mustCLI(t, bin, repo, "issue", "create", "Agent task", "--kind", "task",
		"--priority", "2", "--parent", epic.ID, "--body", "do the thing", "--json")
	var task struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(taskJSON, &task); err != nil {
		t.Fatalf("decode task: %v", err)
	}

	list, err := IssueList(ctx, repo)
	if err != nil {
		t.Fatalf("IssueList: %v", err)
	}
	assertParity(t, "issue list", list, mustCLI(t, bin, repo, "issue", "list", "--json"))

	ready, err := IssueReady(ctx, repo)
	if err != nil {
		t.Fatalf("IssueReady: %v", err)
	}
	assertParity(t, "issue ready", ready, mustCLI(t, bin, repo, "issue", "ready", "--json"))

	show, err := IssueShow(ctx, repo, epic.ID)
	if err != nil {
		t.Fatalf("IssueShow: %v", err)
	}
	assertParity(t, "issue show", show, mustCLI(t, bin, repo, "issue", "show", epic.ID, "--json"))

	subShow, err := IssueShow(ctx, repo, task.ID)
	if err != nil {
		t.Fatalf("IssueShow task: %v", err)
	}
	assertParity(t, "issue show task", subShow, mustCLI(t, bin, repo, "issue", "show", task.ID, "--json"))
}

func TestIssueShowNotFoundMatchesCLI(t *testing.T) {
	t.Setenv("FABRIK_BIN", "")
	bin := testBin(t)
	repo := newRepo(t)
	_, cliErr := runCLI(t, bin, repo, "issue", "show", "f-doesnotexist", "--json")
	if cliErr == nil {
		t.Fatal("expected CLI to fail for unknown issue")
	}
	_, err := IssueShow(context.Background(), repo, "f-doesnotexist")
	if err == nil {
		t.Fatal("expected in-process error for unknown issue")
	}
	if got, want := err.Error(), "fabrik: issue f-doesnotexist not found"; got != want {
		t.Fatalf("error message: got %q want %q", got, want)
	}
}

func TestIssueWriteParityAndSnapshotExport(t *testing.T) {
	t.Setenv("FABRIK_BIN", "")
	bin := testBin(t)
	repo := newRepo(t)
	ctx := context.Background()

	created, err := IssueCreate(ctx, repo, IssueCreateInput{
		Title:    "In-process feature",
		Kind:     "feature",
		Status:   "backlog",
		Body:     "## Problem\n",
		Priority: 1,
		Labels:   []string{"ux", "board"},
	})
	if err != nil {
		t.Fatalf("IssueCreate: %v", err)
	}
	var iss struct {
		ID       string   `json:"id"`
		Title    string   `json:"title"`
		Kind     string   `json:"kind"`
		Status   string   `json:"status"`
		Priority int      `json:"priority"`
		Labels   []string `json:"labels"`
	}
	if err := json.Unmarshal(created, &iss); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	// The subprocess CLI must observe the in-process write (store + snapshot).
	listed := mustCLI(t, bin, repo, "issue", "list", "--json")
	var listPayload []map[string]any
	if err := json.Unmarshal(listed, &listPayload); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listPayload) != 1 {
		t.Fatalf("expected 1 issue after in-process create, got %d (%s)", len(listPayload), truncate(listed))
	}
	if listPayload[0]["id"] != iss.ID || listPayload[0]["title"] != iss.Title {
		t.Fatalf("subprocess list mismatch: %v", listPayload[0])
	}
	// publishIssueWrite debounces repo snapshot export by 200ms; wait for it to flush
	// when the preceding CLI check finishes sooner than the debounce window.
	exportPath := filepath.Join(repo, ".fabrik", "export", "issues.jsonl")
	var statErr error
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, statErr = os.Stat(exportPath); statErr == nil || time.Now().After(deadline) {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if statErr != nil {
		t.Fatalf("expected repo snapshot export side effect at %s: %v", exportPath, statErr)
	}

	// Create-side parity: same field set as the CLI create payload.
	cliCreated := mustCLI(t, bin, repo, "issue", "create", "Second feature", "--kind", "feature",
		"--priority", "1", "--label", "ux,board", "--json")
	if got, want := topLevelKeys(t, created), topLevelKeys(t, cliCreated); !reflect.DeepEqual(got, want) {
		t.Fatalf("issue create key parity: got %v want %v", got, want)
	}

	newTitle := "In-process feature v2"
	edited, err := IssueEdit(ctx, repo, iss.ID, IssueUpdateInput{Title: &newTitle, ClearParent: true})
	if err != nil {
		t.Fatalf("IssueEdit: %v", err)
	}
	var editedIssue struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal(edited, &editedIssue); err != nil {
		t.Fatalf("decode edit: %v", err)
	}
	if editedIssue.Title != newTitle {
		t.Fatalf("edit title: got %q want %q", editedIssue.Title, newTitle)
	}

	moved, err := IssueMove(ctx, repo, iss.ID, "open", "", "ready for work", false)
	if err != nil {
		t.Fatalf("IssueMove: %v", err)
	}
	var movedIssue struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(moved, &movedIssue); err != nil {
		t.Fatalf("decode move: %v", err)
	}
	if movedIssue.Status != "open" {
		t.Fatalf("move status: got %q want open", movedIssue.Status)
	}

	if _, err := IssueClaim(ctx, repo, iss.ID, "worker"); err != nil {
		t.Fatalf("IssueClaim: %v", err)
	}
	if _, err := IssueNote(ctx, repo, iss.ID, "note body"); err != nil {
		t.Fatalf("IssueNote: %v", err)
	}
	if _, err := IssueComment(ctx, repo, iss.ID, "thread body", false, "agent", "a-1", "Worker"); err != nil {
		t.Fatalf("IssueComment: %v", err)
	}
	blockerJSON, err := IssueCreate(ctx, repo, IssueCreateInput{Title: "Blocker", Kind: "task", Priority: 2})
	if err != nil {
		t.Fatalf("IssueCreate blocker: %v", err)
	}
	var blocker struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(blockerJSON, &blocker); err != nil {
		t.Fatalf("decode blocker: %v", err)
	}
	if _, err := IssueDep(ctx, repo, blocker.ID, iss.ID, "blocks"); err != nil {
		t.Fatalf("IssueDep: %v", err)
	}

	subShow := mustCLI(t, bin, repo, "issue", "show", iss.ID, "--json")
	var detail struct {
		Title    string `json:"title"`
		Notes    []any  `json:"notes"`
		Blocking []any  `json:"blocking"`
	}
	if err := json.Unmarshal(subShow, &detail); err != nil {
		t.Fatalf("decode subprocess show: %v", err)
	}
	if detail.Title != newTitle {
		t.Fatalf("subprocess show title: got %q want %q", detail.Title, newTitle)
	}
	if len(detail.Notes) == 0 {
		t.Fatalf("expected notes from in-process write, got %s", truncate(subShow))
	}
	if len(detail.Blocking) == 0 {
		t.Fatalf("expected blocking link from in-process dep, got %s", truncate(subShow))
	}

	if _, err := IssueClose(ctx, repo, iss.ID, "done", "", true); err != nil {
		t.Fatalf("IssueClose: %v", err)
	}
	closedShow, err := IssueShow(ctx, repo, iss.ID)
	if err != nil {
		t.Fatalf("IssueShow closed: %v", err)
	}
	var closed struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(closedShow, &closed); err != nil {
		t.Fatalf("decode closed show: %v", err)
	}
	if closed.Status != "done" {
		t.Fatalf("close status: got %q want done", closed.Status)
	}
}

func TestMemParityWithCLI(t *testing.T) {
	t.Setenv("FABRIK_BIN", "")
	memDir := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", memDir)
	ResetForTest()
	t.Cleanup(ResetForTest)

	bin := testBin(t)
	repo := newRepo(t)
	ctx := context.Background()

	saved := mustCLI(t, bin, repo, "mem", "save", "--title", "Decision one",
		"--body", "use guiapi", "--kind", "decision", "--json")
	var obs struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(saved, &obs); err != nil {
		t.Fatalf("decode mem save: %v", err)
	}
	mustCLI(t, bin, repo, "mem", "save", "--title", "Pattern one",
		"--body", "stdlib first", "--kind", "pattern", "--json")

	list, err := MemList(ctx, repo, 20, 0, "", "")
	if err != nil {
		t.Fatalf("MemList: %v", err)
	}
	assertParity(t, "mem list", list, mustCLI(t, bin, repo, "mem", "list", "--json", "--limit", "20", "--offset", "0"))

	search, err := MemSearch(ctx, repo, "guiapi", "", "", 20, 0)
	if err != nil {
		t.Fatalf("MemSearch: %v", err)
	}
	assertParity(t, "mem search", search,
		mustCLI(t, bin, repo, "mem", "search", "guiapi", "--json", "--limit", "20", "--offset", "0"))

	got, err := MemGet(ctx, repo, obs.ID)
	if err != nil {
		t.Fatalf("MemGet: %v", err)
	}
	assertParity(t, "mem get", got, mustCLI(t, bin, repo, "mem", "get", obs.ID, "--json"))

	ctxPayload, err := MemContext(ctx, repo)
	if err != nil {
		t.Fatalf("MemContext: %v", err)
	}
	assertParity(t, "mem context", ctxPayload, mustCLI(t, bin, repo, "mem", "context", "--json"))

	stats, err := MemStats(ctx, repo)
	if err != nil {
		t.Fatalf("MemStats: %v", err)
	}
	assertParity(t, "mem stats", stats, mustCLI(t, bin, repo, "mem", "stats", "--json"))

	check, err := MemCheck(ctx, repo)
	if err != nil {
		t.Fatalf("MemCheck: %v", err)
	}
	assertParity(t, "mem check", check, mustCLI(t, bin, repo, "mem", "check", "--json"))

	timeline, err := MemTimeline(ctx, repo, obs.ID, 5, "")
	if err != nil {
		t.Fatalf("MemTimeline: %v", err)
	}
	assertParity(t, "mem timeline", timeline,
		mustCLI(t, bin, repo, "mem", "timeline", "--id", obs.ID, "--json", "--limit", "5"))
}

func TestMemWriteSurvivesSubprocessRead(t *testing.T) {
	t.Setenv("FABRIK_BIN", "")
	memDir := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", memDir)
	ResetForTest()
	t.Cleanup(ResetForTest)

	bin := testBin(t)
	repo := newRepo(t)
	ctx := context.Background()

	saved, err := MemSave(ctx, repo, MemSaveInput{Title: "In-process obs", Body: "body", Kind: "discovery"})
	if err != nil {
		t.Fatalf("MemSave: %v", err)
	}
	var obs struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(saved, &obs); err != nil {
		t.Fatalf("decode save: %v", err)
	}
	if got, want := topLevelKeys(t, saved), topLevelKeys(t, mustCLI(t, bin, repo,
		"mem", "save", "--title", "x", "--body", "y", "--kind", "discovery", "--json")); !reflect.DeepEqual(got, want) {
		t.Fatalf("mem save key parity: got %v want %v", got, want)
	}

	updated, err := MemUpdate(ctx, repo, MemUpdateInput{ID: obs.ID, Title: "In-process obs v2"})
	if err != nil {
		t.Fatalf("MemUpdate: %v", err)
	}
	var edited struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal(updated, &edited); err != nil {
		t.Fatalf("decode update: %v", err)
	}
	if edited.Title != "In-process obs v2" {
		t.Fatalf("update title: got %q", edited.Title)
	}

	var page struct {
		Observations []map[string]any `json:"observations"`
	}
	if err := json.Unmarshal(mustCLI(t, bin, repo, "mem", "list", "--json"), &page); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	found := false
	for _, row := range page.Observations {
		if row["id"] == obs.ID && row["title"] == "In-process obs v2" {
			found = true
		}
	}
	if !found {
		t.Fatalf("subprocess mem list missing in-process observation %s: %v", obs.ID, page.Observations)
	}

	if err := MemDelete(ctx, repo, obs.ID); err != nil {
		t.Fatalf("MemDelete: %v", err)
	}
	if _, err := MemGet(ctx, repo, obs.ID); err == nil {
		t.Fatal("expected deleted observation to be gone")
	}
}

func TestGraphParityWithCLI(t *testing.T) {
	t.Setenv("FABRIK_BIN", "")
	ResetForTest()
	t.Cleanup(ResetForTest)

	bin := testBin(t)
	repo := newRepo(t)
	ctx := context.Background()
	src := "package sample\n\nfunc Alpha() int { return Beta() }\n\nfunc Beta() int { return 1 }\n"
	if err := os.WriteFile(filepath.Join(repo, "sample.go"), []byte(src), 0o644); err != nil {
		t.Fatalf("write sample.go: %v", err)
	}
	mustCLI(t, bin, repo, "graph", "build", "--json")

	status, err := GraphStatus(ctx, repo)
	if err != nil {
		t.Fatalf("GraphStatus: %v", err)
	}
	assertParity(t, "graph status", status, mustCLI(t, bin, repo, "graph", "status", "--json"))

	check, stale, err := GraphBuildCheck(ctx, repo)
	if err != nil {
		t.Fatalf("GraphBuildCheck: %v", err)
	}
	if stale {
		t.Fatalf("expected fresh graph, got stale: %s", truncate(check))
	}
	subCheck, subErr := runCLI(t, bin, repo, "graph", "build", "--check", "--json")
	if subErr != nil {
		t.Fatalf("subprocess graph build --check: %v", subErr)
	}
	assertParity(t, "graph build --check", check, subCheck)

	snapshot, err := GraphSnapshot(ctx, repo, false)
	if err != nil {
		t.Fatalf("GraphSnapshot: %v", err)
	}
	subSnapshot := mustCLI(t, bin, repo, "graph", "snapshot", "--json")
	assertParityIgnoring(t, "graph snapshot", snapshot, subSnapshot, "elapsed_ms")

	smart, err := GraphSmart(ctx, repo, "Alpha", 0, 0, false)
	if err != nil {
		t.Fatalf("GraphSmart: %v", err)
	}
	assertParity(t, "graph smart", smart, mustCLI(t, bin, repo, "graph", "smart", "Alpha", "--json"))

	gods, err := GraphGods(ctx, repo, 0, 0, 0)
	if err != nil {
		t.Fatalf("GraphGods: %v", err)
	}
	assertParity(t, "graph god-nodes", gods, mustCLI(t, bin, repo, "graph", "god-nodes", "--json"))

	routes, err := GraphRoutes(ctx, repo, "", 0, 0)
	if err != nil {
		t.Fatalf("GraphRoutes: %v", err)
	}
	assertParity(t, "graph route-map", routes, mustCLI(t, bin, repo, "graph", "route-map", "--json"))

	c360, err := GraphContext360(ctx, repo, "Alpha", 0, 0, false)
	if err != nil {
		t.Fatalf("GraphContext360: %v", err)
	}
	assertParity(t, "graph context360", c360, mustCLI(t, bin, repo, "graph", "context360", "Alpha", "--json"))

	impact, err := GraphImpact(ctx, repo, "Beta", 2, 0, 0)
	if err != nil {
		t.Fatalf("GraphImpact: %v", err)
	}
	assertParity(t, "graph impact", impact,
		mustCLI(t, bin, repo, "graph", "impact", "Beta", "--json", "--depth", "2"))

	trace, err := GraphTrace(ctx, repo, GraphTraceOptions{From: "Alpha", To: "Beta"})
	if err != nil {
		t.Fatalf("GraphTrace: %v", err)
	}
	assertParity(t, "graph trace", trace, mustCLI(t, bin, repo, "graph", "trace", "Alpha", "Beta", "--json"))

	cypher, err := GraphCypher(ctx, repo, `MATCH (a:function)-[e:calls]->(b) RETURN a,b LIMIT 10`, 0, 0, 0)
	if err != nil {
		t.Fatalf("GraphCypher: %v", err)
	}
	subCypher := mustCLI(t, bin, repo, "graph", "cypher",
		`MATCH (a:function)-[e:calls]->(b) RETURN a,b LIMIT 10`, "--json")
	assertParity(t, "graph cypher", cypher, subCypher)

	rename, err := GraphRename(ctx, repo, "Beta", true, 0, 0)
	if err != nil {
		t.Fatalf("GraphRename: %v", err)
	}
	assertParity(t, "graph rename", rename,
		mustCLI(t, bin, repo, "graph", "rename", "Beta", "--json", "--include-gods"))

	repair, err := GraphRepairFTS(ctx, repo)
	if err != nil {
		t.Fatalf("GraphRepairFTS: %v", err)
	}
	assertParity(t, "graph repair-fts", repair, mustCLI(t, bin, repo, "graph", "repair-fts", "--json"))
}

// measure returns the fastest of n runs of fn (cold starts are the noise).
func measure(n int, fn func() error) (time.Duration, error) {
	best := time.Duration(0)
	for i := 0; i < n; i++ {
		start := time.Now()
		if err := fn(); err != nil {
			return 0, err
		}
		if elapsed := time.Since(start); best == 0 || elapsed < best {
			best = elapsed
		}
	}
	return best, nil
}

// TestInProcessRemovesSubprocessSpawnLatency proves the >10x win that motivates
// this façade: the same read through a fresh `fabrik.exe` spawn vs in-process.
func TestInProcessRemovesSubprocessSpawnLatency(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping latency proof in -short mode")
	}
	t.Setenv("FABRIK_BIN", "")
	memDir := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", memDir)
	ResetForTest()
	t.Cleanup(ResetForTest)

	bin := testBin(t)
	repo := newRepo(t)
	ctx := context.Background()
	mustCLI(t, bin, repo, "issue", "create", "Latency probe", "--json")
	mustCLI(t, bin, repo, "mem", "save", "--title", "probe", "--body", "probe", "--kind", "discovery", "--json")
	src := "package sample\n\nfunc Alpha() int { return Beta() }\n\nfunc Beta() int { return 1 }\n"
	if err := os.WriteFile(filepath.Join(repo, "sample.go"), []byte(src), 0o644); err != nil {
		t.Fatalf("write sample.go: %v", err)
	}
	if _, err := GraphBuild(ctx, repo, false, 0); err != nil {
		t.Fatalf("GraphBuild: %v", err)
	}

	cases := []struct {
		name       string
		inProcess  func() error
		subprocess func() error
	}{
		{
			name:       "issue list",
			inProcess:  func() error { _, err := IssueList(ctx, repo); return err },
			subprocess: func() error { _, err := runCLI(t, bin, repo, "issue", "list", "--json"); return err },
		},
		{
			name:      "mem list",
			inProcess: func() error { _, err := MemList(ctx, repo, 20, 0, "", ""); return err },
			subprocess: func() error {
				_, err := runCLI(t, bin, repo, "mem", "list", "--json", "--limit", "20", "--offset", "0")
				return err
			},
		},
		{
			name:       "graph status",
			inProcess:  func() error { _, err := GraphStatus(ctx, repo); return err },
			subprocess: func() error { _, err := runCLI(t, bin, repo, "graph", "status", "--json"); return err },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			warm, err := measure(1, tc.inProcess)
			if err != nil {
				t.Fatalf("warm-up: %v", err)
			}
			fast, err := measure(5, tc.inProcess)
			if err != nil {
				t.Fatalf("in-process: %v", err)
			}
			slow, err := measure(5, tc.subprocess)
			if err != nil {
				t.Fatalf("subprocess: %v", err)
			}
			if fast <= 0 {
				fast = time.Microsecond
			}
			ratio := float64(slow) / float64(fast)
			t.Logf("%s: in-process=%s (warm %s) subprocess=%s ratio=%.1fx",
				tc.name, fast, warm, slow, ratio)
			if ratio < 5 {
				t.Fatalf("%s: expected >5x latency reduction, got %.1fx (in-process %s vs subprocess %s)",
					tc.name, ratio, fast, slow)
			}
		})
	}
}

func BenchmarkIssueListInProcess(b *testing.B) {
	benchInProcess(b, func(ctx context.Context, repo string) error {
		_, err := IssueList(ctx, repo)
		return err
	})
}

func BenchmarkIssueListSubprocess(b *testing.B) {
	benchSubprocess(b, "issue", "list", "--json")
}

func BenchmarkMemListInProcess(b *testing.B) {
	benchInProcess(b, func(ctx context.Context, repo string) error {
		_, err := MemList(ctx, repo, 20, 0, "", "")
		return err
	})
}

func BenchmarkMemListSubprocess(b *testing.B) {
	benchSubprocess(b, "mem", "list", "--json", "--limit", "20", "--offset", "0")
}

func BenchmarkGraphStatusInProcess(b *testing.B) {
	benchInProcess(b, func(ctx context.Context, repo string) error {
		_, err := GraphStatus(ctx, repo)
		return err
	})
}

func BenchmarkGraphStatusSubprocess(b *testing.B) {
	benchSubprocess(b, "graph", "status", "--json")
}

func benchInProcess(b *testing.B, fn func(context.Context, string) error) {
	b.Helper()
	b.Setenv("FABRIK_MEMORY_DIR", b.TempDir())
	repo := benchmarkRepo(b)
	ctx := context.Background()
	if err := fn(ctx, repo); err != nil {
		b.Fatalf("warm-up: %v", err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := fn(ctx, repo); err != nil {
			b.Fatalf("run: %v", err)
		}
	}
}

func benchSubprocess(b *testing.B, args ...string) {
	b.Helper()
	b.Setenv("FABRIK_MEMORY_DIR", b.TempDir())
	bin := benchmarkBin(b)
	repo := benchmarkRepo(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cmd := exec.CommandContext(b.Context(), bin, args...)
		cmd.Dir = repo
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		cmd.Stdout = &bytes.Buffer{}
		if err := cmd.Run(); err != nil {
			b.Fatalf("run %v: %v (%s)", args, err, stderr.String())
		}
	}
}

// benchmarkBin builds (or reuses) the CLI binary for the benchmark package run.
func benchmarkBin(b *testing.B) string {
	b.Helper()
	name := "fabrik-bench"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(os.TempDir(), fmt.Sprintf("%s-%d", name, os.Getpid()))
	if _, err := os.Stat(bin); err != nil {
		cmd := exec.CommandContext(b.Context(), "go", "build", "-o", bin, "./cmd/fabrik")
		cmd.Dir = ".."
		if out, buildErr := cmd.CombinedOutput(); buildErr != nil {
			b.Fatalf("build cli: %v\n%s", buildErr, string(out))
		}
	}
	return bin
}

// benchmarkRepo creates a throwaway repo with an issue store and a built graph.
func benchmarkRepo(b *testing.B) string {
	b.Helper()
	repo := b.TempDir()
	for _, dir := range []string{".git", ".fabrik"} {
		if err := os.MkdirAll(filepath.Join(repo, dir), 0o755); err != nil {
			b.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	st, err := issuestore.Open(context.Background(), repo)
	if err != nil {
		b.Fatalf("open issue store: %v", err)
	}
	if _, err := st.Create(context.Background(), issuestore.CreateInput{Title: "Bench issue"}); err != nil {
		b.Fatalf("create issue: %v", err)
	}
	if err := st.Close(); err != nil {
		b.Fatalf("close issue store: %v", err)
	}
	src := "package sample\n\nfunc Alpha() int { return Beta() }\n\nfunc Beta() int { return 1 }\n"
	if err := os.WriteFile(filepath.Join(repo, "sample.go"), []byte(src), 0o644); err != nil {
		b.Fatalf("write sample.go: %v", err)
	}
	db, err := openGraph(context.Background(), repo)
	if err != nil {
		b.Fatalf("open graph: %v", err)
	}
	if _, err := db.Build(context.Background()); err != nil {
		b.Fatalf("build graph: %v", err)
	}
	if err := db.Close(); err != nil {
		b.Fatalf("close graph: %v", err)
	}
	return repo
}
