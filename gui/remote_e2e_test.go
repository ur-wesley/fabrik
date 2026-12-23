package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/remoteclient"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

const (
	e2eConnectTimeout = 20 * time.Second
	e2eJobTimeout     = 60 * time.Second
	e2eRevokeTimeout  = 5 * time.Second
	e2eCallTimeout    = 20 * time.Second
	e2eAppVersion     = "1.0.0" // client and server must share major.minor
)

// e2eRecorder collects the events and status changes one client observes.
type e2eRecorder struct {
	mu       sync.Mutex
	events   []remoteserver.EventFrame
	statuses []remoteclient.Status
	resyncs  int
}

func (r *e2eRecorder) onEvent(f remoteserver.EventFrame) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, f)
}

func (r *e2eRecorder) onStatus(s remoteclient.Status, _ string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.statuses = append(r.statuses, s)
}

func (r *e2eRecorder) onResync() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.resyncs++
}

// queueJobReached reports whether jobID has reached a running or terminal status in a queue event.
func (r *e2eRecorder) queueJobReached(jobID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, f := range r.events {
		if f.Name != CanvasEventQueueUpdated {
			continue
		}
		var ev struct {
			JobID  string `json:"job_id"`
			Status string `json:"status"`
		}
		if err := json.Unmarshal(f.Data, &ev); err == nil && ev.JobID == jobID && isE2EJobPastQueued(ev.Status) {
			return true
		}
	}
	return false
}

// e2eSession is a running server plus one paired device and its connected client.
type e2eSession struct {
	srv      *remoteserver.Server
	root     string
	env      remoteclient.Environment
	token    string
	deviceID string
	conn     *remoteclient.Conn
	rec      *e2eRecorder
}

// isE2EJobPastQueued reports whether a queue status means the job has started or finished.
func isE2EJobPastQueued(status string) bool {
	switch status {
	case "running", "done", "failed", "cancelled":
		return true
	}
	return false
}

// e2eHost is a running Fabrik engine with its remote server. fan is the engine's event fan-out, which tests
// use to emit events the way the engine does.
type e2eHost struct {
	srv  *remoteserver.Server
	root string
	fan  *events.Multi
}

// startE2EServer runs the real Fabrik engine and remote server in this process, without an approver.
func startE2EServer(t *testing.T) (*remoteserver.Server, string) {
	t.Helper()
	h := startE2EHost(t, nil)
	return h.srv, h.root
}

// startE2EHost runs the real Fabrik engine and remote server in this process. approver answers pair requests;
// nil disables approval.
func startE2EHost(t *testing.T, approver remoteserver.Approver) e2eHost {
	t.Helper()
	return startE2EHostConfig(t, approver, remoteserver.Config{})
}

// startE2EHostConfig is startE2EHost with extra server configuration, such as enabling the terminal.
func startE2EHostConfig(t *testing.T, approver remoteserver.Approver, base remoteserver.Config) e2eHost {
	t.Helper()
	isolateEngineState(t)
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	fan := events.NewMulti()
	hub := events.NewHub(fan)
	core := newCoreServices(ctx, hub, e2eAppVersion)
	attachTestT3Core(t, core, hub)
	t.Cleanup(core.shutdown)

	root := t.TempDir()
	dir := filepath.Join(t.TempDir(), "server")
	var lastErr error
	for i := 0; i < 20; i++ {
		cfg := base
		cfg.Addr = freeLoopbackAddr(t)
		cfg.Roots = []string{root}
		srv, cleanup, err := startRemoteServer(ctx, core, fan, e2eAppVersion, dir, approver, cfg)
		if err != nil {
			lastErr = err
			continue
		}
		t.Cleanup(cleanup)
		return e2eHost{srv: srv, root: root, fan: fan}
	}
	t.Fatalf("could not start remote server in 20 tries: %v", lastErr)
	return e2eHost{}
}

// dialE2E opens a client connection and registers its cleanup. Close is idempotent.
func dialE2E(t *testing.T, env remoteclient.Environment, token string, rec *e2eRecorder) *remoteclient.Conn {
	t.Helper()
	conn := remoteclient.Dial(env, token, e2eAppVersion, rec.onEvent, rec.onStatus, rec.onResync)
	t.Cleanup(conn.Close)
	return conn
}

func waitE2E(t *testing.T, timeout time.Duration, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out after %v waiting for %s", timeout, desc)
}

func waitConnectedE2E(t *testing.T, conn *remoteclient.Conn) {
	t.Helper()
	waitE2E(t, e2eConnectTimeout, "client to connect", func() bool {
		return conn.Status() == remoteclient.StatusConnected
	})
}

// newE2ESession starts a server, pairs a device and waits until it is connected.
func newE2ESession(t *testing.T) *e2eSession {
	t.Helper()
	srv, root := startE2EServer(t)
	return pairE2ESession(t, srv, root)
}

// pairE2ESession pairs a device with a running server by pair code and waits until it is connected.
func pairE2ESession(t *testing.T, srv *remoteserver.Server, root string) *e2eSession {
	t.Helper()
	code, _, err := srv.CreatePairCode()
	if err != nil {
		t.Fatalf("CreatePairCode: %v", err)
	}
	link, err := remoteclient.ParsePairLink(srv.PairLink(code))
	if err != nil {
		t.Fatalf("ParsePairLink: %v", err)
	}
	pairCtx, pairCancel := context.WithTimeout(context.Background(), e2eConnectTimeout)
	defer pairCancel()
	deviceID := uuid.NewString()
	token, serverID, err := remoteclient.Pair(pairCtx, link, "e2e-device", deviceID)
	if err != nil {
		t.Fatalf("Pair: %v", err)
	}

	env := remoteclient.Environment{
		ID:          uuid.NewString(),
		Name:        "e2e",
		URL:         link.URL,
		Fingerprint: link.Fingerprint,
		DeviceID:    deviceID,
		ServerID:    serverID,
	}
	rec := &e2eRecorder{}
	conn := dialE2E(t, env, token, rec)
	waitConnectedE2E(t, conn)
	return &e2eSession{srv: srv, root: root, env: env, token: token, deviceID: deviceID, conn: conn, rec: rec}
}

// invokeE2E calls a remote method with JSON-encodable args and returns the raw result.
func invokeE2E(t *testing.T, conn *remoteclient.Conn, method string, args ...any) (json.RawMessage, error) {
	t.Helper()
	raw := make([]json.RawMessage, 0, len(args))
	for _, a := range args {
		b, err := json.Marshal(a)
		if err != nil {
			t.Fatalf("marshal arg for %s: %v", method, err)
		}
		raw = append(raw, b)
	}
	ctx, cancel := context.WithTimeout(context.Background(), e2eCallTimeout)
	defer cancel()
	return conn.Invoke(ctx, method, raw)
}

func TestRemoteE2E(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping remote end-to-end test in short mode")
	}
	s := newE2ESession(t)

	// Edit methods need a project inside the shared folders: a project with no repo path names no resource.
	repo := filepath.Join(s.root, "e2e-project")
	raw, err := invokeE2E(t, s.conn, "CanvasService.CreateProject", "E2E Project", repo)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	var project struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &project); err != nil || project.ID == "" {
		t.Fatalf("CreateProject result %s: %v", raw, err)
	}

	raw, err = invokeE2E(t, s.conn, "CanvasService.CreateBoard", project.ID, "E2E Board")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}
	var board struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &board); err != nil || board.ID == "" {
		t.Fatalf("CreateBoard result %s: %v", raw, err)
	}

	raw, err = invokeE2E(t, s.conn, "CanvasService.CreateThought", board.ID, map[string]any{"kind": "build", "title": "E2E thought"})
	if err != nil {
		t.Fatalf("CreateThought: %v", err)
	}
	var thought struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &thought); err != nil || thought.ID == "" {
		t.Fatalf("CreateThought result %s: %v", raw, err)
	}

	raw, err = invokeE2E(t, s.conn, "SchedulerService.Enqueue", board.ID,
		map[string]any{"ThoughtID": thought.ID, "Kind": "build", "Lane": "sequential"})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	var job struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &job); err != nil || job.ID == "" {
		t.Fatalf("Enqueue result %s: %v", raw, err)
	}

	// StartBoard runs the queue in the background, so the client can drop mid-run.
	if _, err := invokeE2E(t, s.conn, "SchedulerService.StartBoard", board.ID); err != nil {
		t.Fatalf("StartBoard: %v", err)
	}

	// Drop the socket once the job has started (or finished, if the fake run is very fast).
	waitE2E(t, e2eJobTimeout, "job to start running", func() bool {
		return s.rec.queueJobReached(job.ID)
	})
	t.Logf("disconnecting after queue event (last seq %d)", s.conn.LastSeq())
	s.conn.Close()

	// Reconnect with the same token. Dial takes no resume cursor, so the new Conn starts at
	// seq 0 and receives live events only. Completion is therefore checked by polling the job.
	conn2 := dialE2E(t, s.env, s.token, &e2eRecorder{})
	waitConnectedE2E(t, conn2)

	var final string
	waitE2E(t, e2eJobTimeout, "job to reach a terminal status", func() bool {
		raw, err := invokeE2E(t, conn2, "SchedulerService.GetQueueJob", job.ID)
		if err != nil {
			return false
		}
		var j struct {
			Status string `json:"status"`
		}
		if json.Unmarshal(raw, &j) != nil {
			return false
		}
		switch j.Status {
		case "done", "failed", "cancelled":
			final = j.Status
			return true
		}
		return false
	})
	if final != "done" {
		t.Fatalf("job finished with status %q, want done", final)
	}

	if err := s.srv.RevokeDevice(s.deviceID); err != nil {
		t.Fatalf("RevokeDevice: %v", err)
	}
	waitE2E(t, e2eRevokeTimeout, "client status revoked", func() bool {
		return conn2.Status() == remoteclient.StatusRevoked
	})
}

func TestRemoteE2EPathGuard(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping remote end-to-end test in short mode")
	}
	s := newE2ESession(t)

	outside := t.TempDir() // a sibling of the server root, not inside it
	_, err := invokeE2E(t, s.conn, "WorkspaceService.ProjectOverview", outside)
	if err == nil || !strings.Contains(err.Error(), "permission_denied: project not permitted") {
		t.Fatalf("ProjectOverview(outside) error = %v, want permission_denied: project not permitted", err)
	}
}

func TestRemoteE2EDeniedMethod(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping remote end-to-end test in short mode")
	}
	s := newE2ESession(t)

	_, err := invokeE2E(t, s.conn, "WorkspaceService.SelectDirectory")
	if err == nil || !strings.Contains(err.Error(), "unknown method") {
		t.Fatalf("SelectDirectory error = %v, want unknown method", err)
	}
}

// TestRemoteE2EFileAndDirRelativePaths is the regression for opening a cloned repo on a remote server: a
// relative file or dir argument is confined to the repo as a relative path, not resolved as a project.
func TestRemoteE2EFileAndDirRelativePaths(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping remote end-to-end test in short mode")
	}
	s := newE2ESession(t)

	repo := filepath.Join(s.root, "relative-project")
	if err := os.MkdirAll(filepath.Join(repo, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("hello remote"), 0o600); err != nil {
		t.Fatal(err)
	}

	raw, err := invokeE2E(t, s.conn, "FilesService.ReadRepoFile", repo, "README.md")
	if err != nil {
		t.Fatalf("ReadRepoFile(README.md): %v", err)
	}
	if !strings.Contains(string(raw), "hello remote") {
		t.Errorf("ReadRepoFile(README.md) = %s, want the file contents", raw)
	}

	raw, err = invokeE2E(t, s.conn, "WorkspaceService.ListRepoDir", repo, "sub")
	if err != nil {
		t.Fatalf("ListRepoDir(sub): %v", err)
	}
	if !strings.Contains(string(raw), `"rel_dir":"sub"`) {
		t.Errorf("ListRepoDir(sub) = %s, want rel_dir sub", raw)
	}

	// A relative path may not escape the repo, so the path guard still refuses .. traversal.
	_, err = invokeE2E(t, s.conn, "FilesService.ReadRepoFile", repo, "../escape")
	if err == nil || !strings.Contains(err.Error(), "path outside allowed roots") {
		t.Fatalf("ReadRepoFile(../escape) error = %v, want path outside allowed roots", err)
	}
}

// TestRemoteE2ETerminalList covers listing terminals across repos: TerminalService.List("") is allowed by the
// terminal capability (the empty repo means every repo), and its result is filtered to the device's projects.
func TestRemoteE2ETerminalList(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping remote end-to-end test in short mode")
	}
	approver := &e2eApprover{}
	host := startE2EHostConfig(t, approver, remoteserver.Config{Terminal: true})
	repoA := filepath.Join(host.root, "terminal-a")
	repoB := filepath.Join(host.root, "terminal-b")
	for _, repo := range []string{repoA, repoB} {
		if err := os.MkdirAll(repo, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	// An owner with every project and the terminal capability creates one session in each repo.
	approver.bind(host.srv, remoteserver.Permissions{AllProjects: true, Caps: remoteserver.AllCapabilities})
	owner := pairApprovedE2E(t, host.srv, approver)
	createTerminal := func(repo string) string {
		t.Helper()
		raw, err := invokeE2E(t, owner, "TerminalService.Create", map[string]any{
			"repo_path": repo, "shell_id": "", "title": "e2e", "cols": 80, "rows": 24,
		})
		if err != nil {
			t.Fatalf("TerminalService.Create(%s): %v", repo, err)
		}
		var sess struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &sess); err != nil || sess.ID == "" {
			t.Fatalf("TerminalService.Create(%s) result %s: %v", repo, raw, err)
		}
		t.Cleanup(func() { _, _ = invokeE2E(t, owner, "TerminalService.Close", sess.ID) })
		return sess.ID
	}
	sessA := createTerminal(repoA)
	sessB := createTerminal(repoB)

	// A terminal-capable guest limited to project A sees only project A's session.
	approver.bind(host.srv, remoteserver.Permissions{
		AllProjects: false,
		Projects:    []string{repoA},
		Caps:        []remoteserver.Capability{remoteserver.CapTerminal},
	})
	guest := pairApprovedE2E(t, host.srv, approver)
	raw, err := invokeE2E(t, guest, "TerminalService.List", "")
	if err != nil {
		t.Fatalf("guest TerminalService.List(\"\"): %v", err)
	}
	if !strings.Contains(string(raw), sessA) {
		t.Errorf("guest TerminalService.List does not list its own session %s: %s", sessA, raw)
	}
	if strings.Contains(string(raw), sessB) {
		t.Errorf("guest TerminalService.List lists another project's session %s: %s", sessB, raw)
	}

	// A device without the terminal capability is still denied, empty repo path or not.
	approver.bind(host.srv, remoteserver.Permissions{AllProjects: true, Caps: []remoteserver.Capability{remoteserver.CapView}})
	noTerm := pairApprovedE2E(t, host.srv, approver)
	_, err = invokeE2E(t, noTerm, "TerminalService.List", "")
	if err == nil || !strings.Contains(err.Error(), "permission_denied") {
		t.Fatalf("TerminalService.List without the terminal capability error = %v, want permission_denied", err)
	}
}

// e2eApprover allows every pair request with perms, the way the host GUI's Allow button does. It records the
// six-digit code the host showed, so the test can compare it with the code the guest shows.
type e2eApprover struct {
	mu        sync.Mutex
	srv       *remoteserver.Server
	perms     remoteserver.Permissions
	codes     []string
	decideErr error
}

// bind gives the approver the server it answers for. It runs before any pair request reaches the server and
// clears the previous pairing's recorded code, so a test that pairs several devices can bind perms each time.
func (a *e2eApprover) bind(srv *remoteserver.Server, perms remoteserver.Permissions) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.srv = srv
	a.perms = perms
	a.codes = nil
	a.decideErr = nil
}

func (a *e2eApprover) PairRequested(req remoteserver.PairApprovalRequest) {
	a.mu.Lock()
	a.codes = append(a.codes, req.Code)
	srv, perms := a.srv, a.perms
	a.mu.Unlock()
	err := srv.DecidePairRequest(req.ID, true, perms)
	a.mu.Lock()
	a.decideErr = err
	a.mu.Unlock()
}

func (a *e2eApprover) PairRequestClosed(string) {}

// approveDeviceE2E pairs a new device through the approval flow: the guest asks, the approver allows it, and the
// guest must show the same six-digit code the host showed. It returns the guest's environment and token.
func approveDeviceE2E(t *testing.T, srv *remoteserver.Server, approver *e2eApprover) (remoteclient.Environment, string) {
	t.Helper()
	deviceID := uuid.NewString()
	ctx, cancel := context.WithTimeout(context.Background(), e2eConnectTimeout)
	defer cancel()
	pending, err := remoteclient.StartApproval(ctx, srv.Addr(), "e2e-guest", deviceID)
	if err != nil {
		t.Fatalf("StartApproval: %v", err)
	}
	t.Cleanup(pending.Close)
	res, err := pending.Wait(ctx)
	if err != nil {
		t.Fatalf("approval Wait: %v", err)
	}

	approver.mu.Lock()
	codes, decideErr := append([]string(nil), approver.codes...), approver.decideErr
	approver.mu.Unlock()
	if decideErr != nil {
		t.Fatalf("DecidePairRequest: %v", decideErr)
	}
	if len(codes) != 1 || codes[0] != pending.Code() {
		t.Fatalf("host showed codes %v, guest shows %q: they must match", codes, pending.Code())
	}
	env := remoteclient.Environment{
		ID:          uuid.NewString(),
		Name:        "e2e-guest",
		URL:         srv.URL(),
		Fingerprint: pending.Fingerprint(),
		DeviceID:    deviceID,
		ServerID:    res.ServerID,
	}
	return env, res.Token
}

// pairApprovedE2E pairs a device through the approval flow with the approver's current permissions and waits
// until it is connected.
func pairApprovedE2E(t *testing.T, srv *remoteserver.Server, approver *e2eApprover) *remoteclient.Conn {
	t.Helper()
	env, token := approveDeviceE2E(t, srv, approver)
	conn := dialE2E(t, env, token, &e2eRecorder{})
	waitConnectedE2E(t, conn)
	return conn
}

// e2eJSONFragment is s as it appears inside a JSON string, so raw JSON can be searched for it (Windows paths
// have backslashes that JSON escapes).
func e2eJSONFragment(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("marshal %q: %v", s, err)
	}
	return string(b[1 : len(b)-1])
}

// startChatE2E starts a chat on a board through an invoked RPC (fake provider) and returns its session ID.
func startChatE2E(t *testing.T, conn *remoteclient.Conn, boardID string) string {
	t.Helper()
	raw, err := invokeE2E(t, conn, "ChatService.Start", boardID, "opencode", "fake-default", "{}")
	if err != nil {
		t.Fatalf("ChatService.Start(%s): %v", boardID, err)
	}
	var sess struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &sess); err != nil || sess.ID == "" {
		t.Fatalf("ChatService.Start result %s: %v", raw, err)
	}
	return sess.ID
}

// e2eEventsMentioning counts the events a client received whose payload contains id.
func e2eEventsMentioning(r *e2eRecorder, id string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, f := range r.events {
		if strings.Contains(string(f.Data), id) {
			n++
		}
	}
	return n
}

func TestE2EScopedGuest(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping remote end-to-end test in short mode")
	}
	approver := &e2eApprover{}
	host := startE2EHost(t, approver)
	repoA := filepath.Join(host.root, "project-a")
	repoB := filepath.Join(host.root, "project-b")
	work, err := remoteserver.PresetPermissions("work")
	if err != nil {
		t.Fatalf("PresetPermissions(work): %v", err)
	}
	work.AllProjects = false
	work.Projects = []string{repoA}
	approver.bind(host.srv, work)

	// The owner is a code-paired device with all projects. It creates the two projects and their boards.
	owner := pairE2ESession(t, host.srv, host.root)
	type project struct {
		ID string `json:"id"`
	}
	type board struct {
		ID string `json:"id"`
	}
	createProject := func(title, repo string) project {
		t.Helper()
		raw, err := invokeE2E(t, owner.conn, "CanvasService.CreateProject", title, repo)
		var p project
		if err != nil || json.Unmarshal(raw, &p) != nil || p.ID == "" {
			t.Fatalf("CreateProject(%s): %v (result %s)", title, err, raw)
		}
		return p
	}
	createBoard := func(projectID, title string) board {
		t.Helper()
		raw, err := invokeE2E(t, owner.conn, "CanvasService.CreateBoard", projectID, title)
		var b board
		if err != nil || json.Unmarshal(raw, &b) != nil || b.ID == "" {
			t.Fatalf("CreateBoard(%s): %v (result %s)", title, err, raw)
		}
		return b
	}
	projA := createProject("Project A", repoA)
	projB := createProject("Project B", repoB)
	boardA := createBoard(projA.ID, "Board A")
	boardB := createBoard(projB.ID, "Board B")

	// The guest pairs through the approval flow with the work preset, limited to project A.
	env, token := approveDeviceE2E(t, host.srv, approver)
	rec := &e2eRecorder{}
	guest := dialE2E(t, env, token, rec)
	waitConnectedE2E(t, guest)

	// Listing: only project A is visible.
	raw, err := invokeE2E(t, guest, "CanvasService.ListProjects")
	if err != nil {
		t.Fatalf("guest ListProjects: %v", err)
	}
	if !strings.Contains(string(raw), projA.ID) {
		t.Errorf("guest ListProjects does not list project A: %s", raw)
	}
	if strings.Contains(string(raw), projB.ID) {
		t.Errorf("guest ListProjects lists project B: %s", raw)
	}

	// Recent repos come from the GUI state the frontend saves, which no RPC here writes. The test seeds it with
	// both repos, the way a GUI that opened them would leave it.
	recents, err := json.Marshal([]string{repoA, repoB})
	if err != nil {
		t.Fatalf("marshal recents: %v", err)
	}
	if err := canvasapi.SetGUIState("fabrik.workspace.v1", `{"recents":`+string(recents)+`}`); err != nil {
		t.Fatalf("seed recent repos: %v", err)
	}

	// Recent repos: the owner sees project B's repo (control), the guest must not.
	ownerRecent, err := invokeE2E(t, owner.conn, "WorkspaceService.GetRecentRepos")
	if err != nil {
		t.Fatalf("owner GetRecentRepos: %v", err)
	}
	if !strings.Contains(string(ownerRecent), e2eJSONFragment(t, repoB)) {
		t.Fatalf("control failed: owner GetRecentRepos does not list %s: %s", repoB, ownerRecent)
	}
	guestRecent, err := invokeE2E(t, guest, "WorkspaceService.GetRecentRepos")
	if err != nil {
		t.Fatalf("guest GetRecentRepos: %v", err)
	}
	if strings.Contains(string(guestRecent), e2eJSONFragment(t, repoB)) {
		t.Errorf("guest GetRecentRepos lists project B's repo: %s", guestRecent)
	}

	// Chats: starting an agent on a board of project B is denied.
	_, err = invokeE2E(t, guest, "ChatService.Start", boardB.ID, "", "", "")
	if err == nil || !strings.Contains(err.Error(), "permission_denied:") {
		t.Fatalf("guest ChatService.Start(board B) error = %v, want permission_denied:", err)
	}

	// Events: the owner starts a chat on B, then on A, after the guest is connected. The engine announces each
	// chat with canvas-chat-session-created, whose payload carries session_id, board_id and repo_path. The guest
	// must receive A's announcement (a delta over its count before the start) and never B's.
	baselineA := e2eEventsMentioning(rec, boardA.ID)
	baselineB := e2eEventsMentioning(rec, boardB.ID)
	sessB := startChatE2E(t, owner.conn, boardB.ID)
	sessA := startChatE2E(t, owner.conn, boardA.ID)
	waitE2E(t, e2eCallTimeout, "guest to receive the chat announcement for board A", func() bool {
		return e2eEventsMentioning(rec, boardA.ID) > baselineA
	})
	if n := e2eEventsMentioning(rec, boardB.ID); n != baselineB {
		t.Errorf("guest received %d event(s) for board B's chat %s, want none", n-baselineB, sessB)
	}
	if e2eEventsMentioning(rec, sessB) != 0 {
		t.Errorf("guest received an event carrying board B's session %s", sessB)
	}
	if e2eEventsMentioning(rec, sessA) == 0 {
		t.Errorf("guest received board A's announcement without session %s", sessA)
	}

	// Write access inside scope works before the tightening (control for the denial below).
	if _, err := invokeE2E(t, guest, "CanvasService.CreateThought", boardA.ID, map[string]any{"kind": "build", "title": "allowed"}); err != nil {
		t.Fatalf("guest CreateThought on board A before tightening: %v", err)
	}

	// The host tightens the device to view only, still limited to project A. The very next write is denied on
	// the same connection, without reconnecting.
	view, err := remoteserver.PresetPermissions("view")
	if err != nil {
		t.Fatalf("PresetPermissions(view): %v", err)
	}
	view.AllProjects = false
	view.Projects = []string{repoA}
	if _, err := host.srv.SetDevicePermissions(env.DeviceID, view); err != nil {
		t.Fatalf("SetDevicePermissions(view): %v", err)
	}
	_, err = invokeE2E(t, guest, "CanvasService.CreateThought", boardA.ID, map[string]any{"kind": "build", "title": "denied"})
	if err == nil || !strings.Contains(err.Error(), "permission_denied:") {
		t.Fatalf("guest CreateThought after view-only error = %v, want permission_denied:", err)
	}
	if st := guest.Status(); st != remoteclient.StatusConnected {
		t.Fatalf("guest status after tightening = %v, want connected (no reconnect)", st)
	}
}
