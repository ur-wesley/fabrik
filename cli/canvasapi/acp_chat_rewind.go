package canvasapi

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"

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
	DroppedTurns    int        `json:"dropped_turns"`
}

// RewindPreview is a dry-run of a rewind: how many user turns would be cut and
// which files would be restored.
type RewindPreview struct {
	RepoRoot      string                   `json:"repo_root"`
	Files         []checkpoint.ChangedFile `json:"files"`
	DroppedTurns  int                      `json:"dropped_turns"`
	HasCheckpoint bool                     `json:"has_checkpoint"`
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

	// Best-effort: a non-empty queue must not keep draining after history is cut.
	if perr := pauseQueueIfNonEmpty(ctx, sid); perr != nil {
		log.Printf("canvas chat: rewind pause queue session=%s: %v", sid, perr)
	}

	// Count the cut turns and collect the checkpointed turns in range for the
	// precondition check below.
	droppedTurns := 1
	var rangeCps []canvasstore.ChatCheckpoint
	var rangeRepo string
	if count, cps, cRepo, ok := rewindRange(ctx, sid, uid); ok {
		if count > 0 {
			droppedTurns = count
		}
		rangeCps, rangeRepo = cps, cRepo
	}

	// A clean precondition refusal (sibling writer) must not tear down the live
	// provider session first.
	if restoreFiles && len(rangeCps) > 0 && strings.TrimSpace(rangeRepo) != "" {
		if err = checkSharedRepoWriters(ctx, checkpointRootOrRepo(ctx, rangeRepo), sid); err != nil {
			return RewindResult{}, err
		}
	}

	// The session reset comes before the file writes: a crash between it and the delete leaves a session that replays its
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
		return RewindResult{RestoredPaths: restored, DroppedTurns: droppedTurns}, rerr
	}
	cutCheckpointIDs := make([]string, 0, len(rangeCps))
	for _, cp := range rangeCps {
		cutCheckpointIDs = append(cutCheckpointIDs, cp.UserMessageID)
	}
	if _, derr := canvasstore.DeleteChatMessagesFrom(ctx, sid, uid); derr != nil {
		return RewindResult{}, derr
	}
	// Best-effort: drop the git refs of the cut turns so refs do not leak.
	dropRewindCheckpointRefs(ctx, rangeRepo, sid, cutCheckpointIDs)
	sess, err = canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return RewindResult{}, err
	}
	if restored == nil {
		restored = []string{}
	}
	return RewindResult{
		Session:         sess,
		Body:            removed.Body,
		AttachmentsJSON: chatMessageAttachments(removed),
		RestoredPaths:   restored,
		DroppedTurns:    droppedTurns,
	}, nil
}

// rewindRange counts the user turns from uid onward and collects the
// checkpoints of those turns plus the repo they live in. ok is false when the
// message list cannot be read, which leaves the caller's defaults in place.
func rewindRange(
	ctx context.Context,
	sid, uid string,
) (turns int, cps []canvasstore.ChatCheckpoint, repo string, ok bool) {
	msgsFrom, merr := canvasstore.ListChatMessagesFrom(ctx, sid, uid)
	if merr != nil {
		return 0, nil, "", false
	}
	inRange := make(map[string]struct{}, len(msgsFrom))
	for _, m := range msgsFrom {
		if strings.ToLower(strings.TrimSpace(m.Role)) == "user" {
			turns++
			inRange[m.ID] = struct{}{}
		}
	}
	allCps, cerr := canvasstore.ListChatCheckpoints(ctx, sid)
	if cerr != nil {
		return turns, nil, "", true
	}
	for _, cp := range allCps {
		if _, want := inRange[cp.UserMessageID]; !want {
			continue
		}
		cps = append(cps, cp)
		if repo == "" && strings.TrimSpace(cp.RepoPath) != "" {
			repo = strings.TrimSpace(cp.RepoPath)
		}
	}
	return turns, cps, repo, true
}

// PreviewRewind dry-runs a rewind: it validates the session and user message,
// counts the user messages from userMessageID onward, and aggregates the net
// files that a restore would touch (earliest-touch before SHA vs current tree).
func PreviewRewind(sessionID, userMessageID string) (RewindPreview, error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return RewindPreview{}, errors.New("fabrik: session id is required")
	}
	uid := strings.TrimSpace(userMessageID)
	if uid == "" {
		return RewindPreview{}, errors.New("fabrik: chat message id is required")
	}
	if _, err := canvasstore.GetACPSession(ctx, sid); err != nil {
		return RewindPreview{}, err
	}
	if err := requireUserMessage(ctx, sid, uid); err != nil {
		return RewindPreview{}, err
	}
	dropped, turns, err := previewTurns(ctx, sid, uid)
	if err != nil {
		return RewindPreview{}, err
	}
	files := []checkpoint.ChangedFile{}
	if len(turns) == 0 {
		return RewindPreview{HasCheckpoint: false, DroppedTurns: dropped, Files: files}, nil
	}
	repo := checkpointRepoOf(turns)
	if repo == "" {
		return RewindPreview{HasCheckpoint: true, DroppedTurns: dropped, Files: files}, nil
	}
	repoRoot := repo
	if root, rerr := checkpoint.Root(ctx, repo); rerr == nil && strings.TrimSpace(root) != "" {
		repoRoot = strings.TrimSpace(root)
	}
	skipped := RewindPreview{HasCheckpoint: true, DroppedTurns: dropped, Files: files, RepoRoot: repoRoot}
	if !checkpoint.Available(ctx, repo) {
		return skipped, nil
	}
	groups, err := rewindRestoreGroupsFromTurns(ctx, repo, turns)
	if err != nil {
		return RewindPreview{}, err
	}
	if len(groups) == 0 {
		return skipped, nil
	}
	diffed, err := previewRestoreDiff(ctx, repo, sid, uid, groups)
	if err != nil {
		return RewindPreview{}, err
	}
	skipped.Files = diffed
	return skipped, nil
}

// requireUserMessage loads the rewind target and refuses anything but a user
// message, which is the only kind a rewind may cut at.
func requireUserMessage(ctx context.Context, sid, uid string) error {
	removed, err := findChatMessage(ctx, sid, uid)
	if err != nil {
		return err
	}
	if strings.ToLower(strings.TrimSpace(removed.Role)) != "user" {
		return errors.New("fabrik: rewind target must be a user message")
	}
	return nil
}

// previewTurns counts the turns a rewind would drop and returns its checkpointed
// turns in message order. The range always covers at least the target turn.
func previewTurns(
	ctx context.Context,
	sid, uid string,
) (dropped int, turns []canvasstore.ChatCheckpoint, err error) {
	msgsFrom, err := canvasstore.ListChatMessagesFrom(ctx, sid, uid)
	if err != nil {
		return 0, nil, err
	}
	inRange := make(map[string]struct{}, len(msgsFrom))
	pos := make(map[string]int, len(msgsFrom))
	for i, m := range msgsFrom {
		pos[m.ID] = i
		if strings.ToLower(strings.TrimSpace(m.Role)) == "user" {
			dropped++
			inRange[m.ID] = struct{}{}
		}
	}
	if dropped == 0 {
		dropped = 1
	}
	allCps, err := canvasstore.ListChatCheckpoints(ctx, sid)
	if err != nil {
		return 0, nil, err
	}
	for _, cp := range allCps {
		if _, ok := inRange[cp.UserMessageID]; ok && strings.TrimSpace(cp.BeforeSHA) != "" {
			turns = append(turns, cp)
		}
	}
	// Keep turn order: order by the message range, not by checkpoint row order.
	sort.Slice(turns, func(i, j int) bool { return pos[turns[i].UserMessageID] < pos[turns[j].UserMessageID] })
	return dropped, turns, nil
}

// checkpointRepoOf is the repo recorded by the first checkpoint that has one.
func checkpointRepoOf(turns []canvasstore.ChatCheckpoint) string {
	for _, cp := range turns {
		if repo := strings.TrimSpace(cp.RepoPath); repo != "" {
			return repo
		}
	}
	return ""
}

// previewRestoreDiff is the net file change a rewind would apply: each group's
// earliest before-snapshot against the current tree, one entry per path.
func previewRestoreDiff(
	ctx context.Context,
	repo, sid, uid string,
	groups []restoreGroup,
) ([]checkpoint.ChangedFile, error) {
	cur, err := throwawaySnapshot(ctx, repo, sid, uid)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]checkpoint.ChangedFile)
	for _, group := range groups {
		want := make(map[string]struct{}, len(group.paths))
		for _, p := range group.paths {
			want[p] = struct{}{}
		}
		changed, cerr := checkpoint.Changes(ctx, repo, group.sha, cur)
		if cerr != nil {
			return nil, cerr
		}
		for _, f := range changed {
			if _, ok := want[f.Path]; !ok {
				continue
			}
			if _, dup := seen[f.Path]; !dup {
				seen[f.Path] = f
			}
		}
	}
	files := make([]checkpoint.ChangedFile, 0, len(seen))
	for _, f := range seen {
		files = append(files, f)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}

// RestoreRewindFilesOnly restores the files of userMessageID and all later
// turns without deleting chat messages or resetting the provider session.
func RestoreRewindFilesOnly(sessionID, userMessageID string) ([]string, error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return []string{}, errors.New("fabrik: session id is required")
	}
	uid := strings.TrimSpace(userMessageID)
	if uid == "" {
		return []string{}, errors.New("fabrik: chat message id is required")
	}
	release, err := beginHistoryChange(sid)
	if err != nil {
		return []string{}, err
	}
	defer release()
	if _, err = canvasstore.GetACPSession(ctx, sid); err != nil {
		return []string{}, err
	}
	removed, err := findChatMessage(ctx, sid, uid)
	if err != nil {
		return []string{}, err
	}
	if strings.ToLower(strings.TrimSpace(removed.Role)) != "user" {
		return []string{}, errors.New("fabrik: rewind target must be a user message")
	}
	restored, rerr := rewindRestoreFiles(ctx, sid, uid, true)
	if rerr != nil {
		if restored == nil {
			restored = []string{}
		}
		return restored, rerr
	}
	if restored == nil {
		restored = []string{}
	}
	return restored, nil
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
	// Clearing the provider-native id directly never requires a model: sessions
	// with an empty model (tests, legacy rows) still reset.
	if err := canvasstore.UpdateACPSessionProviderID(ctx, sess.ID, ""); err != nil {
		return err
	}
	dropLiveChatSession(sess.ID)
	return nil
}

// dropLiveChatSession drops a session's cached live handle, cancelling it
// best-effort like CloseChat does. Any prepared or scheduled compaction belongs
// to the dropped provider session and is invalidated too.
func dropLiveChatSession(sid string) {
	controlBackgroundCompaction().Invalidate(sid)
	controlIdleCompaction().Cancel(sid)
	if entry, ok := defaultChatStore.get(sid); ok && entry.provider != nil {
		//nolint:errcheck,gosec // best-effort cleanup of the discarded live handle
		entry.provider.Cancel(entry.handle)
	}
	defaultChatStore.delete(sid)
}

// dropRewindCheckpointRefs deletes the git refs of the cut turns, best-effort.
func dropRewindCheckpointRefs(ctx context.Context, repo, sid string, userMessageIDs []string) {
	if len(userMessageIDs) == 0 || strings.TrimSpace(repo) == "" {
		return
	}
	if !checkpoint.Available(ctx, repo) {
		return
	}
	for _, uid := range userMessageIDs {
		if strings.TrimSpace(uid) == "" {
			continue
		}
		//nolint:errcheck,gosec // best-effort ref cleanup; history is already cut.
		_ = checkpoint.DropRefs(ctx, repo, checkpointRef(sid, strings.TrimSpace(uid), ""))
	}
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
// edits. Turns without checkpoints restore nothing, but later checkpointed
// turns still restore even when the target itself has no checkpoint row.
func rewindRestoreFiles(ctx context.Context, sid, uid string, restoreFiles bool) ([]string, error) {
	restored := []string{}
	if !restoreFiles {
		return restored, nil
	}
	turns, repo, err := rewindCheckpointRange(ctx, sid, uid)
	if err != nil {
		return nil, err
	}
	if len(turns) == 0 {
		return restored, nil
	}
	if strings.TrimSpace(repo) == "" || !checkpoint.Available(ctx, repo) {
		return nil, fmt.Errorf("fabrik: rewind restore: chat turn %s has no git repository to restore", uid)
	}
	if err = checkSharedRepoWriters(ctx, checkpointRootOrRepo(ctx, repo), sid); err != nil {
		return nil, err
	}
	groups, err := rewindRestoreGroupsFromTurns(ctx, repo, turns)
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

// rewindCheckpointRange returns the checkpoints of the rewound turn and of
// every later turn of its session, in turn order, plus the repo of the first
// checkpointed turn. The range is derived from the message list (all user
// messages from uid onward), so a target without its own checkpoint row still
// restores later checkpointed turns.
func rewindCheckpointRange(ctx context.Context, sid, uid string) ([]canvasstore.ChatCheckpoint, string, error) {
	msgsFrom, err := canvasstore.ListChatMessagesFrom(ctx, sid, uid)
	if err != nil {
		// The message may have been cut concurrently; fall back to the target's
		// own checkpoint row so a restore is still attempted.
		cp, ok, cerr := canvasstore.GetChatCheckpoint(ctx, sid, uid)
		if cerr != nil {
			return nil, "", cerr
		}
		if !ok || strings.TrimSpace(cp.BeforeSHA) == "" {
			return nil, "", nil
		}
		return []canvasstore.ChatCheckpoint{cp}, strings.TrimSpace(cp.RepoPath), nil
	}
	inRange := make(map[string]struct{}, len(msgsFrom))
	order := make(map[string]int, len(msgsFrom))
	for i, m := range msgsFrom {
		if strings.ToLower(strings.TrimSpace(m.Role)) == "user" {
			inRange[m.ID] = struct{}{}
			order[m.ID] = i
		}
	}
	all, err := canvasstore.ListChatCheckpoints(ctx, sid)
	if err != nil {
		return nil, "", err
	}
	var turns []canvasstore.ChatCheckpoint
	for _, cp := range all {
		if _, ok := inRange[cp.UserMessageID]; ok && strings.TrimSpace(cp.BeforeSHA) != "" {
			turns = append(turns, cp)
		}
	}
	sort.Slice(turns, func(i, j int) bool { return order[turns[i].UserMessageID] < order[turns[j].UserMessageID] })
	repo := ""
	for _, cp := range turns {
		if strings.TrimSpace(cp.RepoPath) != "" {
			repo = strings.TrimSpace(cp.RepoPath)
			break
		}
	}
	return turns, repo, nil
}

// rewindRestoreGroupsFromTurns is the shared group builder over an explicit turn list.
func rewindRestoreGroupsFromTurns(
	ctx context.Context,
	repo string,
	turns []canvasstore.ChatCheckpoint,
) ([]restoreGroup, error) {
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

// forkChatTitle names a fork after its source, with a readable fallback for an
// untitled source.
func forkChatTitle(title string) string {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		trimmed = "New chat"
	}
	return "Fork: " + trimmed
}
