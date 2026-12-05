package flowtrigger

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
)

func TestWebhookVerificationAndManagerDispatch(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ctx := context.Background()

	def := flowcatalog.PresetDefinition{
		ID:      "flow-hook-test",
		Slug:    "hook-test",
		Title:   "Hook Test",
		Enabled: true,
		Nodes: []flowcatalog.PresetNode{
			{
				ID:     "n_wh",
				Kind:   "trigger.webhook_event",
				Title:  "Webhook",
				Config: map[string]any{"path": "/hooks/deploy", "secret": "s3cr3t", "methods": []string{"POST"}},
			},
			{
				ID:     "n_ev",
				Kind:   "trigger.fabrik_event",
				Title:  "Issue Ready",
				Config: map[string]any{"events": []string{"issue.ready"}},
			},
		},
	}
	_, err := canvasstore.SaveWorkflow(ctx, canvasstore.WorkflowSaveInput{
		Slug:       def.Slug,
		Title:      def.Title,
		Scope:      canvasstore.WorkflowScopeGlobal,
		Definition: def,
	})
	require.NoError(t, err)

	var mu sync.Mutex
	var launched []TriggerLaunchRequest
	mgr := NewManager(ManagerConfig{
		Host:       "test",
		Port:       0,
		DaemonPath: t.TempDir() + "/flow-daemon.json",
		Launcher: func(_ context.Context, req TriggerLaunchRequest) (string, error) {
			mu.Lock()
			launched = append(launched, req)
			mu.Unlock()
			return "wr-test-1", nil
		},
	})
	require.NoError(t, mgr.Start(ctx))
	defer mgr.Stop()

	st := mgr.Status(ctx, "")
	require.True(t, st.Running)
	require.Greater(t, st.Port, 0)
	require.Equal(t, 2, st.ArmedCount)

	body := []byte(`{"env":"prod"}`)
	// Unauthorized without secret
	req0, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("http://127.0.0.1:%d/hooks/deploy", st.Port), bytes.NewReader(body))
	require.NoError(t, err)
	req0.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req0)
	require.NoError(t, err)
	_ = resp.Body.Close() //nolint:errcheck // test cleanup.
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	// Valid HMAC signature
	mac := hmac.New(sha256.New, []byte("s3cr3t"))
	_, _ = mac.Write(body)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("http://127.0.0.1:%d/hooks/deploy", st.Port), bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Signature-256", sig)
	resp2, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp2.Body.Close() }() //nolint:errcheck // test cleanup.
	require.Equal(t, http.StatusAccepted, resp2.StatusCode)

	var out struct {
		Runs []struct {
			RunID string `json:"run_id"`
		} `json:"runs"`
		OK bool `json:"ok"`
	}
	require.NoError(t, json.NewDecoder(resp2.Body).Decode(&out))
	require.True(t, out.OK)
	require.Len(t, out.Runs, 1)
	require.Equal(t, "wr-test-1", out.Runs[0].RunID)

	// Fabrik event bus triggers armed trigger.fabrik_event
	DefaultBus().Publish(ctx, FabrikEvent{Name: "issue.ready", IssueID: "f-42"})
	mu.Lock()
	require.Len(t, launched, 2)
	require.Equal(t, "trigger.fabrik_event", launched[1].TriggerKind)
	require.Equal(t, "f-42", launched[1].IssueID)
	mu.Unlock()
}
