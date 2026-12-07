package canvasacp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenCodePromptPostsResolvedAgent(t *testing.T) {
	var promptBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/event":
			w.Header().Set("Content-Type", "text/event-stream")
			writeStubResponse(t, w, "data: {\"type\":\"session.text.delta\","+
				"\"data\":{\"sessionID\":\"s1\",\"delta\":\"ok\"}}\n\n")
			writeStubResponse(t, w, "data: {\"type\":\"session.execution.succeeded\","+
				"\"data\":{\"sessionID\":\"s1\"}}\n\n")
		case r.Method == http.MethodPost && r.URL.Path == "/api/session/s1/prompt":
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&promptBody))
			w.Header().Set("Content-Type", "application/json")
			writeStubResponse(t, w, `{"data":{"id":"m1"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := newOpenCodeServerClient(srv.URL, "")
	err := c.sendPromptAndStreamWithParts(context.Background(), openCodePromptRequest{
		sessionID: "s1",
		text:      "hello",
		agent:     "build",
		emit:      func(PatchEvent) error { return nil },
	})
	require.NoError(t, err)
	assert.Equal(t, "build", promptBody["agent"])
	assert.Equal(t, "hello", promptBody["text"])
}

func TestOpenCodeAgentSwitchErrorIsNotCached(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/session/oc-sess/agent":
			http.Error(w, "agent switch failed", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	adapter := NewOpenCodeAdapter(nil)
	h, err := adapter.StartSession(ctx, "board-1", "anthropic/claude-sonnet-4", nil)
	require.NoError(t, err)
	h.ProviderSessionID = "oc-sess"
	h.Agent = "architect"
	h.AccessMode = "full"

	workDir := t.TempDir()
	client := newOpenCodeServerClient(srv.URL, "")
	adapter.mu.Lock()
	adapter.servers[workDir] = client
	adapter.sessionState[h.ID] = openCodeSessionState{lastAgent: "general"}
	adapter.mu.Unlock()

	err = adapter.sendViaServer(ctx, openCodeServerSendRequest{
		handle: h, cfgDir: t.TempDir(), workDir: workDir, userMsg: "hi",
		emit: func(PatchEvent) error { return nil },
	})
	require.Error(t, err)

	adapter.mu.Lock()
	state := adapter.sessionState[h.ID]
	adapter.mu.Unlock()
	assert.Equal(t, "general", state.lastAgent, "failed switch must not be cached")
}
