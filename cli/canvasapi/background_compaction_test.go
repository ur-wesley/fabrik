package canvasapi

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

type preparedCompactionTestProvider struct {
	*scriptedChatProvider
	mu           sync.Mutex
	threshold    int
	prepared     *canvasacp.PreparedCompaction
	prepareErr   error
	applyNewID   string
	applyErr     error
	prepareCalls int
	applyCalls   int
	discardCalls int
	prepareGate  <-chan struct{}
}

func (p *preparedCompactionTestProvider) PrepareCompaction(
	ctx context.Context, _ SessionHandle,
) (*canvasacp.PreparedCompaction, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.mu.Lock()
	gate := p.prepareGate
	p.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.prepareCalls++
	return p.prepared, p.prepareErr
}

func (p *preparedCompactionTestProvider) ApplyPreparedCompaction(
	ctx context.Context, _ SessionHandle, _ canvasacp.PreparedCompaction,
) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.applyCalls++
	return p.applyNewID, p.applyErr
}

func (p *preparedCompactionTestProvider) DiscardPreparedCompaction(
	_ context.Context, _ SessionHandle, _ canvasacp.PreparedCompaction,
) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.discardCalls++
	return nil
}

func (p *preparedCompactionTestProvider) CompactionThreshold(_ SessionHandle) int {
	return p.threshold
}

func (p *preparedCompactionTestProvider) counts() (prepare, apply, discard int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.prepareCalls, p.applyCalls, p.discardCalls
}

func waitForBackgroundCompactionState(
	t *testing.T, svc *BackgroundCompactionService, sid, want string,
) {
	t.Helper()
	require.Eventually(t, func() bool {
		svc.mu.Lock()
		defer svc.mu.Unlock()
		entry := svc.entries[sid]
		return entry != nil && entry.state == want
	}, 2*time.Second, 10*time.Millisecond)
}

func setupBackgroundCompactionSession(
	t *testing.T, provider, model string, usedTokens int,
) (context.Context, Board, ACPSession) {
	t.Helper()
	_, b := setupToolsTestBoard(t)
	ResetForTest()
	t.Cleanup(func() { SetCompactionServices(nil, nil) })
	ctx := context.Background()
	sess, err := canvasstore.CreateACPSession(ctx, b.ID, provider, model, "{}")
	require.NoError(t, err)
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sess.ID, "ps-src"))
	updated, err := canvasstore.RecordACPSessionUsage(ctx, sess.ID, canvasstore.ACPSessionTurnUsage{
		LastContextTokens: usedTokens,
	})
	require.NoError(t, err)
	return ctx, b, updated
}

func TestShouldPrepareBackgroundCompaction(t *testing.T) {
	assert.True(t, ShouldPrepareBackgroundCompaction(130_000, 100_000, 200_000, true))
	assert.False(t, ShouldPrepareBackgroundCompaction(129_999, 100_000, 200_000, true))
	assert.False(t, ShouldPrepareBackgroundCompaction(150_000, 100_000, 200_000, false))
	assert.False(t, ShouldPrepareBackgroundCompaction(150_000, 100_000, 0, true))
	assert.False(t, ShouldPrepareBackgroundCompaction(0, 0, 200_000, true))
}

func TestBackgroundCompactionApplyReason(t *testing.T) {
	prepared := canvasacp.PreparedCompaction{
		NativeThreadID:       "copy",
		SourceNativeThreadID: "source",
		CutPoint:             "cut",
		TokensAtCut:          45_000,
		AfterTokenCount:      8_000,
	}

	assert.Equal(t, "compaction_command",
		BackgroundCompactionApplyReason(prepared, true, false, 50_000, 40_000, 67_000))
	assert.Equal(t, "",
		BackgroundCompactionApplyReason(prepared, true, true, 50_000, 40_000, 67_000))
	assert.Equal(t, "",
		BackgroundCompactionApplyReason(prepared, false, false, 50_000, 40_000, 67_000))
	assert.Equal(t, "compaction_due",
		BackgroundCompactionApplyReason(prepared, false, false, 60_000, 50_000, 67_000))
	assert.Equal(t, "",
		BackgroundCompactionApplyReason(prepared, false, false, 60_000, 50_000, 0))
	assert.Equal(t, "does_not_fit",
		BackgroundCompactionApplyReason(canvasacp.PreparedCompaction{
			TokensAtCut: 45_000, AfterTokenCount: 55_000,
		}, true, false, 60_000, 50_000, 67_000))
	assert.Equal(t, "does_not_fit",
		BackgroundCompactionApplyReason(canvasacp.PreparedCompaction{
			TokensAtCut: 1_000, AfterTokenCount: 8_000,
		}, true, false, 60_000, 50_000, 67_000))
}

type recordedCanvasEvent struct {
	name, boardID, sessionID string
	payload                  map[string]any
}

func TestBackgroundCompactionPrepareAndApplyReady(t *testing.T) {
	ctx, b, sess := setupBackgroundCompactionSession(t, "opencode", "fake-default", 150_000)
	prov := &preparedCompactionTestProvider{
		scriptedChatProvider: &scriptedChatProvider{},
		threshold:            200_000,
		prepared: &canvasacp.PreparedCompaction{
			NativeThreadID:       "fork-1",
			SourceNativeThreadID: "ps-src",
			CutPoint:             "cut-1",
			TokensAtCut:          150_000,
			AfterTokenCount:      8_000,
		},
		applyNewID: "fork-1",
	}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{
			ID:                "h-bg-1",
			Provider:          canvasacp.ProviderOpenCode,
			BoardID:           b.ID,
			Model:             "fake-default",
			ProviderSessionID: "ps-src",
		},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	var events []recordedCanvasEvent
	SetControlPlaneHooks(func(name, boardID, sessionID string, payload map[string]any) {
		events = append(events, recordedCanvasEvent{name: name, boardID: boardID, sessionID: sessionID, payload: payload})
	}, nil)
	svc := NewBackgroundCompactionService()
	t.Cleanup(svc.Stop)
	SetCompactionServices(nil, svc)

	svc.OnTurnCompleted(ctx, sess, 100_000)
	waitForBackgroundCompactionState(t, svc, sess.ID, "ready")

	updated, err := CompactChatWithOptions(sess.ID, CompactChatOptions{})
	require.NoError(t, err)
	prepareCalls, applyCalls, discardCalls := prov.counts()
	assert.Equal(t, 1, prepareCalls)
	assert.Equal(t, 1, applyCalls)
	assert.Equal(t, 0, discardCalls)
	assert.Equal(t, "fork-1", updated.ProviderSessionID)
	assert.Equal(t, 8_000, updated.LastContextTokens)
	assert.NotEmpty(t, updated.LastCompactedAt)

	msgs := compactMarkerMessages(t, sess.ID)
	require.NotEmpty(t, msgs)
	var activity []PatchEvent
	require.NotNil(t, msgs[len(msgs)-1].ActivityJSON)
	require.NoError(t, json.Unmarshal([]byte(*msgs[len(msgs)-1].ActivityJSON), &activity))
	require.NotEmpty(t, activity)
	assert.Equal(t, canvasacp.EventKindCompaction, activity[0].Kind)

	require.Len(t, events, 1)
	assert.Equal(t, CanvasEventChatCompacted, events[0].name)
	assert.Equal(t, b.ID, events[0].boardID)
	assert.Equal(t, sess.ID, events[0].sessionID)

	entry, ok := defaultChatStore.get(sess.ID)
	require.True(t, ok)
	assert.Equal(t, "fork-1", entry.handle.ProviderSessionID)

	// Applied entry is consumed.
	svc.mu.Lock()
	_, exists := svc.entries[sess.ID]
	svc.mu.Unlock()
	assert.False(t, exists)
}

func TestBackgroundCompactionMaybeApplyBeforeTurnWhenDue(t *testing.T) {
	ctx, b, sess := setupBackgroundCompactionSession(t, "opencode", "fake-default", 45_000)
	prov := &preparedCompactionTestProvider{
		scriptedChatProvider: &scriptedChatProvider{},
		threshold:            67_000,
		prepared: &canvasacp.PreparedCompaction{
			NativeThreadID:       "fork-due",
			SourceNativeThreadID: "ps-src",
			CutPoint:             "cut-due",
			TokensAtCut:          45_000,
			AfterTokenCount:      8_000,
		},
		applyNewID: "fork-due",
	}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{
			ID:                "h-bg-due",
			Provider:          canvasacp.ProviderOpenCode,
			BoardID:           b.ID,
			Model:             "fake-default",
			ProviderSessionID: "ps-src",
		},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	svc := NewBackgroundCompactionService()
	t.Cleanup(svc.Stop)
	SetCompactionServices(nil, svc)

	svc.OnTurnCompleted(ctx, sess, 30_000)
	waitForBackgroundCompactionState(t, svc, sess.ID, "ready")

	// Before the next turn the context has grown from 45k to 60k; the next
	// growth would pass the 67k compaction point.
	grown, err := canvasstore.RecordACPSessionUsage(ctx, sess.ID, canvasstore.ACPSessionTurnUsage{
		LastContextTokens: 60_000,
	})
	require.NoError(t, err)

	// Another slash command never applies the copy and keeps it ready.
	assert.False(t, svc.MaybeApplyBeforeTurn(ctx, sess.ID, grown, "/compact focus on auth"))
	waitForBackgroundCompactionState(t, svc, sess.ID, "ready")
	assert.True(t, svc.MaybeApplyBeforeTurn(ctx, sess.ID, grown, "next question"))

	prepareCalls, applyCalls, discardCalls := prov.counts()
	assert.Equal(t, 1, prepareCalls)
	assert.Equal(t, 1, applyCalls)
	assert.Equal(t, 0, discardCalls)
	updated, err := canvasstore.GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, "fork-due", updated.ProviderSessionID)
}

func TestBackgroundCompactionInvalidateDiscardsReadyCopy(t *testing.T) {
	ctx, b, sess := setupBackgroundCompactionSession(t, "opencode", "fake-default", 150_000)
	prov := &preparedCompactionTestProvider{
		scriptedChatProvider: &scriptedChatProvider{},
		threshold:            200_000,
		prepared: &canvasacp.PreparedCompaction{
			NativeThreadID:       "fork-inv",
			SourceNativeThreadID: "ps-src",
			CutPoint:             "cut-inv",
			TokensAtCut:          150_000,
			AfterTokenCount:      8_000,
		},
		applyNewID: "fork-inv",
	}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{
			ID:                "h-bg-inv",
			Provider:          canvasacp.ProviderOpenCode,
			BoardID:           b.ID,
			Model:             "fake-default",
			ProviderSessionID: "ps-src",
		},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	svc := NewBackgroundCompactionService()
	t.Cleanup(svc.Stop)
	SetCompactionServices(nil, svc)

	svc.OnTurnCompleted(ctx, sess, 100_000)
	waitForBackgroundCompactionState(t, svc, sess.ID, "ready")

	svc.Invalidate(sess.ID)
	applied, _ := svc.TryApplyReady(ctx, sess.ID, sess)
	assert.False(t, applied)
	_, applyCalls, discardCalls := prov.counts()
	assert.Equal(t, 0, applyCalls)
	assert.Equal(t, 1, discardCalls)
}

func TestBackgroundCompactionConcurrentPrepareInvalidateStop(t *testing.T) {
	ctx, b, sess := setupBackgroundCompactionSession(t, "opencode", "fake-default", 150_000)
	prov := &preparedCompactionTestProvider{
		scriptedChatProvider: &scriptedChatProvider{},
		threshold:            200_000,
		prepared: &canvasacp.PreparedCompaction{
			NativeThreadID:       "fork-race",
			SourceNativeThreadID: "ps-src",
			CutPoint:             "cut-race",
			TokensAtCut:          150_000,
			AfterTokenCount:      8_000,
		},
		applyNewID: "fork-race",
	}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{
			ID:                "h-bg-race",
			Provider:          canvasacp.ProviderOpenCode,
			BoardID:           b.ID,
			Model:             "fake-default",
			ProviderSessionID: "ps-src",
		},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	svc := NewBackgroundCompactionService()
	svc.Start(ctx)
	t.Cleanup(svc.Stop)
	SetCompactionServices(nil, svc)

	for i := 0; i < 25; i++ {
		gate := make(chan struct{})
		prov.mu.Lock()
		prov.prepareGate = gate
		prov.mu.Unlock()
		svc.OnTurnCompleted(ctx, sess, 100_000)
		waitForBackgroundCompactionState(t, svc, sess.ID, "preparing")
		var wg sync.WaitGroup
		wg.Add(5)
		go func() {
			defer wg.Done()
			close(gate)
		}()
		go func() {
			defer wg.Done()
			svc.Invalidate(sess.ID)
		}()
		go func() {
			defer wg.Done()
			_, _ = svc.TryApplyReady(ctx, sess.ID, sess)
		}()
		go func() {
			defer wg.Done()
			_ = svc.MaybeApplyBeforeTurn(ctx, sess.ID, sess, "next question")
		}()
		go func() {
			defer wg.Done()
			svc.Stop()
		}()
		wg.Wait()
	}
	svc.Stop()
}

func TestBackgroundCompactionSkipsWhenDisabled(t *testing.T) {
	ctx, b, sess := setupBackgroundCompactionSession(t, "opencode", "fake-default", 150_000)
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	require.NoError(t, err)
	cfg.ACP.BackgroundCompaction = false
	_, err = canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	prov := &preparedCompactionTestProvider{
		scriptedChatProvider: &scriptedChatProvider{},
		threshold:            200_000,
		prepared:             &canvasacp.PreparedCompaction{NativeThreadID: "fork-off"},
		applyNewID:           "fork-off",
	}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{
			ID:                "h-bg-off",
			Provider:          canvasacp.ProviderOpenCode,
			BoardID:           b.ID,
			Model:             "fake-default",
			ProviderSessionID: "ps-src",
		},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	svc := NewBackgroundCompactionService()
	t.Cleanup(svc.Stop)
	svc.OnTurnCompleted(ctx, sess, 100_000)
	time.Sleep(40 * time.Millisecond)
	prepareCalls, _, _ := prov.counts()
	assert.Equal(t, 0, prepareCalls)
}
