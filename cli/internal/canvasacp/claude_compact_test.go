package canvasacp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

type claudeEnvCaptureRunner struct {
	exec.Fake
	envs [][]string
}

func (r *claudeEnvCaptureRunner) RunStreamEnv(
	ctx context.Context,
	dir string,
	env []string,
	name string,
	onChunk func(string) error,
	args ...string,
) (string, error) {
	r.envs = append(r.envs, append([]string(nil), env...))
	return r.Fake.RunStreamEnv(ctx, dir, env, name, onChunk, args...)
}

func claudeCompactStream() string {
	return strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"cl-sid-99","model":"claude-sonnet-4-6"}`,
		`{"type":"system","subtype":"status","status":"compacting","session_id":"cl-sid-99"}`,
		`{"type":"system","subtype":"compact_boundary","session_id":"cl-sid-99",` +
			`"compact_metadata":{"trigger":"auto","pre_tokens":185000}}`,
		`{"type":"result","subtype":"success","session_id":"cl-sid-99","is_error":false,"result":"",` +
			`"usage":{"input_tokens":100,"output_tokens":20}}`,
	}, "\n") + "\n"
}

func newClaudeCompactFixture(
	t *testing.T, streamOut string, opts AdapterOptions,
) (*ClaudeAdapter, SessionHandle, *claudeEnvCaptureRunner, string) {
	t.Helper()
	canvasTestHome(t)
	ctx := context.Background()
	repo := t.TempDir()
	h := SessionHandle{
		ID:                "claude-1",
		Provider:          ProviderClaude,
		BoardID:           "board-1",
		Model:             "sonnet",
		Agent:             "general",
		AccessMode:        "full",
		RepoPath:          repo,
		ProviderSessionID: "cl-sid-99",
	}
	dir, _, err := MaterializeRuntime(ctx, ProviderClaude, h.BoardID, h.RepoPath)
	require.NoError(t, err)
	wantArgs := claudeRunArgsWithOptions(h, opts, "/compact", dir, false)
	r := &claudeEnvCaptureRunner{Fake: exec.Fake{
		Path:    map[string]bool{"claude": true},
		Outputs: map[string]string{fakeCmdKey("claude", wantArgs): streamOut},
	}}
	a := NewClaudeAdapterWithOptions(r, opts)
	a.sessions[h.ID] = h
	return a, h, r, repo
}

func TestClaudeCompactSendsRawSlashOnResumedSession(t *testing.T) {
	h := SessionHandle{
		ID:                "claude-1",
		Provider:          ProviderClaude,
		BoardID:           "board-1",
		Agent:             "canvas",
		ProviderSessionID: "cl-sid-99",
		ScopeContext:      "- pl-7 [plan] \"Ship build results\": done",
	}
	assert.Equal(t, "/compact focus on auth", buildClaudePrompt(h, "/compact focus on auth"))
	assert.Equal(t, "/compress", buildClaudePrompt(h, "/compress"))
	assert.Equal(t, "/compact", buildClaudePrompt(h, "  /compact  "))
}

func TestClaudeCompactRequiresProviderSession(t *testing.T) {
	a := NewClaudeAdapter(&exec.Fake{})
	h := SessionHandle{ID: "s1", Provider: ProviderClaude, BoardID: "b", Model: "sonnet"}
	a.sessions[h.ID] = h
	err := a.Compact(context.Background(), h)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no provider session")
}

func TestClaudeCompactDrainsStreamAndInjectsAutoCompactWindow(t *testing.T) {
	opts := AdapterOptions{AutoCompactWindow: 500_000}
	a, h, r, _ := newClaudeCompactFixture(t, claudeCompactStream(), opts)
	require.NoError(t, a.Compact(context.Background(), h))
	require.Len(t, r.envs, 1)
	assert.Contains(t, strings.Join(r.envs[0], "\n"), "CLAUDE_CODE_AUTO_COMPACT_WINDOW=500000")
	require.NotEmpty(t, r.Fake.Calls)
	assert.Contains(t, r.Fake.Calls[0], "-p /compact")
	assert.Contains(t, r.Fake.Calls[0], "--resume cl-sid-99")
}

func TestClaudeCompactWithInstructions(t *testing.T) {
	canvasTestHome(t)
	ctx := context.Background()
	repo := t.TempDir()
	h := SessionHandle{
		ID:                "claude-1",
		Provider:          ProviderClaude,
		BoardID:           "board-1",
		Model:             "sonnet",
		Agent:             "general",
		AccessMode:        "full",
		RepoPath:          repo,
		ProviderSessionID: "cl-sid-99",
	}
	dir, _, err := MaterializeRuntime(ctx, ProviderClaude, h.BoardID, h.RepoPath)
	require.NoError(t, err)
	wantArgs := claudeRunArgsWithOptions(h, AdapterOptions{}, "/compact keep the API design", dir, false)
	r := &exec.Fake{
		Path: map[string]bool{"claude": true},
		Outputs: map[string]string{
			fakeCmdKey("claude", wantArgs): claudeCompactStream(),
		},
	}
	a := NewClaudeAdapter(r)
	a.sessions[h.ID] = h
	require.NoError(t, a.CompactWithInstructions(ctx, h, " keep the API design "))
	assert.Contains(t, r.Calls[0], "-p /compact keep the API design")
}

func TestClaudeCompactResolvesStoredProviderSession(t *testing.T) {
	a, h, _, _ := newClaudeCompactFixture(t, claudeCompactStream(), AdapterOptions{})
	h.ProviderSessionID = ""
	require.NoError(t, a.Compact(context.Background(), h))
}

func TestClaudeCompactSurfacesErrorEvent(t *testing.T) {
	errStream := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"cl-sid-99"}`,
		`{"type":"result","subtype":"error","session_id":"cl-sid-99","is_error":true,"result":"cannot compact"}`,
	}, "\n") + "\n"
	a, h, _, _ := newClaudeCompactFixture(t, errStream, AdapterOptions{})
	err := a.Compact(context.Background(), h)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot compact")
}

func TestClaudeCompactErrorDrainsStreamAndReleasesTurn(t *testing.T) {
	errStream := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"cl-sid-99"}`,
		`{"type":"result","subtype":"error","session_id":"cl-sid-99","is_error":true,"result":"cannot compact"}`,
		`{"type":"assistant","session_id":"cl-sid-99","message":{"role":"assistant",` +
			`"content":[{"type":"text","text":"late output"}]}}`,
	}, "\n") + "\n"
	a, h, _, _ := newClaudeCompactFixture(t, errStream, AdapterOptions{})
	err := a.Compact(context.Background(), h)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot compact")
	require.Eventually(t, func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.active[h.ID] == nil
	}, 2*time.Second, 5*time.Millisecond,
		"compact must cancel and drain the stream so the sender releases the turn")
}

func TestClaudeUsageEventStampsAutoCompactThreshold(t *testing.T) {
	streamOut := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"cl-sid-99"}`,
		`{"type":"result","subtype":"success","session_id":"cl-sid-99","is_error":false,"result":"ok",` +
			`"usage":{"input_tokens":1000,"output_tokens":20}}`,
	}, "\n") + "\n"
	canvasTestHome(t)
	ctx := context.Background()
	repo := t.TempDir()
	h := SessionHandle{
		ID:                "claude-1m",
		Provider:          ProviderClaude,
		BoardID:           "board-1",
		Model:             "claude-sonnet-4-6[1m]",
		Agent:             "general",
		AccessMode:        "full",
		RepoPath:          repo,
		ProviderSessionID: "cl-sid-99",
	}
	opts := AdapterOptions{AutoCompactWindow: 500_000}
	dir, _, err := MaterializeRuntime(ctx, ProviderClaude, h.BoardID, h.RepoPath)
	require.NoError(t, err)
	wantArgs := claudeRunArgsWithOptions(h, opts, "hi", dir, false)
	r := &exec.Fake{
		Path:    map[string]bool{"claude": true},
		Outputs: map[string]string{fakeCmdKey("claude", wantArgs): streamOut},
	}
	a := NewClaudeAdapterWithOptions(r, opts)
	a.sessions[h.ID] = h
	// Pre-seed lastAgents so agentChanged is false and the prompt stays raw.
	a.lastAgents[h.ID] = "general"
	ch, err := a.Send(ctx, h, "hi")
	require.NoError(t, err)
	var stamped bool
	for ev := range ch {
		if ev.ContextTokens > 0 {
			stamped = true
			assert.Equal(t, 467_000, ev.AutoCompactThreshold)
		}
	}
	assert.True(t, stamped, "expected a usage event with tokens")
}

func TestClaudeStreamEmitsCompactionStatusAndBoundary(t *testing.T) {
	var dec LineDecoder
	evs := dec.Push(`{"type":"system","subtype":"status","status":"compacting","session_id":"s1"}` + "\n")
	require.Len(t, evs, 1)
	assert.Equal(t, EventKindCompaction, evs[0].Kind)
	assert.Equal(t, StatusRunning, evs[0].Status)
	assert.Equal(t, "Compacting context…", evs[0].Title)
	assert.Equal(t, "s1", evs[0].ProviderSessionID)

	autoEvs := dec.Push(`{"type":"system","subtype":"compact_boundary","session_id":"s1",` +
		`"compact_metadata":{"trigger":"auto","pre_tokens":185000}}` + "\n")
	require.Len(t, autoEvs, 1)
	assert.Equal(t, EventKindCompaction, autoEvs[0].Kind)
	assert.Equal(t, "compacted", autoEvs[0].Status)
	assert.Equal(t, "Context compacted", autoEvs[0].Title)
	assert.Equal(t, 185_000, autoEvs[0].PreCompactTokens)
	assert.Equal(t, "Auto-compacted from 185k tokens", autoEvs[0].Detail)

	manualEvs := dec.Push(`{"type":"system","subtype":"compact_boundary","session_id":"s1",` +
		`"compact_metadata":{"trigger":"manual","pre_tokens":42000}}` + "\n")
	require.Len(t, manualEvs, 1)
	assert.Equal(t, 42_000, manualEvs[0].PreCompactTokens)
	assert.Equal(t, "Compacted from 42k tokens", manualEvs[0].Detail)
}

func TestClaudeCacheTTLParsing(t *testing.T) {
	oneHour := json.RawMessage(`{"input_tokens":10,"cache_creation_input_tokens":1000,` +
		`"cache_read_input_tokens":500,"cache_creation":{"ephemeral_1h_input_tokens":800,` +
		`"ephemeral_5m_input_tokens":200}}`)
	var ev PatchEvent
	require.True(t, applyUsageToPatchEvent(&ev, oneHour, 0))
	assert.Equal(t, 3_600_000, ev.PromptCacheTTLMS)
	require.NotEmpty(t, ev.PromptCacheExpiresAt)
	expires, err := time.Parse(time.RFC3339, ev.PromptCacheExpiresAt)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().UTC().Add(time.Hour), expires, time.Minute)

	fiveMin := json.RawMessage(`{"input_tokens":10,"cache_creation_input_tokens":1000,` +
		`"cache_creation":{"ephemeral_5m_input_tokens":1000}}`)
	ev = PatchEvent{}
	require.True(t, applyUsageToPatchEvent(&ev, fiveMin, 0))
	assert.Equal(t, 300_000, ev.PromptCacheTTLMS)
	expires, err = time.Parse(time.RFC3339, ev.PromptCacheExpiresAt)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().UTC().Add(5*time.Minute), expires, time.Minute)

	defaulted := json.RawMessage(`{"input_tokens":10,"cache_write_input_tokens":700}`)
	ev = PatchEvent{}
	require.True(t, applyUsageToPatchEvent(&ev, defaulted, 0))
	assert.Equal(t, 300_000, ev.PromptCacheTTLMS, "unknown cache TTL defaults to standard 5m ephemeral")
	require.NotEmpty(t, ev.PromptCacheExpiresAt)
	expires, err = time.Parse(time.RFC3339, ev.PromptCacheExpiresAt)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().UTC().Add(5*time.Minute), expires, time.Minute)

	noCache := json.RawMessage(`{"input_tokens":10,"output_tokens":2}`)
	ev = PatchEvent{}
	require.True(t, applyUsageToPatchEvent(&ev, noCache, 0))
	assert.Zero(t, ev.PromptCacheTTLMS)
	assert.Empty(t, ev.PromptCacheExpiresAt)
}

func TestClaudeUsageLineCarriesCacheFieldsAndThreshold(t *testing.T) {
	var dec LineDecoder
	line := `{"type":"stream_event","session_id":"s1","event":{"type":"message_start",` +
		`"message":{"usage":{"input_tokens":10,"cache_creation_input_tokens":1000,` +
		`"cache_creation":{"ephemeral_1h_input_tokens":1000}}}}}`
	evs := dec.Push(line + "\n")
	require.Len(t, evs, 1)
	assert.Equal(t, 3_600_000, evs[0].PromptCacheTTLMS)
	assert.NotEmpty(t, evs[0].PromptCacheExpiresAt)
	assert.Equal(t, claudeAutoCompactThreshold("", 0), evs[0].AutoCompactThreshold)
}

func TestClaudeAutoCompactThreshold(t *testing.T) {
	assert.Equal(t, 167_000, claudeAutoCompactThreshold("claude-sonnet-4-6", 0))
	assert.Equal(t, 967_000, claudeAutoCompactThreshold("claude-sonnet-4-6[1m]", 0))
	assert.Equal(t, 967_000, claudeAutoCompactThreshold("claude-opus-5-5-1m", 0))
	assert.Equal(t, 467_000, claudeAutoCompactThreshold("sonnet", 500_000))
	assert.Equal(t, 167_000, claudeAutoCompactThreshold("sonnet", 33_000))
	assert.Equal(t, 67_000, claudeAutoCompactThreshold("sonnet", 100_000))
}
