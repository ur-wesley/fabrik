package canvasapi

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

type scriptedChatProvider struct {
	onSend func(ctx context.Context, handle SessionHandle, userMsg string, out chan<- PatchEvent)
}

func (p *scriptedChatProvider) Name() canvasacp.Provider { return canvasacp.ProviderOpenCode }

func (p *scriptedChatProvider) ListModels(context.Context) ([]ModelInfo, error) {
	return []ModelInfo{{ID: "fake-default", Label: "fake-default"}}, nil
}

func (p *scriptedChatProvider) StartSession(
	_ context.Context, boardID, model string, scope []string,
) (SessionHandle, error) {
	return SessionHandle{
		ID:       "scripted-1",
		Provider: canvasacp.ProviderOpenCode,
		BoardID:  boardID,
		Model:    model,
		Scope:    scope,
	}, nil
}

func (p *scriptedChatProvider) Send(
	ctx context.Context, handle SessionHandle, userMsg string,
) (<-chan PatchEvent, error) {
	out := make(chan PatchEvent, 8)
	go func() {
		defer close(out)
		if p.onSend != nil {
			p.onSend(ctx, handle, userMsg, out)
		}
	}()
	return out, nil
}

func (p *scriptedChatProvider) Cancel(SessionHandle) error { return nil }

func TestInterruptChatIdempotentForIdlePersistedSession(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	// Drop the in-memory handle (simulating an app restart or cold session).
	defaultChatStore.delete(sess.ID)
	require.NoError(t, InterruptChat(sess.ID))
	require.Error(t, InterruptChat("cas-does-not-exist"))
}

func TestGetActiveChatTurnLifecycleAndInterrupt(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	started := make(chan struct{})
	prov := &scriptedChatProvider{
		onSend: func(ctx context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "Working..."}
			close(started)
			<-ctx.Done()
			out <- PatchEvent{Kind: canvasacp.EventKindActivity, Title: "Cancelled", Status: "cancelled"}
		},
	}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle:   SessionHandle{ID: "h-1", Provider: canvasacp.ProviderOpenCode, BoardID: b.ID, Model: "fake-default"},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	var (
		wg      sync.WaitGroup
		sendErr error
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, sendErr = StreamChat(sess.ID, "run long task", nil)
	}()

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for provider Send to start")
	}

	require.Eventually(t, func() bool {
		snap := GetActiveChatTurn(sess.ID)
		return snap.Active && len(snap.Events) >= 2
	}, 2*time.Second, 10*time.Millisecond)

	snap := GetActiveChatTurn(sess.ID)
	assert.True(t, snap.Active)
	assert.GreaterOrEqual(t, snap.LastIndex, 1)
	assert.NotEmpty(t, snap.StartedAt)
	assert.Equal(t, "Starting agent", snap.Events[0].Title)
	assert.Equal(t, "Working...", snap.Events[1].Reply)

	require.NoError(t, InterruptChat(sess.ID))
	wg.Wait()
	require.NoError(t, sendErr)

	after := GetActiveChatTurn(sess.ID)
	assert.False(t, after.Active)
	assert.Equal(t, -1, after.LastIndex)
	assert.Empty(t, after.Events)
}

func TestStreamChatSilentZeroOutputSurfacesError(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	prov := &scriptedChatProvider{
		onSend: func(_ context.Context, _ SessionHandle, _ string, _ chan<- PatchEvent) {
			// Emit nothing (simulates provider exiting 0 without any response).
		},
	}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle:   SessionHandle{ID: "h-silent", Provider: canvasacp.ProviderOpenCode, BoardID: b.ID, Model: "fake-default"},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	var streamed []PatchEvent
	out, err := StreamChat(sess.ID, "hello", func(ev PatchEvent, _ int) {
		streamed = append(streamed, ev)
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "without producing a response")
	assert.NotEmpty(t, out.Events)
	last := streamed[len(streamed)-1]
	assert.Equal(t, canvasacp.EventKindError, last.Kind)
}

// TestStreamChatEmitsTurnIDOfActiveTurn: every patch of a turn carries the turn id the snapshot reports for it.
func TestStreamChatEmitsTurnIDOfActiveTurn(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	prov := &scriptedChatProvider{
		onSend: func(_ context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "hello"}
		},
	}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle:   SessionHandle{ID: "h-turn", Provider: canvasacp.ProviderOpenCode, BoardID: b.ID, Model: "fake-default"},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	var ids []string
	_, err = StreamChatWithAttachments(sess.ID, "first", "", func(_ PatchEvent, _ int, turnID string) {
		ids = append(ids, turnID)
	})
	require.NoError(t, err)
	require.NotEmpty(t, ids)
	turnID := ids[0]
	require.NotEmpty(t, turnID)
	for _, id := range ids {
		assert.Equal(t, turnID, id)
	}
	assert.Equal(t, turnID, GetActiveChatTurn(sess.ID).TurnID)
}

// TestStreamChatRejectedWhileTurnActiveEmitsNothingAndKeepsTheTurn: a send that begin() rejects emits no patch for
// the running turn, and the running turn stays active under its own id.
func TestStreamChatRejectedWhileTurnActiveEmitsNothingAndKeepsTheTurn(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	running, err := defaultActiveTurns.begin(sess.ID, func() {})
	require.NoError(t, err)
	t.Cleanup(func() { defaultActiveTurns.end(sess.ID, running) })

	var calls int
	_, err = StreamChatWithAttachments(sess.ID, "second", "", func(_ PatchEvent, _ int, _ string) { calls++ })
	require.Error(t, err)
	assert.Equal(t, 0, calls)
	snap := GetActiveChatTurn(sess.ID)
	assert.True(t, snap.Active)
	assert.Equal(t, running.startedAt.Format(time.RFC3339Nano), snap.TurnID)
}

// TestStreamChatAppendFailureCarriesTurnID: a send that fails after its turn began returns a *TurnError that names
// that turn, so the window following it can end the turn. The turn ends and nothing stays in flight.
func TestStreamChatAppendFailureCarriesTurnID(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	boom := errors.New("disk full")
	prev := appendUserMessage
	appendUserMessage = func(
		context.Context, string, string, string, string, string, string,
	) (canvasstore.ChatMessage, error) {
		return canvasstore.ChatMessage{}, boom
	}
	t.Cleanup(func() { appendUserMessage = prev })

	_, err = StreamChatWithAttachments(sess.ID, "hello", "", nil)
	require.Error(t, err)
	var turnErr *TurnError
	require.ErrorAs(t, err, &turnErr)
	assert.ErrorIs(t, err, boom)
	defaultActiveTurns.mu.Lock()
	started := defaultActiveTurns.lastTurn[sess.ID]
	defaultActiveTurns.mu.Unlock()
	require.NotEmpty(t, started)
	assert.Equal(t, started, turnErr.TurnID)
	assert.False(t, GetActiveChatTurn(sess.ID).Active)
}

// TestStreamChatInFlightConflictBelongsToNoTurn: a send that finds the session busy returns ErrTurnInFlight, which
// is not a TurnError, so it cannot end the running turn.
func TestStreamChatInFlightConflictBelongsToNoTurn(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	running, err := defaultActiveTurns.begin(sess.ID, func() {})
	require.NoError(t, err)
	t.Cleanup(func() { defaultActiveTurns.end(sess.ID, running) })

	_, err = StreamChatWithAttachments(sess.ID, "second", "", nil)
	require.ErrorIs(t, err, ErrTurnInFlight)
	var turnErr *TurnError
	assert.False(t, errors.As(err, &turnErr), "a begin conflict must not name the running turn")
}
