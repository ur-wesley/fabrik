package canvasacp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

type openCodeCompactionStub struct {
	mu              sync.Mutex
	sourceMsgs      string
	forkMsgs        string
	forkBody        map[string]any
	summarizedID    string
	deletedID       string
	forks           int
	summarizeStatus int
	onForkSummarize func()
}

func (s *openCodeCompactionStub) setSourceMessages(body string) {
	s.mu.Lock()
	s.sourceMsgs = body
	s.mu.Unlock()
}

func newOpenCodeCompactionStubServer(t *testing.T, stub *openCodeCompactionStub) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stub.mu.Lock()
		defer stub.mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/session/src-1/message":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(stub.sourceMsgs))
		case r.Method == http.MethodGet && r.URL.Path == "/api/session/fork-1/message":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(stub.forkMsgs))
		case r.Method == http.MethodPost && r.URL.Path == "/api/session/src-1/fork":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			stub.forkBody = body
			stub.forks++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"id":"fork-1"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/session/fork-1/summarize":
			if stub.onForkSummarize != nil {
				stub.onForkSummarize()
			}
			if stub.summarizeStatus != 0 {
				w.WriteHeader(stub.summarizeStatus)
				return
			}
			stub.summarizedID = "fork-1"
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/api/session/src-1/summarize":
			stub.summarizedID = "src-1"
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/session/"):
			stub.deletedID = strings.TrimPrefix(r.URL.Path, "/api/session/")
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
}

func newOpenCodeCompactAdapter(
	t *testing.T, srvURL string,
) (*OpenCodeAdapter, SessionHandle, *openCodeServerClient) {
	t.Helper()
	client := newOpenCodeServerClient(srvURL, "")
	adapter := NewOpenCodeAdapter(nil)
	ctx := context.Background()
	h, err := adapter.StartSession(ctx, "board-1", "anthropic/claude-sonnet-4", nil)
	require.NoError(t, err)
	h.ProviderSessionID = "src-1"
	workDir := t.TempDir()
	adapter.mu.Lock()
	stored := adapter.sessions[h.ID]
	stored.ProviderSessionID = "src-1"
	adapter.sessions[h.ID] = stored
	adapter.sessionWork[h.ID] = workDir
	adapter.servers[workDir] = client
	adapter.mu.Unlock()
	return adapter, h, client
}

const openCodeSourceMessages = `[
 {"info":{"id":"m1","role":"user","time":{"created":1}}},
 {"info":{"id":"m2","role":"assistant","time":{"created":2,"completed":3},` +
	`"tokens":{"input":1000,"output":50,"cache":{"read":20000,"write":5000}}}},
 {"info":{"id":"m3","role":"assistant","time":{"created":4}}}
]`

func TestOpenCodePrepareCompaction(t *testing.T) {
	stub := &openCodeCompactionStub{
		sourceMsgs: openCodeSourceMessages,
		forkMsgs: `{"data":[{"info":{"id":"f1","role":"assistant",` +
			`"time":{"created":10,"completed":11},"tokens":{"input":300,"output":20}}}]}`,
	}
	srv := newOpenCodeCompactionStubServer(t, stub)
	defer srv.Close()
	adapter, h, client := newOpenCodeCompactAdapter(t, srv.URL)
	require.NotNil(t, client)

	prepared, err := adapter.PrepareCompaction(context.Background(), h)
	require.NoError(t, err)
	require.NotNil(t, prepared)
	assert.Equal(t, "fork-1", prepared.NativeThreadID)
	assert.Equal(t, "src-1", prepared.SourceNativeThreadID)
	assert.Equal(t, "m2", prepared.CutPoint, "in-flight assistant message m3 must be skipped")
	assert.Equal(t, 26_000, prepared.TokensAtCut)
	assert.Equal(t, 300, prepared.AfterTokenCount)

	stub.mu.Lock()
	defer stub.mu.Unlock()
	assert.Equal(t, 1, stub.forks)
	assert.Equal(t, "m2", stub.forkBody["messageID"])
	assert.Equal(t, "fork-1", stub.summarizedID)
}

func TestOpenCodePrepareCompactionNoCompletedMessages(t *testing.T) {
	stub := &openCodeCompactionStub{
		sourceMsgs: `[{"info":{"id":"m1","role":"assistant","time":{"created":1}}}]`,
	}
	srv := newOpenCodeCompactionStubServer(t, stub)
	defer srv.Close()
	adapter, h, _ := newOpenCodeCompactAdapter(t, srv.URL)
	prepared, err := adapter.PrepareCompaction(context.Background(), h)
	require.NoError(t, err)
	assert.Nil(t, prepared)
	stub.mu.Lock()
	assert.Zero(t, stub.forks)
	stub.mu.Unlock()
}

func TestOpenCodePrepareCompactionCleansUpForkAfterContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stub := &openCodeCompactionStub{
		sourceMsgs:      openCodeSourceMessages,
		summarizeStatus: http.StatusInternalServerError,
		onForkSummarize: cancel,
	}
	srv := newOpenCodeCompactionStubServer(t, stub)
	defer srv.Close()
	adapter, h, _ := newOpenCodeCompactAdapter(t, srv.URL)

	prepared, err := adapter.PrepareCompaction(ctx, h)
	require.Error(t, err)
	assert.Nil(t, prepared)

	stub.mu.Lock()
	defer stub.mu.Unlock()
	assert.Equal(t, "fork-1", stub.deletedID,
		"cleanup must use a non-cancelled context so the forked session is deleted")
}

func TestOpenCodeApplyPreparedCompactionChecksCutPoint(t *testing.T) {
	stub := &openCodeCompactionStub{sourceMsgs: openCodeSourceMessages}
	srv := newOpenCodeCompactionStubServer(t, stub)
	defer srv.Close()
	adapter, h, _ := newOpenCodeCompactAdapter(t, srv.URL)
	prepared := PreparedCompaction{
		NativeThreadID: "fork-1", SourceNativeThreadID: "src-1", CutPoint: "m2",
	}

	// Source advanced to m3 (in-flight): applying would lose work.
	got, err := adapter.ApplyPreparedCompaction(context.Background(), h, prepared)
	require.NoError(t, err)
	assert.Equal(t, "", got)
	adapter.mu.Lock()
	assert.Equal(t, "src-1", adapter.sessions[h.ID].ProviderSessionID)
	adapter.mu.Unlock()

	// Source still at m2: apply switches to the fork.
	stub.setSourceMessages(`[{"info":{"id":"m1","role":"user","time":{"created":1}}},` +
		`{"info":{"id":"m2","role":"assistant","time":{"created":2,"completed":3}}}]`)
	got, err = adapter.ApplyPreparedCompaction(context.Background(), h, prepared)
	require.NoError(t, err)
	assert.Equal(t, "fork-1", got)
	adapter.mu.Lock()
	assert.Equal(t, "fork-1", adapter.sessions[h.ID].ProviderSessionID)
	adapter.mu.Unlock()
}

func TestOpenCodeDiscardPreparedCompaction(t *testing.T) {
	stub := &openCodeCompactionStub{sourceMsgs: openCodeSourceMessages}
	srv := newOpenCodeCompactionStubServer(t, stub)
	defer srv.Close()
	adapter, h, _ := newOpenCodeCompactAdapter(t, srv.URL)
	require.NoError(t, adapter.DiscardPreparedCompaction(context.Background(), h,
		PreparedCompaction{NativeThreadID: "fork-1"}))
	stub.mu.Lock()
	assert.Equal(t, "fork-1", stub.deletedID)
	stub.mu.Unlock()
}

func TestOpenCodeCompactionThreshold(t *testing.T) {
	adapter := NewOpenCodeAdapter(nil)
	h := SessionHandle{ID: "s1", Provider: ProviderOpenCode, Model: "anthropic/claude-sonnet-4"}
	assert.Equal(t, 170_000, adapter.CompactionThreshold(h))
	unknown := SessionHandle{ID: "s2", Provider: ProviderOpenCode, Model: "mystery/model"}
	assert.Equal(t, 128_000*85/100, adapter.CompactionThreshold(unknown))
}

func TestOpenCodeCompactWithInstructionsEmptyUsesSummarize(t *testing.T) {
	stub := &openCodeCompactionStub{sourceMsgs: openCodeSourceMessages}
	srv := newOpenCodeCompactionStubServer(t, stub)
	defer srv.Close()
	adapter, h, _ := newOpenCodeCompactAdapter(t, srv.URL)
	require.NoError(t, adapter.CompactWithInstructions(context.Background(), h, "   "))
	stub.mu.Lock()
	assert.Equal(t, "src-1", stub.summarizedID)
	stub.mu.Unlock()
}

func TestOpenCodeCompactWithInstructionsSendsPrompt(t *testing.T) {
	canvasTestHome(t)
	ctx := context.Background()
	handle := SessionHandle{
		ID: "sess-1", Provider: ProviderOpenCode, BoardID: "b", Model: "m1",
		ProviderSessionID: "src-1",
	}
	f := &exec.Fake{Path: map[string]bool{"opencode": true}}
	wantArgs := openCodeRunArgsWithOptions(handle, AdapterOptions{}, "/compact focus on tests")
	f.Outputs = map[string]string{
		fakeCmdKey("opencode", wantArgs): "{\"reply\":\"done\"}\n",
	}
	a := NewOpenCodeAdapter(f)
	a.sessions[handle.ID] = handle
	require.NoError(t, a.CompactWithInstructions(ctx, handle, "focus on tests"))
	require.Len(t, f.Calls, 1)
	assert.Contains(t, f.Calls[0], "/compact focus on tests")
}

func TestOpenCodeCompactWithInstructionsErrorDrainsStream(t *testing.T) {
	canvasTestHome(t)
	handle := SessionHandle{
		ID: "sess-err", Provider: ProviderOpenCode, BoardID: "b", Model: "m1",
		ProviderSessionID: "src-1",
	}
	f := &exec.Fake{Path: map[string]bool{"opencode": true}}
	wantArgs := openCodeRunArgsWithOptions(handle, AdapterOptions{}, "/compact boom")
	streamOut := `{"type":"error","error":{"message":"boom"}}` + "\n" +
		`{"type":"text","part":{"type":"text","text":"late"}}` + "\n"
	f.Outputs = map[string]string{fakeCmdKey("opencode", wantArgs): streamOut}
	a := NewOpenCodeAdapter(f)
	a.sessions[handle.ID] = handle
	err := a.CompactWithInstructions(context.Background(), handle, "boom")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "boom")
	require.Eventually(t, func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.active[handle.ID] == nil
	}, 2*time.Second, 5*time.Millisecond,
		"compact must cancel and drain the stream so the sender releases the turn")
}

func TestOpenCodeServerForkListDeleteMethods(t *testing.T) {
	stub := &openCodeCompactionStub{
		sourceMsgs: openCodeSourceMessages,
		forkMsgs:   `[{"info":{"id":"f1","role":"assistant","time":{"created":10,"completed":11}}}]`,
	}
	srv := newOpenCodeCompactionStubServer(t, stub)
	defer srv.Close()
	client := newOpenCodeServerClient(srv.URL, "")
	ctx := context.Background()
	msgs, err := client.listSessionMessages(ctx, "src-1")
	require.NoError(t, err)
	require.Len(t, msgs, 3)
	assert.Equal(t, "m2", latestCompletedOpenCodeMessageID(msgs))
	assert.Equal(t, "m3", latestOpenCodeMessageID(msgs))

	forkID, err := client.forkSession(ctx, "src-1", "m2")
	require.NoError(t, err)
	assert.Equal(t, "fork-1", forkID)
	require.NoError(t, client.deleteSession(ctx, "fork-1"))
	stub.mu.Lock()
	assert.Equal(t, "fork-1", stub.deletedID)
	assert.Equal(t, "m2", stub.forkBody["messageID"])
	stub.mu.Unlock()
}
