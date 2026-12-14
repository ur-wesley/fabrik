package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/homeapi"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// allowOnly returns an allow function that accepts exactly the given repos.
func allowOnly(repos ...string) func(string) bool {
	set := make(map[string]bool, len(repos))
	for _, r := range repos {
		set[r] = true
	}
	return func(repo string) bool { return set[repo] }
}

func rawJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func strPtr(s string) *string { return &s }

func TestListProjectsFiltered(t *testing.T) {
	base := t.TempDir()
	repoA := filepath.Join(base, "a")
	repoB := filepath.Join(base, "b")
	in := []CanvasProject{
		{ID: "pa", Title: "A", RepoPath: strPtr(repoA)},
		{ID: "pb", Title: "B", RepoPath: strPtr(repoB)},
		{ID: "pn", Title: "no repo"},
	}
	out, err := remoteResultFilters["CanvasService.ListProjects"](rawJSON(t, in), allowOnly(repoA))
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	var got []CanvasProject
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "pa" {
		t.Fatalf("filtered projects = %+v, want only pa", got)
	}
}

func TestRecentReposFiltered(t *testing.T) {
	base := t.TempDir()
	repoA := filepath.Join(base, "a")
	repoB := filepath.Join(base, "b")
	in := []RecentRepo{{Path: repoA, Name: "a"}, {Path: repoB, Name: "b"}, {Path: "relative", Name: "r"}}
	out, err := remoteResultFilters["WorkspaceService.GetRecentRepos"](rawJSON(t, in), allowOnly(repoA, "relative"))
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	var got []RecentRepo
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Path != repoA {
		t.Fatalf("filtered repos = %+v, want only %s (relative paths are never allowed)", got, repoA)
	}
}

func TestMostRecentProjectFiltered(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "a")
	filter := remoteResultFilters["CanvasService.MostRecentProject"]

	out, err := filter(rawJSON(t, &CanvasProject{ID: "pa", RepoPath: strPtr(repo)}), allowOnly(repo))
	if err != nil {
		t.Fatalf("allowed: %v", err)
	}
	var got *CanvasProject
	if err := json.Unmarshal(out, &got); err != nil || got == nil || got.ID != "pa" {
		t.Fatalf("allowed project = %s, want pa", out)
	}

	for name, raw := range map[string]json.RawMessage{
		"disallowed": rawJSON(t, &CanvasProject{ID: "pa", RepoPath: strPtr(repo)}),
		"none":       json.RawMessage("null"),
	} {
		out, err := filter(raw, allowOnly())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if string(out) != "null" {
			t.Fatalf("%s: result = %s, want null", name, out)
		}
	}
}

func TestActiveCountsFiltered(t *testing.T) {
	base := t.TempDir()
	repoA := filepath.Join(base, "a")
	repoB := filepath.Join(base, "b")
	in := map[string]int{repoA: 2, repoB: 1}
	out, err := remoteResultFilters["TerminalService.ActiveCounts"](rawJSON(t, in), allowOnly(repoA))
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	var got map[string]int
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[repoA] != 2 {
		t.Fatalf("filtered counts = %v, want only %s:2", got, repoA)
	}
}

// TestWikiActiveBuildsFiltered keeps only the running wiki builds whose repo the device may see.
func TestWikiActiveBuildsFiltered(t *testing.T) {
	base := t.TempDir()
	repoA := filepath.Join(base, "a")
	repoB := filepath.Join(base, "b")
	in := []canvasapi.WikiBuildSnapshot{
		{RunID: "wiki-a", RepoPath: repoA, Pages: []canvasapi.WikiBuildPageSnapshot{}},
		{RunID: "wiki-b", RepoPath: repoB, Pages: []canvasapi.WikiBuildPageSnapshot{}},
	}
	out, err := remoteResultFilters["WorkspaceService.WikiActiveBuilds"](rawJSON(t, in), allowOnly(repoA))
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	var got []canvasapi.WikiBuildSnapshot
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].RunID != "wiki-a" {
		t.Fatalf("filtered wiki builds = %+v, want only wiki-a", got)
	}
}

// TestChangeSetsAlwaysEmpty covers ruling R13: change sets carry no repo, so every device gets an empty list.
func TestChangeSetsAlwaysEmpty(t *testing.T) {
	in := []homeapi.ChangeSet{{ID: "cs_1", Status: "pending"}}
	out, err := remoteResultFilters["HomeService.ListChangeSets"](rawJSON(t, in), func(string) bool { return true })
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	if string(out) != "[]" {
		t.Fatalf("change sets = %s, want []", out)
	}
}

// TestFilterAddsNothingForUnknownShape: a result the filter cannot decode is an error, so the call is rejected and
// the unfiltered result never leaves the server.
func TestFilterAddsNothingForUnknownShape(t *testing.T) {
	allowAll := func(string) bool { return true }
	for _, method := range []string{
		"CanvasService.ListProjects",
		"CanvasService.MostRecentProject",
		"WorkspaceService.GetRecentRepos",
		"TerminalService.ActiveCounts",
		"TerminalService.List",
		"WorkspaceService.WikiActiveBuilds",
		"ChatService.ListActiveSessions",
	} {
		filter := remoteResultFilters[method]
		for _, bad := range []string{`not json`, `{"unexpected":true}`, `[1,2]`} {
			if _, err := filter(json.RawMessage(bad), allowAll); err == nil {
				t.Errorf("%s on %s: want an error, got none", method, bad)
			}
		}
	}
}

// TestEveryFilteredMethodHasFilter is the table-level counterpart of TestEveryRemoteMethodClassified.
func TestEveryFilteredMethodHasFilter(t *testing.T) {
	for m, f := range remoteResultFilters {
		if f == nil {
			t.Errorf("%s has a nil filter", m)
		}
		if remoteAccess[m].Scope != remoteserver.ScopeFiltered {
			t.Errorf("%s has a filter but is not ScopeFiltered", m)
		}
	}
}

func TestRemoteEventScope(t *testing.T) {
	useTempCanvasDir(t)
	core := newResolverCore(t)
	scope := remoteEventScope(newAccessResolver(core))

	repo := filepath.Join(t.TempDir(), "a")
	repoB := filepath.Join(t.TempDir(), "b")
	if err := os.MkdirAll(repo, 0o750); err != nil {
		t.Fatal(err)
	}
	p, err := canvasapi.CreateProject("Scope A", repo)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	b, err := canvasapi.CreateBoard(p.ID, "board")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}

	cases := []struct {
		name       string
		data       string
		wantRepo   string
		wantGlobal bool
		wantErr    bool
	}{
		// Top-level keys, in attribution order.
		{name: "canvas-queue-updated", data: `{"board_id":"` + b.ID + `","job_id":"j"}`, wantRepo: repo},
		{name: "canvas-drop-updated", data: `{"board_id":"` + b.ID + `","count":1}`, wantRepo: repo},
		{name: "terminal-output", data: `{"session_id":"t","repo_path":"` + jsonEscape(repo) + `","data":"x"}`, wantRepo: repo},
		{name: "canvas-queue-updated", data: `{"board_id":"missing"}`, wantErr: true},
		{name: "canvas-chat-done", data: `{"session_id":"no-such-session"}`, wantErr: true},
		{name: "canvas-drop-updated", data: `{"board_id":5}`, wantErr: true},
		// One level down: the same keys inside an object-valued field.
		{name: "terminal-state", data: `{"session":{"repo_path":"` + jsonEscape(repo) + `","id":"t"}}`, wantRepo: repo},
		{name: "canvas-queue-stream", data: `{"event":{"kind":"x"},"job":{"board_id":"` + b.ID + `"}}`, wantRepo: repo},
		// Global, unattributable, and dropped events.
		{name: "home-changed", data: `{"namespaces":["*"]}`, wantGlobal: true},
		{name: "remote-ports-changed", data: `{"ports":[{"port":3000}]}`, wantGlobal: true},
		// Two candidates naming two repos conflict (R17), in either nesting.
		{name: "canvas-queue-stream", data: `{"a":{"board_id":"` + b.ID + `"},"b":{"repo_path":"` + jsonEscape(repoB) + `"}}`, wantErr: true},
		// A top-level attribution wins over a nested stale id, which is ignored.
		{name: "canvas-queue-updated", data: `{"board_id":"` + b.ID + `","x":{"board_id":"missing"}}`, wantRepo: repo},
		// With no top-level attribution, a nested stale id fails closed.
		{name: "canvas-queue-updated", data: `{"x":{"board_id":"missing"}}`, wantErr: true},
		// Two candidates naming the same repo agree.
		{name: "canvas-queue-stream", data: `{"a":{"board_id":"` + b.ID + `"},"b":{"repo_path":"` + jsonEscape(repo) + `"}}`, wantRepo: repo},
		{name: "canvas-workflow-updated", data: `{"project_id":null,"id":"w"}`},
		{name: "unknown-event", data: `{"x":1}`},
		{name: "env:status", data: `{"id":"e"}`, wantErr: true},
		{name: "canvas-queue-updated", data: `[1,2]`, wantErr: true},
	}
	for _, tc := range cases {
		gotRepo, gotGlobal, err := scope(tc.name, json.RawMessage(tc.data))
		if tc.wantErr {
			if err == nil {
				t.Errorf("%s %s: want an error, got repo %q global %v", tc.name, tc.data, gotRepo, gotGlobal)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s %s: unexpected error %v", tc.name, tc.data, err)
			continue
		}
		if gotRepo != tc.wantRepo || gotGlobal != tc.wantGlobal {
			t.Errorf("%s %s: repo %q global %v, want repo %q global %v",
				tc.name, tc.data, gotRepo, gotGlobal, tc.wantRepo, tc.wantGlobal)
		}
	}
}

// TestHostLocalEventsNeverReachRemote (R15): every host-local family is an error, so it is dropped for every
// device, full access included. A repo in the payload does not change that.
func TestHostLocalEventsNeverReachRemote(t *testing.T) {
	scope := remoteEventScope(newAccessResolver(nil))
	repo := filepath.Join(t.TempDir(), "a")
	data := json.RawMessage(`{"repo_path":"` + jsonEscape(repo) + `","focused":true}`)
	for _, name := range []string{
		"desktop:window-focus-changed",
		"desktop:files-dropped",
		"launcher:log",
		"launcher:action-state",
		"quickreach:runs-changed",
		"share:state",
		"gui:settings-changed",
		"fabrik-notification-clicked",
		"env:status",
		"env:resync",
		"ports:forwards-changed",
	} {
		if gotRepo, gotGlobal, err := scope(name, data); err == nil {
			t.Errorf("%s: want host-local error, got repo %q global %v", name, gotRepo, gotGlobal)
		}
	}
}

// jsonEscape returns s escaped for use inside a JSON string literal.
func jsonEscape(s string) string {
	b, _ := json.Marshal(s)
	return string(b[1 : len(b)-1])
}

// TestTerminalSessionsFiltered keeps only the terminal sessions whose repo the device may see. A session
// with an empty repo (listed for every repo) is never allowed.
func TestTerminalSessionsFiltered(t *testing.T) {
	base := t.TempDir()
	repoA := filepath.Join(base, "a")
	repoB := filepath.Join(base, "b")
	in := []TerminalSessionInfo{
		{ID: "term-a", RepoPath: repoA},
		{ID: "term-b", RepoPath: repoB},
		{ID: "term-empty"},
	}
	filter, ok := remoteResultFilters["TerminalService.List"]
	if !ok {
		t.Fatal("TerminalService.List has no result filter")
	}
	out, err := filter(rawJSON(t, in), allowOnly(repoA))
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	var got []TerminalSessionInfo
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "term-a" {
		t.Fatalf("filtered terminal sessions = %+v, want only term-a", got)
	}
	if _, err := filter(json.RawMessage(`{"unexpected":true}`), allowOnly(repoA)); err == nil {
		t.Fatal("an unknown result shape must be rejected")
	}
}

// TestActiveChatSessionsFiltered keeps only the chats with an active turn in a repo the device may see.
func TestActiveChatSessionsFiltered(t *testing.T) {
	base := t.TempDir()
	repoA := filepath.Join(base, "a")
	repoB := filepath.Join(base, "b")
	in := []ActiveChatSession{
		{SessionID: "sess-a", BoardID: "b-a", RepoPath: repoA, Title: "A", Provider: "opencode"},
		{SessionID: "sess-b", BoardID: "b-b", RepoPath: repoB, Title: "B", Provider: "opencode"},
	}
	out, err := remoteResultFilters["ChatService.ListActiveSessions"](rawJSON(t, in), allowOnly(repoA))
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	var got []ActiveChatSession
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].SessionID != "sess-a" {
		t.Fatalf("filtered active sessions = %+v, want only sess-a", got)
	}
}

// TestControlPlaneEventsScopeToBoard (Wave 4, E16): the four new control-plane
// events carry board_id (+session_id) in the payload, so remoteEventScope
// attributes each to the owning repo and a device scoped to another project
// is denied.
func TestControlPlaneEventsScopeToBoard(t *testing.T) {
	useTempCanvasDir(t)
	core := newResolverCore(t)
	scope := remoteEventScope(newAccessResolver(core))

	base := t.TempDir()
	repoA := filepath.Join(base, "a")
	repoB := filepath.Join(base, "b")
	for _, d := range []string{repoA, repoB} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	pA, err := canvasapi.CreateProject("Scope A", repoA)
	if err != nil {
		t.Fatalf("CreateProject A: %v", err)
	}
	bA, err := canvasapi.CreateBoard(pA.ID, "board-a")
	if err != nil {
		t.Fatalf("CreateBoard A: %v", err)
	}
	pB, err := canvasapi.CreateProject("Scope B", repoB)
	if err != nil {
		t.Fatalf("CreateProject B: %v", err)
	}
	bB, err := canvasapi.CreateBoard(pB.ID, "board-b")
	if err != nil {
		t.Fatalf("CreateBoard B: %v", err)
	}
	sessB, err := core.Chat.Start(bB.ID, "opencode", "fake-default", "[]")
	if err != nil {
		t.Fatalf("Start session B: %v", err)
	}
	cases := []struct {
		name     string
		data     string
		wantRepo string
		wantErr  bool
	}{
		{name: CanvasEventBoardChanged, data: `{"board_id":"` + bA.ID + `","latest_seq":3,"kinds":["thought"],"entity_ids":["th-1"]}`, wantRepo: repoA},
		{name: CanvasEventChatContinuation, data: `{"board_id":"` + bB.ID + `","session_id":"` + sessB.ID + `","dedupe_key":"cont:run:r1"}`, wantRepo: repoB},
		{name: CanvasEventChatPromptForwarded, data: `{"board_id":"` + bB.ID + `","session_id":"` + sessB.ID + `","request_id":"q1","source_kind":"job","source_id":"job-1","kind":"question"}`, wantRepo: repoB},
		{name: CanvasEventDelegateUpdated, data: `{"board_id":"` + bB.ID + `","session_id":"` + sessB.ID + `","task_id":"task-1","status":"running"}`, wantRepo: repoB},
		// Cross-board payloads attribute to the first top-level key (board_id):
		// emitters always send a consistent board/session pair, and the
		// board remains the authorization anchor.
		{name: CanvasEventChatContinuation, data: `{"board_id":"` + bA.ID + `","session_id":"` + sessB.ID + `"}`, wantRepo: repoA},
		// A newly created project's event carries repo_path, project_id, and
		// board_id for the same repo, so it attributes cleanly with no R17 conflict.
		{name: CanvasEventWorkspaceProjectAdded, data: `{"repo_path":"` + jsonEscape(repoA) + `","project_id":"` + pA.ID + `","board_id":"` + bA.ID + `","title":"Scope A","open_tab":true,"switch_to":false}`, wantRepo: repoA},
		// A moved chat's event carries the target repo plus the session now on its board.
		{name: CanvasEventChatSessionMoved, data: `{"board_id":"` + bB.ID + `","session_id":"` + sessB.ID + `","project_id":"` + pB.ID + `","project_title":"Scope B","repo_path":"` + jsonEscape(repoB) + `","switch_to":true}`, wantRepo: repoB},
		// Unknown boards fail closed.
		{name: CanvasEventBoardChanged, data: `{"board_id":"missing"}`, wantErr: true},
		// New project/session-move events with missing or unknown repo attributes fail closed.
		{name: CanvasEventWorkspaceProjectAdded, data: `{"repo_path":"","project_id":"missing","board_id":"missing"}`, wantErr: true},
		{name: CanvasEventWorkspaceProjectAdded, data: `{"repo_path":"relative/repo","project_id":"` + pA.ID + `"}`, wantErr: true},
		{name: CanvasEventChatSessionMoved, data: `{"board_id":"missing","session_id":"missing-session","project_id":"missing"}`, wantErr: true},
		{name: CanvasEventChatSessionMoved, data: `{"repo_path":"","project_id":"missing"}`, wantErr: true},
		{name: CanvasEventChatSessionMoved, data: `{"project_id":"missing"}`, wantErr: true},
	}
	for _, tc := range cases {
		gotRepo, gotGlobal, err := scope(tc.name, json.RawMessage(tc.data))
		if tc.wantErr {
			if err == nil {
				t.Errorf("%s %s: want an error, got repo %q global %v", tc.name, tc.data, gotRepo, gotGlobal)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s %s: unexpected error %v", tc.name, tc.data, err)
			continue
		}
		if gotRepo != tc.wantRepo || gotGlobal {
			t.Errorf("%s %s: repo %q global %v, want repo %q", tc.name, tc.data, gotRepo, gotGlobal, tc.wantRepo)
		}
		if allowed := repoAllowedBy(gotRepo, allowOnly(repoA)); (tc.wantRepo == repoA) == !allowed {
			t.Errorf("%s %s: repoAllowedBy(A-only) = %v, want %v", tc.name, tc.data, allowed, tc.wantRepo == repoA)
		}
	}
}

// TestActiveWorkflowRunsFiltered keeps only the flow runs in a repo the device may see.
func TestActiveWorkflowRunsFiltered(t *testing.T) {
	base := t.TempDir()
	repoA := filepath.Join(base, "a")
	repoB := filepath.Join(base, "b")
	in := []canvasapi.CanvasWorkflowRun{
		{ID: "wr-a", WorkflowID: "w1", RepoPath: repoA, Status: "running"},
		{ID: "wr-b", WorkflowID: "w1", RepoPath: repoB, Status: "waiting_human"},
	}
	filter, ok := remoteResultFilters["WorkflowService.ListActiveRuns"]
	if !ok {
		t.Fatal("WorkflowService.ListActiveRuns has no result filter")
	}
	out, err := filter(rawJSON(t, in), allowOnly(repoA))
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	var got []canvasapi.CanvasWorkflowRun
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "wr-a" {
		t.Fatalf("filtered active runs = %+v, want only wr-a", got)
	}
	if _, err := filter(json.RawMessage(`{"unexpected":true}`), allowOnly(repoA)); err == nil {
		t.Fatal("an unknown result shape must be rejected")
	}
}

// TestTeamSquadActivityFiltered keeps only the squad activity rows whose repo the device may see. A row with no repo
// (bookkeeping outside a project) is dropped with them.
func TestTeamSquadActivityFiltered(t *testing.T) {
	base := t.TempDir()
	repoA := filepath.Join(base, "a")
	repoB := filepath.Join(base, "b")
	in := []canvasapi.TeamSquadActivity{
		{ID: "act-a", SquadID: "sq-1", RepoPath: repoA, Verdict: "approved"},
		{ID: "act-b", SquadID: "sq-1", RepoPath: repoB, Verdict: "rejected"},
		{ID: "act-none", SquadID: "sq-1", Verdict: "escalated"},
	}
	filter, ok := remoteResultFilters["TeamService.ListSquadActivity"]
	if !ok {
		t.Fatal("TeamService.ListSquadActivity has no result filter")
	}
	out, err := filter(rawJSON(t, in), allowOnly(repoA))
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	var got []canvasapi.TeamSquadActivity
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "act-a" {
		t.Fatalf("filtered squad activity = %+v, want only act-a", got)
	}
	if _, err := filter(json.RawMessage(`{"unexpected":true}`), allowOnly(repoA)); err == nil {
		t.Fatal("an unknown result shape must be rejected")
	}
}
