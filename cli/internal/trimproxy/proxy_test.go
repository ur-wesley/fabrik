package trimproxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func makeLargeLogPayload() string {
	var sb strings.Builder
	for i := 1; i <= 120; i++ {
		if i == 77 {
			sb.WriteString("ERROR: database connection refused on port 5432 in internal/store/db.go\n")
			continue
		}
		fmt.Fprintf(&sb, "2026-11-30T10:00:%02dZ INFO worker heartbeat ok processed=120 queue=0\n", i%60)
	}
	return sb.String()
}

func TestManagerLifecycleAndProxyRewrite(t *testing.T) {
	var seenBody map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read upstream body: %v", err)
			return
		}
		if err := json.Unmarshal(raw, &seenBody); err != nil {
			t.Errorf("unmarshal upstream body: %v", err)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if _, err := w.Write([]byte("data: {\"ok\":true}\n\n")); err != nil {
			t.Errorf("write upstream response: %v", err)
			return
		}
	}))
	defer upstream.Close()

	mgr := NewManager()
	if err := mgr.Apply(Config{
		InEnabled:  true,
		InMode:     "smart_max",
		OutEnabled: true,
		OutMode:    "full",
	}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	defer func() {
		if err := mgr.Stop(); err != nil {
			t.Logf("stop proxy: %v", err)
		}
	}()

	st := mgr.Status()
	if !st.Running || st.BaseURL == "" {
		t.Fatalf("expected proxy running, got %+v", st)
	}

	logBody := makeLargeLogPayload()
	reqPayload := map[string]any{
		"model": "claude-sonnet-4-5",
		"messages": []any{
			map[string]any{
				"role": "user",
				"content": []any{
					map[string]any{
						"type":        "tool_result",
						"tool_use_id": "tool_1",
						"content":     logBody,
					},
					map[string]any{
						"type": "text",
						"text": "Why did internal/store/db.go fail with database connection refused?",
					},
				},
			},
		},
	}
	rawReq, err := json.Marshal(reqPayload)
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		st.BaseURL+"/v1/messages",
		strings.NewReader(string(rawReq)),
	)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Fabrik-Upstream", upstream.URL)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("proxy request failed: %v", err)
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			t.Logf("close response body: %v", cerr)
		}
	}()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	if !strings.Contains(string(body), `"ok":true`) {
		t.Fatalf("unexpected upstream response: %q", string(body))
	}

	sys, ok := seenBody["system"].(string)
	require.True(t, ok, "expected system to be a string")
	if !strings.Contains(sys, "[fabrik-caveman-out:full]") {
		t.Fatalf("expected caveman system directive, got %q", sys)
	}

	msgs, ok := seenBody["messages"].([]any)
	require.True(t, ok, "expected messages to be an array")
	require.NotEmpty(t, msgs)
	firstMsg, ok := msgs[0].(map[string]any)
	require.True(t, ok, "expected message to be an object")
	blocks, ok := firstMsg["content"].([]any)
	require.True(t, ok, "expected content to be an array")
	require.NotEmpty(t, blocks)
	firstBlock, ok := blocks[0].(map[string]any)
	require.True(t, ok, "expected block to be an object")
	trimmedText, ok := firstBlock["content"].(string)
	require.True(t, ok, "expected block content to be a string")
	if len(trimmedText) >= len(logBody) {
		t.Fatalf("expected trimmed tool_result smaller than %d, got %d", len(logBody), len(trimmedText))
	}
	if !strings.Contains(trimmedText, "database connection refused on port 5432") {
		t.Fatalf("expected key error line preserved, got %q", trimmedText)
	}

	after := mgr.Status()
	if after.TrimmedCalls != 1 || after.SavedLines <= 0 {
		t.Fatalf("expected stats updated, got %+v", after)
	}

	if err := mgr.Apply(Config{InEnabled: false, OutEnabled: false}); err != nil {
		t.Fatalf("Apply off: %v", err)
	}
	if mgr.Status().Running {
		t.Fatalf("expected proxy stopped when both toggles are off")
	}
}
