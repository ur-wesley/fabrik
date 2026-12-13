package canvasapi

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// issueChatMu serializes issue-chat lookups inside this process. Cross-process
// creators are reconciled after insertion, where the oldest row wins.
var issueChatMu sync.Mutex

// OpenIssueChat lazily finds or creates the canonical linked chat thread of a
// ticket. Looking up a ticket never starts an agent or claims work. The repo is
// resolved through its Fabrik store, so a worktree maps to the main repository
// and equal ticket IDs in other repositories stay separate.
func OpenIssueChat(ctx context.Context, repo, id string) (ACPSession, bool, error) {
	repo, id = strings.TrimSpace(repo), strings.TrimSpace(id)
	if repo == "" || id == "" {
		return ACPSession{}, false, fmt.Errorf("repository and ticket id are required")
	}
	root, ok := store.RepoRootContext(ctx, repo)
	if !ok {
		return ACPSession{}, false, fmt.Errorf("no Fabrik issue store for %s", repo)
	}
	issue, err := lookupIssue(ctx, root, id)
	if err != nil {
		return ACPSession{}, false, err
	}
	issueChatMu.Lock()
	defer issueChatMu.Unlock()
	pids, err := linkedProjects(ctx, root)
	if err != nil {
		return ACPSession{}, false, err
	}
	if existing, ok, e := issueChatFor(ctx, pids, issue.ID); e != nil {
		return ACPSession{}, false, e
	} else if ok {
		return existing, false, nil
	}
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return ACPSession{}, false, err
	}
	provider, model, err := resolveLinkedChatProviderModel(ctx, cfg)
	if err != nil {
		return ACPSession{}, false, err
	}
	pid := ""
	if len(pids) > 0 {
		pid = pids[0]
	} else {
		p, e := canvasstore.CreateProject(ctx, filepath.Base(root), root)
		if e != nil {
			return ACPSession{}, false, e
		}
		pid = p.ID
	}
	bid, err := linkedBoard(ctx, pid)
	if err != nil {
		return ACPSession{}, false, err
	}
	agent, access := resolveChatDefaults(cfg, StartChatOptions{})
	data, err := json.Marshal(map[string][]string{"linked_issues": {issue.ID}})
	if err != nil {
		return ACPSession{}, false, err
	}
	sess, err := canvasstore.CreateACPSessionWithOptions(ctx, bid, provider, model, "[]",
		canvasstore.CreateACPSessionOptions{Agent: agent, AccessMode: access, ToolsConfigJSON: string(data), ThreadKind: "issue"})
	if err != nil {
		return ACPSession{}, false, err
	}
	// Another process may have created the same link between our lookup and
	// insert. issueChatFor returns the oldest active row, so a later creator
	// drops its own duplicate and reuses the winner.
	pids, err = linkedProjects(ctx, root)
	if err != nil {
		return ACPSession{}, false, err
	}
	winner, found, err := issueChatFor(ctx, pids, issue.ID)
	if err != nil {
		return ACPSession{}, false, err
	}
	if found && winner.ID != sess.ID {
		if err := canvasstore.DeleteACPSession(ctx, sess.ID); err != nil {
			return ACPSession{}, false, fmt.Errorf("remove duplicate issue chat %s: %w", sess.ID, err)
		}
		return winner, false, nil
	}
	title := strings.TrimSpace(issue.Title)
	if title == "" {
		title = "Issue " + issue.ID
	}
	sess, err = canvasstore.RenameACPSession(ctx, sess.ID, title)
	return sess, true, err
}

// lookupIssue reads a ticket from the repository's issue store, wrapping the
// failure with the id so the UI can show a precise inline warning.
func lookupIssue(ctx context.Context, root, id string) (issuestore.Issue, error) {
	st, err := issuestore.Open(ctx, root)
	if err != nil {
		return issuestore.Issue{}, err
	}
	issue, getErr := st.Get(ctx, id)
	closeErr := st.Close()
	if getErr == nil {
		getErr = closeErr
	}
	if getErr != nil {
		return issuestore.Issue{}, fmt.Errorf("fabrik: ticket %s: %w", id, getErr)
	}
	return issue, nil
}

// linkedProjects returns every canvas project already bound to root, in list
// order. A duplicate project left behind by an older build must still be checked
// for an existing issue thread before a new project is created.
func linkedProjects(ctx context.Context, root string) ([]string, error) {
	projects, err := canvasstore.ListProjects(ctx)
	if err != nil {
		return nil, err
	}
	rootInfo, statErr := os.Stat(root)
	var out []string
	for _, project := range projects {
		if project.RepoPath == nil || !repoPathMatches(*project.RepoPath, root, rootInfo, statErr == nil) {
			continue
		}
		out = append(out, project.ID)
	}
	return out, nil
}

// issueChatFor returns the oldest active chat thread of issueID across the
// project candidates. Archived threads never win, so a ticket reopened after its
// conversation was archived starts a new thread.
func issueChatFor(ctx context.Context, projectIDs []string, issueID string) (ACPSession, bool, error) {
	existing, err := canvasstore.IssueSessionID(ctx, projectIDs, issueID)
	if err != nil || existing == "" {
		return ACPSession{}, false, err
	}
	sess, err := canvasstore.GetACPSession(ctx, existing)
	if err != nil || strings.TrimSpace(sess.ArchivedAt) != "" {
		return ACPSession{}, false, err
	}
	return sess, true, nil
}

// resolveLinkedChatProviderModel picks the provider and model a freshly created
// issue thread starts on, with the same defaults and enablement checks a chat
// started from the composer gets.
func resolveLinkedChatProviderModel(ctx context.Context, cfg canvasstore.CanvasConfig) (string, string, error) {
	provider := strings.TrimSpace(cfg.ACP.DefaultProvider)
	if provider == "" {
		provider = canvasstore.ACPProviderOpenCode
	}
	provider, isInstance, err := resolveProviderOrInstanceIn(cfg, provider)
	if err != nil {
		return "", "", err
	}
	if isInstance {
		inst, _ := AgentInstance(cfg, provider)
		model, merr := resolveStartInstanceModel(ctx, cfg, provider, "", inst)
		return provider, model, merr
	}
	model, err := resolveStartProviderModel(ctx, cfg, provider, "")
	return provider, model, err
}

// repoPathMatches reports whether a stored project repo path is the same
// directory as root. os.SameFile wins when both exist (case-insensitive file
// systems); a lexical fallback keeps a deleted path recoverable.
func repoPathMatches(stored, root string, rootInfo os.FileInfo, haveRoot bool) bool {
	stored = strings.TrimSpace(stored)
	if stored == "" {
		return false
	}
	if haveRoot {
		if info, err := os.Stat(stored); err == nil && os.SameFile(rootInfo, info) {
			return true
		}
	}
	if samePath(stored, root) {
		return true
	}
	if runtime.GOOS == "windows" {
		a, errA := filepath.Abs(stored)
		b, errB := filepath.Abs(root)
		return errA == nil && errB == nil && strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return false
}

// linkedBoard returns the first board of the project, creating one when the
// project has none yet.
func linkedBoard(ctx context.Context, projectID string) (string, error) {
	boards, err := canvasstore.ListBoards(ctx, projectID)
	if err != nil {
		return "", err
	}
	if len(boards) > 0 {
		return boards[0].ID, nil
	}
	b, err := canvasstore.CreateBoard(ctx, projectID, "Main")
	if err != nil {
		return "", err
	}
	return b.ID, nil
}

// Reference budgets: the whole block is capped independently of the message,
// and each expansion gets its own slice so one large ticket cannot crowd out
// the others.
const (
	maxChatReferenceRunes          = 4000
	maxMentionSingleReferenceRunes = 2400
)

// chatReferences builds the bounded, deduplicated reference block for one send.
// It expands every typed @mention plus the thread's explicit linked issues, and
// keeps the original message untouched: the caller appends the block only to the
// provider-bound text.
func chatReferences(ctx context.Context, sess ACPSession, h SessionHandle, message string) (string, []string) {
	var settings struct {
		Linked []string `json:"linked_issues"`
	}
	if strings.TrimSpace(sess.ToolsConfigJSON) != "" {
		_ = json.Unmarshal([]byte(sess.ToolsConfigJSON), &settings)
	}
	seen := map[string]bool{}
	var tokens []string
	addToken := func(token string) {
		token = strings.TrimSpace(token)
		// Mentions and links may differ only in case: "@ISSUE:f-1" and the
		// stored "f-1" are the same reference and expand once.
		key := strings.ToLower(token)
		if token == "" || seen[key] {
			return
		}
		seen[key] = true
		tokens = append(tokens, token)
	}
	for _, raw := range mentionPattern.FindAllString(message, 4*maxMentionExpandCount) {
		if at := strings.IndexByte(raw, '@'); at >= 0 {
			addToken(strings.TrimRight(raw[at:], "."))
		}
	}
	for _, id := range settings.Linked {
		if id = strings.TrimSpace(id); id != "" {
			addToken("@issue:" + id)
		}
	}
	if len(tokens) == 0 {
		return "", nil
	}
	repo, _ := boardRepoPath(ctx, sess.BoardID)
	var blocks, labels []string
	remaining := maxChatReferenceRunes
	for _, token := range tokens {
		if ctx.Err() != nil || remaining < 80 || len(labels) >= maxMentionExpandCount {
			break
		}
		dir := repo
		if strings.HasPrefix(strings.ToLower(token), "@issue") {
			// Ticket lookups stay pinned to the linked project, never to an
			// unrelated active worktree directory.
			dir = repo
		} else if repo != "" && h.RepoPath != "" {
			dir = h.RepoPath
		}
		block := ExpandChatMentions(ctx, token, MentionExpandOptions{
			RepoPath:      dir,
			MaxTotalRunes: min(maxMentionSingleReferenceRunes, remaining-1),
		})
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		remaining -= runeLen(block) + 2
		blocks = append(blocks, block)
		labels = append(labels, truncateRunes(token, 80))
	}
	return strings.Join(blocks, "\n\n"), labels
}
