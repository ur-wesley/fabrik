package canvasapi

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func idleBaseInput(now time.Time) IdleCompactionInput {
	return IdleCompactionInput{
		Provider:             "claude",
		LastContextTokens:    CompactionSuggestionMinTokens,
		LastUserMessage:      "explain this code",
		PromptCacheExpiresAt: now.Add(10 * time.Minute).UTC().Format(time.RFC3339),
	}
}

func TestComputeIdleCompactionWindow(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

	t.Run("valid claude session returns window ending at cache expiry", func(t *testing.T) {
		in := idleBaseInput(now)
		expires, err := time.Parse(time.RFC3339, in.PromptCacheExpiresAt)
		require.NoError(t, err)
		window := ComputeIdleCompactionWindow(in, now)
		require.NotNil(t, window)
		assert.Equal(t, expires, window.EndAt)
		assert.Equal(t, expires.Add(-IdleCompactionLead), window.StartAt)
	})

	t.Run("provider is normalized and case insensitive", func(t *testing.T) {
		in := idleBaseInput(now)
		in.Provider = " Claude "
		assert.NotNil(t, ComputeIdleCompactionWindow(in, now))
	})

	reject := map[string]func(*IdleCompactionInput){
		"archived":             func(in *IdleCompactionInput) { in.Archived = true },
		"other provider":       func(in *IdleCompactionInput) { in.Provider = "opencode" },
		"below min tokens":     func(in *IdleCompactionInput) { in.LastContextTokens = CompactionSuggestionMinTokens - 1 },
		"bare compact":         func(in *IdleCompactionInput) { in.LastUserMessage = " /COMPACT " },
		"compact with focus":   func(in *IdleCompactionInput) { in.LastUserMessage = "/compact focus on auth" },
		"active turn":          func(in *IdleCompactionInput) { in.ActiveTurn = true },
		"pending prompt":       func(in *IdleCompactionInput) { in.HasPendingPrompt = true },
		"queued messages":      func(in *IdleCompactionInput) { in.HasQueuedMessages = true },
		"running delegates":    func(in *IdleCompactionInput) { in.HasRunningDelegates = true },
		"empty cache expiry":   func(in *IdleCompactionInput) { in.PromptCacheExpiresAt = "" },
		"invalid cache expiry": func(in *IdleCompactionInput) { in.PromptCacheExpiresAt = "not-a-time" },
		"expired cache expiry": func(in *IdleCompactionInput) { in.PromptCacheExpiresAt = now.Format(time.RFC3339) },
		"cache expires past":   func(in *IdleCompactionInput) { in.PromptCacheExpiresAt = now.Add(-time.Minute).Format(time.RFC3339) },
	}
	for name, mutate := range reject {
		t.Run("rejects "+name, func(t *testing.T) {
			in := idleBaseInput(now)
			mutate(&in)
			assert.Nil(t, ComputeIdleCompactionWindow(in, now), name)
		})
	}

	t.Run("non-compact slash command is still eligible", func(t *testing.T) {
		in := idleBaseInput(now)
		in.LastUserMessage = "/compactness is not a command"
		assert.NotNil(t, ComputeIdleCompactionWindow(in, now))
	})
}

func TestIdleCompactionGuardsFailClosedOnDBError(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()
	sess, err := canvasstore.CreateACPSession(
		context.Background(), b.ID, "claude", "claude-sonnet-4-6", "{}",
	)
	require.NoError(t, err)

	// Healthy store: no queued messages and no running delegates.
	assert.False(t, sessionHasQueuedMessages(context.Background(), sess.ID))
	assert.False(t, sessionHasRunningDelegates(context.Background(), sess.ID))

	// DB error: guards must fail closed (treat as busy) instead of compacting.
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	assert.True(t, sessionHasQueuedMessages(canceled, sess.ID))
	assert.True(t, sessionHasRunningDelegates(canceled, sess.ID))
}

func enableBeforeCacheExpiresIdleCompaction(t *testing.T, ctx context.Context) {
	t.Helper()
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	require.NoError(t, err)
	cfg.ACP.IdleCompaction = canvasstore.IdleCompactionBeforeCacheExpires
	_, err = canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
}

func createIdleCompactionSession(t *testing.T, ctx context.Context) ACPSession {
	t.Helper()
	_, b := setupToolsTestBoard(t)
	ResetForTest()
	t.Cleanup(func() { SetCompactionServices(nil, nil) })
	enableBeforeCacheExpiresIdleCompaction(t, ctx)

	sess, err := canvasstore.CreateACPSession(ctx, b.ID, "claude", "claude-sonnet-4-6", "{}")
	require.NoError(t, err)
	expires := time.Now().UTC().Add(time.Minute).Format(time.RFC3339)
	updated, err := canvasstore.RecordACPSessionUsage(ctx, sess.ID, canvasstore.ACPSessionTurnUsage{
		LastContextTokens:    250_000,
		PromptCacheExpiresAt: expires,
		PromptCacheTTLMS:     300_000,
	})
	require.NoError(t, err)
	return updated
}

func TestIdleCompactionServiceCompactsImmediatelyWhenWindowAlreadyOpen(t *testing.T) {
	ctx := context.Background()
	sess := createIdleCompactionSession(t, ctx)

	svc := NewIdleCompactionService()
	t.Cleanup(svc.Stop)
	called := make(chan string, 1)
	svc.compactFn = func(sessionID string) error {
		called <- sessionID
		return nil
	}

	svc.OnTurnCompleted(ctx, sess, "explain this code")

	select {
	case got := <-called:
		assert.Equal(t, sess.ID, got)
	case <-time.After(2 * time.Second):
		t.Fatal("idle compaction did not run immediately for an open window")
	}
}

func TestIdleCompactionServiceCancelPreventsPendingCompaction(t *testing.T) {
	ctx := context.Background()
	sess := createIdleCompactionSession(t, ctx)

	// Move the cache expiry into the future so StartAt is still ahead.
	expires := time.Now().UTC().Add(10 * time.Minute).Format(time.RFC3339)
	sess, err := canvasstore.RecordACPSessionUsage(ctx, sess.ID, canvasstore.ACPSessionTurnUsage{
		LastContextTokens:    250_000,
		PromptCacheExpiresAt: expires,
	})
	require.NoError(t, err)

	svc := NewIdleCompactionService()
	t.Cleanup(svc.Stop)
	called := make(chan string, 1)
	svc.compactFn = func(sessionID string) error {
		called <- sessionID
		return nil
	}

	svc.OnTurnCompleted(ctx, sess, "explain this code")
	svc.Cancel(sess.ID)

	select {
	case got := <-called:
		t.Fatalf("cancelled idle compaction still ran for %s", got)
	case <-time.After(60 * time.Millisecond):
	}
}

func TestIdleCompactionServiceSkipsWhenCompactingSessionOrPolicyOff(t *testing.T) {
	ctx := context.Background()
	sess := createIdleCompactionSession(t, ctx)

	svc := NewIdleCompactionService()
	t.Cleanup(svc.Stop)
	called := make(chan string, 1)
	svc.compactFn = func(sessionID string) error {
		called <- sessionID
		return nil
	}

	// Last message was a manual /compact: never compact a compaction.
	svc.OnTurnCompleted(ctx, sess, "/compact")
	select {
	case got := <-called:
		t.Fatalf("idle compaction ran after /compact for %s", got)
	case <-time.After(40 * time.Millisecond):
	}

	cfg, err := canvasstore.GetCanvasConfig(ctx)
	require.NoError(t, err)
	cfg.ACP.IdleCompaction = canvasstore.IdleCompactionOff
	_, err = canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	svc.OnTurnCompleted(ctx, sess, "hello")
	select {
	case got := <-called:
		t.Fatalf("idle compaction ran while policy off for %s", got)
	case <-time.After(40 * time.Millisecond):
	}
}
