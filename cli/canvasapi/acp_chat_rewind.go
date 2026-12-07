package canvasapi

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/checkpoint"
)

// RewindResult is what one rewind removed and restored: the truncated session,
// the removed user message for the composer, and the paths put back on disk.
type RewindResult struct {
	Body            string     `json:"body"` // the removed user message, for the composer
	AttachmentsJSON string     `json:"attachments_json"`
	RestoredPaths   []string   `json:"restored_paths"`
	Session         ACPSession `json:"session"`
}

// RewindChat removes userMessageID and everything after it. restoreFiles restores that turn's before snapshot
// (when one exists). Resets the provider session (defaultChatStore.delete + provider id "") and sets replay_pending.
func RewindChat(sessionID, userMessageID string, restoreFiles bool) (RewindResult, error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return RewindResult{}, errors.New("fabrik: session id is required")
	}
	uid := strings.TrimSpace(userMessageID)
	if uid == "" {
		return RewindResult{}, errors.New("fabrik: chat message id is required")
	}
	release, err := beginHistoryChange(sid)
	if err != nil {
		return RewindResult{}, err
	}
	defer release()
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return RewindResult{}, err
	}
	removed, err := findChatMessage(ctx, sid, uid)
	if err != nil {
		return RewindResult{}, err
	}
	if strings.ToLower(strings.TrimSpace(removed.Role)) != "user" {
		return RewindResult{}, errors.New("fabrik: rewind target must be a user message")
	}

	// The session reset comes first: a crash between it and the delete leaves a session that replays its
	// transcript, instead of a provider session that still remembers the turns this rewind cuts.
	if rerr := resetProviderSession(ctx, sess); rerr != nil {
		return RewindResult{}, rerr
	}
	restored, rerr := rewindRestoreFiles(ctx, sid, uid, restoreFiles)
	if rerr != nil {
		// A partial restore still touched the working tree, so the paths it did put back go with the error.
		if restored == nil {
			restored = []string{}
		}
		return RewindResult{RestoredPaths: restored}, rerr
	}
	if _, derr := canvasstore.DeleteChatMessagesFrom(ctx, sid, uid); derr != nil {
		return RewindResult{}, derr
	}
	sess, err = canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return RewindResult{}, err
	}
	return RewindResult{
		Session:         sess,
		Body:            removed.Body,
		AttachmentsJSON: chatMessageAttachments(removed),
		RestoredPaths:   restored,
	}, nil
}

// ForkChat copies the transcript up to and including the reply that follows
// messageID into a new session named after its source. The fork starts with
// replay_pending, so its first turn replays the copied transcript.
func ForkChat(sessionID, messageID string) (ACPSession, error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return ACPSession{}, errors.New("fabrik: session id is required")
	}
	mid := strings.TrimSpace(messageID)
	if mid == "" {
		return ACPSession{}, errors.New("fabrik: chat message id is required")
	}
	release, err := beginHistoryChange(sid)
	if err != nil {
		return ACPSession{}, err
	}
	defer release()
	src, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return ACPSession{}, err
	}
	fork, err := canvasstore.CreateACPSessionWithOptions(ctx, src.BoardID, src.Provider, src.Model, src.ScopeJSON,
		canvasstore.CreateACPSessionOptions{
			Agent:           src.Agent,
			ThinkingLevel:   src.ThinkingLevel,
			AccessMode:      src.AccessMode,
			ToolsConfigJSON: src.ToolsConfigJSON,
		})
	if err != nil {
		return ACPSession{}, err
	}
	if _, cerr := canvasstore.CopyChatMessagesUpTo(ctx, sid, fork.ID, mid); cerr != nil {
		// A fork whose copy failed is an empty session in the sidebar; drop it again.
		//nolint:errcheck,gosec // best-effort cleanup of the half-built fork
		canvasstore.DeleteACPSession(ctx, fork.ID)
		return ACPSession{}, cerr
	}
	if _, rerr := canvasstore.RenameACPSession(ctx, fork.ID, forkChatTitle(src.Title)); rerr != nil {
		//nolint:errcheck,gosec // best-effort cleanup of the half-built fork
		canvasstore.DeleteACPSession(ctx, fork.ID)
		return ACPSession{}, rerr
	}
	if perr := canvasstore.SetACPSessionReplayPending(ctx, fork.ID, true); perr != nil {
		//nolint:errcheck,gosec // best-effort cleanup of the half-built fork
		canvasstore.DeleteACPSession(ctx, fork.ID)
		return ACPSession{}, perr
	}
	// Forked sessions never inherit worktree bindings (E10/E15): two threads
	// must never alias one worktree. New sessions start unbound, but clear
	// explicitly so a future default cannot leak through.
	//nolint:errcheck,gosec // best-effort: the fork is usable even if the clear no-ops.
	canvasstore.SetACPSessionWorktree(ctx, fork.ID, "", "", "")
	return canvasstore.GetACPSession(ctx, fork.ID)
}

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
	p, err := canvasacp.NormalizeProvider(provider)
	if err != nil {
		return ACPSession{}, err
	}
	// The flag goes in before the provider write, like resetProviderSession: a
	// crash after it can only replay one transcript too many, never switch the
	// provider without a replay.
	if err := canvasstore.SetACPSessionReplayPending(ctx, sid, true); err != nil {
		return ACPSession{}, err
	}
	if _, err := canvasstore.SetACPSessionProvider(ctx, sid, string(p), model); err != nil {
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
// alongside would race the provider reset and the files the change writes, so a rewind, undo, fork or provider switch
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
	// Re-setting the session's own provider clears provider_session_id.
	if _, err := canvasstore.SetACPSessionProvider(ctx, sess.ID, sess.Provider, sess.Model); err != nil {
		return err
	}
	dropLiveChatSession(sess.ID)
	return nil
}

// dropLiveChatSession drops a session's cached live handle, cancelling it
// best-effort like CloseChat does.
func dropLiveChatSession(sid string) {
	if entry, ok := defaultChatStore.get(sid); ok && entry.provider != nil {
		//nolint:errcheck,gosec // best-effort cleanup of the discarded live handle
		entry.provider.Cancel(entry.handle)
	}
	defaultChatStore.delete(sid)
}

// findChatMessage returns one persisted message of a session.
func findChatMessage(ctx context.Context, sid, messageID string) (canvasstore.ChatMessage, error) {
	msgs, err := canvasstore.ListChatMessages(ctx, sid)
	if err != nil {
		return canvasstore.ChatMessage{}, err
	}
	for _, msg := range msgs {
		if msg.ID == messageID {
			return msg, nil
		}
	}
	return canvasstore.ChatMessage{}, fmt.Errorf("fabrik: chat message %s not found", messageID)
}

// chatMessageAttachments returns a message's attachments JSON, "" when it has none.
func chatMessageAttachments(msg canvasstore.ChatMessage) string {
	if msg.AttachmentsJSON == nil {
		return ""
	}
	return *msg.AttachmentsJSON
}

// rewindRestoreFiles restores the rewound turn's before snapshot over the
// paths of that turn and of every later one, so the rewind undoes what agent
// turns wrote and nothing else. A file no turn touched keeps the user's hand
// edits. A turn without a checkpoint restores nothing.
func rewindRestoreFiles(ctx context.Context, sid, uid string, restoreFiles bool) ([]string, error) {
	restored := []string{}
	if !restoreFiles {
		return restored, nil
	}
	cp, ok, err := canvasstore.GetChatCheckpoint(ctx, sid, uid)
	if err != nil {
		return nil, err
	}
	if !ok || strings.TrimSpace(cp.BeforeSHA) == "" {
		return restored, nil
	}
	repo := strings.TrimSpace(cp.RepoPath)
	if repo == "" || !checkpoint.Available(ctx, repo) {
		return nil, fmt.Errorf("fabrik: rewind restore: chat turn %s has no git repository to restore", uid)
	}
	if err := checkSharedRepoWriters(ctx, checkpointRootOrRepo(ctx, repo), sid); err != nil {
		return nil, err
	}
	groups, err := rewindRestoreGroups(ctx, repo, cp)
	if err != nil {
		return nil, fmt.Errorf("fabrik: rewind restore: %w", err)
	}
	// Each group restores the paths whose earliest touch is that turn, so a hand edit
	// made between two turns comes back instead of being overwritten by an older anchor.
	var skipped []error
	for _, group := range groups {
		paths, rerr := checkpoint.RestorePaths(ctx, repo, group.sha, group.paths)
		restored = append(restored, paths...)
		if rerr != nil {
			skipped = append(skipped, rerr)
		}
	}
	if len(skipped) > 0 {
		return restored, fmt.Errorf("fabrik: rewind restore: %w", errors.Join(skipped...))
	}
	return restored, nil
}

// restoreGroup is one before-snapshot and the paths whose earliest touching turn is that snapshot.
type restoreGroup struct {
	sha   string
	paths []string
}

// rewindRestoreGroups maps every path changed by the rewound turn or any later one to the before snapshot of the
// earliest turn that changed it, in turn order. It is the path set a rewind to target must restore: exactly the agent
// turns' files, so hand edits outside a turn survive.
func rewindRestoreGroups(ctx context.Context, repo string, target canvasstore.ChatCheckpoint) ([]restoreGroup, error) {
	turns, err := rewindTurns(ctx, target)
	if err != nil {
		return nil, err
	}
	order := make([]string, 0, len(turns))
	pathsBySha := make(map[string][]string, len(turns))
	assigned := make(map[string]struct{}, len(turns))
	for i, cp := range turns {
		before := strings.TrimSpace(cp.BeforeSHA)
		if before == "" {
			continue
		}
		end, eerr := turnEndState(ctx, repo, cp, turns, i)
		if eerr != nil {
			return nil, eerr
		}
		if end == "" {
			continue
		}
		changed, cerr := checkpoint.Changes(ctx, repo, before, end)
		if cerr != nil {
			return nil, cerr
		}
		for _, file := range changed {
			if _, ok := assigned[file.Path]; ok {
				// An earlier turn already owns this path: its before snapshot is the older state.
				continue
			}
			assigned[file.Path] = struct{}{}
			if _, ok := pathsBySha[before]; !ok {
				order = append(order, before)
			}
			pathsBySha[before] = append(pathsBySha[before], file.Path)
		}
	}
	groups := make([]restoreGroup, 0, len(order))
	for _, sha := range order {
		groups = append(groups, restoreGroup{sha: sha, paths: pathsBySha[sha]})
	}
	return groups, nil
}

// turnEndState is the tree a turn ended in. A turn whose after snapshot was lost is bounded by the next turn's before
// snapshot, and only the newest turn may fall back to the current tree: an older one would widen the restore to hand
// edits made after it.
func turnEndState(
	ctx context.Context, repo string, cp canvasstore.ChatCheckpoint, turns []canvasstore.ChatCheckpoint, index int,
) (string, error) {
	if after := strings.TrimSpace(cp.AfterSHA); after != "" {
		return after, nil
	}
	if index+1 < len(turns) {
		return strings.TrimSpace(turns[index+1].BeforeSHA), nil
	}
	if index != len(turns)-1 {
		return "", nil
	}
	sha, err := throwawaySnapshot(ctx, repo, cp.SessionID, cp.UserMessageID)
	if err != nil {
		return "", err
	}
	return sha, nil
}

// rewindTurns returns the checkpoints of the rewound turn and of every later turn of its session, in turn order.
func rewindTurns(ctx context.Context, target canvasstore.ChatCheckpoint) ([]canvasstore.ChatCheckpoint, error) {
	checkpoints, err := canvasstore.ListChatCheckpoints(ctx, target.SessionID)
	if err != nil {
		return nil, err
	}
	start := -1
	for i, cp := range checkpoints {
		if cp.UserMessageID == target.UserMessageID {
			start = i
			break
		}
	}
	if start < 0 {
		// The row is there (the caller just read it), so this only guards a race
		// with a concurrent delete: fall back to the rewound turn alone.
		return []canvasstore.ChatCheckpoint{target}, nil
	}
	return checkpoints[start:], nil
}

// forkChatTitle names a fork after its source, with a readable fallback for an
// untitled source.
func forkChatTitle(title string) string {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		trimmed = "New chat"
	}
	return "Fork: " + trimmed
}
