package canvasapi

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// ResumeAutoContinue resets the auto-continue circuit breaker for a session
// and enqueues one manual continuation turn ("Continue." with a fresh dedupe
// key, so every press is its own turn). When the thread is idle it triggers a
// drain through the registered control-plane continuation, exactly like an
// automatic continuation wake. Without a host (plain CLI runs) the drain is a
// safe no-op and the turn waits in the queue.
//
// A turn already running, or a continuation turn already queued, means there
// is nothing new to enqueue: the count still resets, but only an idle thread
// with an empty continuation lane gets a fresh turn, so two fast presses (or
// a press racing a running turn) never stack two turns.
func ResumeAutoContinue(boardID, sessionID string) (ACPSession, error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return ACPSession{}, fmt.Errorf("fabrik: session id is required")
	}
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return ACPSession{}, err
	}
	if strings.TrimSpace(boardID) != "" && strings.TrimSpace(sess.BoardID) != strings.TrimSpace(boardID) {
		return ACPSession{}, fmt.Errorf("fabrik: session %s does not belong to board %s", sid, strings.TrimSpace(boardID))
	}
	if err := canvasstore.ResetACPSessionAutoContinueCount(ctx, sid); err != nil {
		return ACPSession{}, err
	}
	if !GetActiveChatTurn(sid).Active && !hasPendingContinuationTurn(ctx, sid) {
		dedupeKey := fmt.Sprintf("cont:resume:%d", time.Now().UnixNano())
		if _, _, err := canvasstore.EnqueueChatMessageWithOptions(ctx, sid, "Continue.", "", "continuation", dedupeKey); err != nil {
			return ACPSession{}, err
		}
	}
	if !GetActiveChatTurn(sid).Active {
		if cont := controlContinuation(); cont.triggerDrain != nil {
			cont.triggerDrain(strings.TrimSpace(sess.BoardID), sid)
		}
	}
	updated, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return ACPSession{}, err
	}
	return updated, nil
}

// hasPendingContinuationTurn reports whether the session's queue already holds
// a continuation-sourced turn waiting for the drain. Read errors fail open
// (false) so a resume never drops its turn on a transient queue read.
func hasPendingContinuationTurn(ctx context.Context, sessionID string) bool {
	items, err := canvasstore.ListChatQueue(ctx, sessionID)
	if err != nil {
		return false
	}
	for _, item := range items {
		if item.Source == "continuation" {
			return true
		}
	}
	return false
}

// effectiveMaxAutoContinue reads the configured circuit-breaker limit: 0 means
// unlimited, a negative or unreadable config falls back to MaxAutoContinueTurns.
func effectiveMaxAutoContinue() int {
	cfg, err := canvasstore.GetCanvasConfig(background())
	if err != nil {
		return MaxAutoContinueTurns
	}
	if cfg.ACP.MaxAutoContinue < 0 {
		return MaxAutoContinueTurns
	}
	return cfg.ACP.MaxAutoContinue
}
