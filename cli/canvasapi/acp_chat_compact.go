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

// CompactChat compacts a session's provider-native context window.
//
// It rejects a blank session id and an in-flight turn (ErrTurnInFlight),
// tries the provider's Compact when the live handle supports it, and falls
// back to resetting the provider session (clearing provider_session_id and
// setting replay_pending, the same pattern as rewind) so the next turn sends
// the bounded replay preamble cleanly. It then appends a persisted
// compaction marker message (assistant, empty body) so the UI renders an
// inline compaction divider across reloads.
func CompactChat(sessionID string) (ACPSession, error) {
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

	if !tryProviderCompact(ctx, sid, sess) {
		if rerr := resetProviderSession(ctx, sess); rerr != nil {
			return ACPSession{}, rerr
		}
	} else if sess.ReplayPending {
		// A successful provider compact keeps its summarized native session:
		// the next turn must not replay the full transcript over it.
		// Best-effort: the marker below is what the UI needs.
		//nolint:errcheck,gosec // best-effort flag clear after a successful compact.
		canvasstore.SetACPSessionReplayPending(ctx, sid, false)
	}

	if _, aerr := canvasstore.AppendChatMessage(ctx, sid, "assistant", "", "", compactionMarkerActivityJSON); aerr != nil {
		return ACPSession{}, aerr
	}
	return canvasstore.GetACPSession(ctx, sid)
}

// tryProviderCompact calls Compact on the session's live provider when it
// implements canvasacp.CompactProvider and has a live server session.
// It reports whether the provider compact succeeded.
func tryProviderCompact(ctx context.Context, sid string, sess ACPSession) bool {
	entry, ok := defaultChatStore.get(sid)
	if !ok || entry.provider == nil {
		return false
	}
	cp, ok := entry.provider.(canvasacp.CompactProvider)
	if !ok {
		return false
	}
	handle := entry.handle
	if strings.TrimSpace(handle.ProviderSessionID) == "" {
		handle.ProviderSessionID = strings.TrimSpace(sess.ProviderSessionID)
	}
	if strings.TrimSpace(handle.ProviderSessionID) == "" {
		return false
	}
	if err := cp.Compact(ctx, handle); err != nil {
		return false
	}
	return true
}
