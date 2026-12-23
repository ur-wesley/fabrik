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

// setupQueueTestSession resets the canvas store and starts one idle chat session for queue tests.
func setupQueueTestSession(t *testing.T) ACPSession {
	t.Helper()
	_, b := setupToolsTestBoard(t)
	ResetForTest()
	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	return sess
}

// startQueueTestTurn streams a turn whose provider blocks until the turn is cancelled, and returns the channel
// that carries the send's error. It returns once the turn is active.
func startQueueTestTurn(t *testing.T, sess ACPSession) <-chan error {
	t.Helper()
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
		handle: SessionHandle{
			ID:       "h-queue",
			Provider: canvasacp.ProviderOpenCode,
			BoardID:  sess.BoardID,
			Model:    sess.Model,
		},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	sendErr := make(chan error, 1)
	go func() {
		_, err := StreamChat(sess.ID, "run long task", nil)
		sendErr <- err
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for provider Send to start")
	}
	require.Eventually(t, func() bool {
		active, ready, _, _ := defaultActiveTurns.turnSteerState(sess.ID)
		return active && ready
	}, 2*time.Second, 10*time.Millisecond)
	return sendErr
}

func TestEnqueueWithNoActiveTurnSignalsStart(t *testing.T) {
	sess := setupQueueTestSession(t)

	item, startNow, err := EnqueueChat(sess.ID, "hi", "")
	require.NoError(t, err)
	assert.True(t, startNow, "an idle, unpaused session must start draining")
	assert.Equal(t, "hi", item.Body)
	assert.Equal(t, sess.ID, item.SessionID)
	assert.NotEmpty(t, item.ID)

	list, err := ListChatQueue(sess.ID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, item.ID, list[0].ID)
}

func TestEnqueueDuringTurnDoesNotSignalStart(t *testing.T) {
	sess := setupQueueTestSession(t)
	sendErr := startQueueTestTurn(t, sess)

	_, startNow, err := EnqueueChat(sess.ID, "later", "")
	require.NoError(t, err)
	assert.False(t, startNow, "a running turn must not signal a start")

	_, ok, err := NextQueuedTurn(sess.ID)
	require.NoError(t, err)
	assert.False(t, ok, "a running turn must not pop the queue")

	require.NoError(t, InterruptChat(sess.ID))
	require.NoError(t, <-sendErr)
	require.False(t, GetActiveChatTurn(sess.ID).Active)

	_, ok, err = NextQueuedTurn(sess.ID)
	require.NoError(t, err)
	assert.False(t, ok, "a user interrupt pauses the queue")
}

func TestNextQueuedTurnRespectsPause(t *testing.T) {
	sess := setupQueueTestSession(t)

	queued, _, err := EnqueueChat(sess.ID, "queued", "")
	require.NoError(t, err)
	require.NoError(t, canvasstore.SetChatQueuePaused(background(), sess.ID, true))

	_, ok, err := NextQueuedTurn(sess.ID)
	require.NoError(t, err)
	assert.False(t, ok, "a paused queue must not pop")

	require.NoError(t, canvasstore.SetChatQueuePaused(background(), sess.ID, false))

	item, ok, err := NextQueuedTurn(sess.ID)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, queued.ID, item.ID)
	assert.Equal(t, "queued", item.Body)

	_, ok, err = NextQueuedTurn(sess.ID)
	require.NoError(t, err)
	assert.False(t, ok, "an empty queue must not pop")
}

func TestStreamErrorPausesQueue(t *testing.T) {
	sess := setupQueueTestSession(t)
	// A message waiting behind the failing turn is what the pause protects: only a non-empty queue is paused.
	_, _, err := EnqueueChat(sess.ID, "waiting behind the failure", "")
	require.NoError(t, err)
	prov := &scriptedChatProvider{
		onSend: func(_ context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindError, Title: "boom", Detail: "provider exploded"}
		},
	}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{
			ID:       "h-error",
			Provider: canvasacp.ProviderOpenCode,
			BoardID:  sess.BoardID,
			Model:    sess.Model,
		},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	_, err = StreamChat(sess.ID, "hello", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "provider exploded")

	stored, err := canvasstore.GetACPSession(background(), sess.ID)
	require.NoError(t, err)
	assert.True(t, stored.QueuePaused, "a failed turn pauses the queue")
}

func TestStreamInFlightConflictDoesNotPauseQueue(t *testing.T) {
	sess := setupQueueTestSession(t)
	running, err := defaultActiveTurns.begin(sess.ID, func() {})
	require.NoError(t, err)
	t.Cleanup(func() { defaultActiveTurns.end(sess.ID, running) })

	_, err = StreamChatWithAttachments(sess.ID, "second", "", nil)
	require.ErrorIs(t, err, ErrTurnInFlight)

	stored, err := canvasstore.GetACPSession(background(), sess.ID)
	require.NoError(t, err)
	assert.False(t, stored.QueuePaused, "a busy-session conflict belongs to no turn and must not pause")
}

// TestRequeueChatAtFrontPutsItemFirst: a drain that popped an item but could not start its turn puts the same body
// and attachments back at the head of the queue, ahead of everything queued after it.
func TestRequeueChatAtFrontPutsItemFirst(t *testing.T) {
	sess := setupQueueTestSession(t)
	const attachments = `[{"name":"a.txt","mime_type":"text/plain","kind":"file"}]`

	popped, _, err := EnqueueChat(sess.ID, "first", attachments)
	require.NoError(t, err)
	tail, _, err := EnqueueChat(sess.ID, "second", "")
	require.NoError(t, err)

	head, ok, err := NextQueuedTurn(sess.ID)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, popped.ID, head.ID)

	requeued, err := RequeueChatAtFront(sess.ID, head)
	require.NoError(t, err)
	assert.Equal(t, head.Body, requeued.Body)
	assert.Equal(t, head.AttachmentsJSON, requeued.AttachmentsJSON)

	list, err := ListChatQueue(sess.ID)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, requeued.ID, list[0].ID, "the re-queued item must be first")
	assert.Equal(t, head.Body, list[0].Body)
	assert.Equal(t, head.AttachmentsJSON, list[0].AttachmentsJSON)
	assert.Equal(t, tail.ID, list[1].ID, "the item queued behind it keeps its place")
}

// TestRequeueChatAtFrontRejectsBlankSession: a re-queue needs a session, like every other queue operation.
func TestRequeueChatAtFrontRejectsBlankSession(t *testing.T) {
	_, err := RequeueChatAtFront("  ", ChatQueueItem{Body: "hi"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "session id is required")
}

// cancelRecordingProvider records Cancel calls so a test can prove the provider was asked to stop even when the
// persisted session row is gone.
type cancelRecordingProvider struct {
	scriptedChatProvider
	canceled bool
}

func (p *cancelRecordingProvider) Cancel(SessionHandle) error {
	p.canceled = true
	return nil
}

// TestInterruptStillInterruptsWhenSessionRowIsGone: the live handle keeps a turn running after its persisted row went
// away, and the interrupt must still reach the provider. The queue pause is skipped for an empty queue (the row's
// cascade took the queued messages with it), so the interrupt itself reports no error.
func TestInterruptStillInterruptsWhenSessionRowIsGone(t *testing.T) {
	sess := setupQueueTestSession(t)
	// The send's own result is not asserted: the session row its bookkeeping persists against is gone.
	// The channel is still drained so the turn's goroutine never outlives the test and races teardown.
	sendErr := startQueueTestTurn(t, sess)

	require.NoError(t, canvasstore.DeleteACPSession(background(), sess.ID))

	require.NoError(t, InterruptChat(sess.ID))

	select {
	case err := <-sendErr:
		// The interrupt is what the test asserts; the send's own result is
		// logged so the turn goroutine never outlives the test.
		t.Logf("interrupted send returned: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the interrupted turn to end")
	}
	require.False(t, GetActiveChatTurn(sess.ID).Active, "the turn must end even after the session row went away")
}

// TestCancelStillCancelsWhenSessionRowIsGone: as with an interrupt, a cancel reaches the provider of a session whose
// persisted row is gone.
func TestCancelStillCancelsWhenSessionRowIsGone(t *testing.T) {
	sess := setupQueueTestSession(t)
	prov := &cancelRecordingProvider{}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{
			ID:       "h-cancel",
			Provider: canvasacp.ProviderOpenCode,
			BoardID:  sess.BoardID,
			Model:    sess.Model,
		},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	// Deleting the persisted row removes the queue too, so no pause write is attempted; the cancel still reaches the
	// provider.
	require.NoError(t, canvasstore.DeleteACPSession(background(), sess.ID))

	require.NoError(t, CancelChat(sess.ID))
	assert.True(t, prov.canceled, "the provider must be cancelled after the session row went away")
}

// TestInterruptWithEmptyQueueDoesNotPause: pressing Stop on a session with nothing queued must not leave a pause
// behind, or the next message the user queues sits there until they press Resume.
func TestInterruptWithEmptyQueueDoesNotPause(t *testing.T) {
	sess := setupQueueTestSession(t)
	require.NoError(t, InterruptChat(sess.ID))

	stored, err := canvasstore.GetACPSession(background(), sess.ID)
	require.NoError(t, err)
	assert.False(t, stored.QueuePaused, "an empty queue has nothing to pause")
}

// TestToolErrorDoesNotPauseQueue: a single failed tool call (an error event that names its tool) is not a turn-level
// failure. The turn carries on, so the queue behind it must keep draining.
func TestToolErrorDoesNotPauseQueue(t *testing.T) {
	sess := setupQueueTestSession(t)
	_, _, err := EnqueueChat(sess.ID, "queued behind it", "")
	require.NoError(t, err)

	prov := &scriptedChatProvider{
		onSend: func(_ context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindError, Tool: "bash", Detail: "command failed"}
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "I worked around it."}
		},
	}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{
			ID:       "h-tool-error",
			Provider: canvasacp.ProviderOpenCode,
			BoardID:  sess.BoardID,
			Model:    sess.Model,
		},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	_, err = StreamChat(sess.ID, "run the command", nil)
	require.Error(t, err, "a failed tool call still surfaces as the turn's error")
	assert.Contains(t, err.Error(), "command failed")

	stored, err := canvasstore.GetACPSession(background(), sess.ID)
	require.NoError(t, err)
	assert.False(t, stored.QueuePaused, "a tool failure is not a turn-level failure and must not pause the queue")
}

// TestCancelledTurnDoesNotPauseViaStreamError: interrupting a turn can make its provider emit an error event. The user
// pressed Stop, which pauses explicitly when it should, so the cancelled turn itself never pauses the queue.
func TestCancelledTurnDoesNotPauseViaStreamError(t *testing.T) {
	sess := setupQueueTestSession(t)
	started := make(chan struct{})
	prov := &scriptedChatProvider{
		onSend: func(ctx context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "Working..."}
			close(started)
			<-ctx.Done()
			out <- PatchEvent{Kind: canvasacp.EventKindError, Detail: "turn cancelled"}
		},
	}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{
			ID:       "h-cancelled",
			Provider: canvasacp.ProviderOpenCode,
			BoardID:  sess.BoardID,
			Model:    sess.Model,
		},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	sendErr := make(chan error, 1)
	go func() {
		_, err := StreamChat(sess.ID, "run long task", nil)
		sendErr <- err
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for provider Send to start")
	}
	require.Eventually(t, func() bool { return GetActiveChatTurn(sess.ID).Active },
		2*time.Second, 10*time.Millisecond)

	_, _, err := EnqueueChat(sess.ID, "steer me", "")
	require.NoError(t, err)
	require.NoError(t, interruptTurn(background(), sess.ID))

	t.Logf("steered send returned: %v", <-sendErr)
	require.False(t, GetActiveChatTurn(sess.ID).Active)

	stored, err := canvasstore.GetACPSession(background(), sess.ID)
	require.NoError(t, err)
	assert.False(t, stored.QueuePaused, "a cancelled turn must not pause the queue")
}

// TestCancelChatPausesNonEmptyQueue: a cancel kills the session, so the queue behind it must not start another turn.
// The pause is written while messages are still waiting.
func TestCancelChatPausesNonEmptyQueue(t *testing.T) {
	sess := setupQueueTestSession(t)
	prov := &cancelRecordingProvider{}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{
			ID:       "h-cancel-paused",
			Provider: canvasacp.ProviderOpenCode,
			BoardID:  sess.BoardID,
			Model:    sess.Model,
		},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	_, _, err := EnqueueChat(sess.ID, "waiting behind the cancel", "")
	require.NoError(t, err)

	require.NoError(t, CancelChat(sess.ID))
	assert.True(t, prov.canceled, "the cancel must reach the provider")

	stored, err := canvasstore.GetACPSession(background(), sess.ID)
	require.NoError(t, err)
	assert.True(t, stored.QueuePaused, "a cancel pauses a queue that still holds messages")
}

// TestEnqueueChatWithGitAccessMixedQueuePreservesCeilings: the sender that starts a drain can differ from the sender of
// a queued message. Each row keeps the ceiling it was enqueued with, and popping returns that exact flag in order.
func TestEnqueueChatWithGitAccessMixedQueuePreservesCeilings(t *testing.T) {
	sess := setupQueueTestSession(t)

	trusted, _, err := EnqueueChat(sess.ID, "trusted", "")
	require.NoError(t, err)
	denied, _, err := EnqueueChatWithGitAccess(sess.ID, "denied", "", false)
	require.NoError(t, err)
	allowed, _, err := EnqueueChatWithGitAccess(sess.ID, "allowed", "", true)
	require.NoError(t, err)

	assert.True(t, trusted.GitWrite, "the old enqueue is a trusted local message")
	assert.False(t, denied.GitWrite)
	assert.True(t, allowed.GitWrite)

	list, err := ListChatQueue(sess.ID)
	require.NoError(t, err)
	require.Len(t, list, 3)
	assert.Equal(t, []bool{true, false, true},
		[]bool{list[0].GitWrite, list[1].GitWrite, list[2].GitWrite})

	first, ok, err := NextQueuedTurn(sess.ID)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, trusted.ID, first.ID)
	assert.True(t, first.GitWrite)

	second, ok, err := NextQueuedTurn(sess.ID)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, denied.ID, second.ID)
	assert.False(t, second.GitWrite, "a drain started later must not raise a queued denial")

	third, ok, err := NextQueuedTurn(sess.ID)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, allowed.ID, third.ID)
	assert.True(t, third.GitWrite)
}

// TestRequeueChatAtFrontPreservesGitDenial: a popped denial that is requeued keeps denying, even though the requeue
// goes through the local enqueue path.
func TestRequeueChatAtFrontPreservesGitDenial(t *testing.T) {
	sess := setupQueueTestSession(t)
	_, _, err := EnqueueChatWithGitAccess(sess.ID, "denied", "", false)
	require.NoError(t, err)
	tail, _, err := EnqueueChat(sess.ID, "trusted tail", "")
	require.NoError(t, err)

	head, ok, err := NextQueuedTurn(sess.ID)
	require.NoError(t, err)
	require.True(t, ok)
	require.False(t, head.GitWrite)

	requeued, err := RequeueChatAtFront(sess.ID, head)
	require.NoError(t, err)
	assert.False(t, requeued.GitWrite, "a requeue must not raise the ceiling")

	list, err := ListChatQueue(sess.ID)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, requeued.ID, list[0].ID)
	assert.False(t, list[0].GitWrite)
	assert.Equal(t, tail.ID, list[1].ID)
	assert.True(t, list[1].GitWrite)
}

func TestSteerDeferredDedupeByQueueID(t *testing.T) {
	sess := setupQueueTestSession(t)
	turn, err := defaultActiveTurns.begin(sess.ID, func() {})
	require.NoError(t, err)
	t.Cleanup(func() { defaultActiveTurns.end(sess.ID, turn) })

	require.True(t, defaultActiveTurns.tryParkDeferredSteer(sess.ID, deferredSteer{
		body: "first text", queueID: "ccq-same", gitWrite: true,
	}))
	require.True(t, defaultActiveTurns.tryParkDeferredSteer(sess.ID, deferredSteer{
		body: "edited text", queueID: "ccq-same", gitWrite: true,
	}))
	parked := defaultActiveTurns.markProviderReady(sess.ID, turn)
	require.Len(t, parked, 1, "the same queued steer must be parked once")
	assert.Equal(t, "edited text", parked[0].body)
}

func TestSteerDeferredDeletedQueuedItemIsSkipped(t *testing.T) {
	sess := setupQueueTestSession(t)
	queued, _, err := EnqueueChat(sess.ID, "delete me", "")
	require.NoError(t, err)
	fake := canvasacp.NewFakeProvider(canvasacp.ProviderOpenCode)
	handle, err := fake.StartSession(background(), sess.BoardID, sess.Model, nil)
	require.NoError(t, err)
	entry := chatEntry{provider: fake, handle: handle}
	turn, err := defaultActiveTurns.begin(sess.ID, func() {})
	require.NoError(t, err)
	t.Cleanup(func() { defaultActiveTurns.end(sess.ID, turn) })

	require.True(t, defaultActiveTurns.tryParkDeferredSteer(sess.ID, deferredSteer{
		body: "delete me", queueID: queued.ID, gitWrite: true,
	}))
	require.NoError(t, canvasstore.DeleteChatQueueItem(background(), queued.ID))
	parked := defaultActiveTurns.markProviderReady(sess.ID, turn)
	drainDeferredSteers(background(), background(), sess.ID, entry, parked)
	assert.Empty(t, fake.Supplements(handle.ID), "a queued steer deleted while starting must not be injected")
}

func TestSteerDeferredEditedQueuedItemUsesFreshText(t *testing.T) {
	sess := setupQueueTestSession(t)
	queued, _, err := EnqueueChat(sess.ID, "original", "")
	require.NoError(t, err)
	fake := canvasacp.NewFakeProvider(canvasacp.ProviderOpenCode)
	handle, err := fake.StartSession(background(), sess.BoardID, sess.Model, nil)
	require.NoError(t, err)
	entry := chatEntry{provider: fake, handle: handle}
	turn, err := defaultActiveTurns.begin(sess.ID, func() {})
	require.NoError(t, err)
	t.Cleanup(func() { defaultActiveTurns.end(sess.ID, turn) })

	require.True(t, defaultActiveTurns.tryParkDeferredSteer(sess.ID, deferredSteer{
		body: "original", queueID: queued.ID, gitWrite: true,
	}))
	_, err = canvasstore.UpdateChatQueueItem(background(), queued.ID, "edited while starting")
	require.NoError(t, err)
	parked := defaultActiveTurns.markProviderReady(sess.ID, turn)
	drainDeferredSteers(background(), background(), sess.ID, entry, parked)
	assert.Equal(t, []string{"edited while starting"}, fake.Supplements(handle.ID),
		"the deferred steer must inject the edited queue row body")
	list, err := ListChatQueue(sess.ID)
	require.NoError(t, err)
	assert.Empty(t, list, "the injected queue row is deleted")
}

// failingSteerFakeProvider keeps FakeProvider's stream behavior but rejects
// every live supplement.
type failingSteerFakeProvider struct {
	*canvasacp.FakeProvider
}

func (p *failingSteerFakeProvider) InjectSupplement(
	context.Context, SessionHandle, string,
) error {
	return errors.New("inject failed")
}

func TestSteerDeferredInjectionFailureKeepsQueuePriority(t *testing.T) {
	sess := setupQueueTestSession(t)
	first, _, err := EnqueueChat(sess.ID, "first", "")
	require.NoError(t, err)
	second, _, err := EnqueueChat(sess.ID, "second", "")
	require.NoError(t, err)
	fake := canvasacp.NewFakeProvider(canvasacp.ProviderOpenCode)
	handle, err := fake.StartSession(background(), sess.BoardID, sess.Model, nil)
	require.NoError(t, err)
	entry := chatEntry{provider: &failingSteerFakeProvider{FakeProvider: fake}, handle: handle}
	turn, err := defaultActiveTurns.begin(sess.ID, func() {})
	require.NoError(t, err)
	t.Cleanup(func() { defaultActiveTurns.end(sess.ID, turn) })

	require.True(t, defaultActiveTurns.tryParkDeferredSteer(sess.ID, deferredSteer{
		body: "second", queueID: second.ID, gitWrite: true,
	}))
	parked := defaultActiveTurns.markProviderReady(sess.ID, turn)
	drainDeferredSteers(background(), background(), sess.ID, entry, parked)

	items, err := canvasstore.ListChatQueue(background(), sess.ID)
	require.NoError(t, err)
	bodies := make([]string, 0, len(items))
	for _, it := range items {
		bodies = append(bodies, it.Body)
	}
	assert.Equal(t, []string{"second", "first"}, bodies,
		"a failed queued injection must move back to the front of the queue")
	_ = first
}

// earlyFailSendProvider blocks Send until released, then fails it before the
// provider marks itself ready.
type earlyFailSendProvider struct {
	*canvasacp.FakeProvider
	started   chan struct{}
	release   chan struct{}
	startOnce sync.Once
}

func (p *earlyFailSendProvider) Send(
	context.Context, SessionHandle, string,
) (<-chan PatchEvent, error) {
	p.startOnce.Do(func() { close(p.started) })
	<-p.release
	return nil, errors.New("send failed before ready")
}

func TestSteerDirectDeferredSurvivesEarlySendFailure(t *testing.T) {
	sess := setupQueueTestSession(t)
	fake := canvasacp.NewFakeProvider(canvasacp.ProviderOpenCode)
	handle, err := fake.StartSession(background(), sess.BoardID, sess.Model, nil)
	require.NoError(t, err)
	prov := &earlyFailSendProvider{
		FakeProvider: fake,
		started:      make(chan struct{}),
		release:      make(chan struct{}),
	}
	defaultChatStore.set(sess.ID, chatEntry{provider: prov, handle: handle})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	sendErr := make(chan error, 1)
	go func() {
		_, err := StreamChat(sess.ID, "run long task", nil)
		sendErr <- err
	}()
	select {
	case <-prov.started:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for provider Send to start")
	}
	require.Eventually(t, func() bool {
		active, ready, _, _ := defaultActiveTurns.turnSteerState(sess.ID)
		return active && !ready
	}, 2*time.Second, 10*time.Millisecond)

	require.True(t, defaultActiveTurns.tryParkDeferredSteer(sess.ID, deferredSteer{
		body: "do not lose me", gitWrite: true,
	}))

	close(prov.release)
	select {
	case err := <-sendErr:
		require.Error(t, err, "the early provider failure still surfaces")
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the failed turn to finish")
	}
	list, err := ListChatQueue(sess.ID)
	require.NoError(t, err)
	require.Len(t, list, 1, "an un-drained direct steer must be parked in the session queue")
	assert.Equal(t, "do not lose me", list[0].Body)
	assert.True(t, list[0].GitWrite, "the parked steer keeps its Git ceiling")
}

func TestHasAttachmentsJSON(t *testing.T) {
	assert.False(t, hasAttachmentsJSON(""))
	assert.False(t, hasAttachmentsJSON("   "))
	assert.False(t, hasAttachmentsJSON("[]"))
	assert.False(t, hasAttachmentsJSON(" [ ] "))
	assert.False(t, hasAttachmentsJSON("null"))
	assert.True(t, hasAttachmentsJSON(`[{"name":"a.png"}]`))
	assert.True(t, hasAttachmentsJSON("not-json"))
}
