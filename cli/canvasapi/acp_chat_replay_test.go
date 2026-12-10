package canvasapi

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

const replayHeaderForTest = "Conversation so far (restored by Fabrik after a rewind, fork or provider switch). " +
	"Continue from here."

func TestReplayPreambleEmpty(t *testing.T) {
	assert.Equal(t, "", BuildReplayPreamble(nil))
	assert.Equal(t, "", BuildReplayPreamble([]canvasstore.ChatMessage{}))
}

func TestReplayPreambleFormat(t *testing.T) {
	got := BuildReplayPreamble([]canvasstore.ChatMessage{
		{Role: "user", Body: "hi"},
		{Role: "assistant", Body: "yo"},
	})
	require.NotEmpty(t, got)
	assert.True(t, strings.HasPrefix(got, replayHeaderForTest), "preamble must start with the verbatim header")
	userAt := strings.Index(got, "[user] hi")
	assistantAt := strings.Index(got, "[assistant] yo")
	require.NotEqual(t, -1, userAt, "preamble must render the user message")
	require.NotEqual(t, -1, assistantAt, "preamble must render the assistant message")
	assert.Less(t, userAt, assistantAt, "messages render oldest first")
}

func TestReplayPreambleBudget(t *testing.T) {
	const total = 200
	msgs := make([]canvasstore.ChatMessage, 0, total)
	for i := 0; i < total; i++ {
		msgs = append(msgs, canvasstore.ChatMessage{
			ID:   fmt.Sprintf("m-%03d", i),
			Role: "user",
			Body: fmt.Sprintf("m%03d-", i) + strings.Repeat("x", 3000),
		})
	}
	got := BuildReplayPreamble(msgs)
	require.NotEmpty(t, got)
	assert.LessOrEqual(t, len(got), replayMaxTotal, "preamble must fit the total budget")

	var rendered []string
	for _, block := range strings.Split(got, "\n\n") {
		if strings.HasPrefix(block, "[") {
			rendered = append(rendered, block)
		}
	}
	require.NotEmpty(t, rendered)
	assert.LessOrEqual(t, len(rendered), replayMaxMessages, "preamble must never render more than the message budget")
	for _, block := range rendered {
		body := block[strings.Index(block, "] ")+2:]
		assert.LessOrEqual(t, len([]rune(body)), replayMaxPerMessage, "each body is cut to the per-message budget")
		assert.True(t, strings.HasSuffix(body, "…"), "a cut body ends with an ellipsis")
	}
	assert.True(
		t,
		strings.HasPrefix(rendered[len(rendered)-1], "[user] m199-"),
		"the newest message is the last one rendered, got %q",
		rendered[len(rendered)-1][:min(24, len(rendered[len(rendered)-1]))],
	)
}

// staleOnceProvider fails its first Send with an expired native session
// error; the retry goes through the fake provider after the live handle is
// dropped.
type staleOnceProvider struct {
	scriptedChatProvider
	calls *int
	mu    *sync.Mutex
}

func (p *staleOnceProvider) Send(
	_ context.Context, _ SessionHandle, _ string,
) (<-chan PatchEvent, error) {
	p.mu.Lock()
	*p.calls++
	p.mu.Unlock()
	return nil, fmt.Errorf("claude: session not found (stale-native-1)")
}

// TestStaleProviderSessionAutoReplay: a Send that fails with an expired native
// session ID heals transparently — the binding is cleared, the transcript
// replays once, and the turn succeeds instead of failing.
func TestStaleProviderSessionAutoReplay(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	ctx := background()
	_, err = canvasstore.AppendChatMessage(ctx, sess.ID, "user", "hi", "", "")
	require.NoError(t, err)
	_, err = canvasstore.AppendChatMessage(ctx, sess.ID, "assistant", "yo", "", "")
	require.NoError(t, err)
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sess.ID, "stale-native-1"))

	var (
		mu    sync.Mutex
		calls int
	)
	defaultChatStore.set(sess.ID, chatEntry{
		provider: &staleOnceProvider{calls: &calls, mu: &mu},
		handle:   SessionHandle{ID: "h-stale", Provider: canvasacp.ProviderOpenCode, BoardID: b.ID, Model: "fake-default"},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	out, err := StreamChat(sess.ID, "next", nil)
	require.NoError(t, err, "the stale native session must heal with one replay retry")
	assert.Equal(t, 1, calls, "the stale provider is hit exactly once")
	require.NotEmpty(t, out.Replies)
	assert.Contains(t, out.Replies[0], replayHeaderForTest,
		"the retry replays the stored transcript in front of the typed message")
	assert.Contains(t, out.Replies[0], "[user] hi")
	assert.Contains(t, out.Replies[0], "[assistant] yo")

	stored, err := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Empty(t, stored.ProviderSessionID, "the expired native binding is cleared")
	assert.False(t, stored.ReplayPending, "a healed turn clears the replay flag")
}

// TestStaleStreamErrorAutoReplay: a streamed "conversation not found" error
// with zero substantive output heals the same way as a Send failure.
func TestStaleStreamErrorAutoReplay(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	ctx := background()
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sess.ID, "stale-native-1"))

	prov := &scriptedChatProvider{
		onSend: func(_ context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindError, Detail: "conversation not found for conv-1"}
		},
	}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{ID: "h-stale-stream", Provider: canvasacp.ProviderOpenCode, BoardID: b.ID,
			Model: "fake-default"},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	_, err = StreamChat(sess.ID, "next", nil)
	require.NoError(t, err, "a stale stream error with no output must heal with one retry")

	stored, err := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Empty(t, stored.ProviderSessionID)
}

// TestStaleSessionNoRetryAfterSubstantiveOutput: once the provider delivered
// real output, a later stale-session error surfaces instead of replaying.
func TestStaleSessionNoRetryAfterSubstantiveOutput(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	ctx := background()
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sess.ID, "stale-native-1"))

	prov := &scriptedChatProvider{
		onSend: func(_ context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "partial answer"}
			out <- PatchEvent{Kind: canvasacp.EventKindError, Detail: "session not found (stale-native-1)"}
		},
	}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{ID: "h-stale-partial", Provider: canvasacp.ProviderOpenCode, BoardID: b.ID,
			Model: "fake-default"},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	_, err = StreamChat(sess.ID, "next", nil)
	require.Error(t, err, "substantive output blocks the stale-session retry")
	assert.Contains(t, err.Error(), "session not found")

	stored, err := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, "stale-native-1", stored.ProviderSessionID,
		"a non-retried turn keeps its native binding")
	assert.False(t, stored.ReplayPending)
}

// in front of the typed message, stores the typed message unchanged, and clears the flag so the next turn sends only
// what the user typed.
// TestReplayPendingPrefixesProviderMessageOnce: a turn of a session that needs a replay sends the bounded transcript
// in front of the typed message, stores the typed message unchanged, and clears the flag so the next turn sends only
// what the user typed.
func TestReplayPendingPrefixesProviderMessageOnce(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	ctx := background()
	_, err = canvasstore.AppendChatMessage(ctx, sess.ID, "user", "hi", "", "")
	require.NoError(t, err)
	_, err = canvasstore.AppendChatMessage(ctx, sess.ID, "assistant", "yo", "", "")
	require.NoError(t, err)
	require.NoError(t, canvasstore.SetACPSessionReplayPending(ctx, sess.ID, true))

	var (
		mu   sync.Mutex
		sent []string
	)
	prov := &scriptedChatProvider{
		onSend: func(_ context.Context, _ SessionHandle, userMsg string, out chan<- PatchEvent) {
			mu.Lock()
			sent = append(sent, userMsg)
			mu.Unlock()
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "ok"}
		},
	}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle:   SessionHandle{ID: "h-replay", Provider: canvasacp.ProviderOpenCode, BoardID: b.ID, Model: "fake-default"},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	_, err = StreamChat(sess.ID, "next", nil)
	require.NoError(t, err)

	msgs, err := canvasstore.ListChatMessages(ctx, sess.ID)
	require.NoError(t, err)
	var userBodies []string
	for _, m := range msgs {
		if m.Role == "user" {
			userBodies = append(userBodies, m.Body)
		}
	}
	assert.Equal(t, []string{"hi", "next"}, userBodies, "the persisted user message stays as typed")

	mu.Lock()
	first := sent[0]
	mu.Unlock()
	assert.True(t, strings.HasPrefix(first, replayHeaderForTest), "the provider-bound message starts with the header")
	assert.True(t, strings.HasSuffix(first, "next"), "the provider-bound message ends with the typed message")
	assert.Contains(t, first, "[user] hi")
	assert.Contains(t, first, "[assistant] yo")

	stored, err := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.False(t, stored.ReplayPending, "a successful turn clears the replay flag")

	_, err = StreamChat(sess.ID, "next", nil)
	require.NoError(t, err)

	mu.Lock()
	second := sent[1]
	mu.Unlock()
	assert.Equal(t, "next", second, "the next turn sends only the typed message")
}
