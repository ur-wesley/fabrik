package canvasapi

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// saveFailoverConfig persists a default config with the given failover chain
// and auto-failover toggle for the next StreamChat turn.
func saveFailoverConfig(t *testing.T, chain []string, autoFailover bool) {
	t.Helper()
	cfg := canvasstore.DefaultCanvasConfig()
	cfg.ACP.FailoverChain = chain
	cfg.ACP.AutoFailover = autoFailover
	_, err := canvasstore.SaveCanvasConfig(background(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
}

// installScriptedProviders routes live provider resolution through scripted
// providers per provider name, falling back to the real resolver otherwise.
func installScriptedProviders(t *testing.T, byProvider map[string]*scriptedChatProvider) {
	t.Helper()
	prev := liveProviderFor
	liveProviderFor = func(ctx context.Context, provider, model string) (canvasacp.ACPProvider, error) {
		if p, ok := byProvider[strings.ToLower(strings.TrimSpace(provider))]; ok {
			return p, nil
		}
		return prev(ctx, provider, model)
	}
	t.Cleanup(func() { liveProviderFor = prev })
}

// rateLimitScript streams a lone 429 error event: no substantive output.
func rateLimitScript(_ context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
	out <- PatchEvent{Kind: canvasacp.EventKindError, Title: "rate limit", Detail: "429 rate_limit_error"}
}

// okScript streams a single successful reply.
func okScript(_ context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
	out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "ok"}
}

// failoverUserMessageCount returns the number of persisted user messages.
func failoverUserMessageCount(t *testing.T, sid string) int {
	t.Helper()
	msgs, err := ChatHistory(sid, -1)
	require.NoError(t, err)
	n := 0
	for _, m := range msgs {
		if m.Role == "user" {
			n++
		}
	}
	return n
}

// switchActivityEvents returns emitted activity events titled "Switched to ...".
func switchActivityEvents(streamed []PatchEvent) []PatchEvent {
	var out []PatchEvent
	for _, ev := range streamed {
		if ev.Kind == canvasacp.EventKindActivity && strings.HasPrefix(ev.Title, "Switched to ") {
			out = append(out, ev)
		}
	}
	return out
}

// TestFailoverSwitchFailureRecordedAndChained: when switching to a chain
// target fails, the target is still recorded in tried order and the switch
// error is chained into the exhausted error — the final error explains why
// every target was lost instead of hiding the switch failures.
func TestFailoverSwitchFailureRecordedAndChained(t *testing.T) {
	sess := setupQueueTestSession(t)
	saveFailoverConfig(t, []string{"claude", "cursor"}, true)
	installScriptedProviders(t, map[string]*scriptedChatProvider{
		"opencode": {onSend: rateLimitScript},
		"claude":   {onSend: okScript},
		"cursor":   {onSend: okScript},
	})
	defaultChatStore.delete(sess.ID)
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	prev := switchChatProviderForFailoverFn
	switchChatProviderForFailoverFn = func(_ context.Context, _ ACPSession, provider, _ string) (ACPSession, error) {
		return ACPSession{}, fmt.Errorf("boom-switch %s", provider)
	}
	t.Cleanup(func() { switchChatProviderForFailoverFn = prev })

	_, err := StreamChat(sess.ID, "hello", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "claude", "a switch-failed target must stay in the tried route")
	assert.Contains(t, err.Error(), "cursor", "a switch-failed target must stay in the tried route")
	assert.Contains(t, err.Error(), "boom-switch", "the switch error must be chained")
}

// TestFailoverContinuesAfterSwitchFailure: a failed switch to the first
// chain target does not stall the turn — failover moves to the next target.
func TestFailoverContinuesAfterSwitchFailure(t *testing.T) {
	sess := setupQueueTestSession(t)
	saveFailoverConfig(t, []string{"claude", "cursor"}, true)
	installScriptedProviders(t, map[string]*scriptedChatProvider{
		"opencode": {onSend: rateLimitScript},
		"claude":   {onSend: okScript},
		"cursor":   {onSend: okScript},
	})
	defaultChatStore.delete(sess.ID)
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	prev := switchChatProviderForFailoverFn
	switchChatProviderForFailoverFn = func(ctx context.Context, sess ACPSession, provider, model string) (ACPSession, error) {
		if strings.EqualFold(strings.TrimSpace(provider), "claude") {
			return ACPSession{}, fmt.Errorf("boom-switch claude")
		}
		return switchChatProviderForFailover(ctx, sess, provider, model)
	}
	t.Cleanup(func() { switchChatProviderForFailoverFn = prev })

	var streamed []PatchEvent
	out, err := StreamChat(sess.ID, "hello", func(ev PatchEvent, _ int) {
		streamed = append(streamed, ev)
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"ok"}, out.Replies)
	assert.Equal(t, "cursor", out.Session.Provider)
	assert.NotEmpty(t, switchActivityEvents(streamed), "the successful switch still emits its activity event")
}

// TestRetryOnChipSwitchesProviderAndReplays: after a post-output failure the
// "Retry on B" chip prompt is intercepted — the session switches provider,
// the previous user message is re-sent on the new provider (not the literal
// "Retry on X" text), and one visible switch activity names the retry.
func TestRetryOnChipSwitchesProviderAndReplays(t *testing.T) {
	sess := setupQueueTestSession(t)
	saveFailoverConfig(t, []string{"claude"}, true)
	var gotClaude []string
	installScriptedProviders(t, map[string]*scriptedChatProvider{
		"opencode": {onSend: func(_ context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "partial"}
			out <- PatchEvent{Kind: canvasacp.EventKindError, Title: "rate limit", Detail: "429 rate_limit_error"}
		}},
		"claude": {onSend: func(_ context.Context, _ SessionHandle, msg string, out chan<- PatchEvent) {
			gotClaude = append(gotClaude, msg)
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "ok"}
		}},
	})
	defaultChatStore.delete(sess.ID)
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	out, err := StreamChat(sess.ID, "hello", nil)
	require.Error(t, err, "post-output 429 must still fail the turn")
	var retryPrompt string
	for _, ev := range out.Events {
		if ev.Kind == canvasacp.EventKindError && strings.TrimSpace(ev.Tool) == "" {
			for _, a := range ev.SuggestedActions {
				if a.Label == "Retry on claude" {
					retryPrompt = a.Prompt
				}
			}
		}
	}
	require.NotEmpty(t, retryPrompt, "post-output failure must offer a Retry on claude chip")

	var streamed []PatchEvent
	out2, err := StreamChat(sess.ID, retryPrompt, func(ev PatchEvent, _ int) {
		streamed = append(streamed, ev)
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"ok"}, out2.Replies)
	assert.Equal(t, "claude", out2.Session.Provider, "Retry on claude must switch the session provider")
	require.NotEmpty(t, gotClaude, "the new provider must receive the replayed message")
	for _, m := range gotClaude {
		assert.Contains(t, m, "hello", "the previous user message is re-sent")
		assert.NotContains(t, m, "Retry on", "the literal chip text is never sent to the provider")
	}
	var sawSwitch bool
	for _, ev := range streamed {
		if ev.Kind == canvasacp.EventKindActivity && strings.HasPrefix(ev.Title, "Switched to claude") {
			sawSwitch = true
			assert.Contains(t, ev.Detail, "opencode", "the switch names the old target")
			assert.Contains(t, ev.Detail, "user retry", "the switch names the reason")
		}
	}
	assert.True(t, sawSwitch, "one visible activity event must name the retry switch")
}

// TestRetryOnUnknownTargetPassesThrough: a "Retry on <unknown>" message that
// resolves to no configured provider is sent through unchanged — nothing is
// swallowed and no provider is switched silently.
func TestRetryOnUnknownTargetPassesThrough(t *testing.T) {
	sess := setupQueueTestSession(t)
	saveFailoverConfig(t, []string{"claude"}, true)
	var got []string
	installScriptedProviders(t, map[string]*scriptedChatProvider{
		"opencode": {onSend: func(_ context.Context, _ SessionHandle, msg string, out chan<- PatchEvent) {
			got = append(got, msg)
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "ok"}
		}},
	})
	defaultChatStore.delete(sess.ID)
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	out, err := StreamChat(sess.ID, "Retry on nosuchprovider", nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"ok"}, out.Replies)
	assert.Equal(t, "opencode", out.Session.Provider, "an unresolvable token must not switch providers")
	require.Len(t, got, 1)
	assert.Equal(t, "Retry on nosuchprovider", got[0], "an unresolvable token is sent literally")
}

// TestStreamChatFailsOverOnRateLimit: provider A emits a lone 429 with no
// output, so the turn continues on B, replies "ok" and records one switch
// activity event without duplicating the user message.
func TestStreamChatFailsOverOnRateLimit(t *testing.T) {
	sess := setupQueueTestSession(t)
	saveFailoverConfig(t, []string{"claude"}, true)
	installScriptedProviders(t, map[string]*scriptedChatProvider{
		"opencode": {onSend: rateLimitScript},
		"claude":   {onSend: okScript},
	})
	defaultChatStore.delete(sess.ID)
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	var streamed []PatchEvent
	out, err := StreamChat(sess.ID, "hello", func(ev PatchEvent, _ int) {
		streamed = append(streamed, ev)
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"ok"}, out.Replies)
	assert.Equal(t, "claude", out.Session.Provider)

	switched := switchActivityEvents(streamed)
	require.Len(t, switched, 1, "exactly one switch activity event")
	assert.True(t, strings.HasPrefix(switched[0].Title, "Switched to claude"))
	assert.Contains(t, switched[0].Detail, "rate_limited")

	assert.Equal(t, 1, failoverUserMessageCount(t, sess.ID), "failover must not re-append the user message")

	stored, err := canvasstore.GetACPSession(background(), sess.ID)
	require.NoError(t, err)
	assert.False(t, stored.QueuePaused, "a failovered turn must not pause the queue")
}

// TestStreamChatNoFailoverAfterOutput: a 429 after streamed text must not
// switch providers; the error event carries Retry / Retry-on-B chips instead.
func TestStreamChatNoFailoverAfterOutput(t *testing.T) {
	sess := setupQueueTestSession(t)
	saveFailoverConfig(t, []string{"claude"}, true)
	installScriptedProviders(t, map[string]*scriptedChatProvider{
		"opencode": {onSend: func(_ context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "partial"}
			out <- PatchEvent{Kind: canvasacp.EventKindError, Title: "rate limit", Detail: "429 rate_limit_error"}
		}},
		"claude": {onSend: okScript},
	})
	defaultChatStore.delete(sess.ID)
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	_, _, err := EnqueueChat(sess.ID, "waiting behind the failure", "")
	require.NoError(t, err)

	var streamed []PatchEvent
	out, err := StreamChat(sess.ID, "hello", func(ev PatchEvent, _ int) {
		streamed = append(streamed, ev)
	})
	require.Error(t, err)
	assert.Equal(t, "opencode", out.Session.Provider, "no switch after output was streamed")
	assert.Empty(t, switchActivityEvents(streamed))

	var labels []string
	var prompts []string
	for _, ev := range out.Events {
		if ev.Kind == canvasacp.EventKindError && strings.TrimSpace(ev.Tool) == "" {
			for _, a := range ev.SuggestedActions {
				labels = append(labels, a.Label)
				prompts = append(prompts, a.Prompt)
			}
		}
	}
	assert.Contains(t, labels, "Retry")
	assert.Contains(t, labels, "Retry on claude")
	assert.Contains(t, prompts, "hello", "Retry re-sends the original user message")

	stored, err := canvasstore.GetACPSession(background(), sess.ID)
	require.NoError(t, err)
	assert.True(t, stored.QueuePaused, "a failed turn with output still pauses the queue")
}

// TestStreamChatFailoverExhausted: every target fails, so one final error
// lists every target tried and the queue pauses.
func TestStreamChatFailoverExhausted(t *testing.T) {
	sess := setupQueueTestSession(t)
	saveFailoverConfig(t, []string{"claude", "cursor"}, true)
	installScriptedProviders(t, map[string]*scriptedChatProvider{
		"opencode": {onSend: rateLimitScript},
		"claude":   {onSend: rateLimitScript},
		"cursor":   {onSend: rateLimitScript},
	})
	defaultChatStore.delete(sess.ID)
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	_, _, err := EnqueueChat(sess.ID, "waiting behind the failure", "")
	require.NoError(t, err)

	_, err = StreamChat(sess.ID, "hello", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "opencode")
	assert.Contains(t, err.Error(), "claude")
	assert.Contains(t, err.Error(), "cursor")
	assert.Equal(t, 1, failoverUserMessageCount(t, sess.ID))

	stored, err := canvasstore.GetACPSession(background(), sess.ID)
	require.NoError(t, err)
	assert.True(t, stored.QueuePaused, "an exhausted failover pauses the queue")
}

// TestStreamChatFailoverDisabled: AutoFailover=false keeps the current
// behaviour: no switch, no retry chips, queue paused.
func TestStreamChatFailoverDisabled(t *testing.T) {
	sess := setupQueueTestSession(t)
	saveFailoverConfig(t, []string{"claude"}, false)
	installScriptedProviders(t, map[string]*scriptedChatProvider{
		"opencode": {onSend: rateLimitScript},
		"claude":   {onSend: okScript},
	})
	defaultChatStore.delete(sess.ID)
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	_, _, err := EnqueueChat(sess.ID, "waiting behind the failure", "")
	require.NoError(t, err)

	var streamed []PatchEvent
	out, err := StreamChat(sess.ID, "hello", func(ev PatchEvent, _ int) {
		streamed = append(streamed, ev)
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "429")
	assert.Equal(t, "opencode", out.Session.Provider)
	assert.Empty(t, switchActivityEvents(streamed))
	for _, ev := range out.Events {
		if ev.Kind == canvasacp.EventKindError {
			assert.Empty(t, ev.SuggestedActions, "disabled failover keeps the plain error event")
		}
	}

	stored, err := canvasstore.GetACPSession(background(), sess.ID)
	require.NoError(t, err)
	assert.True(t, stored.QueuePaused, "a failed turn pauses the queue")
}
