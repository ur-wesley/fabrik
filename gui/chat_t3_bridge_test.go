package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/settingsfile"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
)

// t3TestEvent is one event recorded through t3TestEmitter.
type t3TestEvent struct {
	name string
	data any
}

// t3TestEmitter records events emitted by the t3 backend and ChatService.
type t3TestEmitter struct {
	mu     sync.Mutex
	events []t3TestEvent
}

func (e *t3TestEmitter) Emit(name string, data any) {
	e.mu.Lock()
	e.events = append(e.events, t3TestEvent{name: name, data: data})
	e.mu.Unlock()
}

func (e *t3TestEmitter) count(name string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for _, ev := range e.events {
		if ev.name == name {
			n++
		}
	}
	return n
}

func (e *t3TestEmitter) last(name string) (any, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i := len(e.events) - 1; i >= 0; i-- {
		if e.events[i].name == name {
			return e.events[i].data, true
		}
	}
	return nil, false
}

type t3TestWriter struct {
	write func(any) error
}

func (w t3TestWriter) send(v any) { _ = w.write(v) }

func (w t3TestWriter) chunk(reqID string, values ...any) {
	w.send(map[string]any{"_tag": "Chunk", "requestId": reqID, "values": values})
}

func (w t3TestWriter) exitSuccess(reqID string, value any) {
	w.send(map[string]any{
		"_tag":      "Exit",
		"requestId": reqID,
		"exit":      map[string]any{"_tag": "Success", "value": value},
	})
}

func (w t3TestWriter) exitFailure(reqID, message string) {
	w.send(map[string]any{
		"_tag":      "Exit",
		"requestId": reqID,
		"exit": map[string]any{
			"_tag": "Failure",
			"cause": []any{map[string]any{
				"_tag":  "Fail",
				"error": map[string]any{"message": message, "code": "bad"},
			}},
		},
	})
}

type t3TestRun struct {
	t3engine.ProjectionRun
	QueuePosition *int `json:"queuePosition,omitempty"`
}

type t3TestCheckpoint struct {
	ID                 string `json:"id"`
	ThreadID           string `json:"threadId"`
	ScopeID            string `json:"scopeId"`
	RunID              string `json:"runId"`
	OrdinalWithinScope int    `json:"ordinalWithinScope"`
	Status             string `json:"status"`
	CapturedAt         string `json:"capturedAt"`
}

type t3TestCheckpointScope struct {
	ID             string `json:"id"`
	ThreadID       string `json:"threadId"`
	RunID          string `json:"runId"`
	Kind           string `json:"kind"`
	RepositoryPath string `json:"repositoryPath,omitempty"`
}

type t3TestThread struct {
	shell            t3engine.ThreadShell
	runs             []t3TestRun
	turnItems        []t3engine.ProjectionTurnItem
	messages         []t3engine.ConversationMessage
	checkpoints      []t3TestCheckpoint
	checkpointScopes []t3TestCheckpointScope
}

// t3TestFakeT3 is an in-memory t3 WebSocket RPC server covering the methods
// ChatService and the GUI tests exercise.
type t3TestFakeT3 struct {
	t      *testing.T
	token  string
	server *httptest.Server

	mu              sync.Mutex
	providers       []t3engine.ServerProvider
	projects        []t3engine.ProjectShell
	threads         map[string]*t3TestThread
	subs            map[string]map[int]chan any
	subSeq          int
	cancels         map[string]chan struct{}
	seq             int
	runSeq          int
	serverSettings  t3engine.T3ServerSettings
	agentMCPServers []t3engine.AgentMcpServer
	gatewayEnabled  bool
	gatewayServers  []t3engine.McpGatewayServer
	refreshCalls    int
	turnDiffText    string
	turnDiffRepo    string
	blockThreads    map[string]chan struct{}
	visitedThreads  map[string]bool
}

func newT3TestFake(t *testing.T, token string) *t3TestFakeT3 {
	t.Helper()
	s := &t3TestFakeT3{
		t:              t,
		token:          token,
		threads:        map[string]*t3TestThread{},
		subs:           map[string]map[int]chan any{},
		cancels:        map[string]chan struct{}{},
		blockThreads:   map[string]chan struct{}{},
		visitedThreads: map[string]bool{},
		serverSettings: t3engine.T3ServerSettings{
			IdleCompaction: "auto",
		},
		providers: []t3engine.ServerProvider{
			{
				InstanceID: "claudeAgent",
				Driver:     "claudeAgent",
				Enabled:    true,
				Installed:  true,
				Version:    "1.0.0",
				Status:     "ready",
				Models: []t3engine.ServerProviderModel{
					{Slug: "claude-sonnet-4", Name: "Sonnet", IsDefault: t3TestBoolPtr(true)},
					{Slug: "claude-opus-4", Name: "Opus"},
					{Slug: "sonnet", Name: "Sonnet Alias"},
				},
			},
			{
				InstanceID: "opencode",
				Driver:     "opencode",
				Enabled:    true,
				Installed:  true,
				Version:    "1.5.0",
				Status:     "ready",
				Models: []t3engine.ServerProviderModel{
					{Slug: "fake-default", Name: "Fake Default", IsDefault: t3TestBoolPtr(true)},
					{Slug: "fake-reasoner", Name: "Fake Reasoner"},
					{Slug: "opencode-go/deepseek-v4.1-flash#high", Name: "DeepSeek Flash"},
				},
			},
			{
				InstanceID: "codex",
				Driver:     "codex",
				Enabled:    true,
				Installed:  true,
				Version:    "2.0.0",
				Status:     "ready",
				Models: []t3engine.ServerProviderModel{
					{Slug: "gpt-6", Name: "GPT-6", IsDefault: t3TestBoolPtr(true)},
				},
			},
		},
	}
	s.server = httptest.NewServer(http.HandlerFunc(s.handle))
	t.Cleanup(s.server.Close)
	return s
}

func t3TestBoolPtr(v bool) *bool { return &v }

func (s *t3TestFakeT3) wsURL() string {
	return "ws" + strings.TrimPrefix(s.server.URL, "http") + "/ws?orchestrationProtocol=2"
}

// attachTestT3 wires a fake t3 WebSocket server and MetaStore onto chat and
// returns the fake server and backend.
func attachTestT3(t *testing.T, chat *ChatService, emit events.Emitter) (*t3TestFakeT3, *t3engine.Backend) {
	t.Helper()
	fake := newT3TestFake(t, "tok")
	meta, err := t3engine.OpenMetaStore(filepath.Join(t.TempDir(), "t3-meta.db"))
	if err != nil {
		t.Fatalf("OpenMetaStore: %v", err)
	}
	if emit == nil {
		emit = events.Nop()
	}
	backend := t3engine.NewBackend(t3engine.BackendConfig{
		Meta:    meta,
		Emitter: chat.t3Emitter(emit),
		ResolveBoardRepo: func(boardID string) (string, error) {
			return chat.ensureSessionBoardRepo(boardID), nil
		},
		Endpoint: &t3engine.Endpoint{
			Origin:          fake.server.URL,
			WSURL:           fake.wsURL(),
			Token:           "tok",
			ProtocolVersion: t3engine.OrchestrationProtocolVersion,
		},
	})
	t.Cleanup(func() { _ = backend.Close() })
	chat.SetT3Backend(backend)
	return fake, backend
}

func attachTestT3Core(t *testing.T, core *coreServices, emit events.Emitter) (*t3TestFakeT3, *t3engine.Backend) {
	t.Helper()
	fake, backend := attachTestT3(t, core.Chat, emit)
	core.t3 = backend
	return fake, backend
}

func (s *t3TestFakeT3) recordReq(id string) chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := make(chan struct{})
	s.cancels[id] = ch
	return ch
}

func (s *t3TestFakeT3) dropReq(id string) {
	s.mu.Lock()
	delete(s.cancels, id)
	s.mu.Unlock()
}

func (s *t3TestFakeT3) blockThread(tid string) chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := make(chan struct{})
	s.blockThreads[tid] = ch
	return ch
}

func (s *t3TestFakeT3) unblockThread(tid string) {
	s.mu.Lock()
	ch := s.blockThreads[tid]
	delete(s.blockThreads, tid)
	s.mu.Unlock()
	if ch != nil {
		close(ch)
	}
}

func (s *t3TestFakeT3) handle(w http.ResponseWriter, r *http.Request) {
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
		switch t3TestRawString(raw["_tag"]) {
		case "Request":
			id := t3TestRawString(raw["id"])
			method := t3TestRawString(raw["tag"])
			payload := raw["payload"]
			cancelCh := s.recordReq(id)
			go s.respond(id, method, payload, write, cancelCh)
		case "Interrupt":
			id := t3TestRawString(raw["requestId"])
			s.mu.Lock()
			ch := s.cancels[id]
			delete(s.cancels, id)
			s.mu.Unlock()
			if ch != nil {
				close(ch)
			}
		}
	}
}

func (s *t3TestFakeT3) respond(
	id, method string,
	payload json.RawMessage,
	write func(any) error,
	cancelCh <-chan struct{},
) {
	defer s.dropReq(id)
	w := t3TestWriter{write: write}
	var body map[string]any
	_ = json.Unmarshal(payload, &body)
	if body == nil {
		body = map[string]any{}
	}

	switch method {
	case t3engine.MethodServerGetConfig:
		s.mu.Lock()
		providers := append([]t3engine.ServerProvider(nil), s.providers...)
		s.mu.Unlock()
		w.exitSuccess(id, t3engine.ServerConfig{Providers: providers})
	case t3engine.MethodServerRefreshProviders:
		s.mu.Lock()
		s.refreshCalls++
		s.mu.Unlock()
		w.exitSuccess(id, map[string]any{})
	case t3engine.MethodServerGetSettings:
		s.mu.Lock()
		st := s.serverSettings
		s.mu.Unlock()
		w.exitSuccess(id, st)
	case t3engine.MethodServerUpdateSettings:
		s.mu.Lock()
		if patchRaw, err := json.Marshal(body["patch"]); err == nil {
			var patch t3engine.T3ServerSettingsPatch
			if json.Unmarshal(patchRaw, &patch) == nil {
				if patch.DefaultModelSelection != nil {
					s.serverSettings.DefaultModelSelection = patch.DefaultModelSelection
				}
				if patch.IdleCompaction != "" {
					s.serverSettings.IdleCompaction = patch.IdleCompaction
				}
				if patch.AutoResumeLimitedThreads != nil {
					s.serverSettings.AutoResumeLimitedThreads = patch.AutoResumeLimitedThreads
				}
			}
		}
		st := s.serverSettings
		s.mu.Unlock()
		w.exitSuccess(id, st)
	case t3engine.MethodToolsAgentMcpServers:
		s.mu.Lock()
		servers := append([]t3engine.AgentMcpServer(nil), s.agentMCPServers...)
		s.mu.Unlock()
		w.exitSuccess(id, t3engine.AgentMcpServers{Servers: servers})
	case t3engine.MethodMcpGatewayServers:
		s.mu.Lock()
		enabled := s.gatewayEnabled
		servers := append([]t3engine.McpGatewayServer(nil), s.gatewayServers...)
		s.mu.Unlock()
		w.exitSuccess(id, t3engine.McpGatewayServers{Enabled: enabled, Servers: servers})
	case t3engine.MethodProjectsEnsureScratch:
		s.mu.Lock()
		scratchID := ""
		for _, p := range s.projects {
			if p.WorkspaceRoot == "" {
				scratchID = p.ID
				break
			}
		}
		if scratchID == "" {
			scratchID = "proj-scratch"
			s.projects = append(s.projects, t3engine.ProjectShell{ID: scratchID, Title: "Scratch"})
		}
		s.mu.Unlock()
		w.exitSuccess(id, map[string]any{"projectId": scratchID})
	case t3engine.MethodOrchestrationSubscribeShell:
		s.handleSubscribeShell(id, w, cancelCh)
	case t3engine.MethodOrchestrationGetArchivedShellSnapshot:
		w.exitSuccess(id, s.buildShellSnapshot())
	case t3engine.MethodOrchestrationSubscribeThread:
		s.handleSubscribeThread(id, w, cancelCh, body)
	case t3engine.MethodOrchestrationGetThreadProjection:
		tid := t3TestStr(body["threadId"])
		proj, ok := s.projectionFor(tid)
		if !ok {
			w.exitFailure(id, "thread not found")
			return
		}
		w.exitSuccess(id, proj)
	case t3engine.MethodOrchestrationGetThreadFamily:
		tid := t3TestStr(body["threadId"])
		s.mu.Lock()
		ft := s.threads[tid]
		s.mu.Unlock()
		if ft == nil {
			w.exitFailure(id, "thread not found")
			return
		}
		w.exitSuccess(id, map[string]any{
			"kind":             "snapshot",
			"snapshotSequence": 1,
			"threads":          []t3engine.ThreadShell{ft.shell},
			"archivedThreads":  []t3engine.ThreadShell{},
		})
	case t3engine.MethodOrchestrationGetTurnDiff:
		tid := t3TestStr(body["threadId"])
		s.mu.Lock()
		diff := s.turnDiffText
		repoRoot := s.turnDiffRepo
		s.mu.Unlock()
		var repos []t3engine.ThreadTurnRepositoryDiff
		if repoRoot != "" || diff != "" {
			repos = []t3engine.ThreadTurnRepositoryDiff{{Name: "repo", RepositoryPath: repoRoot, Diff: diff}}
		}
		w.exitSuccess(id, t3engine.TurnDiffResult{
			ThreadID:     tid,
			Diff:         diff,
			Repositories: repos,
		})
	case t3engine.MethodOrchestrationGetFullThreadDiff:
		tid := t3TestStr(body["threadId"])
		w.exitSuccess(id, t3engine.FullThreadDiffResult{ThreadID: tid})
	case t3engine.MethodOrchestrationDispatchCommand:
		s.mu.Lock()
		s.seq++
		seq := s.seq
		s.mu.Unlock()
		if err := s.applyCommand(body); err != nil {
			w.exitFailure(id, err.Error())
			return
		}
		w.exitSuccess(id, map[string]any{"sequence": seq})
		if t3TestStr(body["type"]) == "message.dispatch" && !t3TestBool(body["explicitQueue"]) && t3TestStr(body["deliveryIntent"]) != "steer" {
			go s.broadcastMessageEvents(body)
		}
	case t3engine.MethodThreadsMoveWorkspace:
		tid := t3TestStr(body["threadId"])
		target, _ := body["target"].(map[string]any)
		pid := t3TestStr(target["projectId"])
		s.mu.Lock()
		ft := s.threads[tid]
		if ft != nil && pid != "" {
			ft.shell.ProjectID = pid
			ft.shell.WorktreePath = ""
		}
		s.mu.Unlock()
		if ft == nil {
			w.exitFailure(id, "thread not found")
			return
		}
		w.exitSuccess(id, map[string]any{"projectId": pid})
	case t3engine.MethodProjectsMutate:
		if t3TestStr(body["type"]) != "project.create" {
			w.exitFailure(id, "unsupported project mutation")
			return
		}
		project := t3engine.ProjectShell{
			ID:            t3TestStr(body["projectId"]),
			Title:         t3TestStr(body["title"]),
			WorkspaceRoot: t3TestStr(body["workspaceRoot"]),
		}
		s.mu.Lock()
		replaced := false
		for i := range s.projects {
			if s.projects[i].WorkspaceRoot == project.WorkspaceRoot && project.WorkspaceRoot != "" {
				project.ID = s.projects[i].ID
				replaced = true
				break
			}
		}
		if !replaced {
			s.projects = append(s.projects, project)
		}
		s.mu.Unlock()
		w.exitSuccess(id, project)
	default:
		w.exitFailure(id, "fake t3: unhandled method "+method)
	}
}

func (s *t3TestFakeT3) buildShellSnapshot() t3engine.ShellSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	projects := append([]t3engine.ProjectShell(nil), s.projects...)
	threads := make([]t3engine.ThreadShell, 0, len(s.threads))
	archived := make([]t3engine.ThreadShell, 0)
	for _, ft := range s.threads {
		if ft.shell.ArchivedAt != "" {
			archived = append(archived, ft.shell)
		} else {
			threads = append(threads, ft.shell)
		}
	}
	return t3engine.ShellSnapshot{
		SchemaVersion:    1,
		SnapshotSequence: 1,
		Projects:         projects,
		Threads:          threads,
		ArchivedThreads:  archived,
	}
}

func (s *t3TestFakeT3) handleSubscribeShell(id string, w t3TestWriter, cancelCh <-chan struct{}) {
	snap := s.buildShellSnapshot()
	w.chunk(id, map[string]any{"kind": "snapshot", "snapshot": snap})
	select {
	case <-cancelCh:
	case <-time.After(20 * time.Second):
	}
}

func (s *t3TestFakeT3) handleSubscribeThread(
	id string,
	w t3TestWriter,
	cancelCh <-chan struct{},
	body map[string]any,
) {
	tid := t3TestStr(body["threadId"])
	proj, ok := s.projectionFor(tid)
	if !ok {
		w.exitFailure(id, "thread not found")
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
	w.chunk(id, map[string]any{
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
			w.chunk(id, item)
		case <-cancelCh:
			return
		case <-time.After(30 * time.Second):
			return
		}
	}
}

func (s *t3TestFakeT3) projectionFor(threadID string) (map[string]any, bool) {
	s.mu.Lock()
	ft := s.threads[threadID]
	if ft == nil {
		s.mu.Unlock()
		return nil, false
	}
	proj := map[string]any{
		"thread":           ft.shell,
		"runs":             append([]t3TestRun(nil), ft.runs...),
		"turnItems":        append([]t3engine.ProjectionTurnItem(nil), ft.turnItems...),
		"messages":         append([]t3engine.ConversationMessage(nil), ft.messages...),
		"visibleTurnItems": []t3engine.ProjectedTurnItem{},
		"checkpoints":      append([]t3TestCheckpoint(nil), ft.checkpoints...),
		"checkpointScopes": append([]t3TestCheckpointScope(nil), ft.checkpointScopes...),
		"updatedAt":        time.Now().UTC().Format(time.RFC3339Nano),
	}
	s.mu.Unlock()
	return proj, true
}

func (s *t3TestFakeT3) broadcastThread(threadID string, items ...any) {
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

func (s *t3TestFakeT3) eventItem(typ string, payload any) map[string]any {
	s.mu.Lock()
	s.seq++
	seq := s.seq
	s.mu.Unlock()
	return map[string]any{
		"kind":     "event",
		"sequence": seq,
		"event": map[string]any{
			"type":    typ,
			"payload": payload,
		},
	}
}

func (s *t3TestFakeT3) broadcastMessageEvents(cmd map[string]any) {
	tid := t3TestStr(cmd["threadId"])
	if tid == "" {
		return
	}
	msgID := t3TestStr(cmd["messageId"])
	prompt := t3TestStr(cmd["text"])
	now := time.Now().UTC().Format(time.RFC3339Nano)
	streaming := true
	final := false

	s.mu.Lock()
	s.runSeq++
	runID := fmt.Sprintf("run-%d", s.runSeq)
	cpID := fmt.Sprintf("cp-%d", s.runSeq)
	asstID := fmt.Sprintf("asst-%d", s.runSeq)
	blockCh := s.blockThreads[tid]
	replyText := "Hello"
	if prompt != "" && prompt != "hello" {
		replyText = "fake reply to: " + prompt
	}
	if ft := s.threads[tid]; ft != nil {
		ord := len(ft.runs) + 1
		ft.runs = append(ft.runs, t3TestRun{
			ProjectionRun: t3engine.ProjectionRun{
				ID:            runID,
				ThreadID:      tid,
				Ordinal:       ord,
				UserMessageID: msgID,
				Status:        "running",
				CheckpointID:  cpID,
			},
		})
		ft.shell.ActiveRunID = runID
		ft.shell.LatestRunID = runID
		ft.shell.Status = "running"
		if len(ft.checkpointScopes) == 0 {
			ft.checkpointScopes = append(ft.checkpointScopes, t3TestCheckpointScope{
				ID: "scope-1", ThreadID: tid, RunID: runID, Kind: "git",
			})
		}
		ft.checkpoints = append(ft.checkpoints, t3TestCheckpoint{
			ID: cpID, ThreadID: tid, ScopeID: "scope-1", RunID: runID,
			OrdinalWithinScope: ord, Status: "ready", CapturedAt: now,
		})
	}
	s.mu.Unlock()

	s.broadcastThread(tid, s.eventItem("turn-item.updated", t3engine.ProjectionTurnItem{
		ID: asstID, ThreadID: tid, RunID: runID, Type: "assistant_message",
		Text: "Hel", Streaming: &streaming, Status: "running", UpdatedAt: now,
	}))
	if blockCh != nil {
		<-blockCh
	}
	if replyText == "Hello" {
		s.broadcastThread(tid, t3engine.ThreadStreamItem{
			Kind: "text-delta", Target: "turn-item", ID: asstID,
			Offset: 3, Chunk: "lo", OccurredAt: now, UpdatedAt: now,
		})
	}

	s.mu.Lock()
	if ft := s.threads[tid]; ft != nil {
		ft.messages = append(ft.messages, t3engine.ConversationMessage{
			ID: asstID, ThreadID: tid, Role: "assistant", Text: replyText, CreatedAt: now,
		})
		for i := range ft.runs {
			if ft.runs[i].ID == runID {
				ft.runs[i].Status = "completed"
			}
		}
		ft.shell.ActiveRunID = ""
		ft.shell.Status = "idle"
		ft.shell.UpdatedAt = now
	}
	s.mu.Unlock()

	s.broadcastThread(tid,
		s.eventItem("turn-item.updated", t3engine.ProjectionTurnItem{
			ID: asstID, ThreadID: tid, RunID: runID, Type: "assistant_message",
			Text: replyText, Streaming: &final, Status: "completed", CompletedAt: now, UpdatedAt: now,
		}),
		s.eventItem("run.updated", t3engine.ProjectionRun{
			ID: runID, ThreadID: tid, UserMessageID: msgID, Status: "completed", CompletedAt: now,
		}),
	)
}

func (s *t3TestFakeT3) applyCommand(cmd map[string]any) error {
	typ := t3TestStr(cmd["type"])
	tid := t3TestStr(cmd["threadId"])
	now := time.Now().UTC().Format(time.RFC3339Nano)
	s.mu.Lock()
	defer s.mu.Unlock()
	switch typ {
	case "thread.create":
		var sel t3engine.ModelSelection
		if raw, err := json.Marshal(cmd["modelSelection"]); err == nil {
			_ = json.Unmarshal(raw, &sel)
		}
		s.threads[tid] = &t3TestThread{
			shell: t3engine.ThreadShell{
				ID:                 tid,
				ProjectID:          t3TestStr(cmd["projectId"]),
				Title:              t3TestStr(cmd["title"]),
				ProviderInstanceID: sel.InstanceID,
				ModelSelection:     sel,
				RuntimeMode:        t3TestStr(cmd["runtimeMode"]),
				InteractionMode:    t3TestStr(cmd["interactionMode"]),
				Status:             "idle",
				CreatedAt:          now,
				UpdatedAt:          now,
			},
		}
	case "thread.metadata.update":
		ft := s.threads[tid]
		if ft == nil {
			return errors.New("thread not found")
		}
		if v, ok := cmd["title"]; ok {
			if title, ok := v.(string); ok {
				ft.shell.Title = title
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
		if s.threads[tid] == nil {
			return errors.New("thread not found")
		}
		s.visitedThreads[tid] = true
	case "thread.delete":
		delete(s.threads, tid)
	case "thread.stop", "run.interrupt":
		if s.threads[tid] == nil {
			return errors.New("thread not found")
		}
		if ch := s.blockThreads[tid]; ch != nil {
			delete(s.blockThreads, tid)
			close(ch)
		}
		s.threads[tid].shell.ActiveRunID = ""
		s.threads[tid].shell.Status = "idle"
	case "thread.interaction-mode.set":
		ft := s.threads[tid]
		if ft == nil {
			return errors.New("thread not found")
		}
		ft.shell.InteractionMode = t3TestStr(cmd["interactionMode"])
		ft.shell.UpdatedAt = now
	case "thread.runtime-mode.set":
		ft := s.threads[tid]
		if ft == nil {
			return errors.New("thread not found")
		}
		ft.shell.RuntimeMode = t3TestStr(cmd["runtimeMode"])
		ft.shell.UpdatedAt = now
	case "thread.model-selection.set", "provider.switch":
		ft := s.threads[tid]
		if ft == nil {
			return errors.New("thread not found")
		}
		var sel t3engine.ModelSelection
		if raw, err := json.Marshal(cmd["modelSelection"]); err == nil {
			_ = json.Unmarshal(raw, &sel)
		}
		ft.shell.ProviderInstanceID = sel.InstanceID
		ft.shell.ModelSelection = sel
		ft.shell.UpdatedAt = now
	case "thread.fork":
		srcID := t3TestStr(cmd["sourceThreadId"])
		targetID := t3TestStr(cmd["targetThreadId"])
		src := s.threads[srcID]
		if src == nil {
			return errors.New("source thread not found")
		}
		shellCopy := src.shell
		shellCopy.ID = targetID
		shellCopy.Title = t3TestStr(cmd["title"])
		shellCopy.CreatedAt = now
		shellCopy.UpdatedAt = now
		s.threads[targetID] = &t3TestThread{
			shell:            shellCopy,
			runs:             append([]t3TestRun(nil), src.runs...),
			messages:         append([]t3engine.ConversationMessage(nil), src.messages...),
			checkpoints:      append([]t3TestCheckpoint(nil), src.checkpoints...),
			checkpointScopes: append([]t3TestCheckpointScope(nil), src.checkpointScopes...),
		}
	case "checkpoint.rollback":
		ft := s.threads[tid]
		if ft == nil {
			return errors.New("thread not found")
		}
		cpID := t3TestStr(cmd["checkpointId"])
		cutRunIdx := -1
		for _, cp := range ft.checkpoints {
			if cp.ID == cpID {
				for i, r := range ft.runs {
					if r.ID == cp.RunID {
						cutRunIdx = i
						break
					}
				}
				break
			}
		}
		if cutRunIdx >= 0 {
			dropMsgs := map[string]bool{}
			for i := cutRunIdx; i < len(ft.runs); i++ {
				dropMsgs[ft.runs[i].UserMessageID] = true
			}
			// Also drop assistant messages starting from the first dropped user message index.
			msgCut := len(ft.messages)
			for i, m := range ft.messages {
				if dropMsgs[m.ID] {
					msgCut = i
					break
				}
			}
			ft.messages = ft.messages[:msgCut]
			ft.runs = ft.runs[:cutRunIdx]
			if cutRunIdx < len(ft.checkpoints) {
				ft.checkpoints = ft.checkpoints[:cutRunIdx]
			}
		}
	case "message.dispatch":
		ft := s.threads[tid]
		if ft == nil {
			return errors.New("thread not found")
		}
		msgID := t3TestStr(cmd["messageId"])
		if msgID != "" {
			ft.messages = append(ft.messages, t3engine.ConversationMessage{
				ID: msgID, ThreadID: tid, Role: "user", Text: t3TestStr(cmd["text"]), CreatedAt: now,
			})
		}
		if t3TestBool(cmd["explicitQueue"]) {
			s.runSeq++
			pos := 0
			for _, r := range ft.runs {
				if r.Status == "queued" {
					pos++
				}
			}
			ft.runs = append(ft.runs, t3TestRun{
				ProjectionRun: t3engine.ProjectionRun{
					ID:            fmt.Sprintf("qrun-%d", s.runSeq),
					ThreadID:      tid,
					UserMessageID: msgID,
					Status:        "queued",
					RequestedAt:   now,
				},
				QueuePosition: &pos,
			})
		}
	case "queued-run.edit":
		ft := s.threads[tid]
		if ft == nil {
			return errors.New("thread not found")
		}
		qid := t3TestStr(cmd["runId"])
		msgID := ""
		for _, r := range ft.runs {
			if r.ID == qid {
				msgID = r.UserMessageID
				break
			}
		}
		for i := range ft.messages {
			if ft.messages[i].ID == msgID {
				ft.messages[i].Text = t3TestStr(cmd["text"])
			}
		}
	case "queued-run.cancel":
		ft := s.threads[tid]
		if ft == nil {
			return errors.New("thread not found")
		}
		qid := t3TestStr(cmd["runId"])
		kept := ft.runs[:0]
		for _, r := range ft.runs {
			if r.ID != qid {
				kept = append(kept, r)
			}
		}
		ft.runs = kept
	case "queued-run.reorder":
		ft := s.threads[tid]
		if ft == nil {
			return errors.New("thread not found")
		}
		qid := t3TestStr(cmd["runId"])
		beforeID := t3TestStr(cmd["beforeRunId"])
		var queued []t3TestRun
		var other []t3TestRun
		var moving *t3TestRun
		for i := range ft.runs {
			r := ft.runs[i]
			if r.Status == "queued" {
				if r.ID == qid {
					cp := r
					moving = &cp
					continue
				}
				queued = append(queued, r)
			} else {
				other = append(other, r)
			}
		}
		if moving != nil {
			inserted := false
			reordered := make([]t3TestRun, 0, len(queued)+1)
			for _, r := range queued {
				if beforeID != "" && r.ID == beforeID && !inserted {
					reordered = append(reordered, *moving)
					inserted = true
				}
				reordered = append(reordered, r)
			}
			if !inserted {
				reordered = append(reordered, *moving)
			}
			for i := range reordered {
				pos := i
				reordered[i].QueuePosition = &pos
			}
			ft.runs = append(other, reordered...)
		}
	case "queued-run.start", "queued-message.promote-to-steer":
		ft := s.threads[tid]
		if ft == nil {
			return errors.New("thread not found")
		}
		qid := t3TestStr(cmd["runId"])
		if qid == "" {
			qid = t3TestStr(cmd["queuedRunId"])
		}
		for i := range ft.runs {
			if ft.runs[i].ID == qid {
				ft.runs[i].Status = "completed"
				break
			}
		}
	case "queue.resume":
		if s.threads[tid] == nil {
			return errors.New("thread not found")
		}
	}
	return nil
}

func t3TestRawString(raw json.RawMessage) string {
	var s string
	_ = json.Unmarshal(raw, &s)
	return s
}

func t3TestStr(v any) string {
	s, _ := v.(string)
	return s
}

func t3TestBool(v any) bool {
	b, _ := v.(bool)
	return b
}

func TestChatServiceDelegatesToT3Backend(t *testing.T) {
	useTempCanvasDir(t)
	repo := t.TempDir()
	proj, err := canvasapi.CreateProject("T3 Project", repo)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	board, err := canvasapi.CreateBoard(proj.ID, "Main")
	if err != nil {
		t.Fatalf("CreateBoard: %v", err)
	}

	rec := &t3TestEmitter{}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	chat := &ChatService{ctx: ctx, emit: rec}
	fake, _ := attachTestT3(t, chat, rec)

	fake.mu.Lock()
	fake.agentMCPServers = []t3engine.AgentMcpServer{
		{
			Name:      "linear",
			Transport: &t3engine.AgentMcpServerTransport{Type: "http", URL: "https://mcp.linear.app"},
			Sources:   []t3engine.AgentMcpServerSource{{Agent: "claude", File: "/tmp/claude.json"}},
		},
	}
	fake.gatewayEnabled = true
	fake.gatewayServers = []t3engine.McpGatewayServer{
		{Name: "fabrik", Summary: "Fabrik tools"},
	}
	fake.providers[0].McpStartupFailures = []t3engine.McpStartupFailure{
		{Name: "broken-mcp", DefinedBy: "project", Error: "auth expired"},
	}
	fake.mu.Unlock()

	disc, err := chat.ACPDiscovery()
	if err != nil {
		t.Fatalf("ACPDiscovery: %v", err)
	}
	if len(disc) != 3 || disc[0].Provider != "claude" || disc[0].DefaultModel != "claude-sonnet-4" {
		t.Fatalf("ACPDiscovery = %+v", disc)
	}
	refreshed, err := chat.RefreshT3Providers()
	if err != nil {
		t.Fatalf("RefreshT3Providers: %v", err)
	}
	if len(refreshed) != 3 || fake.refreshCalls != 1 {
		t.Fatalf("RefreshT3Providers = %+v, refreshCalls = %d", refreshed, fake.refreshCalls)
	}
	models, err := chat.ListModels("claude")
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(models) != 3 || models[0].ID != "claude-sonnet-4" {
		t.Fatalf("ListModels = %+v", models)
	}

	toolsJSON := `{"linked_issues":["iss-1","iss-2"]}`
	sess, err := chat.StartWithToolsOptions(
		board.ID, "claude", "claude-sonnet-4", "{}", "builder", "high", "full", toolsJSON,
	)
	if err != nil {
		t.Fatalf("StartWithToolsOptions: %v", err)
	}
	if sess == nil || sess.ID == "" || sess.BoardID != board.ID || sess.Provider != "claude" ||
		sess.Model != "claude-sonnet-4" {
		t.Fatalf("StartWithToolsOptions session = %+v", sess)
	}
	updated, err := chat.SetSessionTools(sess.ID, repo, `{"linked_issues":["iss-3"]}`)
	if err != nil {
		t.Fatalf("SetSessionTools: %v", err)
	}
	if updated == nil || !strings.Contains(updated.ToolsConfigJSON, "iss-3") {
		t.Fatalf("SetSessionTools session = %+v", updated)
	}

	sessionTools, err := chat.GetSessionTools(sess.ID, repo)
	if err != nil {
		t.Fatalf("GetSessionTools: %v", err)
	}
	if sessionTools == nil || sessionTools.SessionID != sess.ID {
		t.Fatalf("GetSessionTools = %+v", sessionTools)
	}
	var foundLinear, foundBroken bool
	for _, m := range sessionTools.MCP {
		if m.Name == "linear" && m.Available && m.Enabled {
			foundLinear = true
		}
		if m.Name == "broken-mcp" && m.Error == "auth expired" {
			foundBroken = true
		}
	}
	if !foundLinear || !foundBroken {
		t.Fatalf("GetSessionTools MCP merge missing expected entries: %+v", sessionTools.MCP)
	}

	sessions, err := chat.ListSessions(board.ID)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(sessions) != 1 || sessions[0].ID != sess.ID || sessions[0].BoardID != board.ID {
		t.Fatalf("ListSessions = %+v", sessions)
	}

	out, err := chat.SendStreamWithAttachments(ctx, sess.ID, "hello", "[]")
	if err != nil {
		t.Fatalf("SendStreamWithAttachments: %v", err)
	}
	if out == nil || len(out.Replies) == 0 || out.Replies[0] != "Hello" {
		t.Fatalf("SendStreamWithAttachments result = %+v", out)
	}
	if rec.count("canvas-chat-patch") == 0 {
		t.Fatal("SendStreamWithAttachments emitted no canvas-chat-patch event")
	}
	if rec.count("canvas-chat-done") == 0 {
		t.Fatal("SendStreamWithAttachments emitted no canvas-chat-done event")
	}

	renamed, err := chat.Rename(sess.ID, "Renamed")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if renamed == nil || renamed.Title != "Renamed" {
		t.Fatalf("Rename = %+v", renamed)
	}
	pinned, err := chat.SetPinned(sess.ID, true)
	if err != nil || pinned == nil {
		t.Fatalf("SetPinned: %+v, err=%v", pinned, err)
	}
	fake.mu.Lock()
	var pinnedAt string
	if th := fake.threads[sess.ID]; th != nil {
		pinnedAt = th.shell.PinnedAt
	}
	fake.mu.Unlock()
	if pinnedAt == "" {
		t.Fatal("SetPinned did not set PinnedAt on fake shell")
	}
	if err := chat.MarkVisited(sess.ID); err != nil {
		t.Fatalf("MarkVisited: %v", err)
	}
	fake.mu.Lock()
	visited := fake.visitedThreads[sess.ID]
	fake.mu.Unlock()
	if !visited {
		t.Fatal("MarkVisited did not dispatch thread.visit")
	}
	archived, err := chat.Archive(sess.ID, true)
	if err != nil {
		t.Fatalf("Archive: %v", err)
	}
	if archived == nil || archived.ArchivedAt == "" {
		t.Fatalf("Archive = %+v", archived)
	}

	srvSettings, err := chat.GetT3ServerSettings()
	if err != nil || srvSettings == nil || srvSettings.IdleCompaction != "auto" {
		t.Fatalf("GetT3ServerSettings = %+v, err=%v", srvSettings, err)
	}
	updatedSettings, err := chat.UpdateT3ServerSettings(t3engine.T3ServerSettingsPatch{
		IdleCompaction: "15m",
	})
	if err != nil || updatedSettings == nil || updatedSettings.IdleCompaction != "15m" {
		t.Fatalf("UpdateT3ServerSettings = %+v, err=%v", updatedSettings, err)
	}

	report, err := chat.InspectT3MCPWiring(repo)
	if err != nil || report == nil || !report.EngineReachable || !report.FabrikDetectedByT3 {
		t.Fatalf("InspectT3MCPWiring = %+v, err=%v", report, err)
	}
	wiredReport, err := chat.EnsureT3MCPWiringTargets(repo, []string{t3engine.MCPConfigKindProjectMCPJSON})
	if err != nil || wiredReport == nil || !wiredReport.ProjectWired {
		t.Fatalf("EnsureT3MCPWiringTargets = %+v, err=%v", wiredReport, err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".mcp.json")); err != nil {
		t.Fatalf("EnsureT3MCPWiringTargets did not create .mcp.json: %v", err)
	}
	if rec.count(t3engine.EventEngineStatus) == 0 {
		t.Fatal("EnsureT3MCPWiringTargets emitted no t3-engine-status event")
	}

	settingsPath := filepath.Join(t.TempDir(), "settings.toml")
	store := settingsfile.NewStore(func() (string, error) { return settingsPath, nil })
	chat.settingsStore = store
	if _, err := store.Save(settingsfile.UserSettings{
		ChatEngine: settingsfile.ChatEngineSettings{
			BaseDir:    "/custom/t3",
			BinaryPath: "/custom/bin/t3",
		},
	}); err != nil {
		t.Fatalf("save settings: %v", err)
	}

	status, err := chat.T3EngineStatus(repo)
	if err != nil {
		t.Fatalf("T3EngineStatus: %v", err)
	}
	if status == nil || status.State != string(t3engine.StateStopped) ||
		status.ConfigBaseDir != "/custom/t3" || status.ConfigBinaryPath != "/custom/bin/t3" {
		t.Fatalf("T3EngineStatus = %+v", status)
	}
	if status.PinnedVersion != t3engine.PinnedT3Version ||
		status.ProtocolVersion != t3engine.OrchestrationProtocolVersion {
		t.Fatalf("T3EngineStatus versions = %+v", status)
	}
}

func TestChatServiceT3RequiresInstalledAndConfiguredBackend(t *testing.T) {
	chat := &ChatService{}
	if _, err := chat.ACPDiscovery(); !errors.Is(err, errT3EngineNotConfigured) {
		t.Fatalf("unconfigured ACPDiscovery err = %v, want %v", err, errT3EngineNotConfigured)
	}
	// File-only MCP wiring inspection still works when s.t3 is nil.
	repo := t.TempDir()
	report, err := chat.InspectT3MCPWiring(repo)
	if err != nil || report == nil || report.EngineReachable {
		t.Fatalf("nil-t3 InspectT3MCPWiring = %+v, err=%v", report, err)
	}
	if report.AgentServers == nil || report.GatewayServers == nil || report.StartupFailures == nil {
		t.Fatalf("InspectT3MCPWiring must return non-nil slices: %+v", report)
	}
	if _, err := chat.EnsureT3MCPWiringTargets(repo, []string{t3engine.MCPConfigKindProjectMCPJSON}); err != nil {
		t.Fatalf("nil-t3 EnsureT3MCPWiringTargets: %v", err)
	}

	missing := filepath.Join(t.TempDir(), "missing-t3-binary")
	sup := t3engine.New(t3engine.Config{BinaryPath: missing})
	backend := t3engine.NewBackend(t3engine.BackendConfig{Supervisor: sup})
	t.Cleanup(func() { _ = backend.Close() })

	rec := &t3TestEmitter{}
	chat.emit = rec
	settingsPath := filepath.Join(t.TempDir(), "settings.toml")
	chat.settingsStore = settingsfile.NewStore(func() (string, error) { return settingsPath, nil })
	chat.SetT3Backend(backend)

	if _, err := chat.Start("b1", "claude", "claude-sonnet-4", "{}"); !errors.Is(err, errT3EngineNotInstalled) {
		t.Fatalf("not-installed Start err = %v, want %v", err, errT3EngineNotInstalled)
	}
	status, err := chat.T3EngineStatus("")
	if err != nil {
		t.Fatalf("T3EngineStatus: %v", err)
	}
	if status == nil || status.State != string(t3engine.StateNotInstalled) {
		t.Fatalf("T3EngineStatus = %+v", status)
	}

	newBase := filepath.Join(t.TempDir(), "t3-base")
	if _, err := chat.UpdateT3EngineConfig(newBase, missing); err == nil {
		t.Fatal("UpdateT3EngineConfig with missing binary succeeded, want error")
	}
	saved, err := chat.settingsStore.LoadOrInit()
	if err != nil {
		t.Fatalf("load settings: %v", err)
	}
	if !reflect.DeepEqual(saved.ChatEngine, settingsfile.ChatEngineSettings{BaseDir: newBase, BinaryPath: missing}) {
		t.Fatalf("persisted ChatEngine = %+v", saved.ChatEngine)
	}
	if rec.count(t3engine.EventEngineStatus) == 0 {
		t.Fatal("UpdateT3EngineConfig emitted no t3-engine-status event")
	}
}

func TestT3EmitterEmitsHomeChangedOnFabrikExecToolEnd(t *testing.T) {
	rec := &t3TestEmitter{}
	chat := &ChatService{emit: rec}
	wrapped := chat.t3Emitter(rec)

	// Non-fabrik_exec tool_end must NOT emit HomeEventChanged.
	wrapped.Emit(t3engine.EventChatPatch, t3engine.ChatPatchEvent{
		SessionID: "sess-1",
		Event: CanvasPatchEvent{
			Kind: homeToolEndKind,
			Tool: "bash",
		},
	})
	if got := rec.count(HomeEventChanged); got != 0 {
		t.Fatalf("bash tool_end emitted %d HomeEventChanged events, want 0", got)
	}

	// Non-tool_end for fabrik_exec must NOT emit HomeEventChanged.
	wrapped.Emit(t3engine.EventChatPatch, t3engine.ChatPatchEvent{
		SessionID: "sess-1",
		Event: CanvasPatchEvent{
			Kind: "tool_start",
			Tool: "fabrik_exec",
		},
	})
	if got := rec.count(HomeEventChanged); got != 0 {
		t.Fatalf("fabrik_exec tool_start emitted %d HomeEventChanged events, want 0", got)
	}

	// tool_end for fabrik_exec MUST emit HomeEventChanged with Namespaces: ["*"].
	wrapped.Emit(t3engine.EventChatPatch, t3engine.ChatPatchEvent{
		SessionID: "sess-1",
		Event: CanvasPatchEvent{
			Kind: homeToolEndKind,
			Tool: "mcp__fabrik__fabrik_exec",
		},
	})
	if got := rec.count(HomeEventChanged); got != 1 {
		t.Fatalf("fabrik_exec tool_end emitted %d HomeEventChanged events, want 1", got)
	}
	raw, ok := rec.last(HomeEventChanged)
	if !ok {
		t.Fatal("missing HomeEventChanged payload")
	}
	ev, ok := raw.(HomeChangedEvent)
	if !ok {
		t.Fatalf("HomeEventChanged payload = %T, want HomeChangedEvent", raw)
	}
	if want := []string{"*"}; !reflect.DeepEqual(ev.Namespaces, want) {
		t.Fatalf("HomeChangedEvent.Namespaces = %v, want %v", ev.Namespaces, want)
	}
}
