package canvasapi

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/chatbuild"
	"github.com/ur-wesley/fabrik/cli/internal/chatgit"
)

// runChatActionCommit executes the proposed groups as ordered local commits.
// The snapshot id pins the exact checkout the agent inspected, so a checkout
// that moved on stops before the first commit. Every group re-checks the turn,
// the access mode and the live user message, so a stopped turn, a downgraded
// access level or a new user message stops the remaining groups.
func runChatActionCommit(
	ctx context.Context,
	caller chatActionCaller,
	req chatActionRequest,
) (int, any) {
	snap, err := chatgit.Inspect(ctx, caller.Dir)
	if err != nil {
		if ctx.Err() != nil {
			return hostErr(http.StatusConflict, fmt.Errorf("fabrik: the chat turn ended before the commits started"))
		}
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: inspect %s: %w", caller.Dir, err))
	}
	if snap.ID != req.SnapshotID {
		return hostErr(http.StatusConflict, fmt.Errorf(
			"fabrik: the checkout changed since it was inspected (snapshot %s, now %s); inspect it again before committing",
			req.SnapshotID, snap.ID))
	}
	// Defense in depth for a checkout that moved between the pre-claim check and
	// this inspection: the groups must still describe the observed changes.
	if err := requireChatActionCoverage(caller, req, snap); err != nil {
		return chatActionFailure(err)
	}
	groups := make([]chatgit.Group, 0, len(req.Groups))
	for _, group := range req.Groups {
		groups = append(groups, chatgit.Group{Subject: group.Subject, IDs: group.IDs})
	}
	beforeEach := func() error {
		refreshed, rerr := recheckChatAction(caller, req)
		if rerr != nil {
			return rerr
		}
		caller = refreshed
		return nil
	}
	res, cerr := chatgit.Commit(ctx, caller.Dir, req.SnapshotID, groups, beforeEach)
	body := map[string]any{
		"action":    req.Operation,
		"dir":       caller.Dir,
		"commits":   res.Commits,
		"remaining": remainingChatActionChanges(res.Remaining),
		"ok":        cerr == nil,
	}
	if cerr == nil {
		recordChatActionResult(ctx, caller, chatActionSummary(res.Commits, res.Remaining))
		return http.StatusOK, body
	}
	// A partial run keeps the completed commits and the exact blocker: the user
	// must see what landed before the failure. Nothing committed means the
	// request itself was refused, which is an error, not a result.
	body["partial"] = len(res.Commits) > 0
	body["error"] = cerr.Error()
	recordChatActionResult(ctx, caller, chatActionPartialSummary(req, res.Commits, res.Remaining, cerr))
	if len(res.Commits) > 0 {
		if ctx.Err() != nil {
			body["cancelled"] = true
		}
		return http.StatusOK, body
	}
	if ctx.Err() != nil {
		body["cancelled"] = true
		body["ok"] = false
		return http.StatusConflict, body
	}
	return http.StatusBadRequest, body
}

// recheckChatAction re-validates the whole action right before a further
// effect: the same live turn and user message, the same actor and access level,
// the same board and the same checkout. An Ask approval does not survive a
// downgrade, and a group loop cannot outlive the turn that earned it. It
// returns the refreshed caller for the next step.
func recheckChatAction(caller chatActionCaller, req chatActionRequest) (chatActionCaller, error) {
	ctx := background()
	sess, err := canvasstore.GetACPSession(ctx, caller.Sess.ID)
	if err != nil {
		return caller, fmt.Errorf("fabrik: re-read the chat session: %w", err)
	}
	if strings.TrimSpace(sess.ArchivedAt) != "" {
		return caller, fmt.Errorf("fabrik: this chat is archived; %q stopped", req.Operation)
	}
	board, err := canvasstore.GetBoard(ctx, strings.TrimSpace(caller.Board.ID))
	if err != nil {
		return caller, fmt.Errorf("fabrik: re-read the chat board: %w", err)
	}
	if sessBoard := strings.TrimSpace(sess.BoardID); sessBoard != "" &&
		sessBoard != strings.TrimSpace(board.ID) {
		return caller, fmt.Errorf("fabrik: this chat session no longer belongs to board %s", board.ID)
	}
	active, gitWrite, err := canvasstore.AgentTurn(ctx, caller.Sess.ID, req.TurnID)
	if err != nil {
		return caller, fmt.Errorf("fabrik: re-check the chat turn: %w", err)
	}
	if !active {
		return caller, fmt.Errorf("fabrik: the chat turn ended; %q stopped", req.Operation)
	}
	if _, _, perr := canvasstore.ChatPolicy(ctx, caller.Sess.ID, req.TurnID); perr != nil {
		return caller, fmt.Errorf("fabrik: %w", perr)
	}
	latestID, message, err := canvasstore.LastChatRequest(ctx, caller.Sess.ID)
	if err != nil {
		return caller, fmt.Errorf("fabrik: re-read the chat request: %w", err)
	}
	if latestID != caller.MessageID || strings.TrimSpace(message) != strings.TrimSpace(caller.Message) {
		return caller, fmt.Errorf("fabrik: a new chat message arrived; %q stopped", req.Operation)
	}
	access, aerr := canvasstore.NormalizeAccessMode(sess.AccessMode)
	if aerr != nil || access == canvasstore.AccessModeReadOnly {
		return caller, fmt.Errorf("fabrik: this thread is read-only now; %q stopped", req.Operation)
	}
	if access != caller.Access {
		return caller, fmt.Errorf(
			"fabrik: the access mode changed from %s to %s; approve %q again before it continues",
			caller.Access, access, req.Operation)
	}
	dir, derr := chatActionRepoDir(ctx, sess, board)
	if derr != nil {
		return caller, derr
	}
	if filepath.Clean(dir) != filepath.Clean(caller.Dir) {
		return caller, fmt.Errorf(
			"fabrik: the checkout changed from %s to %s; %q stopped", caller.Dir, dir, req.Operation)
	}
	refreshed := caller
	refreshed.Sess, refreshed.Board, refreshed.Dir = sess, board, dir
	refreshed.Access, refreshed.GitWrite = access, gitWrite
	refreshed.Active, refreshed.Message, refreshed.MessageID = active, message, latestID
	if err := requireChatActionCeiling(refreshed, req); err != nil {
		return caller, err
	}
	return refreshed, nil
}

// runChatActionBuild runs the selected local build in the thread's checkout.
func runChatActionBuild(
	ctx context.Context,
	caller chatActionCaller,
	req chatActionRequest,
) (int, any) {
	refreshed, rerr := recheckChatAction(caller, req)
	if rerr != nil {
		return chatActionFailure(rerr)
	}
	caller = refreshed
	body := map[string]any{"action": req.Operation, "target": req.Target, "dir": caller.Dir}
	out, err := chatbuild.Run(ctx, caller.Dir, req.Target)
	if err != nil {
		if ctx.Err() != nil {
			return hostErr(http.StatusConflict, fmt.Errorf("fabrik: the chat turn ended during the local build"))
		}
		message := err.Error()
		var failure *chatbuild.Error
		if errors.As(err, &failure) {
			message = failure.Message
			if failure.MissingWebTarget {
				body["missing_web_target"] = true
			}
		}
		body["ok"] = false
		body["error"] = message
		recordChatActionResult(ctx, caller, fmt.Sprintf("Local build (%s) failed: %s",
			chatActionBuildLabel(req.Target), truncateFirstLine(message, 300)))
		return http.StatusOK, body
	}
	body["ok"] = true
	body["output"] = out
	recordChatActionResult(ctx, caller, fmt.Sprintf("Local build (%s) finished.",
		chatActionBuildLabel(req.Target)))
	return http.StatusOK, body
}

// runChatActionFetch fetches remote-tracking refs without touching the working
// tree or local branches.
func runChatActionFetch(
	ctx context.Context,
	caller chatActionCaller,
	req chatActionRequest,
) (int, any) {
	refreshed, rerr := recheckChatAction(caller, req)
	if rerr != nil {
		return chatActionFailure(rerr)
	}
	caller = refreshed
	res, err := chatgit.Fetch(ctx, caller.Dir, req.Remote)
	if err != nil {
		return chatActionRemoteFailure(ctx, caller, req, "fetch", err)
	}
	recordChatActionResult(ctx, caller, chatActionFetchSummary(res))
	return http.StatusOK, map[string]any{
		"ok": true, "action": req.Operation, "dir": caller.Dir, "result": res,
	}
}

// runChatActionPull fast-forwards the active branch from its upstream.
func runChatActionPull(
	ctx context.Context,
	caller chatActionCaller,
	req chatActionRequest,
) (int, any) {
	refreshed, rerr := recheckChatAction(caller, req)
	if rerr != nil {
		return chatActionFailure(rerr)
	}
	caller = refreshed
	res, err := chatgit.Pull(ctx, caller.Dir)
	if err != nil {
		return chatActionRemoteFailure(ctx, caller, req, "pull", err)
	}
	recordChatActionResult(ctx, caller, chatActionPullSummary(res))
	return http.StatusOK, map[string]any{
		"ok": true, "action": req.Operation, "dir": caller.Dir, "result": res,
	}
}

// runChatActionPush pushes local commits on the current branch to its remote.
func runChatActionPush(
	ctx context.Context,
	caller chatActionCaller,
	req chatActionRequest,
) (int, any) {
	refreshed, rerr := recheckChatAction(caller, req)
	if rerr != nil {
		return chatActionFailure(rerr)
	}
	caller = refreshed
	res, err := chatgit.Push(ctx, caller.Dir, req.SetUpstream)
	if err != nil {
		return chatActionRemoteFailure(ctx, caller, req, "push", err)
	}
	recordChatActionResult(ctx, caller, chatActionPushSummary(res))
	return http.StatusOK, map[string]any{
		"ok": true, "action": req.Operation, "dir": caller.Dir, "result": res,
	}
}

// chatActionRemoteFailure answers a failed fetch/pull/push: a cancelled turn is
// a conflict, while a Git refusal keeps a structured ok:false body with its
// failure kind and records a concise system notice.
func chatActionRemoteFailure(
	ctx context.Context,
	caller chatActionCaller,
	req chatActionRequest,
	label string,
	err error,
) (int, any) {
	if ctx.Err() != nil {
		return hostErr(http.StatusConflict, fmt.Errorf("fabrik: the chat turn ended during the git %s", label))
	}
	body := map[string]any{
		"ok":     false,
		"action": req.Operation,
		"dir":    caller.Dir,
		"error":  err.Error(),
		"kind":   string(chatgit.KindOf(err)),
	}
	recordChatActionResult(ctx, caller, fmt.Sprintf("Git %s failed: %s",
		label, truncateFirstLine(err.Error(), 300)))
	return http.StatusOK, body
}

// chatActionFetchSummary renders the successful fetch report.
func chatActionFetchSummary(res chatgit.FetchResult) string {
	branch := strings.TrimSpace(res.Branch)
	if branch == "" {
		branch = "detached HEAD"
	}
	where := strings.TrimSpace(res.Upstream)
	if where == "" {
		where = strings.TrimSpace(res.Remote)
	}
	if where == "" {
		where = "remote"
	}
	return fmt.Sprintf("Fetched remote-tracking refs for %s (%s): %d ahead, %d behind.",
		branch, where, res.Ahead, res.Behind)
}

// chatActionPullSummary renders the successful fast-forward report.
func chatActionPullSummary(res chatgit.PullResult) string {
	if !res.Updated {
		return fmt.Sprintf("Already up to date on %s (%s).",
			res.Branch, truncateFirstLine(res.NewHead, 12))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Pulled %d commit(s) on %s (%s..%s):",
		len(res.Commits), res.Branch,
		truncateFirstLine(res.OldHead, 12), truncateFirstLine(res.NewHead, 12))
	for _, commit := range res.Commits {
		fmt.Fprintf(&b, "\n- %s %s", truncateFirstLine(commit.SHA, 12), commit.Subject)
	}
	return b.String()
}

// chatActionPushSummary renders the successful push report.
func chatActionPushSummary(res chatgit.PushResult) string {
	target := strings.TrimSpace(res.Upstream)
	if target == "" {
		target = strings.TrimSpace(res.Remote)
	}
	if target == "" {
		target = "remote"
	}
	if res.UpToDate {
		return fmt.Sprintf("Branch %s is already up to date with %s.", res.Branch, target)
	}
	return fmt.Sprintf("Pushed %s to %s (%s).",
		res.Branch, target, truncateFirstLine(res.Head, 12))
}

// chatActionBuildLabel names the build target in a chat notice.
func chatActionBuildLabel(target string) string {
	if strings.TrimSpace(target) == "" {
		return "default target"
	}
	return strings.TrimSpace(target)
}

// runChatActionImplement registers a one-shot request to continue this same
// primary chat in code mode and tells the agent to stop. No shell, edit or build
// runs inside the restricted turn.
func runChatActionImplement(
	caller chatActionCaller,
	req chatActionRequest,
) (int, any) {
	if _, rerr := recheckChatAction(caller, req); rerr != nil {
		return chatActionFailure(rerr)
	}
	registerChatImplementation(caller.Sess.ID, req.TurnID)
	return http.StatusOK, map[string]any{
		"ok":      true,
		"action":  req.Operation,
		"resumed": true,
		"instruction": "Stop here and end this reply. The host continues this same thread in code mode " +
			"with the user's request; do not run commands, edit files, delegate or change tickets in this turn.",
	}
}

// remainingChatActionChanges normalizes a nil remaining list for JSON.
func remainingChatActionChanges(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// chatActionSummary renders the successful grouped-commit report.
func chatActionSummary(commits []chatgit.CommitInfo, remaining []string) string {
	if len(commits) == 0 {
		return "Nothing to commit."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Committed %d group(s) locally, no push:", len(commits))
	for _, commit := range commits {
		fmt.Fprintf(&b, "\n- %s %s", truncateFirstLine(commit.SHA, 12), commit.Subject)
	}
	if len(remaining) > 0 {
		fmt.Fprintf(&b, "\nRemaining changes: %s", strings.Join(remaining, ", "))
	} else {
		b.WriteString("\nWorking tree is clean.")
	}
	return b.String()
}

// chatActionPartialSummary renders a partial grouped-commit report.
func chatActionPartialSummary(
	req chatActionRequest,
	commits []chatgit.CommitInfo,
	remaining []string,
	cause error,
) string {
	var b strings.Builder
	if len(commits) == 0 {
		b.WriteString("No commits were made.")
	} else {
		fmt.Fprintf(&b, "Stopped after %d of %d proposed group(s):", len(commits), len(req.Groups))
		for _, commit := range commits {
			fmt.Fprintf(&b, "\n- %s %s", truncateFirstLine(commit.SHA, 12), commit.Subject)
		}
	}
	if len(remaining) > 0 {
		fmt.Fprintf(&b, "\nStill changed: %s", strings.Join(remaining, ", "))
	}
	fmt.Fprintf(&b, "\nBlocker: %s", truncateFirstLine(cause.Error(), 300))
	return b.String()
}

// recordChatActionResult appends one system notice so the thread keeps a
// durable trace of a host-executed action, and refreshes open transcripts.
func recordChatActionResult(ctx context.Context, caller chatActionCaller, summary string) {
	summary = strings.TrimSpace(summary)
	if summary == "" {
		return
	}
	writeCtx := context.WithoutCancel(ctx)
	if _, err := canvasstore.AppendChatMessage(writeCtx, caller.Sess.ID, "system", summary, "", ""); err != nil {
		log.Printf("canvasapi: record chat action result for session %s: %v", caller.Sess.ID, err)
		return
	}
	emitControlEvent(CanvasEventChatHistoryChanged, strings.TrimSpace(caller.Board.ID),
		strings.TrimSpace(caller.Sess.ID), map[string]any{"reason": "chat-action"})
}

// chatImplementation is one pending code-mode continuation of a primary chat
// turn. The stream consumes it in this same process; a restart loses it by
// design, because a resumed turn needs the live provider session.
type chatImplementation struct {
	Since  time.Time
	TurnID string
}

var (
	//nolint:gochecknoglobals // process-local continuation requests keyed by session.
	chatImplementMu sync.Mutex
	//nolint:gochecknoglobals // process-local continuation requests keyed by session.
	chatImplementations = map[string]chatImplementation{}
)

// chatImplementationTTL bounds a pending continuation that is never consumed.
const chatImplementationTTL = 30 * time.Minute

// registerChatImplementation records that the current primary turn asked to
// continue in code mode. Registering twice for the same turn is a no-op, so a
// duplicate or retried request never queues two continuations.
func registerChatImplementation(sid, tid string) {
	sid, tid = strings.TrimSpace(sid), strings.TrimSpace(tid)
	if sid == "" || tid == "" {
		return
	}
	chatImplementMu.Lock()
	defer chatImplementMu.Unlock()
	if existing, ok := chatImplementations[sid]; ok {
		if existing.TurnID == tid {
			return
		}
	}
	now := time.Now()
	for key, entry := range chatImplementations {
		if now.Sub(entry.Since) > chatImplementationTTL {
			delete(chatImplementations, key)
		}
	}
	chatImplementations[sid] = chatImplementation{TurnID: tid, Since: now}
}

// consumeChatImplementation reports whether the given primary turn asked to
// continue in code mode, and atomically removes that request. Only the turn
// that registered it can consume it: an entry for another turn stays untouched,
// and a duplicate stream pass sees false.
func consumeChatImplementation(sid, tid string) bool {
	sid, tid = strings.TrimSpace(sid), strings.TrimSpace(tid)
	if sid == "" || tid == "" {
		return false
	}
	chatImplementMu.Lock()
	entry, ok := chatImplementations[sid]
	if ok && entry.TurnID == tid {
		delete(chatImplementations, sid)
	}
	chatImplementMu.Unlock()
	if !ok || entry.TurnID != tid {
		return false
	}
	return true
}

// clearChatImplementation drops a pending continuation when its turn was
// cancelled, so a stopped turn never resumes in code mode later.
func clearChatImplementation(sid, tid string) {
	sid, tid = strings.TrimSpace(sid), strings.TrimSpace(tid)
	if sid == "" {
		return
	}
	chatImplementMu.Lock()
	defer chatImplementMu.Unlock()
	entry, ok := chatImplementations[sid]
	if ok && (tid == "" || entry.TurnID == tid) {
		delete(chatImplementations, sid)
	}
}
