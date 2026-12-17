package canvasapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/chatgit"
	"github.com/ur-wesley/fabrik/cli/internal/chatintent"
)

// chatActionShipAction is the /v1/ship action the MCP chat tools forward. The
// host intercepts it before the ordinary ship dispatch, so a chat turn never
// gains commit/push/PR/merge through this route.
const chatActionShipAction = "chat_action"

// The chat action operations a primary chat turn may request. Each one is a
// narrow, host-executed effect: the provider keeps its restricted tool set and
// never receives a generic shell for these workflows.
const (
	chatActionGitInspect = "git_inspect"
	chatActionGitCommit  = "git_commit"
	chatActionGitFetch   = "git_fetch"
	chatActionGitPull    = "git_pull"
	chatActionGitPush    = "git_push"
	chatActionLocalBuild = "local_build"
	chatActionImplement  = "implement"
)

const (
	// chatActionMaxGroups bounds one grouped commit request.
	chatActionMaxGroups = 24
	// chatActionMaxGroupIDs bounds the change ids of one group.
	chatActionMaxGroupIDs = 500
	// chatActionMaxSubjectRunes bounds one commit subject.
	chatActionMaxSubjectRunes = 200
	// chatActionMaxOmittedNames bounds how many omitted changes a refusal names.
	chatActionMaxOmittedNames = 12
	// chatActionOperationTimeout caps one inspect/commit/build execution.
	chatActionOperationTimeout = 15 * time.Minute
	// chatActionTurnPollInterval is how often a running action re-checks that
	// its chat turn is still live, so a stopped turn cancels the action.
	chatActionTurnPollInterval = 750 * time.Millisecond
)

// chatActionGroup is one ordered commit group proposed by the chat agent:
// a short Conventional Commit subject and the observed change ids it covers.
type chatActionGroup struct {
	Subject string   `json:"subject"`
	IDs     []string `json:"ids"`
}

// chatActionRequest is the parsed and normalized chat_action envelope. The
// target directory and the acting session always come from the authenticated
// session, never from the body.
type chatActionRequest struct {
	BoardID     string            `json:"board_id"`
	TurnID      string            `json:"turn_id"`
	Operation   string            `json:"operation"`
	Evidence    string            `json:"evidence"`
	Target      string            `json:"target"`
	SnapshotID  string            `json:"snapshot_id"`
	Remote      string            `json:"remote"`
	SetUpstream bool              `json:"set_upstream"`
	Groups      []chatActionGroup `json:"groups"`
}

// chatActionRefusal is a policy refusal with the HTTP status the host answers
// with. It keeps identity, turn and permission refusals distinguishable from an
// internal store or Git failure.
type chatActionRefusal struct {
	Err    error
	Status int
}

func (f *chatActionRefusal) Error() string { return f.Err.Error() }

func (f *chatActionRefusal) Unwrap() error { return f.Err }

func refuseChatAction(status int, format string, args ...any) *chatActionRefusal {
	return &chatActionRefusal{Status: status, Err: fmt.Errorf(format, args...)}
}

// chatActionFailure answers a refused chat action with its status.
func chatActionFailure(err error) (int, any) {
	var refusal *chatActionRefusal
	if errors.As(err, &refusal) {
		return hostErr(refusal.Status, refusal.Err)
	}
	return hostErr(http.StatusInternalServerError, err)
}

// parseChatActionRequest validates the operation, identity and the groups of
// one /v1/ship chat_action body. A malformed request never reaches the store.
func parseChatActionRequest(r hostDispatchRequest) (chatActionRequest, error) {
	req := chatActionRequest{
		BoardID:     strings.TrimSpace(r.BoardID),
		TurnID:      strings.TrimSpace(r.TurnID),
		Operation:   strings.ToLower(strings.TrimSpace(r.Operation)),
		Evidence:    strings.TrimSpace(r.Evidence),
		Target:      strings.TrimSpace(r.Target),
		SnapshotID:  strings.TrimSpace(r.SnapshotID),
		Remote:      strings.TrimSpace(r.Remote),
		SetUpstream: r.SetUpstream,
		Groups:      normalizeChatActionGroups(r.Groups),
	}
	switch req.Operation {
	case chatActionGitInspect, chatActionGitCommit, chatActionGitFetch,
		chatActionGitPull, chatActionGitPush, chatActionLocalBuild, chatActionImplement:
	default:
		return req, fmt.Errorf(
			"fabrik: invalid chat action operation %q (want git_inspect|git_commit|git_fetch|git_pull|git_push|local_build|implement)",
			r.Operation)
	}
	if req.TurnID == "" {
		return req, fmt.Errorf("fabrik: turn_id is required for a chat action")
	}
	if req.Operation != chatActionGitCommit {
		return req, nil
	}
	if req.SnapshotID == "" {
		return req, fmt.Errorf("fabrik: snapshot_id is required for git_commit (inspect the checkout first)")
	}
	if err := validateChatActionGroups(req.Groups); err != nil {
		return req, err
	}
	return req, nil
}

// normalizeChatActionGroups trims the proposed subjects and change ids. It
// keeps the given order, because the commits run in exactly that order.
func normalizeChatActionGroups(in []chatActionGroup) []chatActionGroup {
	out := make([]chatActionGroup, 0, len(in))
	for _, group := range in {
		ids := make([]string, 0, len(group.IDs))
		for _, id := range group.IDs {
			ids = append(ids, strings.TrimSpace(id))
		}
		out = append(out, chatActionGroup{Subject: strings.TrimSpace(group.Subject), IDs: ids})
	}
	return out
}

// validateChatActionGroups rejects a grouping the host cannot execute safely:
// missing or multi-line subjects, blank change ids, duplicate assignments and
// oversized requests. Whether the ids exist in the snapshot is the Git
// operation's own validation.
func validateChatActionGroups(groups []chatActionGroup) error {
	if len(groups) == 0 {
		return fmt.Errorf("fabrik: git_commit needs at least one group")
	}
	if len(groups) > chatActionMaxGroups {
		return fmt.Errorf("fabrik: git_commit accepts at most %d groups", chatActionMaxGroups)
	}
	seen := make(map[string]bool)
	for i, group := range groups {
		n := i + 1
		switch {
		case group.Subject == "":
			return fmt.Errorf("fabrik: group %d needs a commit subject", n)
		case strings.ContainsAny(group.Subject, "\r\n"):
			return fmt.Errorf("fabrik: group %d subject must be a single line", n)
		case len([]rune(group.Subject)) > chatActionMaxSubjectRunes:
			return fmt.Errorf("fabrik: group %d subject is too long (max %d characters)", n, chatActionMaxSubjectRunes)
		case len(group.IDs) == 0:
			return fmt.Errorf("fabrik: group %d (%s) has no change ids", n, group.Subject)
		case len(group.IDs) > chatActionMaxGroupIDs:
			return fmt.Errorf("fabrik: group %d (%s) has more than %d change ids", n, group.Subject, chatActionMaxGroupIDs)
		}
		for _, id := range group.IDs {
			if id == "" {
				return fmt.Errorf("fabrik: group %d (%s) has a blank change id", n, group.Subject)
			}
			if seen[id] {
				return fmt.Errorf("fabrik: change %q is assigned to more than one group", id)
			}
			seen[id] = true
		}
	}
	return nil
}

// The request-shape detectors below bind a proposal to the user's own words.
// They are deliberately narrow: a scoped request never triggers the "everything"
// completeness gate and a request without the word "conventional" is never held
// to that subject format.

//nolint:gochecknoglobals // read-only request detector.
var chatActionEverythingRe = regexp.MustCompile(
	`(?i)\b(?:everything|all (?:of )?(?:the )?(?:changes?|edits?|modifications?|files?|diffs?|work)|` +
		`whole (?:checkout|tree|change set|diff)|alle[nrms]? (?:änderungen|änderunge?n?|dateien)|sämtliche[nrms]?|alles)\b`)

//nolint:gochecknoglobals // read-only request detector.
var chatActionExclusionRe = regexp.MustCompile(
	`(?i)\b(?:except|excluding|exclude|but not|apart from|other than|ohne|au(?:ß|ss)er|bis auf|nicht)\b`)

//nolint:gochecknoglobals // read-only request detector.
var chatActionConventionalRe = regexp.MustCompile(`(?i)\bconventional\b`)

// chatActionConventionalSubjectRe is the subject shape a Conventional Commit
// request must deliver: a lowercase type, an optional scope, an optional
// breaking marker, then a colon and a description.
//
//nolint:gochecknoglobals // read-only format check.
var chatActionConventionalSubjectRe = regexp.MustCompile(
	`^(?:feat|fix|docs|style|refactor|perf|test|build|ci|chore|revert)(?:\([a-z0-9][a-z0-9._/-]*\))?!?: \S`)

// chatActionEditCueRe matches a request to change something. It separates real
// source work from a narrower Git or build instruction that happens to share
// the same quoted words; "build" is left out because running a build is not an
// edit by itself.
//
//nolint:gochecknoglobals // read-only request detector.
var chatActionEditCueRe = regexp.MustCompile(
	`(?i)\b(?:add|adds|added|implement|implements|implemented|fix|fixes|fixing|refactor|` +
		`change|changes|update|updates|improve|adjust|rename|move|remove|delete|extract|split|` +
		`replace|introduce|write|create|edit|rewrite|port|migrate|` +
		`anpassen|ändere|ändern|umschreiben|implementiere|repariere|ergänze|hinzufügen|erstellen|bearbeite)\b`)

// chatActionRequestsEverything reports whether the live user message explicitly
// asks for every change in the checkout, so an omission in the proposal needs
// explaining.
func chatActionRequestsEverything(message string) bool {
	return chatActionEverythingRe.MatchString(message)
}

// chatActionRequestsConventional reports whether the live user message asks for
// Conventional Commit subjects.
func chatActionRequestsConventional(message string) bool {
	return chatActionConventionalRe.MatchString(message)
}

// chatActionEditCue reports a change request in the quoted words.
func chatActionEditCue(evidence string) bool {
	return chatActionEditCueRe.MatchString(evidence)
}

// chatActionExplainsExclusion reports a request that names its own exception
// ("everything except the generated files"), so the agent's omission is
// explained by the user's words and needs no host refusal.
func chatActionExplainsExclusion(message string) bool {
	return chatActionExclusionRe.MatchString(message)
}

// requireChatActionSubjects holds a proposal to the subject format the user
// asked for. A malformed subject is refused before the approval card or any
// commit, so an explicit Conventional Commit request never lands a loose one.
func requireChatActionSubjects(caller chatActionCaller, req chatActionRequest) error {
	if req.Operation != chatActionGitCommit || !chatActionRequestsConventional(caller.Message) {
		return nil
	}
	for i, group := range req.Groups {
		if chatActionConventionalSubjectRe.MatchString(strings.TrimSpace(group.Subject)) {
			continue
		}
		return refuseChatAction(http.StatusBadRequest,
			"fabrik: group %d subject %q is not a conventional commit subject (type(scope): description); "+
				"the request asks for a conventional message", i+1, group.Subject)
	}
	return nil
}

// requireChatActionCoverage binds the proposed groups to the inspected
// snapshot. A change id that is not in the snapshot is always refused; an
// explicit "commit everything" request must also account for every observed
// change, naming the ones the proposal leaves out. A scoped or staged-only
// request keeps its subset.
func requireChatActionCoverage(caller chatActionCaller, req chatActionRequest, snap chatgit.Snapshot) error {
	known := make(map[string]chatgit.Change, len(snap.Changes))
	for _, change := range snap.Changes {
		known[change.ID] = change
	}
	assigned := make(map[string]bool, len(known))
	for _, group := range req.Groups {
		for _, id := range group.IDs {
			change, ok := known[id]
			if !ok {
				return refuseChatAction(http.StatusBadRequest,
					"fabrik: group %q names change %q, which is not part of snapshot %s; use one of the inspected ids",
					group.Subject, id, truncateFirstLine(snap.ID, 12))
			}
			if change.Unsplittable {
				return refuseChatAction(http.StatusBadRequest,
					"fabrik: change %q (%s) cannot be committed on its own: %s",
					id, change.Path, change.Note)
			}
			assigned[id] = true
		}
	}
	if !chatActionRequestsEverything(caller.Message) || chatActionExplainsExclusion(caller.Message) {
		return nil
	}
	missing := make([]string, 0, len(known))
	for _, change := range snap.Changes {
		if assigned[change.ID] {
			continue
		}
		missing = append(missing, fmt.Sprintf("%s (%s, %s)", change.Path, change.ID, change.Source))
	}
	if len(missing) == 0 {
		return nil
	}
	total := len(missing)
	if total > chatActionMaxOmittedNames {
		missing = append(missing[:chatActionMaxOmittedNames], fmt.Sprintf("and %d more", total-chatActionMaxOmittedNames))
	}
	return refuseChatAction(http.StatusBadRequest,
		"fabrik: the request asks to commit every change, but the groups leave out %d: %s; "+
			"include them or explain the exclusion before committing", total, strings.Join(missing, ", "))
}

// requireChatActionSnapshot validates the proposal against the inspected
// checkout before the action is claimed, so an incomplete or invented grouping
// can be corrected in the same turn instead of consuming that turn's one commit
// slot. A checkout that already moved is left to the claimed path, which answers
// a replay from its record and a stale attempt with its own snapshot conflict.
func requireChatActionSnapshot(ctx context.Context, caller chatActionCaller, req chatActionRequest) error {
	if req.Operation != chatActionGitCommit {
		return nil
	}
	snap, err := chatgit.Inspect(ctx, caller.Dir)
	if err != nil {
		return refuseChatAction(http.StatusBadRequest, "fabrik: inspect %s: %w", caller.Dir, err)
	}
	if snap.ID != req.SnapshotID {
		return refuseChatAction(http.StatusConflict,
			"fabrik: the checkout changed since it was inspected (snapshot %s, now %s); inspect it again before committing",
			req.SnapshotID, snap.ID)
	}
	return requireChatActionCoverage(caller, req, snap)
}

// chatActionKey is the canonical input digest of one chat action. The store
// claims it per (session, turn, operation) so a duplicate send, a retried HTTP
// call or a replayed request never runs the same mutation twice.
func chatActionKey(req chatActionRequest) string {
	groups := req.Groups
	if groups == nil {
		groups = []chatActionGroup{}
	}
	payload, err := json.Marshal(struct {
		Operation   string            `json:"operation"`
		TurnID      string            `json:"turn_id"`
		Evidence    string            `json:"evidence"`
		Target      string            `json:"target"`
		SnapshotID  string            `json:"snapshot_id"`
		Remote      string            `json:"remote"`
		SetUpstream bool              `json:"set_upstream"`
		Groups      []chatActionGroup `json:"groups"`
	}{
		Operation: req.Operation, TurnID: req.TurnID, Evidence: req.Evidence,
		Target: req.Target, SnapshotID: req.SnapshotID, Remote: req.Remote,
		SetUpstream: req.SetUpstream, Groups: groups,
	})
	if err != nil {
		// Every field is a string or a slice of strings, so this cannot fail;
		// a digest of the operation keeps the claim unique if it ever does.
		return req.Operation
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

// chatActionCaller is the validated context of one chat action: the acting
// session, its board, the selected checkout, the live turn policy and the
// current user message that must contain the evidence.
type chatActionCaller struct {
	Sess      canvasstore.ACPSession
	Board     canvasstore.Board
	Dir       string
	Mode      string
	MessageID string
	Message   string
	Access    string
	Active    bool
	GitWrite  bool
}

// resolveChatActionCaller re-reads the authenticated session, its board and the
// exact live chat turn from the store. Nothing supplied by the caller decides
// identity or scope.
func resolveChatActionCaller(
	admin bool,
	tokenSessionID, tokenBoardID string,
	req chatActionRequest,
) (chatActionCaller, error) {
	ctx := background()
	if admin {
		return chatActionCaller{}, refuseChatAction(http.StatusForbidden,
			"fabrik: chat actions must use the chat thread's own session token")
	}
	sid := strings.TrimSpace(tokenSessionID)
	if sid == "" {
		return chatActionCaller{}, refuseChatAction(http.StatusUnauthorized,
			"fabrik: session token is required for a chat action")
	}
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return chatActionCaller{}, refuseChatAction(http.StatusUnauthorized, "fabrik: %w", err)
	}
	if strings.TrimSpace(sess.ArchivedAt) != "" {
		return chatActionCaller{}, refuseChatAction(http.StatusForbidden, "fabrik: this chat is archived")
	}
	bid := strings.TrimSpace(tokenBoardID)
	if bid == "" {
		bid = strings.TrimSpace(sess.BoardID)
	}
	if req.BoardID != "" && req.BoardID != bid {
		return chatActionCaller{}, refuseChatAction(http.StatusForbidden,
			"fabrik: board %s does not match this chat session", req.BoardID)
	}
	board, err := canvasstore.GetBoard(ctx, bid)
	if err != nil {
		return chatActionCaller{}, refuseChatAction(http.StatusUnauthorized, "fabrik: %w", err)
	}
	if sessBoard := strings.TrimSpace(sess.BoardID); sessBoard != "" &&
		sessBoard != strings.TrimSpace(board.ID) {
		return chatActionCaller{}, refuseChatAction(http.StatusForbidden,
			"fabrik: session %s does not belong to board %s", sid, board.ID)
	}
	mode, messageID, err := canvasstore.ChatPolicy(ctx, sid, req.TurnID)
	if err != nil {
		return chatActionCaller{}, refuseChatAction(http.StatusConflict, "fabrik: %w", err)
	}
	if strings.TrimSpace(mode) == "" {
		return chatActionCaller{}, refuseChatAction(http.StatusConflict,
			"fabrik: this turn has no managed chat policy; chat actions only run inside a live chat turn")
	}
	latestID, message, err := canvasstore.LastChatRequest(ctx, sid)
	if err != nil {
		return chatActionCaller{}, fmt.Errorf("fabrik: read the current chat request: %w", err)
	}
	if strings.TrimSpace(latestID) == "" {
		return chatActionCaller{}, refuseChatAction(http.StatusConflict,
			"fabrik: this turn has no user message to authorize a chat action")
	}
	if expected := strings.TrimSpace(messageID); expected != "" && expected != latestID {
		return chatActionCaller{}, refuseChatAction(http.StatusConflict,
			"fabrik: the chat request changed; answer the new message before acting")
	}
	active, gitWrite, err := canvasstore.AgentTurn(ctx, sid, req.TurnID)
	if err != nil {
		return chatActionCaller{}, fmt.Errorf("fabrik: read the chat turn state: %w", err)
	}
	if !active && !(req.Operation == chatActionGitInspect && mode == canvasacp.TurnPolicyRead) {
		return chatActionCaller{}, refuseChatAction(http.StatusConflict,
			"fabrik: only the current agent-led chat turn can request %q", req.Operation)
	}
	dir, derr := chatActionRepoDir(ctx, sess, board)
	if derr != nil {
		return chatActionCaller{}, derr
	}
	access, aerr := canvasstore.NormalizeAccessMode(sess.AccessMode)
	if aerr != nil {
		// An unreadable access mode fails closed: it never grants a write.
		access = canvasstore.AccessModeReadOnly
	}
	return chatActionCaller{
		Sess: sess, Board: board, Dir: dir, Mode: mode, MessageID: latestID,
		Message: message, Access: access, Active: active, GitWrite: gitWrite,
	}, nil
}

// chatActionRepoDir resolves the checkout once for the whole action. A pinned
// thread worktree wins; if it has disappeared the action stops instead of
// silently falling back to another checkout.
func chatActionRepoDir(
	ctx context.Context,
	sess canvasstore.ACPSession,
	board canvasstore.Board,
) (string, error) {
	if wt := strings.TrimSpace(sess.WorktreePath); wt != "" {
		info, err := os.Stat(wt)
		if err != nil || !info.IsDir() {
			return "", refuseChatAction(http.StatusConflict,
				"fabrik: the thread worktree %s is missing; refusing to fall back to another checkout", wt)
		}
		return wt, nil
	}
	repo, err := boardRepoPath(ctx, strings.TrimSpace(board.ID))
	if err != nil || strings.TrimSpace(repo) == "" {
		return "", refuseChatAction(http.StatusBadRequest,
			"fabrik: this thread has no repository checkout; link a repository to the project first")
	}
	if info, serr := os.Stat(repo); serr != nil || !info.IsDir() {
		return "", refuseChatAction(http.StatusConflict,
			"fabrik: the project repository %s is missing", repo)
	}
	return repo, nil
}

// requireChatActionCeiling applies the session access mode and the agent's
// tool tier to the requested operation. The provider keeps its restricted turn
// policy; this is the only place a chat turn earns a write.
func requireChatActionCeiling(caller chatActionCaller, req chatActionRequest) error {
	if req.Operation == chatActionGitInspect {
		return nil
	}
	if caller.Access == canvasstore.AccessModeReadOnly {
		return refuseChatAction(http.StatusForbidden,
			"fabrik: this thread is read-only; %q needs write access", req.Operation)
	}
	policy := canvasacp.ToolPolicyForAgent(caller.Sess.Agent)
	switch req.Operation {
	case chatActionGitCommit, chatActionGitFetch, chatActionGitPull, chatActionGitPush:
		if policy != canvasacp.ToolPolicyCodeEdit {
			return refuseChatAction(http.StatusForbidden,
				"fabrik: agent %q can answer but cannot write Git", caller.Sess.Agent)
		}
		if !caller.GitWrite {
			return refuseChatAction(http.StatusForbidden,
				"fabrik: Git writes are disabled for this turn")
		}
	case chatActionLocalBuild:
		if policy != canvasacp.ToolPolicyCodeEdit && policy != canvasacp.ToolPolicyVerifyOnly {
			return refuseChatAction(http.StatusForbidden,
				"fabrik: agent %q can answer but cannot run a build", caller.Sess.Agent)
		}
	case chatActionImplement:
		if policy != canvasacp.ToolPolicyCodeEdit {
			return refuseChatAction(http.StatusForbidden,
				"fabrik: agent %q cannot implement; continue in a code-capable thread", caller.Sess.Agent)
		}
	}
	return nil
}

// requireChatActionEvidence binds a mutation to the user's current words. The
// evidence must be an exact substring of the live user message and the host's
// own proposal check must agree, so a model paraphrase or a quoted instruction
// never authorizes a write.
func requireChatActionEvidence(caller chatActionCaller, req chatActionRequest) error {
	if req.Operation == chatActionGitInspect {
		return nil
	}
	if req.Evidence == "" {
		return refuseChatAction(http.StatusForbidden,
			"fabrik: include the user's exact words that ask for %q", req.Operation)
	}
	if !strings.Contains(caller.Message, req.Evidence) {
		return refuseChatAction(http.StatusForbidden,
			"fabrik: evidence %q is not an exact quote from the current request", req.Evidence)
	}
	if !chatintent.AllowsProposal(caller.Message, req.Operation, req.Evidence) {
		return refuseChatAction(http.StatusForbidden,
			"fabrik: the current request does not authorize %q", req.Operation)
	}
	// Implementation is the broadest effect this route offers. The same quoted
	// words may never turn a narrower Git or build instruction into broad code
	// execution: when the host already reads them as a bounded operation and the
	// words ask for no change, the proposal is a widening, not a request.
	if req.Operation == chatActionImplement && !chatActionEditCue(req.Evidence) {
		for _, narrower := range []string{
			chatActionGitCommit, chatActionGitFetch, chatActionGitPull, chatActionGitPush,
			chatActionGitInspect, chatActionLocalBuild,
		} {
			if chatintent.AllowsProposal(caller.Message, narrower, req.Evidence) {
				return refuseChatAction(http.StatusForbidden,
					"fabrik: the current request only authorizes %q, not %q", narrower, req.Operation)
			}
		}
	}
	return nil
}

// chatActionApprovalCommand renders the concrete effect for the approval card.
func chatActionApprovalCommand(req chatActionRequest) string {
	switch req.Operation {
	case chatActionGitCommit:
		subjects := make([]string, 0, len(req.Groups))
		for _, group := range req.Groups {
			subjects = append(subjects, fmt.Sprintf("git commit -m %q", group.Subject))
		}
		return strings.Join(subjects, " && ")
	case chatActionGitFetch:
		if req.Remote == "" {
			return "git fetch --prune"
		}
		return "git fetch --prune " + req.Remote
	case chatActionGitPull:
		return "git pull --ff-only"
	case chatActionGitPush:
		if req.SetUpstream {
			return "git push --set-upstream"
		}
		return "git push"
	case chatActionLocalBuild:
		if req.Target == "" {
			return "build locally"
		}
		return "build " + req.Target + " locally"
	case chatActionImplement:
		return "implement the requested change in this thread"
	default:
		return req.Operation
	}
}

// chatActionApprovalMessage names the concrete groups (with their change ids)
// so Ask mode approves one exact set of commits, not a vague capability.
func chatActionApprovalMessage(req chatActionRequest) string {
	switch req.Operation {
	case chatActionGitPush:
		return "Push current branch to remote (no force-push): " + chatActionApprovalCommand(req)
	case chatActionGitPull:
		return "Fast-forward current branch from upstream: git pull --ff-only"
	case chatActionGitFetch:
		return "Fetch remote-tracking refs (working tree untouched): " + chatActionApprovalCommand(req)
	}
	if req.Operation != chatActionGitCommit {
		return chatActionApprovalCommand(req)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d local commit(s), no push:", len(req.Groups))
	for i, group := range req.Groups {
		fmt.Fprintf(&b, "\n%d. %s — %s", i+1, group.Subject, strings.Join(group.IDs, ", "))
	}
	return b.String()
}

// requestChatActionApproval forwards one concrete Ask-mode approval into the
// thread and blocks for the user's decision. A rejected or cancelled prompt
// refuses the action; the provider never decides it.
func requestChatActionApproval(
	ctx context.Context,
	caller chatActionCaller,
	req chatActionRequest,
	key string,
) error {
	bridge := GetPromptBridge()
	if bridge == nil {
		return refuseChatAction(http.StatusServiceUnavailable,
			"fabrik: approval is unavailable; start the desktop host or switch this thread out of Ask mode")
	}
	requestID := "chat-action-" + truncateFirstLine(key, 16)
	reply, err := bridge.ForwardPermission(ctx, ForwardedPromptRequest{
		BoardID: strings.TrimSpace(caller.Board.ID), OriginSessionID: strings.TrimSpace(caller.Sess.ID),
		SourceKind: "chat_action", SourceID: req.TurnID, RequestID: requestID,
		Permission: &canvasacp.PermissionRequest{
			ID: requestID, SessionID: strings.TrimSpace(caller.Sess.ID),
			Action: req.Operation, Command: chatActionApprovalCommand(req),
			Message: chatActionApprovalMessage(req),
		},
	})
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return refuseChatAction(http.StatusConflict,
				"fabrik: the chat turn ended before the approval was answered")
		}
		return refuseChatAction(http.StatusForbidden, "fabrik: %w", err)
	}
	switch strings.ToLower(strings.TrimSpace(reply.Decision)) {
	case "once", "always":
		return nil
	default:
		return refuseChatAction(http.StatusForbidden,
			"fabrik: the user did not approve %q", req.Operation)
	}
}

// handleHostChatAction serves /v1/ship action=chat_action. It runs after the
// ordinary ship authentication only in the sense that the handler receives the
// same verified token; it never calls hostCaller and never grants ship.
func handleHostChatAction(
	deps HostDispatchDeps,
	sessionID, boardID string,
	admin bool,
	r hostDispatchRequest,
) (int, any) {
	_ = deps
	req, err := parseChatActionRequest(r)
	if err != nil {
		return hostErr(http.StatusBadRequest, err)
	}
	caller, err := resolveChatActionCaller(admin, sessionID, boardID, req)
	if err != nil {
		return chatActionFailure(err)
	}
	if err := requireChatActionCeiling(caller, req); err != nil {
		return chatActionFailure(err)
	}
	if err := requireChatActionEvidence(caller, req); err != nil {
		return chatActionFailure(err)
	}
	if err := requireChatActionSubjects(caller, req); err != nil {
		return chatActionFailure(err)
	}
	ctx := background()
	// Inspection is read-only: it needs no claim and no recorded result. Every
	// mutation goes through the per-turn claim so it can only run once.
	if req.Operation == chatActionGitInspect {
		return executeChatAction(ctx, caller, req, "")
	}
	// The proposal must describe the inspected changes: invented ids, a wrong or
	// stale snapshot and, for an explicit "everything" request, unexplained
	// omissions stop before anything is claimed or committed, so a bad first
	// attempt never burns the turn's single action slot. Once this turn has
	// already claimed the operation, skip the pre-claim snapshot check: an exact
	// retry must reach ClaimAgentAction and replay its recorded result even if
	// the commit already moved the checkout, and a competing request must still
	// answer "already bound to a different request".
	if req.Operation == chatActionGitCommit {
		_, _, _, found, lerr := canvasstore.LookupAgentAction(ctx, caller.Sess.ID, req.TurnID, req.Operation)
		if lerr != nil {
			return hostErr(http.StatusConflict, fmt.Errorf("fabrik: %w", lerr))
		}
		if !found {
			if err := requireChatActionSnapshot(ctx, caller, req); err != nil {
				return chatActionFailure(err)
			}
		}
	}
	key := chatActionKey(req)
	won, prior, err := canvasstore.ClaimAgentAction(ctx, caller.Sess.ID, req.TurnID, req.Operation, key)
	if err != nil {
		// A claim error is a turn/identity conflict (stale turn, or this
		// operation already bound to another request), never a success.
		log.Printf("canvasapi: claim chat action %s for session %s: %v", req.Operation, caller.Sess.ID, err)
		return hostErr(http.StatusConflict, fmt.Errorf("fabrik: %w", err))
	}
	if !won {
		return replayChatAction(req, prior)
	}
	status, body := executeChatAction(ctx, caller, req, key)
	finishChatAction(caller, req, key, body)
	return status, body
}

// replayChatAction answers a duplicate or retried chat action from its recorded
// result. An empty record means the first call is still running.
func replayChatAction(req chatActionRequest, prior string) (int, any) {
	if strings.TrimSpace(prior) == "" {
		return hostErr(http.StatusConflict, fmt.Errorf(
			"fabrik: this exact %s request is already running", req.Operation))
	}
	var replay map[string]any
	if err := json.Unmarshal([]byte(prior), &replay); err != nil || replay == nil {
		return http.StatusOK, map[string]any{
			"ok": true, "action": req.Operation, "result": json.RawMessage(prior), "replayed": true,
		}
	}
	replay["replayed"] = true
	return http.StatusOK, replay
}

// finishChatAction records the outcome so a retry replays it instead of running
// the mutation again. The record is written even for a failure: completed
// commits and the blocker must not be re-attempted blindly.
func finishChatAction(
	caller chatActionCaller,
	req chatActionRequest,
	key string,
	body any,
) {
	raw, err := json.Marshal(body)
	if err != nil {
		log.Printf("canvasapi: encode chat action result for session %s: %v", caller.Sess.ID, err)
		return
	}
	ctx := context.WithoutCancel(background())
	if ferr := canvasstore.FinishAgentAction(ctx, caller.Sess.ID, req.TurnID, req.Operation, key, string(raw)); ferr != nil {
		log.Printf("canvasapi: record chat action result for session %s: %v", caller.Sess.ID, ferr)
	}
}

// executeChatAction runs one claimed chat action under a context that is
// cancelled when the chat turn stops being live.
func executeChatAction(
	ctx context.Context,
	caller chatActionCaller,
	req chatActionRequest,
	key string,
) (int, any) {
	opCtx, stop := watchChatActionTurn(ctx, caller.Sess.ID, req.TurnID, req.Operation, caller.MessageID)
	defer stop()
	opCtx, cancel := context.WithTimeout(opCtx, chatActionOperationTimeout)
	defer cancel()
	if req.Operation != chatActionGitInspect && caller.Access == canvasstore.AccessModeAsk {
		if err := requestChatActionApproval(opCtx, caller, req, key); err != nil {
			return chatActionFailure(err)
		}
		// The approval may have waited for a while: re-read the turn, the access
		// level, the actor and the checkout before the approved effect runs.
		if _, err := recheckChatAction(caller, req); err != nil {
			return chatActionFailure(err)
		}
	}
	switch req.Operation {
	case chatActionGitInspect:
		return runChatActionInspect(opCtx, caller, req)
	case chatActionGitCommit:
		return runChatActionCommit(opCtx, caller, req)
	case chatActionGitFetch:
		return runChatActionFetch(opCtx, caller, req)
	case chatActionGitPull:
		return runChatActionPull(opCtx, caller, req)
	case chatActionGitPush:
		return runChatActionPush(opCtx, caller, req)
	case chatActionLocalBuild:
		return runChatActionBuild(opCtx, caller, req)
	case chatActionImplement:
		return runChatActionImplement(caller, req)
	default:
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: unsupported chat action %q", req.Operation))
	}
}

// watchChatActionTurn cancels the action once its turn is no longer the live
// turn for this operation, so a stopped chat does not keep an approval prompt, a
// build or a commit run alive.
func watchChatActionTurn(
	parent context.Context,
	sid, tid, operation, messageID string,
) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	var once sync.Once
	stop := func() {
		once.Do(func() { close(done) })
		cancel()
	}
	go func() {
		ticker := time.NewTicker(chatActionTurnPollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				if chatActionTurnLive(sid, tid, operation, messageID) {
					continue
				}
				cancel()
				return
			}
		}
	}()
	return ctx, stop
}

// chatActionTurnLive reports whether sid/tid is still the live managed turn for
// the operation. A mutation needs the agent-led turn; a read inspection only
// needs the live read policy and the same user message, because it never writes
// and therefore never carries an agent grant.
func chatActionTurnLive(sid, tid, operation, messageID string) bool {
	ctx := background()
	active, _, err := canvasstore.AgentTurn(ctx, sid, tid)
	if err != nil {
		// A transient store failure is not a cancelled turn: keep watching, the
		// per-effect recheck still guards every write.
		return true
	}
	if active {
		return true
	}
	if operation != chatActionGitInspect {
		return false
	}
	mode, storedMessage, err := canvasstore.ChatPolicy(ctx, sid, tid)
	if err != nil || strings.TrimSpace(mode) == "" {
		return false
	}
	if stored := strings.TrimSpace(storedMessage); stored != "" && stored != messageID {
		return false
	}
	latest, _, lerr := canvasstore.LastChatRequest(ctx, sid)
	if lerr != nil {
		return false
	}
	return strings.TrimSpace(latest) == "" || strings.TrimSpace(latest) == messageID
}

// runChatActionInspect returns the scoped Git snapshot the agent groups.
func runChatActionInspect(
	ctx context.Context,
	caller chatActionCaller,
	req chatActionRequest,
) (int, any) {
	if err := ctx.Err(); err != nil {
		return hostErr(http.StatusConflict, fmt.Errorf("fabrik: the chat turn ended before the checkout was inspected"))
	}
	snap, err := chatgit.Inspect(ctx, caller.Dir)
	if err != nil {
		if ctx.Err() != nil {
			return hostErr(http.StatusConflict, fmt.Errorf("fabrik: the chat turn ended while inspecting %s", caller.Dir))
		}
		return hostErr(http.StatusBadRequest, fmt.Errorf("fabrik: inspect %s: %w", caller.Dir, err))
	}
	raw, merr := json.Marshal(snap)
	if merr != nil {
		return hostErr(http.StatusInternalServerError, fmt.Errorf("fabrik: encode the git snapshot: %w", merr))
	}
	return http.StatusOK, map[string]any{
		"ok": true, "action": req.Operation, "dir": caller.Dir,
		"message_id": caller.MessageID, "snapshot_id": snap.ID, "snapshot": json.RawMessage(raw),
	}
}
