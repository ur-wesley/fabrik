package canvasapi

import (
	"context"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// ArchiveThoughtInput configures archiving or restoring a thought (and optional subtree).
type ArchiveThoughtInput struct {
	ThoughtID      string `json:"thought_id"`
	IssueReason    string `json:"issue_reason,omitempty"`
	IncludeSubtree bool   `json:"include_subtree"`
	Archived       bool   `json:"archived"`
	CloseIssues    bool   `json:"close_issues"`
	ArchiveChats   bool   `json:"archive_chats"`
}

// ArchiveThoughtResult reports updated thoughts and cascaded issue/chat changes.
type ArchiveThoughtResult struct {
	Thoughts      []Thought `json:"thoughts"`
	ClosedIssues  []string  `json:"closed_issues"`
	ArchivedChats int       `json:"archived_chats"`
}

// ArchiveThought archives or restores a thought (and optionally its downstream
// subtree), optionally closing open linked Fabrik issues and archiving scoped chats.
func ArchiveThought(in ArchiveThoughtInput) (ArchiveThoughtResult, error) {
	ctx := background()
	thoughts, err := canvasstore.SetThoughtArchived(ctx, in.ThoughtID, in.IncludeSubtree, in.Archived)
	if err != nil {
		return ArchiveThoughtResult{}, err
	}
	res := ArchiveThoughtResult{
		Thoughts:     thoughts,
		ClosedIssues: []string{},
	}
	if len(thoughts) == 0 {
		return res, nil
	}

	targetSet := make(map[string]bool, len(thoughts))
	boardID := thoughts[0].BoardID
	for _, th := range thoughts {
		targetSet[th.ID] = true
	}

	if in.Archived && in.CloseIssues {
		res.ClosedIssues = closeLinkedThoughtIssues(ctx, boardID, thoughts, targetSet, in.IssueReason, "canvas-archive")
	}
	if in.ArchiveChats {
		res.ArchivedChats = syncScopedChatsArchived(ctx, boardID, targetSet, in.Archived)
	}
	return res, nil
}

func closeThoughtIssues(ctx context.Context, th Thought, reason, by string) []string {
	return closeLinkedThoughtIssues(ctx, th.BoardID, []Thought{th}, map[string]bool{th.ID: true}, reason, by)
}

func closeLinkedThoughtIssues(
	ctx context.Context,
	boardID string,
	thoughts []Thought,
	targetSet map[string]bool,
	reason, by string,
) []string {
	defaultRepo := ""
	if board, err := canvasstore.GetBoard(ctx, boardID); err == nil {
		if proj, err := canvasstore.GetProject(ctx, board.ProjectID); err == nil && proj.RepoPath != nil {
			defaultRepo = strings.TrimSpace(*proj.RepoPath)
		}
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "Archived on canvas"
	}
	by = strings.TrimSpace(by)
	if by == "" {
		by = "canvas-archive"
	}

	byRepo := collectLinkedIssuesByRepo(ctx, boardID, thoughts, targetSet, defaultRepo)
	closed := []string{}
	for repo, ids := range byRepo {
		st, err := issuestore.Open(ctx, repo)
		if err != nil {
			continue
		}
		for _, iid := range ids {
			iss, err := st.Get(ctx, iid)
			if err != nil || issuestore.IsTerminalStatus(iss.Status) {
				continue
			}
			if _, err := st.CloseIssueBy(ctx, iid, reason, by, true); err == nil {
				closed = append(closed, iid)
			}
		}
		//nolint:errcheck,gosec // best-effort: per-issue mutations above already applied; close failure only leaks a handle.
		st.Close()
	}
	return closed
}

func collectLinkedIssuesByRepo(
	ctx context.Context,
	boardID string,
	thoughts []Thought,
	targetSet map[string]bool,
	defaultRepo string,
) map[string][]string {
	byRepo := make(map[string][]string)
	seenIssue := make(map[string]bool)
	addIssue := func(issueID, issueRepo string) {
		iid := strings.TrimSpace(issueID)
		if iid == "" {
			return
		}
		repo := strings.TrimSpace(issueRepo)
		if repo == "" {
			repo = defaultRepo
		}
		if repo == "" {
			return
		}
		key := repo + "\x00" + iid
		if seenIssue[key] {
			return
		}
		seenIssue[key] = true
		byRepo[repo] = append(byRepo[repo], iid)
	}

	for _, th := range thoughts {
		if th.IssueID == nil {
			continue
		}
		r := ""
		if th.IssueRepo != nil {
			r = *th.IssueRepo
		}
		addIssue(*th.IssueID, r)
	}
	if jobs, err := canvasstore.ListQueueJobs(ctx, boardID); err == nil {
		for _, job := range jobs {
			if job.ThoughtID == nil || !targetSet[strings.TrimSpace(*job.ThoughtID)] || job.IssueID == nil {
				continue
			}
			addIssue(*job.IssueID, job.RepoPath)
		}
	}
	return byRepo
}

func syncScopedChatsArchived(ctx context.Context, boardID string, targetSet map[string]bool, archived bool) int {
	sessions, err := canvasstore.ListACPSessions(ctx, boardID)
	if err != nil {
		return 0
	}
	count := 0
	for _, sess := range sessions {
		scope := scopeList(sess.ScopeJSON)
		if len(scope) == 0 || !allScopeIDsInSet(scope, targetSet) {
			continue
		}
		if (archived && sess.ArchivedAt != "") || (!archived && sess.ArchivedAt == "") {
			continue
		}
		if _, err := canvasstore.SetACPSessionArchived(ctx, sess.ID, archived); err == nil {
			count++
		}
	}
	return count
}

func allScopeIDsInSet(scope []string, targetSet map[string]bool) bool {
	matched := 0
	for _, id := range scope {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			continue
		}
		if !targetSet[trimmed] {
			return false
		}
		matched++
	}
	return matched > 0
}
