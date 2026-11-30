package scheduler

import (
	"context"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

// RollupOptions configures RollupOutcome.
type RollupOptions struct {
	Summary       string
	SessionID     string
	MemoryTitle   string
	MemoryKind    string
	PersistMemory bool
}

// RollupOutcome compresses a discuss/thread thought into a canvas_outcomes row,
// links it via a rollup edge, updates target context, and optionally saves to memory.db.
func RollupOutcome(ctx context.Context, boardID, discussThoughtID, targetThoughtID string,
	opts RollupOptions) (canvasstore.Outcome, error) {
	boardID = strings.TrimSpace(boardID)
	discussThoughtID = strings.TrimSpace(discussThoughtID)
	targetThoughtID = strings.TrimSpace(targetThoughtID)
	if err := requireNonEmpty("board id", boardID); err != nil {
		return canvasstore.Outcome{}, err
	}
	if err := requireNonEmpty("discuss thought id", discussThoughtID); err != nil {
		return canvasstore.Outcome{}, err
	}
	if err := requireNonEmpty("target thought id", targetThoughtID); err != nil {
		return canvasstore.Outcome{}, err
	}
	if discussThoughtID == targetThoughtID {
		return canvasstore.Outcome{}, errSameThought
	}
	discuss, err := canvasstore.GetThought(ctx, discussThoughtID)
	if err != nil {
		return canvasstore.Outcome{}, err
	}
	target, err := canvasstore.GetThought(ctx, targetThoughtID)
	if err != nil {
		return canvasstore.Outcome{}, err
	}
	if discuss.BoardID != boardID || target.BoardID != boardID {
		return canvasstore.Outcome{}, errWrongBoard
	}
	summary, sessionID := resolveRollupSummary(ctx, discuss, opts)
	if summary == "" {
		return canvasstore.Outcome{}, errSummaryRequired
	}
	created, err := canvasstore.CreateOutcome(ctx, boardID, canvasstore.OutcomeInput{
		ThoughtID: discussThoughtID, SessionID: sessionID, Summary: summary,
		Status: canvasstore.OutcomeStatusRolledUp, TargetThoughtID: targetThoughtID,
	})
	if err != nil {
		return canvasstore.Outcome{}, err
	}
	if _, eerr := canvasstore.CreateEdge(ctx, boardID, discussThoughtID, targetThoughtID,
		canvasstore.EdgeKindRollup, false, 1); eerr != nil {
		return canvasstore.Outcome{}, eerr
	}

	block := "\n\n## Rollup from " + strings.TrimSpace(discuss.Title) + ":\n" + summary
	newBody := strings.TrimSpace(target.Body) + block
	if _, err := canvasstore.UpdateThought(ctx, target.ID, canvasstore.ThoughtInput{
		BranchID: derefStr(target.BranchID), Kind: target.Kind, Title: target.Title,
		Body: newBody, FileRefsJSON: target.FileRefsJSON, MetaJSON: target.MetaJSON,
	}); err != nil {
		return canvasstore.Outcome{}, err
	}
	if !opts.PersistMemory {
		return created, nil
	}
	return persistRollupMemory(ctx, created.ID, discussThoughtID, sessionID, summary, target, opts)
}

func resolveRollupSummary(ctx context.Context, discuss canvasstore.Thought, opts RollupOptions) (string, string) {
	summary := strings.TrimSpace(opts.Summary)
	sessionID := strings.TrimSpace(opts.SessionID)
	if summary == "" && sessionID != "" {
		summary = summarizeSession(ctx, sessionID, 2000)
	}
	if summary == "" {
		summary = strings.TrimSpace(discuss.Body)
		if summary == "" {
			summary = strings.TrimSpace(discuss.Title)
		}
	}
	return summary, sessionID
}

func persistRollupMemory(ctx context.Context, outcomeID, discussID, sessionID, summary string,
	target canvasstore.Thought, opts RollupOptions) (canvasstore.Outcome, error) {
	kind := strings.ToLower(strings.TrimSpace(opts.MemoryKind))
	if kind == "" {
		kind = "decision"
	}
	title := strings.TrimSpace(opts.MemoryTitle)
	if title == "" {
		if t := strings.TrimSpace(target.Title); t != "" {
			title = "Canvas rollup: " + t
		} else {
			title = "Canvas rollup " + target.ID
		}
	}
	obs, merr := memory.Save(ctx, memory.SaveOptions{Title: title, Body: summary, Kind: kind})
	if merr != nil {
		return canvasstore.Outcome{}, merr
	}
	return canvasstore.UpdateOutcome(ctx, outcomeID, canvasstore.OutcomeInput{
		ThoughtID: discussID, SessionID: sessionID, Summary: summary,
		Status: canvasstore.OutcomeStatusRolledUp, TargetThoughtID: target.ID, MemObsID: obs.ID,
	})
}

func summarizeSession(ctx context.Context, sessionID string, maxRunes int) string {
	msgs, err := canvasstore.ListChatMessages(ctx, sessionID)
	if err != nil || len(msgs) == 0 {
		return ""
	}
	var parts []string
	for _, m := range msgs {
		if strings.EqualFold(strings.TrimSpace(m.Role), "assistant") && strings.TrimSpace(m.Body) != "" {
			parts = append(parts, strings.TrimSpace(m.Body))
		}
	}
	if len(parts) == 0 {
		parts = []string{strings.TrimSpace(msgs[len(msgs)-1].Body)}
	}
	joined := strings.Join(parts, "\n\n")
	runes := []rune(joined)
	if len(runes) > maxRunes {
		joined = string(runes[:maxRunes])
	}
	return strings.TrimSpace(joined)
}

// OpenIssueAsRoot maps a Fabrik-native issue (.fabrik/issues.db) 1:1 to a root thought.
func OpenIssueAsRoot(ctx context.Context, boardID, repoPath, issueID string) (canvasstore.Thought, error) {
	boardID = strings.TrimSpace(boardID)
	repoPath = strings.TrimSpace(repoPath)
	issueID = strings.TrimSpace(issueID)
	if err := requireNonEmpty("board id", boardID); err != nil {
		return canvasstore.Thought{}, err
	}
	if err := requireNonEmpty("repo path", repoPath); err != nil {
		return canvasstore.Thought{}, err
	}
	if err := requireNonEmpty("issue id", issueID); err != nil {
		return canvasstore.Thought{}, err
	}
	if _, err := canvasstore.GetBoard(ctx, boardID); err != nil {
		return canvasstore.Thought{}, err
	}
	st, err := issuestore.Open(ctx, repoPath)
	if err != nil {
		return canvasstore.Thought{}, err
	}
	iss, err := st.Get(ctx, issueID)
	closeQuiet(st)
	if err != nil {
		return canvasstore.Thought{}, err
	}
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return canvasstore.Thought{}, err
	}
	for _, th := range thoughts {
		if derefStr(th.IssueID) == issueID {
			return th, nil
		}
	}
	body := strings.TrimSpace(iss.Body)
	if acc := strings.TrimSpace(iss.Acceptance); acc != "" {
		body = strings.TrimSpace(body + "\n\nAcceptance:\n" + acc)
	}
	th, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindRoot, Title: iss.Title, Body: body,
	})
	if err != nil {
		return canvasstore.Thought{}, err
	}
	if _, perr := canvasstore.PlaceThought(ctx, boardID, th.ID, canvasstore.PlacementHint{}); perr != nil {
		return canvasstore.Thought{}, perr
	}
	return canvasstore.LinkThoughtIssue(ctx, th.ID, iss.ID, repoPath)
}
