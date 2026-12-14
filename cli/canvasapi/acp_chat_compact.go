package canvasapi

import (
	"context"
	"errors"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// compactionMarkerActivityJSON is the persisted inline divider the UI renders
// across reloads for a compacted session.
const compactionMarkerActivityJSON = `[{"kind":"compaction","title":"Context compacted","status":"done"}]`

// idleCompactionMarkerActivityJSON is the persisted divider for an idle
// compaction triggered just before the prompt cache expired.
const idleCompactionMarkerActivityJSON = `[{"kind":"compaction","title":"Context compacted","detail":"Compacted before the prompt cache expired","status":"done"}]`

// CompactChatOptions configures a chat compaction request.
type CompactChatOptions struct {
	Instructions        string
	AllowReplayFallback bool
	Trigger             string
}

// CompactChat compacts a session's provider-native context window.
//
// It keeps the historical behaviour of falling back to a transcript replay
// reset when the provider has no native compact support.
func CompactChat(sessionID string) (ACPSession, error) {
	return CompactChatWithOptions(sessionID, CompactChatOptions{AllowReplayFallback: true})
}

// CompactChatWithOptions compacts a session's provider-native context window.
//
// It rejects a blank session id and an in-flight turn (ErrTurnInFlight). For a
// bare compact with no instructions it first consumes a prepared background
// compaction copy when one is ready. Otherwise it tries the provider's native
// compact (with instructions when given), falling back to a provider-session
// reset only when AllowReplayFallback is set. On success it records the
// compaction, invalidates prepared/idle compaction state, appends a persisted
// compaction marker message and emits CanvasEventChatCompacted.
func CompactChatWithOptions(sessionID string, opts CompactChatOptions) (ACPSession, error) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return ACPSession{}, errors.New("fabrik: session id is required")
	}
	release, err := beginHistoryChange(sid)
	if err != nil {
		return ACPSession{}, err
	}
	defer release()

	ctx := background()
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return ACPSession{}, err
	}

	instructions := strings.TrimSpace(opts.Instructions)
	if instructions == "" {
		if applied, _ := controlBackgroundCompaction().tryApplyReady(ctx, sid, sess, opts.Trigger); applied {
			controlBackgroundCompaction().Invalidate(sid)
			controlIdleCompaction().Cancel(sid)
			return canvasstore.GetACPSession(ctx, sid)
		}
	}

	afterTokens := 0
	if ok, tokens := tryProviderCompactWithInstructions(ctx, sid, sess, instructions); ok {
		afterTokens = tokens
		if sess.ReplayPending {
			// A successful provider compact keeps its summarized native session:
			// the next turn must not replay the full transcript over it.
			// Best-effort: the marker below is what the UI needs.
			//nolint:errcheck,gosec // best-effort flag clear after a successful compact.
			canvasstore.SetACPSessionReplayPending(ctx, sid, false)
		}
		if _, rerr := canvasstore.RecordACPSessionCompacted(ctx, sid, afterTokens); rerr != nil {
			return ACPSession{}, rerr
		}
	} else {
		if !opts.AllowReplayFallback {
			return ACPSession{}, errors.New("fabrik: provider does not support native /compact")
		}
		if rerr := resetProviderSession(ctx, sess); rerr != nil {
			return ACPSession{}, rerr
		}
		if _, cerr := canvasstore.RecordACPSessionCompacted(ctx, sid, 0); cerr != nil {
			return ACPSession{}, cerr
		}
	}

	controlBackgroundCompaction().Invalidate(sid)
	controlIdleCompaction().Cancel(sid)

	if _, aerr := canvasstore.AppendChatMessage(
		ctx, sid, "assistant", "", "", compactionMarkerActivityJSONForTrigger(opts.Trigger),
	); aerr != nil {
		return ACPSession{}, aerr
	}
	emitControlEvent(CanvasEventChatCompacted, sess.BoardID, sid, map[string]any{"trigger": opts.Trigger})
	return canvasstore.GetACPSession(ctx, sid)
}

// DismissChatCompactionPrompt records whether the compaction prompt is
// dismissed for a session.
func DismissChatCompactionPrompt(sessionID string, dismissed bool) (ACPSession, error) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return ACPSession{}, errors.New("fabrik: session id is required")
	}
	return canvasstore.SetACPSessionCompactionDismissed(background(), sid, dismissed)
}

// compactionMarkerActivityJSONForTrigger returns the persisted marker for a
// compaction trigger ("idle" uses the idle-specific detail).
func compactionMarkerActivityJSONForTrigger(trigger string) string {
	if strings.EqualFold(strings.TrimSpace(trigger), "idle") {
		return idleCompactionMarkerActivityJSON
	}
	return compactionMarkerActivityJSON
}

// liveEntryForCompaction resolves the provider entry for compaction work. It
// prefers a cached live entry (keeping FakeProvider tests working), and falls
// back to resolving the provider for a reopened session that still carries a
// persisted provider-native session id.
func liveEntryForCompaction(ctx context.Context, sid string, sess ACPSession) (chatEntry, bool) {
	if entry, ok := defaultChatStore.get(sid); ok && entry.provider != nil {
		if strings.TrimSpace(entry.handle.ProviderSessionID) == "" {
			entry.handle.ProviderSessionID = strings.TrimSpace(sess.ProviderSessionID)
		}
		return entry, true
	}
	if strings.TrimSpace(sess.ProviderSessionID) == "" {
		return chatEntry{}, false
	}
	prov, err := liveProviderFor(ctx, sess.Provider, sess.Model)
	if err != nil || prov == nil {
		return chatEntry{}, false
	}
	handle, err := prov.StartSession(ctx, sess.BoardID, sess.Model, scopeList(sess.ScopeJSON))
	if err != nil {
		return chatEntry{}, false
	}
	handle = hydrateHandle(ctx, sess, handle)
	entry := chatEntry{provider: prov, handle: handle}
	defaultChatStore.set(sid, entry)
	return entry, true
}

// tryProviderCompact calls Compact on the session's live provider when it
// implements canvasacp.CompactProvider and has a live server session.
// It reports whether the provider compact succeeded.
func tryProviderCompact(ctx context.Context, sid string, sess ACPSession) bool {
	ok, _ := tryProviderCompactWithInstructions(ctx, sid, sess, "")
	return ok
}

// tryProviderCompactWithInstructions tries the provider-native compact path.
// Non-empty instructions require CompactWithInstructionsProvider; a provider
// that only implements Compact must not silently drop them.
func tryProviderCompactWithInstructions(
	ctx context.Context, sid string, sess ACPSession, instructions string,
) (bool, int) {
	entry, ok := liveEntryForCompaction(ctx, sid, sess)
	if !ok || entry.provider == nil {
		return false, 0
	}
	handle := entry.handle
	if strings.TrimSpace(handle.ProviderSessionID) == "" {
		handle.ProviderSessionID = strings.TrimSpace(sess.ProviderSessionID)
	}
	if strings.TrimSpace(handle.ProviderSessionID) == "" {
		return false, 0
	}
	instr := strings.TrimSpace(instructions)
	if instr != "" {
		cp, ok := entry.provider.(canvasacp.CompactWithInstructionsProvider)
		if !ok {
			return false, 0
		}
		if err := cp.CompactWithInstructions(ctx, handle, instr); err != nil {
			return false, 0
		}
		return true, 0
	}
	cp, ok := entry.provider.(canvasacp.CompactProvider)
	if !ok {
		return false, 0
	}
	if err := cp.Compact(ctx, handle); err != nil {
		return false, 0
	}
	return true, 0
}
