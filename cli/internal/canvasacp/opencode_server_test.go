package canvasacp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeStubResponse writes a stub body in test handlers, surfacing write
// failures instead of discarding them.
func writeStubResponse(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	if _, err := w.Write([]byte(body)); err != nil {
		assert.NoError(t, err)
	}
}

func TestOpenCodeServerInteractiveQuestionAndPermission(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())

	var mu sync.Mutex
	var gotFormReply map[string]any
	var gotFormRejected bool
	var gotPermReply map[string]any
	sseReady := make(chan struct{})
	formRepliedCh := make(chan struct{})
	permRepliedCh := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/session":
			w.Header().Set("Content-Type", "application/json")
			writeStubResponse(t, w, `{"data":{"id":"oc-sess-1"}}`)

		case r.Method == http.MethodGet && r.URL.Path == "/api/event":
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, ok := w.(http.Flusher)
			if !ok {
				t.Fatal("expected flusher")
			}
			w.WriteHeader(http.StatusOK)
			flusher.Flush()
			close(sseReady)

			<-r.Context().Done()

		case r.Method == http.MethodPost && r.URL.Path == "/api/session/oc-sess-1/prompt":
			w.Header().Set("Content-Type", "application/json")
			writeStubResponse(t, w, `{"data":{"id":"msg-1"}}`)

		case r.Method == http.MethodPost && r.URL.Path == "/api/session/oc-sess-1/form/form-1/reply":
			var body map[string]any
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			mu.Lock()
			gotFormReply = body
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
			close(formRepliedCh)

		case r.Method == http.MethodDelete && r.URL.Path == "/api/session/oc-sess-1/form/form-2":
			mu.Lock()
			gotFormRejected = true
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodPost && r.URL.Path == "/api/session/oc-sess-1/permission/perm-1/reply":
			var body map[string]any
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			mu.Lock()
			gotPermReply = body
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
			close(permRepliedCh)

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Test SSE parser + interactive replies directly against client.
	client := newOpenCodeServerClient(srv.URL, "secret")
	ctx := context.Background()

	sid, err := client.createSession(ctx,
		parseOpenCodeModelRef("anthropic/claude-sonnet-4", AdapterOptions{}, "medium"), "canvas", t.TempDir())
	if err != nil {
		t.Fatalf("createSession: %v", err)
	}
	if sid != "oc-sess-1" {
		t.Fatalf("expected oc-sess-1, got %q", sid)
	}

	// Register client in adapter to verify InteractiveProvider methods.
	adapter := NewOpenCodeAdapter(nil)
	h, err := adapter.StartSession(ctx, "board-1", "anthropic/claude-sonnet-4", nil)
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	h.ProviderSessionID = sid
	workDir := t.TempDir()
	adapter.mu.Lock()
	s := adapter.sessions[h.ID]
	s.ProviderSessionID = sid
	adapter.sessions[h.ID] = s
	adapter.sessionWork[h.ID] = workDir
	adapter.servers[workDir] = client
	adapter.mu.Unlock()

	if err := adapter.ReplyQuestion(ctx, h, "form-1", map[string]any{"choice": "yes"}); err != nil {
		t.Fatalf("ReplyQuestion: %v", err)
	}
	<-formRepliedCh
	if err := adapter.RejectQuestion(ctx, h, "form-2"); err != nil {
		t.Fatalf("RejectQuestion: %v", err)
	}
	if err := adapter.ReplyPermission(ctx, h, "perm-1", "once", ""); err != nil {
		t.Fatalf("ReplyPermission: %v", err)
	}
	<-permRepliedCh

	mu.Lock()
	defer mu.Unlock()
	ans, ok := gotFormReply["answer"].(map[string]any)
	if !ok || ans["choice"] != "yes" {
		t.Fatalf("unexpected form reply: %#v", gotFormReply)
	}
	if !gotFormRejected {
		t.Fatal("expected form-2 rejection")
	}
	if gotPermReply["decision"] != "once" {
		t.Fatalf("unexpected perm reply: %#v", gotPermReply)
	}
	_ = sseReady
}

func TestHandleOpenCodeSSEDataEvents(t *testing.T) {
	state := newOpenCodeSSEState("s1")
	var events []PatchEvent
	emit := func(ev PatchEvent) error {
		events = append(events, ev)
		return nil
	}

	lines := []string{
		`{"type":"session.reasoning.delta","data":{"sessionID":"s1","delta":"thinking..."}}`,
		`{"type":"session.tool.input.started","data":{"sessionID":"s1","id":"t1","name":"question"}}`,
		`{"type":"form.created","data":{"form":{"id":"f1","sessionID":"s1","title":"Pick mode",` +
			`"fields":[{"key":"mode","title":"Mode","type":"string","required":true,` +
			`"options":[{"value":"fast","label":"Fast"}]}]}}}`,
		`{"type":"form.replied","data":{"id":"f1","sessionID":"s1","answer":{"mode":"fast"}}}`,
		`{"type":"permission.asked","data":{"id":"p1","sessionID":"s1","action":"bash",` +
			`"resources":["go test"],"message":"Run tests?"}}`,
		`{"type":"permission.replied","data":{"sessionID":"s1","requestID":"p1","reply":"once"}}`,
		`{"type":"session.tool.success","data":{"sessionID":"s1","id":"t1"}}`,
		`{"type":"session.text.delta","data":{"sessionID":"s1","delta":"All set!"}}`,
		`{"type":"session.execution.succeeded","data":{"sessionID":"s1"}}`,
	}

	var done bool
	for i, raw := range lines {
		var err error
		done, err = handleOpenCodeSSEData([]byte(raw), "s1", true, state, emit)
		if err != nil {
			t.Fatalf("line %d error: %v", i, err)
		}
	}
	if !done {
		t.Fatal("expected done=true on session.execution.succeeded")
	}
	if len(events) != 8 {
		t.Fatalf("expected 8 events, got %d: %#v", len(events), events)
	}
	if events[2].Kind != EventKindQuestion || events[2].Question == nil || events[2].Question.ID != "f1" {
		t.Fatalf("expected question event, got %#v", events[2])
	}
	if events[2].Question.Fields[0].Options[0].Value != "fast" {
		t.Fatalf("expected option fast, got %#v", events[2].Question)
	}
	if events[4].Kind != EventKindPermission || events[4].Permission == nil || events[4].Permission.Action != "bash" {
		t.Fatalf("expected permission event, got %#v", events[4])
	}
	if events[7].Kind != EventKindText || events[7].Reply != "All set!" {
		t.Fatalf("expected text event, got %#v", events[7])
	}

	// Verify SSE streaming end-to-end with a real SSE response.
	sseSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/event":
			w.Header().Set("Content-Type", "text/event-stream")
			for _, line := range lines {
				writeStubResponse(t, w, fmt.Sprintf("data: %s\n\n", line))
			}
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/prompt"):
			w.Header().Set("Content-Type", "application/json")
			writeStubResponse(t, w, `{"data":{"id":"m1"}}`)
		}
	}))
	defer sseSrv.Close()

	c := newOpenCodeServerClient(sseSrv.URL, "")
	var streamed []PatchEvent
	if err := c.sendPromptAndStream(context.Background(), "s1", "hello", true, func(ev PatchEvent) error {
		streamed = append(streamed, ev)
		return nil
	}); err != nil {
		t.Fatalf("sendPromptAndStream: %v", err)
	}
	if len(streamed) != 8 {
		t.Fatalf("expected 8 streamed events, got %d", len(streamed))
	}
}

func TestOpenCodeSendViaServerSkipsUnchangedAgentAndModel(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())

	var mu sync.Mutex
	var agentPosts int
	var modelPosts int
	var postedAgents []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/session":
			w.Header().Set("Content-Type", "application/json")
			writeStubResponse(t, w, `{"data":{"id":"oc-sess-cache"}}`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/session/oc-sess-cache/agent":
			var body struct {
				Agent string `json:"agent"`
			}
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			mu.Lock()
			agentPosts++
			postedAgents = append(postedAgents, body.Agent)
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/api/session/oc-sess-cache/model":
			mu.Lock()
			modelPosts++
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/api/event":
			w.Header().Set("Content-Type", "text/event-stream")
			writeStubResponse(t, w,
				"data: {\"type\":\"session.text.delta\",\"data\":{\"sessionID\":\"oc-sess-cache\",\"delta\":\"ok\"}}\n\n")
			writeStubResponse(t, w,
				"data: {\"type\":\"session.execution.succeeded\",\"data\":{\"sessionID\":\"oc-sess-cache\"}}\n\n")
		case r.Method == http.MethodPost && r.URL.Path == "/api/session/oc-sess-cache/prompt":
			w.Header().Set("Content-Type", "application/json")
			writeStubResponse(t, w, `{"data":{"id":"m1"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	adapter := NewOpenCodeAdapter(nil)
	h, err := adapter.StartSession(ctx, "board-1", "anthropic/claude-sonnet-4", nil)
	require.NoError(t, err)
	h.Agent = "canvas"
	h.AccessMode = "full"

	workDir := t.TempDir()
	client := newOpenCodeServerClient(srv.URL, "")
	adapter.mu.Lock()
	adapter.servers[workDir] = client
	adapter.mu.Unlock()

	noopEmit := func(PatchEvent) error { return nil }
	// Turn 1: createSession sets agent + model.
	require.NoError(t, adapter.sendViaServer(ctx, openCodeServerSendRequest{
		handle: h, cfgDir: t.TempDir(), workDir: workDir, userMsg: "turn 1", emit: noopEmit,
	}))
	h.ProviderSessionID = "oc-sess-cache"
	// Turn 2: same agent/access/model -> 0 update calls.
	require.NoError(t, adapter.sendViaServer(ctx, openCodeServerSendRequest{
		handle: h, cfgDir: t.TempDir(), workDir: workDir, userMsg: "turn 2", emit: noopEmit,
	}))

	mu.Lock()
	assert.Equal(t, 0, agentPosts, "unchanged agent must skip /agent POST")
	assert.Equal(t, 0, modelPosts, "unchanged model must skip /model POST")
	mu.Unlock()

	// Turn 3: primary Canvas agent switched to architect -> sends /agent architect, still skips /model.
	h.Agent = "architect"
	require.NoError(t, adapter.sendViaServer(ctx, openCodeServerSendRequest{
		handle: h, cfgDir: t.TempDir(), workDir: workDir, userMsg: "turn 3", emit: noopEmit,
	}))

	mu.Lock()
	assert.Equal(t, 1, agentPosts)
	assert.Equal(t, []string{"architect"}, postedAgents)
	assert.Equal(t, 0, modelPosts)
	mu.Unlock()
}

func TestHandleOpenCodeSSEAsyncSubagent(t *testing.T) {
	state := newOpenCodeSSEState("parent")
	var events []PatchEvent
	emit := func(ev PatchEvent) error {
		events = append(events, ev)
		return nil
	}

	child := "ses_child_1"
	lines := []string{
		`{"type":"session.tool.input.started","data":{"sessionID":"parent","id":"d1","name":"subagent"}}`,
		`{"type":"session.tool.called","data":{"sessionID":"parent","id":"d1","input":{"agent":"canvas-writer"}}}`,
		`{"type":"session.tool.success","data":{"sessionID":"parent","id":"d1",` +
			`"output":"The subagent is working in the background (sessionID: ` + child + `)"}}`,
		`{"type":"session.idle","data":{"sessionID":"parent"}}`,
		`{"type":"session.created","data":{"sessionID":"` + child + `","parentID":"parent"}}`,
		`{"type":"session.tool.input.started","data":{"sessionID":"` + child + `","id":"e1","name":"execute"}}`,
		`{"type":"session.tool.called","data":{"sessionID":"` + child + `","id":"e1",` +
			`"input":"tools.fabrik.canvas_patch({\"ops\":[]})"}}`,
		`{"type":"session.tool.success","data":{"sessionID":"` + child + `","id":"e1","output":"ok"}}`,
		`{"type":"session.idle","data":{"sessionID":"` + child + `"}}`,
		`{"type":"session.text.delta","data":{"sessionID":"parent","delta":"Writer finished."}}`,
		`{"type":"session.idle","data":{"sessionID":"parent"}}`,
	}

	var done bool
	for i, raw := range lines {
		var err error
		done, err = handleOpenCodeSSEData([]byte(raw), "parent", false, state, emit)
		if err != nil {
			t.Fatalf("line %d: %v", i, err)
		}
	}
	if !done {
		t.Fatal("expected stream done after parent idle following child work")
	}
	var dirty bool
	for _, ev := range events {
		if ev.BoardDirty {
			dirty = true
		}
	}
	assert.True(t, dirty, "child execute canvas_patch should mark board dirty")
}

func TestExtractAsyncChildSessionID(t *testing.T) {
	assert.Equal(t, "ses_abc", extractAsyncChildSessionID("background (sessionID: ses_abc)"))
}

func TestOpenCodeAccessModeAndTimeoutOptions(t *testing.T) {
	roArgs := openCodeRunArgsWithOptions(SessionHandle{
		BoardID: "b1", Model: "m1", Agent: "canvas", AccessMode: "read-only",
	}, AdapterOptions{}, "inspect")
	assert.NotContains(t, roArgs, "--auto")
	// Access no longer rewrites the role; the read-only guard is stated instead.
	assert.Contains(t, strings.Join(roArgs, " "), "Access is read-only for this session")
	assert.Contains(t, roArgs, "canvas")

	askArgs := openCodeRunArgsWithOptions(SessionHandle{
		BoardID: "b1", Model: "m1", Agent: "build", AccessMode: "ask",
	}, AdapterOptions{}, "edit")
	assert.NotContains(t, askArgs, "--auto")

	fullArgs := openCodeRunArgsWithOptions(SessionHandle{
		BoardID: "b1", Model: "m1", Agent: "build", AccessMode: "full",
	}, AdapterOptions{}, "edit")
	assert.Contains(t, fullArgs, "--auto")

	assert.Equal(t, 42*time.Second, sendTimeoutForWithOptions("canvas", AdapterOptions{TimeoutSeconds: 42}))
	assert.Equal(t, agentSendTimeout, sendTimeoutForWithOptions("canvas", AdapterOptions{}))
}

func TestOpenCodeSSEParentIdleGraceTimeoutExitsCleanly(t *testing.T) {
	prevGrace := openCodeAsyncParentGrace
	openCodeAsyncParentGrace = 40 * time.Millisecond
	t.Cleanup(func() { openCodeAsyncParentGrace = prevGrace })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/event":
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, ok := w.(http.Flusher)
			writeStubResponse(t, w, "data: {\"type\":\"session.tool.input.started\","+
				"\"data\":{\"sessionID\":\"parent\",\"id\":\"d1\",\"name\":\"subagent\"}}\n\n")
			writeStubResponse(t, w, "data: {\"type\":\"session.tool.success\","+
				"\"data\":{\"sessionID\":\"parent\",\"id\":\"d1\",\"output\":\"sessionID: ses_kid\"}}\n\n")
			writeStubResponse(t, w, "data: {\"type\":\"session.created\","+
				"\"data\":{\"sessionID\":\"ses_kid\",\"parentID\":\"parent\"}}\n\n")
			writeStubResponse(t, w, "data: {\"type\":\"session.idle\",\"data\":{\"sessionID\":\"ses_kid\"}}\n\n")
			if ok {
				flusher.Flush()
			}
			// Keep connection open silently to simulate parent never emitting another idle event.
			<-r.Context().Done()
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/prompt"):
			w.Header().Set("Content-Type", "application/json")
			writeStubResponse(t, w, `{"data":{"id":"m1"}}`)
		}
	}))
	defer srv.Close()

	c := newOpenCodeServerClient(srv.URL, "")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := c.sendPromptAndStream(ctx, "parent", "hello", false, func(PatchEvent) error { return nil })
	require.NoError(t, err)
}
