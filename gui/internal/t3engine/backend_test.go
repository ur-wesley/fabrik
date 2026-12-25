package t3engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

type fakeThread struct {
	shell           ThreadShell
	runs            []ProjectionRun
	turnItems       []ProjectionTurnItem
	messages        []ConversationMessage
	runtimeRequests []RuntimeRequest
	extra           map[string]any
}

type fakeWriter struct {
	write func(any) error
}

func (w fakeWriter) send(v any) {
	_ = w.write(v)
}

func (w fakeWriter) chunk(reqID string, values ...any) {
	w.send(map[string]any{
		"_tag":      "Chunk",
		"requestId": reqID,
		"values":    values,
	})
}

func (w fakeWriter) exitSuccess(reqID string, value any) {
	w.send(map[string]any{
		"_tag":      "Exit",
		"requestId": reqID,
		"exit": map[string]any{
			"_tag":  "Success",
			"value": value,
		},
	})
}

func (w fakeWriter) exitFailure(reqID, message string) {
	w.send(map[string]any{
		"_tag":      "Exit",
		"requestId": reqID,
		"exit": map[string]any{
			"_tag": "Failure",
			"cause": []any{
				map[string]any{
					"_tag":  "Fail",
					"error": map[string]any{"message": message, "code": "bad"},
				},
			},
		},
	})
}

type fakeT3 struct {
	t      *testing.T
	token  string
	server *httptest.Server

	mu              sync.Mutex
	requests        []capturedRequest
	commands        []map[string]any
	providers       []ServerProvider
	projects        []ProjectShell
	threads         map[string]*fakeThread
	archivedExtras  map[string]ThreadShell
	subs            map[string]map[int]chan any
	subSeq          int
	reqCancels      map[string]chan struct{}
	scratchID       string
	seq             int
	order           []string
	agentMcpServers []AgentMcpServer
	gatewayServers  McpGatewayServers
	serverSettings  T3ServerSettings
	customTurnDiff  *TurnDiffResult

	terminalGate chan struct{}
}

func newFakeT3(t *testing.T, token string) *fakeT3 {
	t.Helper()
	s := &fakeT3{
		t:              t,
		token:          token,
		threads:        map[string]*fakeThread{},
		archivedExtras: map[string]ThreadShell{},
		subs:           map[string]map[int]chan any{},
		reqCancels:     map[string]chan struct{}{},
	}
	s.server = httptest.NewServer(http.HandlerFunc(s.handle))
	t.Cleanup(s.server.Close)
	return s
}

func (s *fakeT3) wsURL() string {
	return "ws" + strings.TrimPrefix(s.server.URL, "http") + "/ws?orchestrationProtocol=2"
}

func (s *fakeT3) nextSeqLocked() int {
	s.seq++
	return s.seq
}

func (s *fakeT3) nextSeq() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nextSeqLocked()
}

func (s *fakeT3) recordOrder(value string) {
	s.mu.Lock()
	s.order = append(s.order, value)
	s.mu.Unlock()
}

func (s *fakeT3) orderCopy() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.order...)
}

func (s *fakeT3) setTerminalGate(ch chan struct{}) {
	s.mu.Lock()
	s.terminalGate = ch
	s.mu.Unlock()
}

func (s *fakeT3) getTerminalGate() chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.terminalGate
}

func (s *fakeT3) requestsFor(method string) []capturedRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]capturedRequest, 0)
	for _, r := range s.requests {
		if r.Method == method {
			out = append(out, r)
		}
	}
	return out
}

func (s *fakeT3) commandsOfType(typ string) []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]map[string]any, 0)
	for _, cmd := range s.commands {
		if strAny(cmd["type"]) == typ {
			out = append(out, cmd)
		}
	}
	return out
}

func (s *fakeT3) threadCopy(threadID string) (ThreadShell, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ft := s.threads[threadID]
	if ft == nil {
		return ThreadShell{}, false
	}
	return ft.shell, true
}

func (s *fakeT3) setThreadActiveRun(threadID, runID string) {
	s.mu.Lock()
	if ft := s.threads[threadID]; ft != nil {
		ft.shell.ActiveRunID = runID
	}
	s.mu.Unlock()
}

func (s *fakeT3) setThreadExtra(threadID, key string, value any) {
	s.mu.Lock()
	if ft := s.threads[threadID]; ft != nil {
		if ft.extra == nil {
			ft.extra = map[string]any{}
		}
		ft.extra[key] = value
	}
	s.mu.Unlock()
}

func (s *fakeT3) setThreadTurnItems(threadID string, items ...ProjectionTurnItem) {
	s.mu.Lock()
	if ft := s.threads[threadID]; ft != nil {
		ft.turnItems = append([]ProjectionTurnItem(nil), items...)
	}
	s.mu.Unlock()
}

func (s *fakeT3) addThread(shell ThreadShell) {
	s.mu.Lock()
	s.threads[shell.ID] = &fakeThread{
		shell: shell,
		extra: map[string]any{},
	}
	s.mu.Unlock()
}

func (s *fakeT3) addArchivedExtra(shell ThreadShell) {
	s.mu.Lock()
	s.archivedExtras[shell.ID] = shell
	s.mu.Unlock()
}

func (s *fakeT3) handle(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/ws" || r.URL.Query().Get("orchestrationProtocol") != "2" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if s.token != "" && r.Header.Get("Authorization") != "Bearer "+s.token {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(32 << 20)

	var writeMu sync.Mutex
	write := func(value any) error {
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.Write(ctx, websocket.MessageText, data)
	}

	for {
		_, data, err := conn.Read(context.Background())
		if err != nil {
			return
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			continue
		}
		switch rawString(raw["_tag"]) {
		case "Request":
			req := capturedRequest{
				Raw:     raw,
				Tag:     rawString(raw["_tag"]),
				ID:      rawString(raw["id"]),
				Method:  rawString(raw["tag"]),
				Payload: raw["payload"],
			}
			_ = json.Unmarshal(raw["headers"], &req.Headers)
			cancelCh := make(chan struct{})
			s.mu.Lock()
			s.requests = append(s.requests, req)
			s.reqCancels[req.ID] = cancelCh
			s.mu.Unlock()
			go s.respond(req, write, cancelCh)
		case "Interrupt":
			id := rawString(raw["requestId"])
			s.mu.Lock()
			ch := s.reqCancels[id]
			delete(s.reqCancels, id)
			s.mu.Unlock()
			if ch != nil {
				close(ch)
			}
		case "Ack", "Pong":
		}
	}
}

func (s *fakeT3) dropReq(id string) {
	s.mu.Lock()
	delete(s.reqCancels, id)
	s.mu.Unlock()
}

func (s *fakeT3) respond(req capturedRequest, write func(any) error, cancelCh <-chan struct{}) {
	defer s.dropReq(req.ID)
	w := fakeWriter{write: write}
	var payload map[string]any
	_ = json.Unmarshal(req.Payload, &payload)
	if payload == nil {
		payload = map[string]any{}
	}

	switch req.Method {
	case MethodServerGetConfig:
		s.mu.Lock()
		providers := append([]ServerProvider(nil), s.providers...)
		s.mu.Unlock()
		w.exitSuccess(req.ID, ServerConfig{Providers: providers})
	case MethodServerRefreshProviders:
		w.exitSuccess(req.ID, map[string]any{})
	case MethodToolsAgentMcpServers:
		s.mu.Lock()
		servers := append([]AgentMcpServer(nil), s.agentMcpServers...)
		s.mu.Unlock()
		if servers == nil {
			servers = []AgentMcpServer{}
		}
		w.exitSuccess(req.ID, AgentMcpServers{Servers: servers})
	case MethodMcpGatewayServers:
		s.mu.Lock()
		gw := s.gatewayServers
		gw.Servers = append([]McpGatewayServer(nil), s.gatewayServers.Servers...)
		s.mu.Unlock()
		if gw.Servers == nil {
			gw.Servers = []McpGatewayServer{}
		}
		w.exitSuccess(req.ID, gw)
	case MethodServerGetSettings:
		s.mu.Lock()
		st := s.serverSettings
		s.mu.Unlock()
		w.exitSuccess(req.ID, st)
	case MethodServerUpdateSettings:
		var patchWrap struct {
			Patch T3ServerSettingsPatch `json:"patch"`
		}
		_ = json.Unmarshal(req.Payload, &patchWrap)
		s.mu.Lock()
		if patchWrap.Patch.DefaultModelSelection != nil {
			sel := *patchWrap.Patch.DefaultModelSelection
			s.serverSettings.DefaultModelSelection = &sel
		}
		if patchWrap.Patch.IdleCompaction != "" {
			s.serverSettings.IdleCompaction = patchWrap.Patch.IdleCompaction
		}
		if patchWrap.Patch.AutoResumeLimitedThreads != nil {
			v := *patchWrap.Patch.AutoResumeLimitedThreads
			s.serverSettings.AutoResumeLimitedThreads = &v
		}
		st := s.serverSettings
		s.mu.Unlock()
		w.exitSuccess(req.ID, st)
	case MethodOrchestrationSubscribeShell:
		s.handleSubscribeShell(req, w, cancelCh)
	case MethodOrchestrationGetArchivedShellSnapshot:
		s.handleGetArchivedShellSnapshot(req, w)
	case MethodOrchestrationSubscribeThread:
		s.handleSubscribeThread(req, w, cancelCh, payload)
	case MethodOrchestrationGetThreadProjection:
		tid := strAny(payload["threadId"])
		proj, ok := s.projectionFor(tid)
		if !ok {
			w.exitFailure(req.ID, "thread not found")
			return
		}
		w.exitSuccess(req.ID, proj)
	case MethodOrchestrationGetThreadFamily:
		s.mu.Lock()
		threads := make([]ThreadShell, 0, len(s.threads))
		for _, ft := range s.threads {
			threads = append(threads, ft.shell)
		}
		s.mu.Unlock()
		w.exitSuccess(req.ID, map[string]any{
			"kind":             "snapshot",
			"snapshotSequence": 1,
			"threads":          threads,
		})
	case MethodOrchestrationDispatchCommand:
		s.mu.Lock()
		cmdCopy := cloneAnyMap(payload)
		s.commands = append(s.commands, cmdCopy)
		seq := s.nextSeqLocked()
		s.mu.Unlock()
		if invalid := validateDispatchCommand(payload); invalid != "" {
			w.exitFailure(req.ID, invalid)
			return
		}
		s.applyCommand(payload)
		w.exitSuccess(req.ID, map[string]any{"sequence": seq})
		if strAny(payload["type"]) == "message.dispatch" {
			s.broadcastMessageEvents(payload)
		}
	case MethodProjectsMutate:
		s.handleProjectsMutate(req, w, payload)
	case MethodProjectsEnsureScratch:
		s.mu.Lock()
		if s.scratchID == "" {
			s.scratchID = "project-scratch"
			s.projects = append(s.projects, ProjectShell{
				ID: s.scratchID, Title: "Scratch", WorkspaceRoot: "",
			})
		}
		id := s.scratchID
		s.mu.Unlock()
		w.exitSuccess(req.ID, map[string]any{"projectId": id})
	case MethodThreadsMoveWorkspace:
		s.handleMoveWorkspace(req, w, payload)
	case MethodVCSCreateWorktree:
		s.handleCreateWorktree(req, w, payload)
	case MethodVCSRemoveWorktree:
		s.recordOrder("vcs.removeWorktree")
		w.exitSuccess(req.ID, nil)
	case MethodVCSRefreshStatus:
		s.handleVCSRefreshStatus(req, w, payload)
	case MethodOrchestrationGetTurnDiff:
		from := intAny(payload["fromTurnCount"])
		to := intAny(payload["toTurnCount"])
		s.mu.Lock()
		custom := s.customTurnDiff
		s.mu.Unlock()
		if custom != nil {
			res := *custom
			res.ThreadID = strAny(payload["threadId"])
			res.FromTurnCount = from
			res.ToTurnCount = to
			w.exitSuccess(req.ID, res)
			return
		}
		w.exitSuccess(req.ID, TurnDiffResult{
			ThreadID:      strAny(payload["threadId"]),
			FromTurnCount: from,
			ToTurnCount:   to,
			Diff:          "diff --git a/app.txt b/app.txt\n--- a/app.txt\n+++ b/app.txt\n@@ -1 +1,2 @@\n-old\n+new\n+extra\n",
		})
	case MethodOrchestrationGetFullThreadDiff:
		to := intAny(payload["toTurnCount"])
		w.exitSuccess(req.ID, FullThreadDiffResult{
			ThreadID:      strAny(payload["threadId"]),
			FromTurnCount: 0,
			ToTurnCount:   to,
			Diff:          "diff --git a/app.txt b/app.txt\n--- a/app.txt\n+++ b/app.txt\n@@ -1 +1,2 @@\n-old\n+new\n+extra\n",
		})
	case MethodGitRunStackedAction:
		s.handleGitRunStackedAction(req, w, payload)
	default:
		w.exitFailure(req.ID, "fake t3: unhandled method "+req.Method)
	}
}

func (s *fakeT3) handleSubscribeShell(req capturedRequest, w fakeWriter, cancelCh <-chan struct{}) {
	s.mu.Lock()
	projects := append([]ProjectShell(nil), s.projects...)
	threads := make([]ThreadShell, 0, len(s.threads))
	archived := make([]ThreadShell, 0)
	for _, ft := range s.threads {
		if ft.shell.ArchivedAt != "" {
			archived = append(archived, ft.shell)
		} else {
			threads = append(threads, ft.shell)
		}
	}
	s.mu.Unlock()
	snap := ShellSnapshot{
		SchemaVersion:    1,
		SnapshotSequence: 1,
		Projects:         projects,
		Threads:          threads,
		ArchivedThreads:  archived,
	}
	w.chunk(req.ID, map[string]any{"kind": "snapshot", "snapshot": snap})
	select {
	case <-cancelCh:
	case <-time.After(20 * time.Second):
	}
}

func (s *fakeT3) handleGetArchivedShellSnapshot(req capturedRequest, w fakeWriter) {
	s.mu.Lock()
	archived := make([]ThreadShell, 0)
	for _, ft := range s.threads {
		if ft.shell.ArchivedAt != "" {
			archived = append(archived, ft.shell)
		}
	}
	for _, extra := range s.archivedExtras {
		archived = append(archived, extra)
	}
	s.mu.Unlock()
	w.exitSuccess(req.ID, ShellSnapshot{
		SchemaVersion:    1,
		SnapshotSequence: 1,
		ArchivedThreads:  archived,
		Threads:          []ThreadShell{},
		Projects:         []ProjectShell{},
	})
}

func (s *fakeT3) handleSubscribeThread(
	req capturedRequest,
	w fakeWriter,
	cancelCh <-chan struct{},
	payload map[string]any,
) {
	tid := strAny(payload["threadId"])
	proj, ok := s.projectionFor(tid)
	if !ok {
		w.exitFailure(req.ID, "thread not found")
		return
	}
	ch := make(chan any, 64)
	s.mu.Lock()
	s.subSeq++
	subID := s.subSeq
	if s.subs[tid] == nil {
		s.subs[tid] = map[int]chan any{}
	}
	s.subs[tid][subID] = ch
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if m := s.subs[tid]; m != nil {
			delete(m, subID)
		}
		s.mu.Unlock()
	}()
	w.chunk(req.ID, map[string]any{
		"kind":             "snapshot",
		"snapshotSequence": 1,
		"projection":       proj,
	})
	for {
		select {
		case item := <-ch:
			if item == nil {
				return
			}
			w.chunk(req.ID, item)
		case <-cancelCh:
			return
		case <-time.After(30 * time.Second):
			return
		}
	}
}

func (s *fakeT3) projectionFor(threadID string) (map[string]any, bool) {
	s.mu.Lock()
	ft := s.threads[threadID]
	if ft == nil {
		s.mu.Unlock()
		return nil, false
	}
	shell := ft.shell
	runs := append([]ProjectionRun(nil), ft.runs...)
	turnItems := append([]ProjectionTurnItem(nil), ft.turnItems...)
	messages := append([]ConversationMessage(nil), ft.messages...)
	runtimeRequests := append([]RuntimeRequest(nil), ft.runtimeRequests...)
	extra := map[string]any{}
	for k, v := range ft.extra {
		extra[k] = v
	}
	s.mu.Unlock()
	out := map[string]any{
		"thread":           shell,
		"runs":             runs,
		"turnItems":        turnItems,
		"visibleTurnItems": []ProjectedTurnItem{},
		"messages":         messages,
		"runtimeRequests":  runtimeRequests,
		"updatedAt":        time.Now().UTC().Format(time.RFC3339Nano),
	}
	for k, v := range extra {
		out[k] = v
	}
	return out, true
}

func (s *fakeT3) broadcastThread(threadID string, items ...any) {
	s.mu.Lock()
	subs := make([]chan any, 0, len(s.subs[threadID]))
	for _, ch := range s.subs[threadID] {
		subs = append(subs, ch)
	}
	s.mu.Unlock()
	for _, item := range items {
		for _, ch := range subs {
			select {
			case ch <- item:
			default:
			}
		}
	}
}

func (s *fakeT3) eventItem(typ string, payload any) map[string]any {
	return map[string]any{
		"kind":     "event",
		"sequence": s.nextSeq(),
		"event": map[string]any{
			"type":    typ,
			"payload": payload,
		},
	}
}

func (s *fakeT3) broadcastMessageEvents(cmd map[string]any) {
	tid := strAny(cmd["threadId"])
	if tid == "" {
		return
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	streaming := true
	s.broadcastThread(tid,
		s.eventItem("turn-item.updated", ProjectionTurnItem{
			ID: "asst-1", ThreadID: tid, RunID: "run-1", Type: "assistant_message",
			Text: "Hel", Streaming: &streaming, Status: "running", UpdatedAt: now,
		}),
	)
	s.broadcastThread(tid, ThreadStreamItem{
		Kind: "text-delta", Target: "turn-item", ID: "asst-1",
		Offset: 3, Chunk: "lo", OccurredAt: now, UpdatedAt: now,
	})
	s.broadcastThread(tid, s.eventItem("runtime-request.updated", RuntimeRequest{
		ID: "req-1", Kind: "command", Status: "pending", ProviderTurnID: "turn-1",
	}))
	if gate := s.getTerminalGate(); gate != nil {
		<-gate
	}
	final := false
	s.broadcastThread(tid,
		s.eventItem("turn-item.updated", ProjectionTurnItem{
			ID: "asst-1", ThreadID: tid, RunID: "run-1", Type: "assistant_message",
			Text: "Hello", Streaming: &final, Status: "completed", CompletedAt: now, UpdatedAt: now,
		}),
		s.eventItem("run.updated", ProjectionRun{
			ID: "run-1", ThreadID: tid, Status: "completed", CompletedAt: now,
		}),
	)
}

func (s *fakeT3) handleProjectsMutate(req capturedRequest, w fakeWriter, payload map[string]any) {
	if strAny(payload["type"]) != "project.create" {
		w.exitFailure(req.ID, "fake t3: unsupported project mutation")
		return
	}
	project := ProjectShell{
		ID:            strAny(payload["projectId"]),
		Title:         strAny(payload["title"]),
		WorkspaceRoot: strAny(payload["workspaceRoot"]),
	}
	if project.ID == "" {
		project.ID = "project-" + strconvItoa(s.nextSeq())
	}
	s.mu.Lock()
	replaced := false
	for i := range s.projects {
		if s.projects[i].WorkspaceRoot == project.WorkspaceRoot && project.WorkspaceRoot != "" {
			s.projects[i] = project
			replaced = true
			break
		}
	}
	if !replaced {
		s.projects = append(s.projects, project)
	}
	s.mu.Unlock()
	w.exitSuccess(req.ID, project)
}

func (s *fakeT3) handleMoveWorkspace(req capturedRequest, w fakeWriter, payload map[string]any) {
	tid := strAny(payload["threadId"])
	target, _ := payload["target"].(map[string]any)
	projectID := strAny(target["projectId"])
	s.mu.Lock()
	ft := s.threads[tid]
	if ft != nil {
		ft.shell.ProjectID = projectID
	}
	cwd := ""
	for _, p := range s.projects {
		if p.ID == projectID {
			cwd = p.WorkspaceRoot
			break
		}
	}
	s.mu.Unlock()
	if ft == nil {
		w.exitFailure(req.ID, "thread not found")
		return
	}
	w.exitSuccess(req.ID, map[string]any{"projectId": projectID, "cwd": cwd})
}

func (s *fakeT3) handleCreateWorktree(req capturedRequest, w fakeWriter, payload map[string]any) {
	s.recordOrder("vcs.createWorktree")
	path := strAny(payload["path"])
	branch := strAny(payload["newRefName"])
	if branch == "" {
		branch = strAny(payload["refName"])
	}
	w.exitSuccess(req.ID, map[string]any{
		"worktree": map[string]any{"path": path, "refName": branch},
	})
}

func (s *fakeT3) handleVCSRefreshStatus(req capturedRequest, w fakeWriter, payload map[string]any) {
	cwd := strAny(payload["cwd"])
	status := map[string]any{
		"isRepo":                true,
		"refName":               "main",
		"hasWorkingTreeChanges": false,
		"aheadCount":            0,
		"behindCount":           0,
		"workingTree":           map[string]any{"fileCount": 0, "files": []any{}},
		"branchChanges":         map[string]any{"baseRef": "main"},
	}
	if strings.Contains(strings.ToLower(cwd), "worktrees") {
		status["refName"] = "feature"
		status["hasWorkingTreeChanges"] = true
		status["aheadCount"] = 1
		status["behindCount"] = 2
		status["workingTree"] = map[string]any{"fileCount": 3, "files": []any{}}
		status["branchChanges"] = map[string]any{"baseRef": "main"}
	}
	w.exitSuccess(req.ID, status)
}

func (s *fakeT3) handleGitRunStackedAction(req capturedRequest, w fakeWriter, payload map[string]any) {
	action := strAny(payload["action"])
	commitMessage := strAny(payload["commitMessage"])
	result := GitStackedActionResult{
		Action: action,
		Branch: GitStackedActionBranchStep{Status: "skipped_not_requested", Name: "main"},
		Commit: GitStackedActionCommitStep{Status: "skipped_not_requested"},
		Push:   GitStackedActionPushStep{Status: "skipped_not_requested"},
		PR:     GitStackedActionPRStep{Status: "skipped_not_requested"},
		Toast: GitStackedActionToast{
			Title: "Done",
			CTA:   GitStackedActionToastCTA{Kind: "none"},
		},
	}
	switch action {
	case "commit":
		result.Branch.Status = "created"
		result.Commit = GitStackedActionCommitStep{
			Status: "created", CommitSHA: "abc1234", Subject: commitMessage,
		}
	case "push":
		result.Push = GitStackedActionPushStep{Status: "pushed", Branch: "main"}
	case "create_pr":
		result.PR = GitStackedActionPRStep{
			Status: "created", URL: "https://github.com/example/repo/pull/1",
			Number: 1, BaseBranch: "main", HeadBranch: "feature",
		}
	}
	w.chunk(req.ID, map[string]any{
		"kind":     "action_started",
		"actionId": strAny(payload["actionId"]),
		"cwd":      strAny(payload["cwd"]),
		"action":   action,
	})
	w.chunk(req.ID, map[string]any{
		"kind":     "action_finished",
		"actionId": strAny(payload["actionId"]),
		"cwd":      strAny(payload["cwd"]),
		"action":   action,
		"result":   result,
	})
	w.exitSuccess(req.ID, nil)
}

func (s *fakeT3) applyCommand(cmd map[string]any) {
	typ := strAny(cmd["type"])
	tid := strAny(cmd["threadId"])
	now := time.Now().UTC().Format(time.RFC3339Nano)
	s.mu.Lock()
	defer s.mu.Unlock()
	switch typ {
	case "thread.create":
		sel := modelSelectionFromAny(cmd["modelSelection"])
		shell := ThreadShell{
			ID:                 tid,
			ProjectID:          strAny(cmd["projectId"]),
			Title:              strAny(cmd["title"]),
			ProviderInstanceID: sel.InstanceID,
			ModelSelection:     sel,
			RuntimeMode:        strAny(cmd["runtimeMode"]),
			InteractionMode:    strAny(cmd["interactionMode"]),
			Status:             "idle",
			CreatedAt:          now,
			UpdatedAt:          now,
		}
		s.threads[tid] = &fakeThread{shell: shell, extra: map[string]any{}}
	case "thread.metadata.update":
		ft := s.threads[tid]
		if ft == nil {
			return
		}
		if v, ok := cmd["title"]; ok {
			if title, ok := v.(string); ok {
				ft.shell.Title = title
			}
		}
		if v, ok := cmd["branch"]; ok {
			if v == nil {
				ft.shell.Branch = ""
			} else if branch, ok := v.(string); ok {
				ft.shell.Branch = branch
			}
		}
		if v, ok := cmd["worktreePath"]; ok {
			if v == nil {
				ft.shell.WorktreePath = ""
			} else if wt, ok := v.(string); ok {
				ft.shell.WorktreePath = wt
			}
		}
		ft.shell.UpdatedAt = now
	case "thread.archive":
		if ft := s.threads[tid]; ft != nil {
			ft.shell.ArchivedAt = now
		}
	case "thread.unarchive":
		if ft := s.threads[tid]; ft != nil {
			ft.shell.ArchivedAt = ""
		}
	case "thread.pin":
		if ft := s.threads[tid]; ft != nil {
			ft.shell.PinnedAt = now
		}
	case "thread.unpin":
		if ft := s.threads[tid]; ft != nil {
			ft.shell.PinnedAt = ""
		}
	case "thread.visit":
		if ft := s.threads[tid]; ft != nil {
			ft.shell.UpdatedAt = now
		}
	case "thread.settle":
		if ft := s.threads[tid]; ft != nil {
			ft.shell.SettledAt = now
		}
	case "thread.unsettle":
		if ft := s.threads[tid]; ft != nil {
			ft.shell.SettledAt = ""
			ft.shell.SettledOverride = ""
			ft.shell.UnsettledAt = now
		}
	case "thread.delete":
		delete(s.threads, tid)
	case "thread.interaction-mode.set":
		if ft := s.threads[tid]; ft != nil {
			ft.shell.InteractionMode = strAny(cmd["interactionMode"])
		}
	case "thread.runtime-mode.set":
		if ft := s.threads[tid]; ft != nil {
			ft.shell.RuntimeMode = strAny(cmd["runtimeMode"])
		}
	case "thread.model-selection.set", "provider.switch":
		if ft := s.threads[tid]; ft != nil {
			sel := modelSelectionFromAny(cmd["modelSelection"])
			ft.shell.ModelSelection = sel
			if sel.InstanceID != "" {
				ft.shell.ProviderInstanceID = sel.InstanceID
			}
		}
	case "thread.fork":
		src := s.threads[strAny(cmd["sourceThreadId"])]
		if src != nil {
			clone := &fakeThread{
				shell:           src.shell,
				extra:           map[string]any{},
				runs:            append([]ProjectionRun(nil), src.runs...),
				turnItems:       append([]ProjectionTurnItem(nil), src.turnItems...),
				messages:        append([]ConversationMessage(nil), src.messages...),
				runtimeRequests: append([]RuntimeRequest(nil), src.runtimeRequests...),
			}
			clone.shell.ID = strAny(cmd["targetThreadId"])
			if title := strAny(cmd["title"]); title != "" {
				clone.shell.Title = title
			}
			clone.shell.CreatedAt = now
			clone.shell.UpdatedAt = now
			s.threads[clone.shell.ID] = clone
		}
	case "message.dispatch":
		ft := s.threads[tid]
		if ft == nil {
			return
		}
		msgID := strAny(cmd["messageId"])
		text := strAny(cmd["text"])
		if msgID != "" {
			ft.messages = append(ft.messages, ConversationMessage{
				ID: msgID, ThreadID: tid, Role: "user", Text: text, CreatedAt: now,
			})
		}
		if explicit, _ := cmd["explicitQueue"].(bool); explicit {
			runID := "run-q-" + strconvItoa(len(ft.runs)+1)
			ft.runs = append(ft.runs, ProjectionRun{
				ID: runID, ThreadID: tid, UserMessageID: msgID, Ordinal: len(ft.runs) + 1,
				Status: "queued", RequestedAt: now,
			})
		}
	}
}

func strAny(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func intAny(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	default:
		return 0
	}
}

func strconvItoa(v int) string {
	return strconv.Itoa(v)
}

func cloneAnyMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// validateDispatchCommand mirrors the t3 v0.1.16 OrchestrationV2Command schema
// checks Fabrik relies on.
func validateDispatchCommand(cmd map[string]any) string {
	switch strAny(cmd["type"]) {
	case "message.dispatch":
		mode, _ := cmd["dispatchMode"].(map[string]any)
		if strings.TrimSpace(strAny(mode["type"])) == "" {
			return `t3 rpc orchestration.dispatchCommand failed: Missing key at ["dispatchMode"]`
		}
	case "thread.unsettle":
		if strAny(cmd["reason"]) != "user" {
			return `t3 rpc orchestration.dispatchCommand failed: Invalid value at ["reason"]`
		}
	case "thread.visit":
		if strings.TrimSpace(strAny(cmd["visitedAt"])) == "" {
			return `t3 rpc orchestration.dispatchCommand failed: Missing key at ["visitedAt"]`
		}
	}
	return ""
}

func modelSelectionFromAny(v any) ModelSelection {
	var sel ModelSelection
	if v == nil {
		return sel
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return sel
	}
	_ = json.Unmarshal(raw, &sel)
	return sel
}

type recordedEvent struct {
	name string
	data any
}

type testEmitter struct {
	mu     sync.Mutex
	events []recordedEvent
}

func (e *testEmitter) Emit(name string, data any) {
	e.mu.Lock()
	e.events = append(e.events, recordedEvent{name: name, data: data})
	e.mu.Unlock()
}

func (e *testEmitter) byName(name string) []any {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]any, 0)
	for _, ev := range e.events {
		if ev.name == name {
			out = append(out, ev.data)
		}
	}
	return out
}

func (e *testEmitter) waitFor(t *testing.T, name string, timeout time.Duration) any {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		items := e.byName(name)
		if len(items) > 0 {
			return items[len(items)-1]
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for event %s", name)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func newBackendHarness(
	t *testing.T,
) (*Backend, *fakeT3, *testEmitter, *MetaStore) {
	t.Helper()
	srv := newFakeT3(t, "tok")
	meta, err := OpenMetaStore(filepath.Join(t.TempDir(), "t3-meta.db"))
	if err != nil {
		t.Fatalf("OpenMetaStore: %v", err)
	}
	emitter := &testEmitter{}
	b := NewBackend(BackendConfig{Meta: meta, Emitter: emitter})
	b.override = &Endpoint{
		Origin:          srv.server.URL,
		WSURL:           srv.wsURL(),
		Token:           "tok",
		ProtocolVersion: OrchestrationProtocolVersion,
	}
	t.Cleanup(func() { _ = b.Close() })
	return b, srv, emitter, meta
}

func defaultFakeProviders() []ServerProvider {
	return []ServerProvider{
		{
			InstanceID: "claudeAgent",
			Driver:     "claudeAgent",
			Enabled:    true,
			Installed:  true,
			Version:    "1.0.0",
			Status:     "ready",
			Models: []ServerProviderModel{
				{Slug: "claude-sonnet-4", Name: "Sonnet", IsDefault: mapTestBoolPtr(true)},
				{Slug: "claude-opus-4", Name: "Opus"},
			},
		},
		{
			InstanceID: "codex",
			Driver:     "codex",
			Enabled:    true,
			Installed:  true,
			Version:    "2.0.0",
			Status:     "ready",
			Models: []ServerProviderModel{
				{Slug: "gpt-6", Name: "GPT-6", IsDefault: mapTestBoolPtr(true)},
				{Slug: "gpt-6-mini", Name: "GPT-6 mini"},
			},
		},
	}
}

func TestBackendACPDiscoveryAndModels(t *testing.T) {
	b, srv, _, _ := newBackendHarness(t)
	srv.providers = defaultFakeProviders()
	ctx := context.Background()

	disc, err := b.ACPDiscovery(ctx)
	if err != nil {
		t.Fatalf("ACPDiscovery: %v", err)
	}
	if len(disc) != 2 {
		t.Fatalf("ACPDiscovery returned %d cards, want 2", len(disc))
	}
	if disc[0].Provider != "claude" || disc[0].DefaultModel != "claude-sonnet-4" {
		t.Fatalf("unexpected claude discovery: %+v", disc[0])
	}
	if !disc[0].IsDefault || disc[0].Fallback {
		t.Fatalf("expected first provider default, got %+v", disc[0])
	}
	if disc[1].Provider != "codex" || disc[1].DefaultModel != "gpt-6" {
		t.Fatalf("unexpected codex discovery: %+v", disc[1])
	}

	models, err := b.ListModels(ctx, "claude")
	if err != nil {
		t.Fatalf("ListModels(claude): %v", err)
	}
	if len(models) != 2 || models[0].ID != "claude-sonnet-4" || models[1].ID != "claude-opus-4" {
		t.Fatalf("unexpected claude models: %+v", models)
	}
	models, err = b.ListModels(ctx, "codex")
	if err != nil {
		t.Fatalf("ListModels(codex): %v", err)
	}
	if len(models) != 2 || models[0].ID != "gpt-6" {
		t.Fatalf("unexpected codex models: %+v", models)
	}
	if _, err := b.ListModels(ctx, "unknown"); err == nil {
		t.Fatal("ListModels(unknown) succeeded, want error")
	}
	if err := b.RefreshProviders(ctx); err != nil {
		t.Fatalf("RefreshProviders: %v", err)
	}
	if len(srv.requestsFor(MethodServerRefreshProviders)) != 1 {
		t.Fatal("server.refreshProviders was not called")
	}
}

func TestBackendStartSessionMetaListGet(t *testing.T) {
	b, srv, emitter, meta := newBackendHarness(t)
	srv.providers = defaultFakeProviders()
	ctx := context.Background()
	repo := t.TempDir()

	projectID, err := b.EnsureProject(ctx, repo)
	if err != nil {
		t.Fatalf("EnsureProject: %v", err)
	}
	if projectID == "" {
		t.Fatal("EnsureProject returned empty id")
	}
	if projectID2, err := b.EnsureProject(ctx, repo); err != nil || projectID2 != projectID {
		t.Fatalf("EnsureProject cached = %q, %v; want %q", projectID2, err, projectID)
	}
	mutations := 0
	for _, r := range srv.requestsFor(MethodProjectsMutate) {
		var p map[string]any
		if err := json.Unmarshal(r.Payload, &p); err != nil {
			t.Fatalf("decode projects.mutate payload: %v", err)
		}
		if strAny(p["type"]) != "project.create" {
			t.Fatalf("projects.mutate type = %q, want project.create", strAny(p["type"]))
		}
		if strAny(p["workspaceRoot"]) != repo {
			t.Fatalf("projects.mutate workspaceRoot = %q, want %q", strAny(p["workspaceRoot"]), repo)
		}
		mutations++
	}
	if mutations != 1 {
		t.Fatalf("projects.mutate called %d times, want 1", mutations)
	}

	sess, err := b.StartSession(ctx, StartSessionInput{
		BoardID:         "board-1",
		RepoPath:        repo,
		Title:           "Fix bug",
		Provider:        "claude",
		ScopeJSON:       `{"thoughts":["t1"]}`,
		ToolsConfigJSON: `{"linked_issues":["issue-1","issue-2"]}`,
		Agent:           "architect",
		ThinkingLevel:   "high",
		AccessMode:      "ask",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	if sess.ID == "" || sess.BoardID != "board-1" || sess.Title != "Fix bug" {
		t.Fatalf("unexpected session: %+v", sess)
	}
	if sess.Provider != "claude" || sess.Model != "claude-sonnet-4" {
		t.Fatalf("provider/model = %q/%q, want claude/claude-sonnet-4", sess.Provider, sess.Model)
	}
	if sess.Agent != "architect" || sess.AccessMode != "ask" || sess.ThinkingLevel != "high" {
		t.Fatalf("agent/access/thinking = %q/%q/%q", sess.Agent, sess.AccessMode, sess.ThinkingLevel)
	}
	if sess.ScopeJSON != `{"thoughts":["t1"]}` || !strings.Contains(sess.ToolsConfigJSON, "issue-2") {
		t.Fatalf("overlay fields scope=%q tools=%q", sess.ScopeJSON, sess.ToolsConfigJSON)
	}

	threadCmd := srv.commandsOfType("thread.create")
	if len(threadCmd) != 1 {
		t.Fatalf("thread.create commands = %d, want 1", len(threadCmd))
	}
	if strAny(threadCmd[0]["runtimeMode"]) != RuntimeModeApprovalRequired ||
		strAny(threadCmd[0]["interactionMode"]) != InteractionModePlan {
		t.Fatalf("thread.create modes runtime=%q interaction=%q",
			strAny(threadCmd[0]["runtimeMode"]), strAny(threadCmd[0]["interactionMode"]))
	}
	if threadCmd[0]["branch"] != nil || threadCmd[0]["worktreePath"] != nil {
		t.Fatalf("thread.create branch/worktreePath should be null: %#v", threadCmd[0])
	}

	metaRow, err := meta.Get(sess.ID)
	if err != nil {
		t.Fatalf("meta.Get: %v", err)
	}
	if metaRow.BoardID != "board-1" || metaRow.RepoPath != repo || metaRow.Agent != "architect" {
		t.Fatalf("unexpected meta row: %+v", metaRow)
	}
	issues, err := meta.ListIssuesForThread(sess.ID)
	if err != nil || len(issues) != 2 || issues[0] != "issue-1" || issues[1] != "issue-2" {
		t.Fatalf("ListIssuesForThread = %v, %v", issues, err)
	}
	threads, err := meta.ListThreadsForIssue(repo, "issue-1")
	if err != nil || len(threads) != 1 || threads[0] != sess.ID {
		t.Fatalf("ListThreadsForIssue = %v, %v", threads, err)
	}

	createdEv, ok := emitter.waitFor(t, EventChatSessionCreated, 2*time.Second).(ChatSessionCreatedEvent)
	if !ok {
		t.Fatal("session-created event type mismatch")
	}
	if createdEv.SessionID != sess.ID || createdEv.BoardID != "board-1" || createdEv.RepoPath != repo {
		t.Fatalf("unexpected session-created event: %+v", createdEv)
	}

	got, err := b.GetSession(ctx, sess.ID)
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if got.ID != sess.ID || got.Title != "Fix bug" {
		t.Fatalf("GetSession returned %+v", got)
	}

	listed, err := b.ListSessions(ctx, "board-1", repo)
	if err != nil {
		t.Fatalf("ListSessions repo: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != sess.ID {
		t.Fatalf("ListSessions repo = %+v, want only %s", listed, sess.ID)
	}

	scratch, err := b.StartSession(ctx, StartSessionInput{
		BoardID:  "home",
		Title:    "Scratch chat",
		Provider: "claude",
	})
	if err != nil {
		t.Fatalf("StartSession scratch: %v", err)
	}
	homeList, err := b.ListSessions(ctx, "home", "")
	if err != nil {
		t.Fatalf("ListSessions home: %v", err)
	}
	if len(homeList) != 1 || homeList[0].ID != scratch.ID {
		t.Fatalf("ListSessions home = %+v, want only %s", homeList, scratch.ID)
	}
}

func TestBackendMutationsOverlayAndMove(t *testing.T) {
	b, srv, _, meta := newBackendHarness(t)
	srv.providers = defaultFakeProviders()
	ctx := context.Background()
	repo := t.TempDir()

	sess, err := b.StartSession(ctx, StartSessionInput{
		BoardID: "board-1", RepoPath: repo, Title: "Ops", Provider: "claude", Model: "claude-sonnet-4",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	tid := sess.ID

	updated, err := b.SetThinking(ctx, tid, "medium")
	if err != nil || updated.ThinkingLevel != "medium" {
		t.Fatalf("SetThinking = %+v, %v", updated, err)
	}
	updated, err = b.SetAgent(ctx, tid, "architect")
	if err != nil || updated.Agent != "architect" {
		t.Fatalf("SetAgent = %+v, %v", updated, err)
	}
	if cmds := srv.commandsOfType("thread.interaction-mode.set"); len(cmds) == 0 ||
		strAny(cmds[len(cmds)-1]["interactionMode"]) != InteractionModePlan {
		t.Fatalf("interaction-mode.set commands: %#v", cmds)
	}
	updated, err = b.SetAccessMode(ctx, tid, "auto")
	if err != nil || updated.AccessMode != "auto" {
		t.Fatalf("SetAccessMode = %+v, %v", updated, err)
	}
	if cmds := srv.commandsOfType("thread.runtime-mode.set"); len(cmds) == 0 ||
		strAny(cmds[len(cmds)-1]["runtimeMode"]) != RuntimeModeAuto {
		t.Fatalf("runtime-mode.set commands: %#v", cmds)
	}

	updated, err = b.SetModel(ctx, tid, "codex", "gpt-6")
	if err != nil || updated.Provider != "codex" || updated.Model != "gpt-6" {
		t.Fatalf("SetModel switch = %+v, %v", updated, err)
	}
	if cmds := srv.commandsOfType("provider.switch"); len(cmds) != 1 {
		t.Fatalf("provider.switch commands = %d, want 1", len(cmds))
	}
	updated, err = b.SetModel(ctx, tid, "codex", "gpt-6-mini")
	if err != nil || updated.Model != "gpt-6-mini" {
		t.Fatalf("SetModel same provider = %+v, %v", updated, err)
	}
	if cmds := srv.commandsOfType("thread.model-selection.set"); len(cmds) != 1 {
		t.Fatalf("model-selection.set commands = %d, want 1", len(cmds))
	}

	updated, err = b.SetScope(ctx, tid, `{"thoughts":["scope-1"]}`)
	if err != nil || updated.ScopeJSON != `{"thoughts":["scope-1"]}` {
		t.Fatalf("SetScope = %+v, %v", updated, err)
	}
	updated, err = b.SetSessionTools(ctx, tid, repo, `{"linked_issues":["linked-1"]}`)
	if err != nil || !strings.Contains(updated.ToolsConfigJSON, "linked-1") {
		t.Fatalf("SetSessionTools = %+v, %v", updated, err)
	}
	issues, err := meta.ListIssuesForThread(tid)
	if err != nil || len(issues) != 1 || issues[0] != "linked-1" {
		t.Fatalf("linked issues after SetSessionTools = %v, %v", issues, err)
	}

	flow, err := b.SetFlow(ctx, tid, `{"nodes":["n1"]}`)
	if err != nil || flow != `{"nodes":["n1"]}` {
		t.Fatalf("SetFlow = %q, %v", flow, err)
	}
	flow, err = b.GetFlow(ctx, tid)
	if err != nil || flow != `{"nodes":["n1"]}` {
		t.Fatalf("GetFlow = %q, %v", flow, err)
	}
	if _, err := b.SetFlow(ctx, tid, "{not json"); err == nil {
		t.Fatal("SetFlow invalid json succeeded, want error")
	}

	repo2 := t.TempDir()
	moved, err := b.MoveSessionToProject(ctx, tid, repo2)
	if err != nil || moved == nil || moved.ID != tid {
		t.Fatalf("MoveSessionToProject = %+v, %v", moved, err)
	}
	metaRow, err := meta.Get(tid)
	if err != nil || metaRow.RepoPath != repo2 || metaRow.T3ProjectID == "" {
		t.Fatalf("meta after move = %+v, %v", metaRow, err)
	}
	if len(srv.requestsFor(MethodThreadsMoveWorkspace)) != 1 {
		t.Fatalf("threads.moveWorkspace calls = %d, want 1", len(srv.requestsFor(MethodThreadsMoveWorkspace)))
	}
}

func TestBackendRenameArchiveDelete(t *testing.T) {
	b, srv, _, meta := newBackendHarness(t)
	srv.providers = defaultFakeProviders()
	ctx := context.Background()
	sess, err := b.StartSession(ctx, StartSessionInput{
		BoardID: "board-1", RepoPath: t.TempDir(), Title: "Old", Provider: "claude",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	renamed, err := b.Rename(ctx, sess.ID, "New title")
	if err != nil || renamed.Title != "New title" {
		t.Fatalf("Rename = %+v, %v", renamed, err)
	}
	if len(srv.commandsOfType("thread.metadata.update")) == 0 {
		t.Fatal("Rename did not dispatch thread.metadata.update")
	}
	archived, err := b.Archive(ctx, sess.ID, true)
	if err != nil || archived.ArchivedAt == "" {
		t.Fatalf("Archive(true) = %+v, %v", archived, err)
	}
	if len(srv.commandsOfType("thread.archive")) != 1 {
		t.Fatal("Archive(true) did not dispatch thread.archive")
	}
	unarchived, err := b.Archive(ctx, sess.ID, false)
	if err != nil || unarchived.ArchivedAt != "" {
		t.Fatalf("Archive(false) = %+v, %v", unarchived, err)
	}
	if len(srv.commandsOfType("thread.unarchive")) != 1 {
		t.Fatal("Archive(false) did not dispatch thread.unarchive")
	}
	closed, err := b.CloseSession(ctx, sess.ID)
	if err != nil || closed == nil || closed.ID != sess.ID {
		t.Fatalf("CloseSession = %+v, %v", closed, err)
	}
	if len(srv.commandsOfType("thread.delete")) != 1 {
		t.Fatal("CloseSession did not dispatch thread.delete")
	}
	if _, gerr := meta.Get(sess.ID); !errors.Is(gerr, sql.ErrNoRows) {
		t.Fatalf("meta.Get after delete = %v, want sql.ErrNoRows", gerr)
	}
}

func TestBackendSendStreamLivePatchesAndActiveTurn(t *testing.T) {
	b, srv, emitter, _ := newBackendHarness(t)
	srv.providers = defaultFakeProviders()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	repo := t.TempDir()
	sess, err := b.StartSession(ctx, StartSessionInput{
		BoardID: "board-stream", RepoPath: repo, Title: "Stream", Provider: "claude",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	gate := make(chan struct{})
	srv.setTerminalGate(gate)

	type sendResult struct {
		out *canvasapi.ChatSendOut
		err error
	}
	resCh := make(chan sendResult, 1)
	go func() {
		out, err := b.SendStream(ctx, sess.ID, "Hello", "")
		resCh <- sendResult{out: out, err: err}
	}()

	waitFor(t, 5*time.Second, func() bool {
		return len(emitter.byName(EventChatPatch)) > 0
	}, "first streamed chat patch")
	patchesBefore := emitter.byName(EventChatPatch)
	first := patchesBefore[0].(ChatPatchEvent)
	if first.SessionID != sess.ID || first.TurnID == "" || first.Index != 0 {
		t.Fatalf("unexpected first patch: %+v", first)
	}
	if first.Event.Kind != "text" || !strings.Contains(first.Event.Reply, "Hel") {
		t.Fatalf("unexpected first patch event: %+v", first)
	}

	active := b.ActiveTurn(sess.ID)
	if !active.Active || active.TurnID == "" || len(active.Events) == 0 || active.LastIndex < 0 {
		t.Fatalf("ActiveTurn during stream = %+v", active)
	}
	sessions := b.ListActiveSessions()
	if len(sessions) != 1 || sessions[0].SessionID != sess.ID ||
		sessions[0].BoardID != "board-stream" || sessions[0].Title != "Stream" {
		t.Fatalf("ListActiveSessions = %+v", sessions)
	}

	close(gate)
	var res sendResult
	select {
	case res = <-resCh:
	case <-time.After(10 * time.Second):
		t.Fatal("SendStream did not finish")
	}
	if res.err != nil {
		t.Fatalf("SendStream: %v", res.err)
	}
	if res.out == nil || res.out.Session.ID != sess.ID {
		t.Fatalf("SendStream result = %+v", res.out)
	}
	dispatches := srv.commandsOfType("message.dispatch")
	if len(dispatches) != 1 {
		t.Fatalf("message.dispatch commands = %d, want 1", len(dispatches))
	}
	if strAny(dispatches[0]["deliveryIntent"]) != "auto" {
		t.Fatalf("message.dispatch deliveryIntent = %#v, want auto", dispatches[0]["deliveryIntent"])
	}
	mode, _ := dispatches[0]["dispatchMode"].(map[string]any)
	if strAny(mode["type"]) != "start_immediately" {
		t.Fatalf("message.dispatch dispatchMode = %#v, want start_immediately", dispatches[0]["dispatchMode"])
	}
	if len(res.out.Replies) != 1 || res.out.Replies[0] != "Hello" {
		t.Fatalf("SendStream replies = %v, want [Hello]", res.out.Replies)
	}
	if len(res.out.Events) < 3 {
		t.Fatalf("SendStream events = %d, want >=3", len(res.out.Events))
	}

	doneEv := emitter.waitFor(t, EventChatDone, 2*time.Second).(ChatDoneEvent)
	if doneEv.SessionID != sess.ID || doneEv.TurnID != first.TurnID ||
		len(doneEv.Replies) != 1 || doneEv.Replies[0] != "Hello" {
		t.Fatalf("unexpected done event: %+v", doneEv)
	}
	patches := emitter.byName(EventChatPatch)
	sawPermission := false
	for i, raw := range patches {
		p, ok := raw.(ChatPatchEvent)
		if !ok {
			t.Fatalf("patch %d type mismatch: %T", i, raw)
		}
		if p.SessionID != sess.ID || p.TurnID != first.TurnID || p.Index != i {
			t.Fatalf("patch %d metadata = %+v", i, p)
		}
		if p.Event.Kind == "permission" {
			sawPermission = true
		}
	}
	if !sawPermission {
		t.Fatal("stream did not emit a permission patch for runtime-request.updated")
	}
	final := b.ActiveTurn(sess.ID)
	if final.Active || final.TurnID != first.TurnID || len(final.Events) == 0 {
		t.Fatalf("ActiveTurn after completion = %+v", final)
	}
	if len(b.ListActiveSessions()) != 0 {
		t.Fatalf("ListActiveSessions after completion = %+v", b.ListActiveSessions())
	}
}

func TestBackendReplyPromptsInterruptCancel(t *testing.T) {
	b, srv, _, _ := newBackendHarness(t)
	srv.providers = defaultFakeProviders()
	ctx := context.Background()
	sess, err := b.StartSession(ctx, StartSessionInput{
		BoardID: "board-1", RepoPath: t.TempDir(), Title: "Prompts", Provider: "claude",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	srv.setThreadActiveRun(sess.ID, "run-1")

	if err := b.ReplyPermission(ctx, sess.ID, "req-1", "always", "looks good"); err != nil {
		t.Fatalf("ReplyPermission: %v", err)
	}
	if err := b.ReplyQuestion(ctx, sess.ID, "req-2", `{"q1":"yes"}`); err != nil {
		t.Fatalf("ReplyQuestion: %v", err)
	}
	if err := b.RejectQuestion(ctx, sess.ID, "req-3"); err != nil {
		t.Fatalf("RejectQuestion: %v", err)
	}
	if err := b.Interrupt(ctx, sess.ID); err != nil {
		t.Fatalf("Interrupt: %v", err)
	}
	if err := b.Cancel(ctx, sess.ID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	responds := srv.commandsOfType("runtime-request.respond")
	if len(responds) != 2 {
		t.Fatalf("runtime-request.respond commands = %d, want 2", len(responds))
	}
	if strAny(responds[0]["requestId"]) != "req-1" ||
		strAny(responds[0]["decision"]) != "acceptAlways" ||
		strAny(responds[0]["feedback"]) != "looks good" {
		t.Fatalf("permission respond payload = %#v", responds[0])
	}
	if strAny(responds[1]["requestId"]) != "req-2" {
		t.Fatalf("question respond payload = %#v", responds[1])
	}
	answers, _ := responds[1]["answers"].(map[string]any)
	if strAny(answers["q1"]) != "yes" {
		t.Fatalf("question answers = %#v", responds[1]["answers"])
	}
	dismiss := srv.commandsOfType("thread.user-input.dismiss")
	if len(dismiss) != 1 || strAny(dismiss[0]["requestId"]) != "req-3" {
		t.Fatalf("dismiss commands = %#v", dismiss)
	}
	interrupts := srv.commandsOfType("run.interrupt")
	if len(interrupts) != 1 || strAny(interrupts[0]["runId"]) != "run-1" {
		t.Fatalf("run.interrupt commands = %#v", interrupts)
	}
	stops := srv.commandsOfType("thread.stop")
	if len(stops) != 1 || strAny(stops[0]["threadId"]) != sess.ID {
		t.Fatalf("thread.stop commands = %#v", stops)
	}
}

func TestBackendHistory(t *testing.T) {
	b, srv, _, _ := newBackendHarness(t)
	srv.providers = defaultFakeProviders()
	ctx := context.Background()
	sess, err := b.StartSession(ctx, StartSessionInput{
		BoardID: "board-1", RepoPath: t.TempDir(), Title: "History", Provider: "claude",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	srv.setThreadTurnItems(sess.ID,
		ProjectionTurnItem{ID: "u1", ThreadID: sess.ID, Type: "user_message", Text: "Hi"},
		ProjectionTurnItem{ID: "a1", ThreadID: sess.ID, Type: "assistant_message", Text: "Hello"},
		ProjectionTurnItem{ID: "a2", ThreadID: sess.ID, Type: "assistant_message", Text: "Bye"},
	)
	msgs, err := b.History(ctx, sess.ID, -1)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(msgs) != 3 {
		t.Fatalf("History(-1) returned %d messages, want 3", len(msgs))
	}
	if msgs[0].Role != "user" || msgs[0].Body != "Hi" ||
		msgs[1].Role != "assistant" || msgs[1].Body != "Hello" ||
		msgs[2].Body != "Bye" {
		t.Fatalf("unexpected history: %+v", msgs)
	}
	limited, err := b.History(ctx, sess.ID, 1)
	if err != nil || len(limited) != 1 || limited[0].Body != "Bye" {
		t.Fatalf("History(1) = %+v, %v", limited, err)
	}
}

func TestBackendWorktreeLifecycleAndReleaseOrder(t *testing.T) {
	b, srv, _, _ := newBackendHarness(t)
	srv.providers = defaultFakeProviders()
	ctx := context.Background()
	repo := t.TempDir()
	sess, err := b.StartSession(ctx, StartSessionInput{
		BoardID: "board-1", RepoPath: repo, Title: "Worktree", Provider: "claude",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	var released string
	b.cfg.OnWorktreeRelease = func(path string) {
		released = path
		srv.recordOrder("release:" + path)
	}

	info, err := b.CreateWorktree(ctx, sess.ID, "My Feature")
	if err != nil {
		t.Fatalf("CreateWorktree: %v", err)
	}
	if !strings.HasPrefix(info.Branch, "fabrik/chat-my-feature-") {
		t.Fatalf("worktree branch = %q", info.Branch)
	}
	if info.BaseBranch != "main" {
		t.Fatalf("worktree base branch = %q, want main", info.BaseBranch)
	}
	if !strings.Contains(info.Path, filepath.Join(".fabrik", "worktrees")) {
		t.Fatalf("worktree path = %q", info.Path)
	}
	createReqs := srv.requestsFor(MethodVCSCreateWorktree)
	if len(createReqs) != 1 {
		t.Fatalf("vcs.createWorktree calls = %d, want 1", len(createReqs))
	}
	var createPayload map[string]any
	_ = json.Unmarshal(createReqs[0].Payload, &createPayload)
	if strAny(createPayload["newRefName"]) != info.Branch || strAny(createPayload["cwd"]) != repo {
		t.Fatalf("vcs.createWorktree payload = %#v", createPayload)
	}

	shell, _ := srv.threadCopy(sess.ID)
	if shell.WorktreePath != info.Path || shell.Branch != info.Branch {
		t.Fatalf("thread shell after CreateWorktree = %+v", shell)
	}

	status, err := b.GetWorktreeStatus(ctx, sess.ID)
	if err != nil {
		t.Fatalf("GetWorktreeStatus: %v", err)
	}
	if status.Branch != "feature" || status.BaseBranch != "main" ||
		status.AheadCount != 1 || status.BehindCount != 2 ||
		status.ChangedFiles != 3 || !status.Dirty || status.Path != info.Path {
		t.Fatalf("unexpected worktree status: %+v", status)
	}

	if err := b.RemoveWorktree(ctx, sess.ID, true); err != nil {
		t.Fatalf("RemoveWorktree: %v", err)
	}
	if released != info.Path {
		t.Fatalf("OnWorktreeRelease got %q, want %q", released, info.Path)
	}
	order := srv.orderCopy()
	wantOrder := []string{"vcs.createWorktree", "release:" + info.Path, "vcs.removeWorktree"}
	if len(order) != len(wantOrder) {
		t.Fatalf("worktree order = %v, want %v", order, wantOrder)
	}
	for i := range wantOrder {
		if order[i] != wantOrder[i] {
			t.Fatalf("worktree order[%d] = %q, want %q (all=%v)", i, order[i], wantOrder[i], order)
		}
	}
	shell, _ = srv.threadCopy(sess.ID)
	if shell.WorktreePath != "" || shell.Branch != "" {
		t.Fatalf("thread shell after RemoveWorktree = %+v", shell)
	}
}

func TestBackendRewindForkShipCommit(t *testing.T) {
	b, srv, _, _ := newBackendHarness(t)
	srv.providers = defaultFakeProviders()
	ctx := context.Background()
	repo := t.TempDir()
	sess, err := b.StartSession(ctx, StartSessionInput{
		BoardID: "board-1", RepoPath: repo, Title: "Checkpoints", Provider: "claude",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	srv.setThreadExtra(sess.ID, "checkpoints", []map[string]any{{
		"id": "cp-1", "threadId": sess.ID, "scopeId": "scope-1",
		"runId": "run-1", "status": "ready", "nodeId": "node-1",
	}})
	srv.setThreadExtra(sess.ID, "checkpointScopes", []map[string]any{{
		"id": "scope-1", "threadId": sess.ID, "kind": "root_run", "cwd": repo,
	}})
	// Give the thread a completed run so run-id and user-message rewinds resolve.
	srv.mu.Lock()
	if ft := srv.threads[sess.ID]; ft != nil {
		ft.runs = []ProjectionRun{{
			ID: "run-1", ThreadID: sess.ID, UserMessageID: "u-1", Ordinal: 1, Status: "completed",
		}}
	}
	srv.mu.Unlock()

	if err := b.Rewind(ctx, sess.ID, "cp-1", true); err != nil {
		t.Fatalf("Rewind(cp-1): %v", err)
	}
	rollbacks := srv.commandsOfType("checkpoint.rollback")
	if len(rollbacks) != 1 {
		t.Fatalf("checkpoint.rollback commands = %d, want 1", len(rollbacks))
	}
	if strAny(rollbacks[0]["scopeId"]) != "scope-1" ||
		strAny(rollbacks[0]["checkpointId"]) != "cp-1" ||
		rollbacks[0]["restoreFiles"] != true {
		t.Fatalf("checkpoint.rollback payload = %#v", rollbacks[0])
	}
	if err := b.Rewind(ctx, sess.ID, "u-1", false); err != nil {
		t.Fatalf("Rewind(u-1): %v", err)
	}
	if len(srv.commandsOfType("checkpoint.rollback")) != 2 {
		t.Fatal("Rewind by user message did not dispatch checkpoint.rollback")
	}

	forked, err := b.Fork(ctx, sess.ID, "run-1")
	if err != nil {
		t.Fatalf("Fork: %v", err)
	}
	if forked == nil || forked.ID == "" || forked.ID == sess.ID {
		t.Fatalf("Fork returned %+v", forked)
	}
	forks := srv.commandsOfType("thread.fork")
	if len(forks) != 1 || strAny(forks[0]["sourceThreadId"]) != sess.ID ||
		strAny(forks[0]["targetThreadId"]) != forked.ID {
		t.Fatalf("thread.fork commands = %#v", forks)
	}
	point, _ := forks[0]["sourcePoint"].(map[string]any)
	if strAny(point["type"]) != "run" || strAny(point["runId"]) != "run-1" {
		t.Fatalf("thread.fork sourcePoint = %#v", point)
	}

	commit, err := b.ShipCommit(ctx, sess.ID, "Commit message", true)
	if err != nil {
		t.Fatalf("ShipCommit: %v", err)
	}
	if commit.CommitSHA != "abc1234" || commit.Subject != "Commit message" || commit.Branch != "main" {
		t.Fatalf("ShipCommit result = %+v", commit)
	}
	gitReqs := srv.requestsFor(MethodGitRunStackedAction)
	if len(gitReqs) != 1 {
		t.Fatalf("git.runStackedAction calls = %d, want 1", len(gitReqs))
	}
	var gitPayload map[string]any
	_ = json.Unmarshal(gitReqs[0].Payload, &gitPayload)
	if strAny(gitPayload["action"]) != "commit" || strAny(gitPayload["commitMessage"]) != "Commit message" ||
		strAny(gitPayload["cwd"]) != repo || strAny(gitPayload["threadId"]) != sess.ID {
		t.Fatalf("git.runStackedAction payload = %#v", gitPayload)
	}

	push, err := b.ShipPush(ctx, sess.ID, false)
	if err != nil || push.PushedBranch != "main" {
		t.Fatalf("ShipPush = %+v, %v", push, err)
	}
	pr, err := b.ShipCreatePR(ctx, sess.ID, "Title", "Body", "main", false)
	if err != nil || pr.URL != "https://github.com/example/repo/pull/1" {
		t.Fatalf("ShipCreatePR = %+v, %v", pr, err)
	}

	stats, err := b.SessionDiffStats(ctx, "board-1", repo)
	if err != nil {
		t.Fatalf("SessionDiffStats: %v", err)
	}
	if len(stats) == 0 {
		t.Fatal("SessionDiffStats returned no stats")
	}
	foundStat := false
	for _, st := range stats {
		if st.SessionID == sess.ID {
			foundStat = true
			if st.FilesChanged != 1 || st.Additions != 2 || st.Deletions != 1 || !st.Dirty {
				t.Fatalf("session diff stat = %+v", st)
			}
		}
	}
	if !foundStat {
		t.Fatalf("SessionDiffStats missing %s: %+v", sess.ID, stats)
	}

	turnChanges, err := b.TurnChanges(ctx, sess.ID, "1")
	if err != nil {
		t.Fatalf("TurnChanges: %v", err)
	}
	if !turnChanges.Available || len(turnChanges.Files) != 1 ||
		turnChanges.Files[0].Path != "app.txt" || turnChanges.Files[0].Adds != 2 ||
		turnChanges.Files[0].Dels != 1 {
		t.Fatalf("TurnChanges = %+v", turnChanges)
	}
	turnReqs := srv.requestsFor(MethodOrchestrationGetTurnDiff)
	if len(turnReqs) != 1 {
		t.Fatalf("getTurnDiff calls = %d, want 1", len(turnReqs))
	}
	var turnPayload map[string]any
	_ = json.Unmarshal(turnReqs[0].Payload, &turnPayload)
	if intAny(turnPayload["fromTurnCount"]) != 0 || intAny(turnPayload["toTurnCount"]) != 1 {
		t.Fatalf("getTurnDiff payload = %#v", turnPayload)
	}
}

func TestBackendQueueAndDelegates(t *testing.T) {
	b, srv, _, _ := newBackendHarness(t)
	srv.providers = defaultFakeProviders()
	ctx := context.Background()
	sess, err := b.StartSession(ctx, StartSessionInput{
		BoardID: "board-1", RepoPath: t.TempDir(), Title: "Queue", Provider: "claude",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}

	item, err := b.Enqueue(ctx, sess.ID, "queued message", "")
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if item == nil || item.ID == "" || item.SessionID != sess.ID || item.Body != "queued message" {
		t.Fatalf("Enqueue returned %+v", item)
	}
	if cmds := srv.commandsOfType("message.dispatch"); len(cmds) == 0 {
		t.Fatal("Enqueue did not dispatch message.dispatch")
	}
	items, err := b.ListQueue(ctx, sess.ID)
	if err != nil {
		t.Fatalf("ListQueue: %v", err)
	}
	if len(items) != 1 || items[0].ID != item.ID || items[0].Body != "queued message" {
		t.Fatalf("ListQueue = %+v", items)
	}
	edited, err := b.EditQueued(ctx, sess.ID, item.ID, "edited message")
	if err != nil || edited.Body != "edited message" {
		t.Fatalf("EditQueued = %+v, %v", edited, err)
	}
	if err := b.ReorderQueued(ctx, sess.ID, item.ID, ""); err != nil {
		t.Fatalf("ReorderQueued: %v", err)
	}
	reorders := srv.commandsOfType("queued-run.reorder")
	if len(reorders) != 1 || strAny(reorders[0]["runId"]) != item.ID {
		t.Fatalf("queued-run.reorder payloads = %#v", reorders)
	}
	if v, ok := reorders[0]["beforeRunId"]; !ok || v != nil {
		t.Fatalf("queued-run.reorder beforeRunId = %#v (present=%v), want null", v, ok)
	}

	srv.setThreadActiveRun(sess.ID, "run-active")
	if err := b.Steer(ctx, sess.ID, item.ID); err != nil {
		t.Fatalf("Steer: %v", err)
	}
	steers := srv.commandsOfType("queued-message.promote-to-steer")
	if len(steers) != 1 || strAny(steers[0]["queuedRunId"]) != item.ID ||
		strAny(steers[0]["targetRunId"]) != "run-active" {
		t.Fatalf("promote-to-steer payloads = %#v", steers)
	}
	outcome, err := b.SteerDirect(ctx, sess.ID, "steer me", "")
	if err != nil || outcome.Mode != "live_injected" || outcome.StartNow {
		t.Fatalf("SteerDirect = %+v, %v", outcome, err)
	}
	if err := b.ResumeQueue(ctx, sess.ID); err != nil {
		t.Fatalf("ResumeQueue: %v", err)
	}
	if len(srv.commandsOfType("queue.resume")) != 1 {
		t.Fatal("ResumeQueue did not dispatch queue.resume")
	}
	if err := b.RemoveQueued(ctx, sess.ID, item.ID); err != nil {
		t.Fatalf("RemoveQueued: %v", err)
	}
	if len(srv.commandsOfType("queued-run.cancel")) != 1 {
		t.Fatal("RemoveQueued did not dispatch queued-run.cancel")
	}

	// Delegation.
	childID := "child-thread-1"
	srv.addThread(ThreadShell{
		ID: childID, ProjectID: "project-child", Title: "Child", ProviderInstanceID: "claudeAgent",
		ModelSelection: ModelSelection{InstanceID: "claudeAgent", Model: "claude-sonnet-4"},
		Status:         "completed", CreatedAt: "2026-01-01T00:00:00Z",
	})
	srv.mu.Lock()
	if ft := srv.threads[sess.ID]; ft != nil {
		if ft.extra == nil {
			ft.extra = map[string]any{}
		}
		ft.extra["nodes"] = []map[string]any{{"id": "node-root", "runId": "run-active", "kind": "root_turn"}}
		ft.shell.ModelSelection = ModelSelection{InstanceID: "claudeAgent", Model: "claude-sonnet-4"}
	}
	srv.mu.Unlock()

	delegates, err := b.ListDelegates(ctx, sess.ID)
	if err != nil || len(delegates) != 1 || delegates[0].ChildSessionID != childID {
		t.Fatalf("ListDelegates = %+v, %v", delegates, err)
	}
	started, err := b.StartDelegate(ctx, canvasapi.StartDelegatedTaskInput{
		BoardID: "board-1", ParentSessionID: sess.ID, Task: "Do a thing",
	})
	if err != nil || started == nil || started.ParentSessionID != sess.ID {
		t.Fatalf("StartDelegate = %+v, %v", started, err)
	}
	delegated := srv.commandsOfType("delegated_task.request")
	if len(delegated) != 1 || strAny(delegated[0]["parentThreadId"]) != sess.ID ||
		strAny(delegated[0]["task"]) != "Do a thing" {
		t.Fatalf("delegated_task.request payloads = %#v", delegated)
	}
	if err := b.CancelDelegate(ctx, sess.ID, "node-child"); err != nil {
		t.Fatalf("CancelDelegate: %v", err)
	}
	if len(srv.commandsOfType("subagent.stop")) != 1 {
		t.Fatal("CancelDelegate did not dispatch subagent.stop")
	}

	srv.mu.Lock()
	if ft := srv.threads[childID]; ft != nil {
		ft.turnItems = []ProjectionTurnItem{
			{ID: "cu1", ThreadID: childID, Type: "user_message", Text: "Do"},
			{ID: "ca1", ThreadID: childID, Type: "assistant_message", Text: "Done"},
		}
	}
	srv.mu.Unlock()
	transcript, err := b.ReadDelegateTranscript(ctx, childID, -1)
	if err != nil || len(transcript) != 2 || transcript[1].Body != "Done" {
		t.Fatalf("ReadDelegateTranscript = %+v, %v", transcript, err)
	}
}

func TestBackendArchiveUnsettlesSettledThreads(t *testing.T) {
	b, srv, _, _ := newBackendHarness(t)
	ctx := context.Background()

	srv.addThread(ThreadShell{
		ID: "t-settled", ProjectID: "proj-1", Title: "Settled",
		ProviderInstanceID: "claudeAgent", Status: "idle",
		CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-02T00:00:00Z",
		SettledAt: "2026-01-03T00:00:00Z",
	})
	settled, err := b.Archive(ctx, "t-settled", false)
	if err != nil {
		t.Fatalf("Archive(settled, false): %v", err)
	}
	if settled == nil || settled.ArchivedAt != "" {
		t.Fatalf("Archive(settled, false) = %+v, want active session", settled)
	}
	unsettles := srv.commandsOfType("thread.unsettle")
	if len(unsettles) != 1 {
		t.Fatalf("thread.unsettle commands = %d, want 1", len(unsettles))
	}
	if strAny(unsettles[0]["reason"]) != "user" {
		t.Fatalf("thread.unsettle reason = %#v, want user", unsettles[0]["reason"])
	}
	if got := len(srv.commandsOfType("thread.unarchive")); got != 0 {
		t.Fatalf("thread.unarchive commands = %d, want 0", got)
	}

	srv.addThread(ThreadShell{
		ID: "t-archived-settled", ProjectID: "proj-1", Title: "Archived and settled",
		ProviderInstanceID: "claudeAgent", Status: "idle",
		CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-02T00:00:00Z",
		ArchivedAt: "2026-01-04T00:00:00Z", SettledAt: "2026-01-03T00:00:00Z",
	})
	both, err := b.Archive(ctx, "t-archived-settled", false)
	if err != nil {
		t.Fatalf("Archive(archived+settled, false): %v", err)
	}
	if both == nil || both.ArchivedAt != "" {
		t.Fatalf("Archive(archived+settled, false) = %+v, want active session", both)
	}
	if got := len(srv.commandsOfType("thread.unarchive")); got != 1 {
		t.Fatalf("thread.unarchive commands = %d, want 1", got)
	}
	if got := len(srv.commandsOfType("thread.unsettle")); got != 2 {
		t.Fatalf("thread.unsettle commands = %d, want 2", got)
	}
}

func TestBackendSendStreamQueuesWhenThreadHasActiveRun(t *testing.T) {
	b, srv, emitter, _ := newBackendHarness(t)
	srv.providers = defaultFakeProviders()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	sess, err := b.StartSession(ctx, StartSessionInput{
		BoardID: "board-stream", RepoPath: t.TempDir(), Title: "Busy", Provider: "claude",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	srv.setThreadActiveRun(sess.ID, "run-pre")
	gate := make(chan struct{})
	srv.setTerminalGate(gate)

	type sendResult struct {
		out *canvasapi.ChatSendOut
		err error
	}
	resCh := make(chan sendResult, 1)
	go func() {
		out, err := b.SendStream(ctx, sess.ID, "Queued", "")
		resCh <- sendResult{out: out, err: err}
	}()

	waitFor(t, 5*time.Second, func() bool {
		return len(srv.commandsOfType("message.dispatch")) > 0
	}, "message.dispatch command")
	dispatches := srv.commandsOfType("message.dispatch")
	if strAny(dispatches[0]["deliveryIntent"]) != "auto" {
		t.Fatalf("message.dispatch deliveryIntent = %#v, want auto", dispatches[0]["deliveryIntent"])
	}
	mode, _ := dispatches[0]["dispatchMode"].(map[string]any)
	if strAny(mode["type"]) != "queue_after_active" {
		t.Fatalf("message.dispatch dispatchMode = %#v, want queue_after_active", dispatches[0]["dispatchMode"])
	}

	waitFor(t, 5*time.Second, func() bool {
		return len(emitter.byName(EventChatPatch)) > 0
	}, "first streamed chat patch")
	close(gate)
	select {
	case res := <-resCh:
		if res.err != nil {
			t.Fatalf("SendStream: %v", res.err)
		}
		if res.out == nil || len(res.out.Replies) != 1 || res.out.Replies[0] != "Hello" {
			t.Fatalf("SendStream result = %+v", res.out)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("SendStream did not finish")
	}
}

func TestTurnStreamStateHandleRunBindsOwnRunAndIgnoresPreexisting(t *testing.T) {
	state := newTurnStreamState("msg-own")
	state.initialActiveRunID = "run-pre"
	turn := newActiveTurn("tid", "turn", "", "", "", "")

	if err := state.handleRun(turn, ProjectionRun{
		ID: "run-pre", UserMessageID: "msg-old", Status: "completed",
	}); err != nil {
		t.Fatalf("pre-existing run terminal should be ignored, got %v", err)
	}
	if state.terminalStatus() != "" {
		t.Fatalf("terminal status = %q, want empty", state.terminalStatus())
	}

	if err := state.handleRun(turn, ProjectionRun{
		ID: "run-own", UserMessageID: "msg-own", Status: "running",
	}); err != nil {
		t.Fatalf("own run running returned %v", err)
	}
	turn.mu.Lock()
	runID := turn.runID
	turn.mu.Unlock()
	if runID != "run-own" {
		t.Fatalf("turn.runID = %q, want run-own", runID)
	}

	if err := state.handleRun(turn, ProjectionRun{
		ID: "run-own", UserMessageID: "msg-own", Status: "completed",
	}); !errors.Is(err, errTurnStreamDone) {
		t.Fatalf("own run terminal error = %v, want errTurnStreamDone", err)
	}
	if state.terminalStatus() != "completed" {
		t.Fatalf("terminal status = %q, want completed", state.terminalStatus())
	}
}

func TestBackendGetWorktreeStatusWithoutWorktree(t *testing.T) {
	b, srv, _, _ := newBackendHarness(t)
	srv.providers = defaultFakeProviders()
	ctx := context.Background()
	repo := filepath.Join(t.TempDir(), "worktrees")
	sess, err := b.StartSession(ctx, StartSessionInput{
		BoardID: "board-1", RepoPath: repo, Title: "No worktree", Provider: "claude",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	status, err := b.GetWorktreeStatus(ctx, sess.ID)
	if err != nil {
		t.Fatalf("GetWorktreeStatus without worktree: %v", err)
	}
	if status.Path != "" {
		t.Fatalf("GetWorktreeStatus path = %q, want empty", status.Path)
	}
	if status.Branch != "feature" || status.BaseBranch != "main" ||
		status.AheadCount != 1 || status.BehindCount != 2 ||
		status.ChangedFiles != 3 || !status.Dirty {
		t.Fatalf("unexpected repo status for thread without worktree: %+v", status)
	}

	scratch, err := b.StartSession(ctx, StartSessionInput{
		BoardID: "home", Title: "Scratch", Provider: "claude",
	})
	if err != nil {
		t.Fatalf("StartSession scratch: %v", err)
	}
	empty, err := b.GetWorktreeStatus(ctx, scratch.ID)
	if err != nil {
		t.Fatalf("GetWorktreeStatus scratch: %v", err)
	}
	if empty.Path != "" || empty.Branch != "" || empty.BaseBranch != "" ||
		empty.AheadCount != 0 || empty.BehindCount != 0 ||
		empty.ChangedFiles != 0 || empty.Dirty {
		t.Fatalf("unexpected scratch worktree status: %+v", empty)
	}
}

func TestBackendListSessionsMergesArchivedSnapshot(t *testing.T) {
	b, srv, _, meta := newBackendHarness(t)
	srv.providers = defaultFakeProviders()
	ctx := context.Background()
	repo := t.TempDir()

	sess, err := b.StartSession(ctx, StartSessionInput{
		BoardID: "board-1", RepoPath: repo, Title: "Parent", Provider: "claude",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	metaRow, err := meta.Get(sess.ID)
	if err != nil {
		t.Fatalf("meta.Get: %v", err)
	}
	projectID := metaRow.T3ProjectID
	if projectID == "" {
		t.Fatal("started thread meta has empty T3ProjectID")
	}

	// Subagent thread only present in the archived shell snapshot.
	srv.addArchivedExtra(ThreadShell{
		ID: "t-subagent", ProjectID: projectID, Title: "Subagent child",
		ProviderInstanceID: "claudeAgent", Status: "completed",
		ArchivedAt: "2026-02-01T00:00:00Z", CreatedAt: "2026-01-05T00:00:00Z",
		Lineage: json.RawMessage(`{"parentThreadId":"` + sess.ID +
			`","relationshipToParent":"subagent","rootThreadId":"` + sess.ID + `"}`),
	})
	// Duplicate ID also present in the archived snapshot must not shadow active.
	srv.addArchivedExtra(ThreadShell{
		ID: sess.ID, ProjectID: projectID, Title: "Stale duplicate",
		ArchivedAt: "2026-02-02T00:00:00Z", CreatedAt: "2026-01-01T00:00:00Z",
	})

	listed, err := b.ListSessions(ctx, "board-1", repo)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(listed) != 2 {
		t.Fatalf("ListSessions returned %d sessions, want 2: %+v", len(listed), listed)
	}
	byID := make(map[string]canvasapi.ACPSession, len(listed))
	for _, s := range listed {
		byID[s.ID] = s
	}
	parent, ok := byID[sess.ID]
	if !ok {
		t.Fatalf("missing active session %s in %+v", sess.ID, listed)
	}
	if parent.Title != "Parent" || parent.ArchivedAt != "" {
		t.Fatalf("active session shadowed by archived snapshot: %+v", parent)
	}
	child, ok := byID["t-subagent"]
	if !ok {
		t.Fatalf("missing archived-only subagent thread in %+v", listed)
	}
	if child.ParentSessionID != sess.ID || child.ThreadKind != "subagent" {
		t.Fatalf("subagent lineage = parent %q kind %q, want %q subagent",
			child.ParentSessionID, child.ThreadKind, sess.ID)
	}
	if child.ArchivedAt != "2026-02-01T00:00:00Z" {
		t.Fatalf("child ArchivedAt = %q", child.ArchivedAt)
	}
}

func TestBackendUpdateEngineConfig(t *testing.T) {
	baseDir1, wrapper, _, _ := fakeEnvDir(t)
	baseDir2 := filepath.Join(t.TempDir(), "t3-home-2")
	sup := New(Config{BinaryPath: wrapper, BaseDir: baseDir1})
	b := NewBackend(BackendConfig{Supervisor: sup})
	t.Cleanup(func() { _ = b.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// Start initial supervised server.
	if _, err := sup.EnsureRunning(ctx); err != nil {
		t.Fatalf("EnsureRunning: %v", err)
	}
	if err := b.UpdateEngineConfig(ctx, baseDir2, wrapper); err != nil {
		t.Fatalf("UpdateEngineConfig: %v", err)
	}
	st := sup.Status()
	if st.State != StateRunning || st.BaseDir != baseDir2 || st.BinaryPath != wrapper {
		t.Fatalf("status after UpdateEngineConfig = %+v", st)
	}

	// Missing supervisor returns clear error.
	noSup := NewBackend(BackendConfig{})
	if err := noSup.UpdateEngineConfig(ctx, baseDir2, wrapper); err == nil {
		t.Fatal("expected error when supervisor is nil")
	}
}

func TestBackendListT3ProvidersAndServerSettings(t *testing.T) {
	b, srv, _, _ := newBackendHarness(t)
	providers := defaultFakeProviders()
	providers[0].Auth = &ServerProviderAuth{Status: "authenticated", Email: "user@example.com"}
	providers[0].Setup = &ServerProviderSetup{CanAuthenticate: true, CanInstall: false}
	providers[0].McpStartupFailures = []McpStartupFailure{{
		Name:       "fabrik",
		CanDisable: true,
		DefinedBy:  "project",
		Message:    "auth required",
	}}
	srv.providers = providers
	autoResume := false
	srv.serverSettings = T3ServerSettings{
		IdleCompaction:           "onReturn",
		AutoResumeLimitedThreads: &autoResume,
	}

	ctx := context.Background()
	gotProviders, err := b.ListT3Providers(ctx)
	if err != nil {
		t.Fatalf("ListT3Providers: %v", err)
	}
	if len(gotProviders) != 2 || gotProviders[0].Auth == nil || gotProviders[0].Auth.Email != "user@example.com" {
		t.Fatalf("ListT3Providers = %+v", gotProviders)
	}
	if len(gotProviders[0].McpStartupFailures) != 1 || gotProviders[0].McpStartupFailures[0].Name != "fabrik" {
		t.Fatalf("McpStartupFailures = %+v", gotProviders[0].McpStartupFailures)
	}

	settings, err := b.GetServerSettings(ctx)
	if err != nil {
		t.Fatalf("GetServerSettings: %v", err)
	}
	if settings.IdleCompaction != "onReturn" || settings.AutoResumeLimitedThreads == nil || *settings.AutoResumeLimitedThreads {
		t.Fatalf("GetServerSettings = %+v", settings)
	}

	wantAutoResume := true
	updated, err := b.UpdateServerSettings(ctx, T3ServerSettingsPatch{
		DefaultModelSelection:    &ModelSelection{InstanceID: "codex", Model: "gpt-5"},
		IdleCompaction:           "never",
		AutoResumeLimitedThreads: &wantAutoResume,
	})
	if err != nil {
		t.Fatalf("UpdateServerSettings: %v", err)
	}
	if updated.IdleCompaction != "never" ||
		updated.DefaultModelSelection == nil || updated.DefaultModelSelection.Model != "gpt-5" ||
		updated.AutoResumeLimitedThreads == nil || !*updated.AutoResumeLimitedThreads {
		t.Fatalf("UpdateServerSettings = %+v", updated)
	}
}

func TestBackendInspectLiveMCPAndEnsureMCPTargets(t *testing.T) {
	env := newMCPTestEnv(t)
	bin := makeMCPTestBinary(t, env)
	t.Setenv("FABRIK_BIN", bin)
	ctx := context.Background()

	// Unreachable backend (no supervisor, no endpoint) returns non-nil empty slices.
	offline := NewBackend(BackendConfig{})
	offReport, err := offline.InspectLiveMCP(ctx, env.repo)
	if err != nil {
		t.Fatalf("InspectLiveMCP offline: %v", err)
	}
	if offReport.EngineReachable || offReport.FabrikDetectedByT3 {
		t.Fatalf("expected offline report, got %+v", offReport)
	}
	if offReport.AgentServers == nil || offReport.GatewayServers == nil || offReport.StartupFailures == nil {
		t.Fatalf("expected non-nil slices on offline report: %+v", offReport)
	}

	// Live backend detects Fabrik via agent servers and gateway + startup failures.
	b, srv, _, _ := newBackendHarness(t)
	srv.providers = []ServerProvider{{
		InstanceID: "claudeAgent",
		Driver:     "claudeAgent",
		Enabled:    true,
		Installed:  true,
		McpStartupFailures: []McpStartupFailure{{
			Name: "broken-mcp", CanDisable: true, DefinedBy: "agent", Error: "failed",
		}},
	}}
	srv.agentMcpServers = []AgentMcpServer{{
		Name:      "Fabrik",
		Transport: &AgentMcpServerTransport{Type: "stdio", Command: "fabrik", Args: []string{"mcp"}},
		Sources:   []AgentMcpServerSource{{Agent: "Claude", Driver: "claudeAgent", File: filepath.Join(env.repo, ".mcp.json")}},
	}}
	srv.gatewayServers = McpGatewayServers{
		Enabled: true,
		Servers: []McpGatewayServer{{Name: "docs", Summary: "https://example.com/mcp", SignIn: "signed-in"}},
	}

	report, err := b.EnsureMCPTargets(ctx, env.repo, []string{MCPConfigKindProjectMCPJSON, MCPConfigKindCursorUser})
	if err != nil {
		t.Fatalf("EnsureMCPTargets: %v", err)
	}
	if !report.ProjectWired || !report.UserWired || !report.Ready {
		t.Fatalf("expected wired & ready report: %+v", report)
	}
	if !report.EngineReachable || !report.FabrikDetectedByT3 || !report.GatewayEnabled {
		t.Fatalf("expected live engine detection: %+v", report)
	}
	if len(report.AgentServers) != 1 || len(report.GatewayServers) != 1 || len(report.StartupFailures) != 1 {
		t.Fatalf("unexpected live slices: %+v", report)
	}

	// Unknown target returns error and preserves non-nil slices.
	badReport, err := b.EnsureMCPTargets(ctx, env.repo, []string{"invalid_target"})
	if err == nil {
		t.Fatal("expected error for invalid target")
	}
	if badReport.AgentServers == nil || badReport.GatewayServers == nil || badReport.StartupFailures == nil {
		t.Fatalf("expected non-nil slices on error report: %+v", badReport)
	}
}

func TestBackendPinAndMarkVisited(t *testing.T) {
	b, srv, _, _ := newBackendHarness(t)
	srv.providers = defaultFakeProviders()
	ctx := context.Background()

	sess, err := b.StartSession(ctx, StartSessionInput{
		BoardID: "board-1", RepoPath: t.TempDir(), Title: "Pin test", Provider: "claude",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}

	if _, err := b.SetPinned(ctx, sess.ID, true); err != nil {
		t.Fatalf("SetPinned(true): %v", err)
	}
	shell, _ := srv.threadCopy(sess.ID)
	if shell.PinnedAt == "" {
		t.Fatal("expected thread.pin to set PinnedAt")
	}

	if _, err := b.SetPinned(ctx, sess.ID, false); err != nil {
		t.Fatalf("SetPinned(false): %v", err)
	}
	shell, _ = srv.threadCopy(sess.ID)
	if shell.PinnedAt != "" {
		t.Fatalf("expected thread.unpin to clear PinnedAt, got %q", shell.PinnedAt)
	}

	if err := b.MarkVisited(ctx, sess.ID); err != nil {
		t.Fatalf("MarkVisited: %v", err)
	}
	visits := srv.commandsOfType("thread.visit")
	if len(visits) != 1 {
		t.Fatalf("thread.visit commands = %d, want 1", len(visits))
	}
	if opened, _ := visits[0]["opened"].(bool); !opened {
		t.Fatalf("thread.visit opened = %#v, want true", visits[0]["opened"])
	}
	if _, perr := time.Parse(time.RFC3339, strAny(visits[0]["visitedAt"])); perr != nil {
		t.Fatalf("thread.visit visitedAt = %q, err=%v", visits[0]["visitedAt"], perr)
	}
}

func TestBackendRewindPreview(t *testing.T) {
	b, srv, _, _ := newBackendHarness(t)
	srv.providers = defaultFakeProviders()
	ctx := context.Background()
	repo := t.TempDir()

	sess, err := b.StartSession(ctx, StartSessionInput{
		BoardID: "board-1", RepoPath: repo, Title: "Rewind preview", Provider: "claude",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}

	srv.mu.Lock()
	ft := srv.threads[sess.ID]
	ft.runs = []ProjectionRun{
		{ID: "run-1", ThreadID: sess.ID, Ordinal: 1, UserMessageID: "msg-1", Status: "completed"},
		{ID: "run-2", ThreadID: sess.ID, Ordinal: 2, UserMessageID: "msg-2", Status: "completed"},
		{ID: "run-3", ThreadID: sess.ID, Ordinal: 3, UserMessageID: "msg-3", Status: "completed"},
	}
	ft.extra["checkpoints"] = []map[string]any{
		{"id": "cp-1", "threadId": sess.ID, "scopeId": "scope-1", "runId": "run-1", "ordinalWithinScope": 1, "status": "ready"},
		{"id": "cp-2", "threadId": sess.ID, "scopeId": "scope-1", "runId": "run-2", "ordinalWithinScope": 2, "status": "ready"},
	}
	ft.extra["checkpointScopes"] = []map[string]any{
		{"id": "scope-1", "threadId": sess.ID, "repositoryPath": repo},
	}
	srv.customTurnDiff = &TurnDiffResult{
		Repositories: []ThreadTurnRepositoryDiff{{
			RepositoryPath: repo,
			Diff:           "diff --git a/foo.go b/foo.go\nnew file mode 100644\n--- /dev/null\n+++ b/foo.go\n@@ -0,0 +1 @@\n+hello\n",
		}},
	}
	srv.mu.Unlock()

	prev, err := b.RewindPreview(ctx, sess.ID, "msg-2")
	if err != nil {
		t.Fatalf("RewindPreview: %v", err)
	}
	if !prev.HasCheckpoint || prev.DroppedTurns != 2 || prev.RepoRoot != repo {
		t.Fatalf("RewindPreview = %+v, want HasCheckpoint=true DroppedTurns=2 RepoRoot=%q", prev, repo)
	}
	if len(prev.Files) != 1 || prev.Files[0].Path != "foo.go" || prev.Files[0].Status != "A" || prev.Files[0].Adds != 1 {
		t.Fatalf("RewindPreview.Files = %+v", prev.Files)
	}
	diffReqs := srv.requestsFor(MethodOrchestrationGetTurnDiff)
	if len(diffReqs) == 0 {
		t.Fatal("expected orchestration.getTurnDiff call")
	}
	var diffPayload map[string]any
	_ = json.Unmarshal(diffReqs[len(diffReqs)-1].Payload, &diffPayload)
	if intAny(diffPayload["fromTurnCount"]) != 1 || intAny(diffPayload["toTurnCount"]) != 3 {
		t.Fatalf("getTurnDiff range = %+v, want fromTurnCount=1 toTurnCount=3", diffPayload)
	}

	// Thread with runs but no checkpoints reports HasCheckpoint=false and non-nil empty Files.
	srv.mu.Lock()
	ft.extra["checkpoints"] = []map[string]any{}
	srv.customTurnDiff = &TurnDiffResult{Diff: ""}
	srv.mu.Unlock()
	prevNoCP, err := b.RewindPreview(ctx, sess.ID, "run-3")
	if err != nil {
		t.Fatalf("RewindPreview without checkpoints: %v", err)
	}
	if prevNoCP.HasCheckpoint || prevNoCP.DroppedTurns != 1 || prevNoCP.Files == nil || len(prevNoCP.Files) != 0 {
		t.Fatalf("RewindPreview without checkpoints = %+v", prevNoCP)
	}
}

func TestBackendListBoardDelegatesAndGetDelegate(t *testing.T) {
	b, srv, _, meta := newBackendHarness(t)
	srv.providers = defaultFakeProviders()
	ctx := context.Background()
	repoA := t.TempDir()
	repoB := t.TempDir()

	parentA, err := b.StartSession(ctx, StartSessionInput{
		BoardID: "board-A", RepoPath: repoA, Title: "Parent A", Provider: "claude",
	})
	if err != nil {
		t.Fatalf("StartSession A: %v", err)
	}
	parentB, err := b.StartSession(ctx, StartSessionInput{
		BoardID: "board-B", RepoPath: repoB, Title: "Parent B", Provider: "claude",
	})
	if err != nil {
		t.Fatalf("StartSession B: %v", err)
	}
	metaA, _ := meta.Get(parentA.ID)
	metaB, _ := meta.Get(parentB.ID)

	srv.addThread(ThreadShell{
		ID: "sub-A1", ProjectID: metaA.T3ProjectID, Title: "Sub A1",
		ProviderInstanceID: "claudeAgent", ModelSelection: ModelSelection{InstanceID: "claudeAgent", Model: "claude-sonnet-4"},
		Status: "running", CreatedAt: "2026-01-01T00:00:00Z",
		Lineage: json.RawMessage(`{"parentThreadId":"` + parentA.ID + `","relationshipToParent":"subagent"}`),
	})
	srv.addThread(ThreadShell{
		ID: "sub-A2", ProjectID: metaA.T3ProjectID, Title: "Sub A2",
		ProviderInstanceID: "codex", ModelSelection: ModelSelection{InstanceID: "codex", Model: "gpt-5"},
		Status: "completed", WorktreePath: filepath.Join(repoA, ".wt"), Branch: "feat/sub",
		CreatedAt:     "2026-01-02T00:00:00Z",
		DelegatedFrom: json.RawMessage(`{"environmentId":"env-1","threadId":"` + parentA.ID + `","title":"Parent A"}`),
	})
	srv.addThread(ThreadShell{
		ID: "sub-B1", ProjectID: metaB.T3ProjectID, Title: "Sub B1",
		ProviderInstanceID: "claudeAgent", Status: "completed", CreatedAt: "2026-01-03T00:00:00Z",
		Lineage: json.RawMessage(`{"parentThreadId":"` + parentB.ID + `","relationshipToParent":"subagent"}`),
	})

	delegatesA, err := b.ListBoardDelegates(ctx, "board-A", repoA)
	if err != nil {
		t.Fatalf("ListBoardDelegates A: %v", err)
	}
	if len(delegatesA) != 2 || delegatesA[0].ID != "sub-A1" || delegatesA[1].ID != "sub-A2" {
		t.Fatalf("ListBoardDelegates A = %+v", delegatesA)
	}
	if delegatesA[0].BoardID != "board-A" || delegatesA[1].Isolation != "worktree" {
		t.Fatalf("unexpected delegate fields: %+v", delegatesA)
	}

	got, err := b.GetDelegate(ctx, "sub-A2")
	if err != nil {
		t.Fatalf("GetDelegate: %v", err)
	}
	if got.ParentSessionID != parentA.ID || got.WorktreeBranch != "feat/sub" || got.Status != "done" {
		t.Fatalf("GetDelegate = %+v", got)
	}

	// Non-delegate root thread must be rejected by GetDelegate.
	if _, err := b.GetDelegate(ctx, parentA.ID); err == nil {
		t.Fatal("expected error for non-delegate thread")
	}
}

func TestBackendListPendingRuntimeRequests(t *testing.T) {
	b, srv, _, _ := newBackendHarness(t)
	srv.providers = defaultFakeProviders()
	ctx := context.Background()

	parent, err := b.StartSession(ctx, StartSessionInput{
		BoardID: "board-1", RepoPath: t.TempDir(), Title: "Parent", Provider: "claude",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}

	// No child pending requests -> non-nil empty slice.
	empty, err := b.ListPendingRuntimeRequests(ctx, parent.ID)
	if err != nil {
		t.Fatalf("ListPendingRuntimeRequests empty: %v", err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatalf("expected non-nil empty slice, got %+v", empty)
	}

	srv.addThread(ThreadShell{
		ID: "child-req", ProjectID: "proj-1", Title: "Child",
		ProviderInstanceID: "claudeAgent", Status: "waiting", CreatedAt: "2026-01-01T00:00:00Z",
		Lineage: json.RawMessage(`{"parentThreadId":"` + parent.ID + `","relationshipToParent":"subagent"}`),
	})
	srv.mu.Lock()
	child := srv.threads["child-req"]
	child.runtimeRequests = []RuntimeRequest{
		{ID: "req-q", Kind: "user_input", Status: "pending", CreatedAt: "2026-01-01T00:01:00Z"},
		{ID: "req-p", Kind: "command_approval", Status: "pending", CreatedAt: "2026-01-01T00:02:00Z"},
		{ID: "req-done", Kind: "command_approval", Status: "resolved", ResolvedAt: "2026-01-01T00:03:00Z"},
	}
	child.turnItems = []ProjectionTurnItem{
		{
			ID:        "item-q",
			ThreadID:  "child-req",
			Type:      "user_input_request",
			RequestID: "req-q",
			Questions: []UserInputQuestion{{
				ID:       "env",
				Header:   "Environment",
				Question: "Which env?",
				Options:  []UserInputOption{{Label: "Prod", Value: "prod"}},
			}},
		},
		{
			ID:          "item-p",
			ThreadID:    "child-req",
			Type:        "approval_request",
			RequestID:   "req-p",
			RequestKind: "bash",
			Prompt:      "Run rm -rf build?",
			Options:     []ApprovalOption{{Decision: "acceptAlways", Label: "Always allow"}},
		},
	}
	srv.mu.Unlock()

	prompts, err := b.ListPendingRuntimeRequests(ctx, parent.ID)
	if err != nil {
		t.Fatalf("ListPendingRuntimeRequests: %v", err)
	}
	if len(prompts) != 2 {
		t.Fatalf("ListPendingRuntimeRequests = %+v, want 2 prompts", prompts)
	}
	if prompts[0].Kind != "question" || prompts[0].RequestID != "req-q" ||
		prompts[0].OriginSessionID != parent.ID || prompts[0].SourceID != "child-req" ||
		prompts[0].BoardID != "board-1" || prompts[0].Question == nil || len(prompts[0].Question.Fields) != 1 {
		t.Fatalf("unexpected question prompt: %+v", prompts[0])
	}
	if prompts[1].Kind != "permission" || prompts[1].RequestID != "req-p" ||
		prompts[1].Permission == nil || prompts[1].Permission.Action != "bash" ||
		prompts[1].Permission.Message != "Run rm -rf build?" {
		t.Fatalf("unexpected permission prompt: %+v", prompts[1])
	}
}
