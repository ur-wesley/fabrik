package canvasdecide

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

type decisionEffectInput struct {
	thought    canvasstore.Thought
	winner     canvasstore.Branch
	wb         WorkingBackwards
	rev        string
	disagree   string
	decidedBy  string
	updated    canvasstore.DecisionRecord
	totals     []OptionTotal
	criteria   []Criterion
	confidence int
}

func runDecisionSideEffects(ctx context.Context, in decisionEffectInput) CommitResult {
	out := CommitResult{Decision: in.updated, Totals: in.totals}
	if in.thought.IssueID != nil && strings.TrimSpace(*in.thought.IssueID) != "" {
		if noteID, err := appendDecisionNote(ctx, in); err != nil {
			out.Warnings = append(out.Warnings, err.Error())
		} else if noteID != "" {
			out.NoteID = &noteID
		}
	}
	if memID, err := saveDecisionMemory(ctx, in); err != nil {
		out.Warnings = append(out.Warnings, err.Error())
	} else if memID != "" {
		out.MemoryID = &memID
	}
	return out
}

func appendDecisionNote(ctx context.Context, in decisionEffectInput) (noteID string, err error) {
	repo := ""
	if in.thought.IssueRepo != nil {
		repo = strings.TrimSpace(*in.thought.IssueRepo)
	}
	if repo == "" {
		return "", fmt.Errorf("fabrik: linked issue has no issue_repo; note skipped")
	}
	st, err := issuestore.Open(ctx, repo)
	if err != nil {
		return "", fmt.Errorf("fabrik: decision note skipped (open issue store: %w)", err)
	}
	defer func() {
		if cerr := st.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()

	var b strings.Builder
	fmt.Fprintf(&b, "Canvas decision: %s → %s (%s)", in.thought.Title, in.winner.Name, in.winner.ID)
	fmt.Fprintf(&b, "\nreversibility=%s thought=%s board=%s", in.rev, in.thought.ID, in.thought.BoardID)
	ranked := append([]OptionTotal(nil), in.totals...)
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].Total > ranked[j].Total })
	for _, t := range ranked {
		fmt.Fprintf(&b, "\n- %s (%s): %.2f", t.Label, t.BranchID, t.Total)
	}
	if strings.TrimSpace(in.disagree) != "" {
		fmt.Fprintf(&b, "\ndisagree-and-commit: %s", strings.TrimSpace(in.disagree))
	}
	if strings.TrimSpace(in.decidedBy) != "" {
		fmt.Fprintf(&b, "\ndecided-by: %s", strings.TrimSpace(in.decidedBy))
	}
	note, err := st.Note(ctx, strings.TrimSpace(*in.thought.IssueID), b.String())
	if err != nil {
		return "", fmt.Errorf("fabrik: decision note failed: %w", err)
	}
	return note.ID, nil
}

func saveDecisionMemory(ctx context.Context, in decisionEffectInput) (string, error) {
	title := fmt.Sprintf("Canvas decision: %s → %s", in.thought.Title, in.winner.Name)
	if len([]rune(title)) > 200 {
		title = string([]rune(title)[:200])
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Decision on thought %q (%s, board %s): selected %q (%s).",
		in.thought.Title, in.thought.ID, in.thought.BoardID, in.winner.Name, in.winner.ID)
	fmt.Fprintf(&b, "\nreversibility=%s confidence=%d", in.rev, in.confidence)
	ranked := append([]OptionTotal(nil), in.totals...)
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].Total > ranked[j].Total })
	b.WriteString("\nTrade-off matrix:")
	for _, t := range ranked {
		fmt.Fprintf(&b, "\n- %s (%s): %.2f", t.Label, t.BranchID, t.Total)
	}
	if len(in.criteria) > 0 {
		parts := make([]string, 0, len(in.criteria))
		for _, c := range in.criteria {
			parts = append(parts, fmt.Sprintf("%s (w=%.2f)", c.Name, c.Weight))
		}
		fmt.Fprintf(&b, "\nCriteria: %s", strings.Join(parts, ", "))
	}
	if in.rev == Type1 {
		fmt.Fprintf(&b, "\nWorking backwards: problem=%q press=%q risks=%q reversal=%q",
			in.wb.CustomerProblem, in.wb.PressRelease, in.wb.FAQRisks, in.wb.ReversalCost)
	}
	if strings.TrimSpace(in.disagree) != "" {
		fmt.Fprintf(&b, "\nDisagree-and-commit: %s", strings.TrimSpace(in.disagree))
	}
	if strings.TrimSpace(in.decidedBy) != "" {
		fmt.Fprintf(&b, "\nDecided by: %s", strings.TrimSpace(in.decidedBy))
	}
	o, err := memory.Save(ctx, memory.SaveOptions{Title: title, Body: b.String(), Kind: "decision"})
	if err != nil {
		return "", fmt.Errorf("fabrik: decision memory skipped: %w", err)
	}
	return o.ID, nil
}
