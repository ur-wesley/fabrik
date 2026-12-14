package canvasapi

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// renderSweepSkew is how far before the turn start a render may have been
// written and still belong to the turn. The turn start is stamped by Fabrik
// while created_at comes from the store, so a row written in the same second as
// the turn started must not be dropped.
const renderSweepSkew = 2 * time.Second

// emittedHTMLRenders remembers which render ids each session already emitted,
// so a follow-up turn starting inside renderSweepSkew cannot replay the prior
// turn's page even when its turn_id is empty. Guarded by mu and reset with the
// test state or when a session is deleted.
//
//nolint:gochecknoglobals // per-session emission state is intentionally process-wide like the chat stores.
var emittedHTMLRenders = struct {
	bySession map[string]map[string]bool
	mu        sync.Mutex
}{bySession: map[string]map[string]bool{}}

// claimEmittedHTMLRender reports whether renderID was not yet emitted for
// sessionID and records it. An empty session or render id is never claimed.
func claimEmittedHTMLRender(sessionID, renderID string) bool {
	sessionID = strings.TrimSpace(sessionID)
	renderID = strings.TrimSpace(renderID)
	if sessionID == "" || renderID == "" {
		return false
	}
	emittedHTMLRenders.mu.Lock()
	defer emittedHTMLRenders.mu.Unlock()
	seen := emittedHTMLRenders.bySession[sessionID]
	if seen == nil {
		seen = map[string]bool{}
		emittedHTMLRenders.bySession[sessionID] = seen
	}
	if seen[renderID] {
		return false
	}
	seen[renderID] = true
	return true
}

// forgetEmittedHTMLRenders clears the tracker of a deleted session.
func forgetEmittedHTMLRenders(sessionID string) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return
	}
	emittedHTMLRenders.mu.Lock()
	delete(emittedHTMLRenders.bySession, sessionID)
	emittedHTMLRenders.mu.Unlock()
}

// resetEmittedHTMLRenders clears every session's tracker for tests.
func resetEmittedHTMLRenders() {
	emittedHTMLRenders.mu.Lock()
	emittedHTMLRenders.bySession = map[string]map[string]bool{}
	emittedHTMLRenders.mu.Unlock()
}

// renderSweeper turns stored canvas_chat_html_renders rows of one chat session
// into html_render events for one turn. It reads the store rather than tool
// output, so a render reaches the GUI the same way for every provider, and it
// emits each id at most once per turn and per session. Fields are ordered for
// pointer-word packing.
type renderSweeper struct {
	since     time.Time
	seen      map[string]bool
	sessionID string
	turnID    string
}

// newRenderSweeper builds the sweeper of one turn. turnID is the owning turn id
// (may be empty when unknown) and since is the turn start (turn.startedAt, the
// value turn.turnID is formatted from).
func newRenderSweeper(sessionID, turnID string, since time.Time) *renderSweeper {
	return &renderSweeper{
		sessionID: strings.TrimSpace(sessionID),
		turnID:    strings.TrimSpace(turnID),
		since:     since.Add(-renderSweepSkew),
		seen:      make(map[string]bool),
	}
}

// sweep returns an html_render event for every render of the turn's session
// written since the turn started and not yet emitted. It returns nil when
// nothing is new. A store error is logged and treated as no change: a render is
// a nicety, never a reason to fail the turn.
func (s *renderSweeper) sweep(ctx context.Context) []PatchEvent {
	if s == nil || s.sessionID == "" {
		return nil
	}
	// The read is metadata-only and must outlive a cancelled turn, which still
	// persists the pages its tools already stored.
	rows, err := canvasstore.ListChatHTMLRendersSince(context.WithoutCancel(ctx), s.sessionID, s.since)
	if err != nil {
		log.Printf("canvas chat: sweep html renders of session %s: %v", s.sessionID, err)
		return nil
	}
	var out []PatchEvent
	for _, row := range rows {
		if s.seen[row.ID] {
			continue
		}
		if row.TurnID != "" && s.turnID != "" && row.TurnID != s.turnID {
			continue
		}
		if !claimEmittedHTMLRender(s.sessionID, row.ID) {
			s.seen[row.ID] = true
			continue
		}
		s.seen[row.ID] = true
		out = append(out, PatchEvent{
			Kind: canvasacp.EventKindHTMLRender,
			HTMLRender: &canvasacp.HTMLRenderRef{
				ID:     row.ID,
				Title:  row.Title,
				Height: row.Height,
			},
			TS: time.Now().UnixMilli(),
		})
	}
	return out
}

// appendSweptRenders appends swept render events to the turn's event and
// activity feeds in arrival order.
func appendSweptRenders(events, activity, swept []PatchEvent) ([]PatchEvent, []PatchEvent) {
	for _, ev := range swept {
		events = append(events, ev)
		activity = appendActivityEvent(activity, ev)
	}
	return events, activity
}
