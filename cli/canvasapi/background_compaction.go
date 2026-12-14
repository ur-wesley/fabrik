package canvasapi

import (
	"context"
	"log"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// backgroundCompactionStartRatio mirrors t3code's BackgroundCompaction.ts:
// start preparing when the session is at 65% of its compaction point.
const backgroundCompactionStartRatio = 0.65

// ShouldPrepareBackgroundCompaction reports whether a session's context is
// close enough to the provider's compaction point to prepare a copy beside it.
func ShouldPrepareBackgroundCompaction(usedTokens, prevUsedTokens, threshold int, enabled bool) bool {
	if !enabled || threshold <= 0 || usedTokens <= 0 {
		return false
	}
	_ = prevUsedTokens
	return float64(usedTokens) >= backgroundCompactionStartRatio*float64(threshold)
}

// BackgroundCompactionApplyReason reports why a starting run should switch to
// a prepared compaction copy: "compaction_command" for a bare /compact,
// "compaction_due" when the next growth would pass the threshold,
// "does_not_fit" when the copy plus tail would not stay below the threshold,
// or "" when the copy should stay ready for later.
func BackgroundCompactionApplyReason(
	prepared canvasacp.PreparedCompaction,
	isBareCompact, isOtherSlash bool,
	usedTokens, prevUsedTokens, threshold int,
) string {
	if isOtherSlash {
		return ""
	}
	if prepared.AfterTokenCount > 0 {
		if usedTokens <= 0 || threshold <= 0 {
			return ""
		}
		atCut := prepared.TokensAtCut
		if atCut <= 0 {
			// Unknown cut: assume the copy already covers the current context
			// rather than counting the whole context as tail.
			atCut = usedTokens
		}
		tailTokens := usedTokens - atCut
		if tailTokens < 0 {
			tailTokens = 0
		}
		if prepared.AfterTokenCount+tailTokens >= threshold {
			return "does_not_fit"
		}
	}
	if isBareCompact {
		return "compaction_command"
	}
	if usedTokens <= 0 || prevUsedTokens <= 0 || threshold <= 0 {
		return ""
	}
	growth := usedTokens - prevUsedTokens
	if growth < 0 {
		growth = 0
	}
	if usedTokens+growth >= threshold {
		return "compaction_due"
	}
	return ""
}

type backgroundCompactionEntry struct {
	state                   string
	sourceProvider          string
	sourceModel             string
	sourceProviderSessionID string
	usedTokensAtCut         int
	prepared                *canvasacp.PreparedCompaction
	provider                canvasacp.PreparedCompactionProvider
	handle                  canvasacp.SessionHandle
	cancel                  context.CancelFunc
}

// BackgroundCompactionService prepares provider-native compaction copies in
// the background so a later turn can switch to one without blocking. At most
// one entry exists per session.
type BackgroundCompactionService struct {
	mu      sync.Mutex
	entries map[string]*backgroundCompactionEntry
	rootCtx context.Context
	cancel  context.CancelFunc
}

// NewBackgroundCompactionService constructs a background compaction service.
func NewBackgroundCompactionService() *BackgroundCompactionService {
	return &BackgroundCompactionService{entries: map[string]*backgroundCompactionEntry{}}
}

// Start installs the service lifetime context for preparation work.
func (s *BackgroundCompactionService) Start(ctx context.Context) {
	if s == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.entries == nil {
		s.entries = map[string]*backgroundCompactionEntry{}
	}
	if s.cancel != nil {
		s.cancel()
	}
	s.rootCtx, s.cancel = context.WithCancel(ctx)
}

// OnTurnCompleted checks whether the session's provider supports prepared
// compaction and whether the context crossed the preparation threshold. When
// so, it reserves the session and prepares a copy in the background.
func (s *BackgroundCompactionService) OnTurnCompleted(
	ctx context.Context, sess ACPSession, prevUsedTokens int,
) {
	if s == nil {
		return
	}
	sid := strings.TrimSpace(sess.ID)
	if sid == "" {
		return
	}
	ctx = nonNilContext(ctx)
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil || !cfg.ACP.BackgroundCompaction {
		return
	}
	entry, ok := liveEntryForCompaction(ctx, sid, sess)
	if !ok || entry.provider == nil {
		return
	}
	pp, ok := entry.provider.(canvasacp.PreparedCompactionProvider)
	if !ok {
		return
	}
	threshold := pp.CompactionThreshold(entry.handle)
	if !ShouldPrepareBackgroundCompaction(
		sess.LastContextTokens, prevUsedTokens, threshold, cfg.ACP.BackgroundCompaction,
	) {
		return
	}

	s.mu.Lock()
	if s.entries == nil {
		s.entries = map[string]*backgroundCompactionEntry{}
	}
	if _, exists := s.entries[sid]; exists {
		s.mu.Unlock()
		return
	}
	base := s.rootCtx
	if base == nil {
		base = context.Background()
	}
	prepCtx, cancel := context.WithCancel(base)
	be := &backgroundCompactionEntry{
		state:                   "preparing",
		sourceProvider:          strings.TrimSpace(sess.Provider),
		sourceModel:             strings.TrimSpace(sess.Model),
		sourceProviderSessionID: strings.TrimSpace(sess.ProviderSessionID),
		usedTokensAtCut:         sess.LastContextTokens,
		provider:                pp,
		handle:                  entry.handle,
		cancel:                  cancel,
	}
	s.entries[sid] = be
	s.mu.Unlock()

	go s.prepare(prepCtx, sid, be)
}

func (s *BackgroundCompactionService) prepare(
	prepCtx context.Context, sid string, be *backgroundCompactionEntry,
) {
	prepared, err := be.provider.PrepareCompaction(prepCtx, be.handle)
	if prepCtx.Err() != nil {
		s.dropEntryAndDiscard(sid, be, prepared)
		return
	}

	s.mu.Lock()
	cur, ok := s.entries[sid]
	if !ok || cur != be || be.state != "preparing" {
		s.mu.Unlock()
		if prepCtx.Err() == nil && prepared != nil {
			discardPreparedCompaction(be.provider, be.handle, prepared)
		}
		return
	}
	if err != nil || prepared == nil {
		delete(s.entries, sid)
		cancel := be.cancel
		be.cancel = nil
		s.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		if prepared != nil {
			discardPreparedCompaction(be.provider, be.handle, prepared)
		}
		return
	}
	be.prepared = prepared
	be.state = "ready"
	cancel := be.cancel
	be.cancel = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// TryApplyReady applies a prepared copy for an explicit /compact when one is
// ready and fits the current context.
func (s *BackgroundCompactionService) TryApplyReady(
	ctx context.Context, sid string, sess ACPSession,
) (bool, int) {
	return s.tryApplyReady(ctx, sid, sess, "")
}

func (s *BackgroundCompactionService) tryApplyReady(
	ctx context.Context, sid string, sess ACPSession, trigger string,
) (bool, int) {
	if s == nil {
		return false, 0
	}
	sid = strings.TrimSpace(sid)
	if sid == "" {
		return false, 0
	}
	ctx = nonNilContext(ctx)

	s.mu.Lock()
	be := s.entries[sid]
	if be == nil || be.state != "ready" || be.prepared == nil || be.provider == nil {
		s.mu.Unlock()
		return false, 0
	}
	if !backgroundCompactionSourceMatches(be, sess) {
		delete(s.entries, sid)
		prepared := be.prepared
		provider, handle := be.provider, be.handle
		s.mu.Unlock()
		if prepared != nil {
			discardPreparedCompaction(provider, handle, prepared)
		}
		return false, 0
	}
	threshold := be.provider.CompactionThreshold(be.handle)
	prepared := *be.prepared
	if prepared.TokensAtCut <= 0 {
		prepared.TokensAtCut = be.usedTokensAtCut
	}
	reason := BackgroundCompactionApplyReason(
		prepared, true, false, sess.LastContextTokens, be.usedTokensAtCut, threshold,
	)
	if reason == "does_not_fit" {
		delete(s.entries, sid)
		orig := be.prepared
		provider, handle := be.provider, be.handle
		s.mu.Unlock()
		if orig != nil {
			discardPreparedCompaction(provider, handle, orig)
		}
		return false, 0
	}
	if reason == "" {
		s.mu.Unlock()
		return false, 0
	}
	s.mu.Unlock()

	return s.applyPrepared(ctx, sid, sess, be, trigger)
}

// MaybeApplyBeforeTurn decides whether a starting turn should consume the
// ready prepared copy: bare /compact takes it, other slash commands never do,
// and normal turns take it when the next growth would pass the compaction
// point. A copy that no longer fits or whose source moved on is invalidated.
func (s *BackgroundCompactionService) MaybeApplyBeforeTurn(
	ctx context.Context, sid string, sess ACPSession, message string,
) bool {
	if s == nil {
		return false
	}
	sid = strings.TrimSpace(sid)
	if sid == "" {
		return false
	}
	ctx = nonNilContext(ctx)

	s.mu.Lock()
	be := s.entries[sid]
	if be == nil || be.state != "ready" || be.prepared == nil || be.provider == nil {
		s.mu.Unlock()
		return false
	}
	if !backgroundCompactionSourceMatches(be, sess) {
		delete(s.entries, sid)
		prepared := be.prepared
		provider, handle := be.provider, be.handle
		s.mu.Unlock()
		if prepared != nil {
			discardPreparedCompaction(provider, handle, prepared)
		}
		return false
	}
	msg := strings.TrimSpace(message)
	isBareCompact := strings.EqualFold(msg, "/compact")
	isOtherSlash := strings.HasPrefix(msg, "/") && !isBareCompact
	threshold := be.provider.CompactionThreshold(be.handle)
	prepared := *be.prepared
	if prepared.TokensAtCut <= 0 {
		prepared.TokensAtCut = be.usedTokensAtCut
	}
	reason := BackgroundCompactionApplyReason(
		prepared, isBareCompact, isOtherSlash, sess.LastContextTokens, be.usedTokensAtCut, threshold,
	)
	if reason == "does_not_fit" {
		delete(s.entries, sid)
		orig := be.prepared
		provider, handle := be.provider, be.handle
		s.mu.Unlock()
		if orig != nil {
			discardPreparedCompaction(provider, handle, orig)
		}
		return false
	}
	if reason == "" {
		s.mu.Unlock()
		return false
	}
	s.mu.Unlock()

	applied, _ := s.applyPrepared(ctx, sid, sess, be, "background")
	return applied
}

// applyPrepared switches a ready entry to applying, applies the provider copy
// and commits the new provider session id and compaction state. A copy dropped
// by Invalidate while it was being applied is never committed.
func (s *BackgroundCompactionService) applyPrepared(
	ctx context.Context, sid string, sess ACPSession, be *backgroundCompactionEntry, trigger string,
) (bool, int) {
	s.mu.Lock()
	cur, ok := s.entries[sid]
	if !ok || cur != be || be.state != "ready" || be.prepared == nil || be.provider == nil {
		s.mu.Unlock()
		return false, 0
	}
	if !backgroundCompactionSourceMatches(be, sess) {
		delete(s.entries, sid)
		orig := be.prepared
		provider, handle := be.provider, be.handle
		s.mu.Unlock()
		if orig != nil {
			discardPreparedCompaction(provider, handle, orig)
		}
		return false, 0
	}
	be.state = "applying"
	provider, handle := be.provider, be.handle
	prepared := *be.prepared
	s.mu.Unlock()

	if strings.TrimSpace(handle.ProviderSessionID) == "" {
		handle.ProviderSessionID = strings.TrimSpace(be.sourceProviderSessionID)
	}
	newID, err := provider.ApplyPreparedCompaction(ctx, handle, prepared)
	if err != nil || strings.TrimSpace(newID) == "" {
		s.mu.Lock()
		if s.entries[sid] == be {
			delete(s.entries, sid)
		}
		s.mu.Unlock()
		discardPreparedCompaction(provider, handle, &prepared)
		return false, 0
	}
	newID = strings.TrimSpace(newID)

	s.mu.Lock()
	if s.entries[sid] != be || be.state != "applying" {
		s.mu.Unlock()
		discardCopy := prepared
		discardCopy.NativeThreadID = newID
		discardPreparedCompaction(provider, handle, &discardCopy)
		return false, 0
	}
	delete(s.entries, sid)
	s.mu.Unlock()

	updated, uerr := canvasstore.SetACPSessionProviderSessionID(ctx, sid, newID)
	if uerr != nil {
		log.Printf("canvasapi: background compaction apply session %s: %v", sid, uerr)
		discardCopy := prepared
		discardCopy.NativeThreadID = newID
		discardPreparedCompaction(provider, handle, &discardCopy)
		return false, 0
	}
	if updated.ReplayPending || sess.ReplayPending {
		//nolint:errcheck,gosec // best-effort replay-flag clear after switching to the compacted copy.
		canvasstore.SetACPSessionReplayPending(ctx, sid, false)
	}
	defaultChatStore.update(sid, func(h *SessionHandle) {
		h.ProviderSessionID = newID
	})
	afterTokens := max(0, prepared.AfterTokenCount)
	if _, err := canvasstore.RecordACPSessionCompacted(ctx, sid, afterTokens); err != nil {
		log.Printf("canvasapi: record background compaction for session %s: %v", sid, err)
	}

	if _, err := canvasstore.AppendChatMessage(
		ctx, sid, "assistant", "", "", compactionMarkerActivityJSONForTrigger(trigger),
	); err != nil {
		log.Printf("canvasapi: record compaction marker for session %s: %v", sid, err)
	}
	boardID := strings.TrimSpace(sess.BoardID)
	if boardID == "" {
		boardID = strings.TrimSpace(updated.BoardID)
	}
	emitControlEvent(CanvasEventChatCompacted, boardID, sid, map[string]any{"trigger": trigger})
	return true, afterTokens
}

// Invalidate cancels preparation and discards any ready prepared copy for a
// session.
func (s *BackgroundCompactionService) Invalidate(sessionID string) {
	if s == nil {
		return
	}
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return
	}
	s.mu.Lock()
	be := s.entries[sid]
	if be == nil {
		s.mu.Unlock()
		return
	}
	delete(s.entries, sid)
	cancel := be.cancel
	be.cancel = nil
	state := be.state
	prepared := be.prepared
	provider := be.provider
	handle := be.handle
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if state == "ready" && prepared != nil {
		discardPreparedCompaction(provider, handle, prepared)
	}
}

// Stop cancels all preparation work and discards ready copies.
func (s *BackgroundCompactionService) Stop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	rootCancel := s.cancel
	s.cancel = nil
	s.rootCtx = nil
	snapshots := make([]backgroundCompactionEntry, 0, len(s.entries))
	for sid, be := range s.entries {
		snap := *be
		snap.cancel = be.cancel
		be.cancel = nil
		snapshots = append(snapshots, snap)
		delete(s.entries, sid)
	}
	s.mu.Unlock()
	if rootCancel != nil {
		rootCancel()
	}
	for i := range snapshots {
		be := &snapshots[i]
		if be.cancel != nil {
			be.cancel()
		}
		if be.state == "ready" && be.prepared != nil {
			discardPreparedCompaction(be.provider, be.handle, be.prepared)
		}
	}
}

func (s *BackgroundCompactionService) dropEntryAndDiscard(
	sid string, be *backgroundCompactionEntry, prepared *canvasacp.PreparedCompaction,
) {
	s.mu.Lock()
	if s.entries[sid] == be {
		delete(s.entries, sid)
	}
	cancel := be.cancel
	be.cancel = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if prepared != nil {
		discardPreparedCompaction(be.provider, be.handle, prepared)
	}
}

func backgroundCompactionSourceMatches(be *backgroundCompactionEntry, sess ACPSession) bool {
	if be == nil {
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(be.sourceProvider), strings.TrimSpace(sess.Provider)) {
		return false
	}
	if strings.TrimSpace(be.sourceModel) != strings.TrimSpace(sess.Model) {
		return false
	}
	return strings.TrimSpace(be.sourceProviderSessionID) == strings.TrimSpace(sess.ProviderSessionID)
}

func discardPreparedCompaction(
	provider canvasacp.PreparedCompactionProvider,
	handle canvasacp.SessionHandle,
	prepared *canvasacp.PreparedCompaction,
) {
	if provider == nil || prepared == nil {
		return
	}
	//nolint:errcheck,gosec // best-effort cleanup of a discarded prepared copy.
	_ = provider.DiscardPreparedCompaction(context.Background(), handle, *prepared)
}
