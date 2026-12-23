package canvasapi

import (
	"context"
	"errors"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// SetChatProvider switches a session to another provider/model, drops its
// provider-native conversation and asks the next turn to replay the transcript.
func SetChatProvider(sessionID, provider, model string) (ACPSession, error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return ACPSession{}, errors.New("fabrik: session id is required")
	}
	release, err := beginHistoryChange(sid)
	if err != nil {
		return ACPSession{}, err
	}
	defer release()
	return setChatProviderInner(ctx, sid, provider, model)
}

// setChatProviderInner switches a session to another provider/model, drops its
// provider-native conversation and marks the next turn for transcript replay.
// The caller must own the session's turn slot: SetChatProvider takes it via a
// history change, while a provider failover runs inside its own active turn
// and must not block on the slot it already holds.
func setChatProviderInner(ctx context.Context, sid, provider, model string) (ACPSession, error) {
	p, _, err := resolveProviderOrInstance(ctx, provider)
	if err != nil {
		return ACPSession{}, err
	}
	// The flag goes in before the provider write, like resetProviderSession: a
	// crash after it can only replay one transcript too many, never switch the
	// provider without a replay.
	if err := canvasstore.SetACPSessionReplayPending(ctx, sid, true); err != nil {
		return ACPSession{}, err
	}
	if _, err := canvasstore.SetACPSessionProvider(ctx, sid, p, model); err != nil {
		return ACPSession{}, err
	}
	dropLiveChatSession(sid)
	return canvasstore.GetACPSession(ctx, sid)
}

// historySlotHook runs inside a history change once it holds the session's turn slot. Tests use it to interleave a
// send; production never sets it.
//
//nolint:gochecknoglobals // test seam for the slot a history change holds.
var historySlotHook func(sessionID string)

// runHistorySlotHook calls the test seam when one is installed.
func runHistorySlotHook(sessionID string) {
	if historySlotHook != nil {
		historySlotHook(sessionID)
	}
}

// beginHistoryChange claims the session's turn slot for a history change and returns its release. A turn that started
// alongside would race the provider reset and the files the change writes, so a history change or provider switch
// owns the slot for its whole duration instead of only checking that it is free.
func beginHistoryChange(sid string) (func(), error) {
	turn, err := defaultActiveTurns.begin(sid, func() {})
	if err != nil {
		return nil, err
	}
	runHistorySlotHook(sid)
	return func() { defaultActiveTurns.end(sid, turn) }, nil
}

// resetProviderSession marks the session for replay and forgets its
// provider-native conversation id. Order matters: the flag goes in first, so a
// crash after it can only replay one transcript too many.
func resetProviderSession(ctx context.Context, sess ACPSession) error {
	if err := canvasstore.SetACPSessionReplayPending(ctx, sess.ID, true); err != nil {
		return err
	}
	// Clearing the provider-native id directly never requires a model: sessions
	// with an empty model (tests, legacy rows) still reset.
	if err := canvasstore.UpdateACPSessionProviderID(ctx, sess.ID, ""); err != nil {
		return err
	}
	dropLiveChatSession(sess.ID)
	return nil
}

// dropLiveChatSession drops a session's cached live handle, cancelling it
// best-effort.
func dropLiveChatSession(sid string) {
	if entry, ok := defaultChatStore.get(sid); ok && entry.provider != nil {
		//nolint:errcheck,gosec // best-effort cleanup of the discarded live handle
		entry.provider.Cancel(entry.handle)
	}
	defaultChatStore.delete(sid)
}
