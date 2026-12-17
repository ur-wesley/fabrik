package canvasacp

import (
	"context"
	"strings"
	"time"
)

func (a *OpenCodeAdapter) openCodeServerForSession(id string) *openCodeServerClient {
	a.mu.Lock()
	defer a.mu.Unlock()
	workDir := a.sessionWork[id]
	srv := a.servers[workDir]
	if srv == nil || !srv.alive() {
		return nil
	}
	return srv
}

// PrepareCompaction forks the live OpenCode session at the latest completed
// message, summarizes the fork, and returns the prepared fork metadata.
func (a *OpenCodeAdapter) PrepareCompaction(
	ctx context.Context, handle SessionHandle,
) (*PreparedCompaction, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	srv, psid, err := a.interactiveTarget(handle)
	if err != nil {
		return nil, err
	}
	messages, err := srv.listSessionMessages(ctx, psid)
	if err != nil {
		return nil, err
	}
	cutPoint := latestCompletedOpenCodeMessageID(messages)
	if cutPoint == "" {
		return nil, nil
	}
	tokensAtCut := estimateOpenCodeMessagesTokens(messages)
	forkID, err := srv.forkSession(ctx, psid, cutPoint)
	if err != nil {
		return nil, err
	}
	if err := srv.summarizeSession(ctx, forkID); err != nil {
		cleanCtx, cleanCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cleanCancel()
		//nolint:errcheck,gosec // best effort: discard the half-prepared fork.
		_ = srv.deleteSession(cleanCtx, forkID)
		return nil, err
	}
	afterTokens := 0
	if forkMessages, lerr := srv.listSessionMessages(ctx, forkID); lerr == nil {
		afterTokens = estimateOpenCodeMessagesTokens(forkMessages)
	}
	return &PreparedCompaction{
		NativeThreadID:       forkID,
		SourceNativeThreadID: psid,
		CutPoint:             cutPoint,
		TokensAtCut:          tokensAtCut,
		AfterTokenCount:      afterTokens,
	}, nil
}

// ApplyPreparedCompaction switches the session to the prepared fork only when
// the source session has not advanced past the prepared cut point.
//
//nolint:nilerr // applying prepared compaction is best-effort; errors fall back to live compaction.
func (a *OpenCodeAdapter) ApplyPreparedCompaction(
	ctx context.Context, handle SessionHandle, prepared PreparedCompaction,
) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	forkID := strings.TrimSpace(prepared.NativeThreadID)
	cutPoint := strings.TrimSpace(prepared.CutPoint)
	if forkID == "" || cutPoint == "" {
		return "", nil
	}
	srv, targetPSID, err := a.interactiveTarget(handle)
	if err != nil {
		return "", nil
	}
	sourceID := strings.TrimSpace(prepared.SourceNativeThreadID)
	if sourceID == "" {
		sourceID = targetPSID
	}
	messages, err := srv.listSessionMessages(ctx, sourceID)
	if err != nil {
		return "", nil
	}
	if latestOpenCodeMessageID(messages) != cutPoint {
		return "", nil
	}
	a.mu.Lock()
	stored, ok := a.sessions[handle.ID]
	if !ok {
		a.mu.Unlock()
		return "", nil
	}
	stored.ProviderSessionID = forkID
	a.sessions[handle.ID] = stored
	a.mu.Unlock()
	return forkID, nil
}

// DiscardPreparedCompaction deletes the prepared forked session best-effort.
func (a *OpenCodeAdapter) DiscardPreparedCompaction(
	ctx context.Context, handle SessionHandle, prepared PreparedCompaction,
) error {
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	forkID := strings.TrimSpace(prepared.NativeThreadID)
	if forkID == "" {
		return nil
	}
	srv, _, err := a.interactiveTarget(handle)
	if err != nil || srv == nil {
		srv = a.openCodeServerForSession(handle.ID)
	}
	if srv == nil {
		return nil
	}
	if err := srv.deleteSession(ctx, forkID); err != nil && !isOpenCodeSessionGone(err) {
		return err
	}
	return nil
}

// CompactionThreshold returns ~85% of the model's context window.
func (a *OpenCodeAdapter) CompactionThreshold(handle SessionHandle) int {
	model := strings.TrimSpace(handle.Model)
	if model == "" {
		a.mu.Lock()
		if stored, ok := a.sessions[handle.ID]; ok {
			model = strings.TrimSpace(stored.Model)
		}
		a.mu.Unlock()
	}
	window, _ := ResolveModelContextLimits(ProviderOpenCode, model)
	if window <= 0 {
		window = defaultContextWindow
	}
	return window * 85 / 100
}

var (
	_ CompactWithInstructionsProvider = (*OpenCodeAdapter)(nil)
	_ PreparedCompactionProvider      = (*OpenCodeAdapter)(nil)
)
