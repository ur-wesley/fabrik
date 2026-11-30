package canvashandoff

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/graph"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func lineageParentID(e canvasstore.Edge, cur string) string {
	k := strings.ToLower(strings.TrimSpace(e.Kind))
	switch {
	case e.ToID == cur && (k == canvasstore.EdgeKindLeadsTo || k == canvasstore.EdgeKindImplements):
		return strings.TrimSpace(e.FromID)
	case e.FromID == cur && k == canvasstore.EdgeKindImplements:
		// Tolerate legacy Task --implements--> Spec/Feature direction.
		return strings.TrimSpace(e.ToID)
	default:
		return ""
	}
}

func walkLineage(ctx context.Context, start string, edges []canvasstore.Edge, byID map[string]canvasstore.Thought) ([]LineageThought, error) {
	seen := map[string]bool{start: true}
	var out []LineageThought
	queue := []string{start}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range edges {
			up := lineageParentID(e, cur)
			if up == "" || seen[up] {
				continue
			}
			seen[up] = true
			th, ok := byID[up]
			if !ok {
				var err error
				th, err = canvasstore.GetThought(ctx, up)
				if err != nil {
					return nil, err
				}
			}
			out = append(out, LineageThought{ID: th.ID, Kind: th.Kind, Title: th.Title, Body: th.Body})
			queue = append(queue, up)
		}
	}
	return out, nil
}

func findParentFeature(start string, edges []canvasstore.Edge, byID map[string]canvasstore.Thought) *canvasstore.Thought {
	seen := map[string]bool{start: true}
	queue := []string{start}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range edges {
			up := lineageParentID(e, cur)
			if up == "" || seen[up] {
				continue
			}
			seen[up] = true
			if th, ok := byID[up]; ok && th.Kind == canvasstore.ThoughtKindFeature {
				cp := th
				return &cp
			}
			queue = append(queue, up)
		}
	}
	return nil
}

func collectDecisions(ctx context.Context, boardID string) (*DecisionGuardrail, []ArchivedBranch, error) {
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return nil, nil, err
	}
	var promoted *DecisionGuardrail
	for _, th := range thoughts {
		if th.Kind != canvasstore.ThoughtKindDecision {
			continue
		}
		rec, err := canvasstore.GetDecision(ctx, th.ID)
		if err != nil || rec.SelectedBranchID == nil || strings.TrimSpace(*rec.SelectedBranchID) == "" {
			continue
		}
		promoted = &DecisionGuardrail{
			ThoughtID: th.ID, Title: th.Title, Reversibility: rec.Reversibility,
			SelectedBranchID: rec.SelectedBranchID, DisagreeAndCommit: rec.DisagreeAndCommit,
		}
		break
	}
	branches, err := canvasstore.ListBranches(ctx, boardID)
	if err != nil {
		return promoted, nil, err
	}
	archived := []ArchivedBranch{}
	for _, b := range branches {
		if b.Status == canvasstore.BranchStatusArchived {
			archived = append(archived, ArchivedBranch{ID: b.ID, Name: b.Name, CommitRationale: b.CommitRationale})
		}
	}
	return promoted, archived, nil
}

func parseFileRefs(raw string) ([]string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return []string{}, nil
	}
	var refs []string
	if err := json.Unmarshal([]byte(s), &refs); err != nil {
		return nil, fmt.Errorf("fabrik: invalid file_refs_json: %w", err)
	}
	if refs == nil {
		return []string{}, nil
	}
	return refs, nil
}

func verifyFileRefs(ctx context.Context, repo string, todo canvasstore.Thought, refs []string) ([]VerifiedRef, error) {
	if len(refs) == 0 {
		return []VerifiedRef{}, nil
	}
	if repo == "" || canvasstore.IsVirtual(canvasstore.Project{RepoPath: strPtrOrNil(repo)}) {
		return skippedVerifiedRefs(refs, "virtual project - link repo first"), nil
	}
	if _, err := os.Stat(store.GraphDBPath(repo)); err != nil {
		return skippedVerifiedRefs(refs, "no .fabrik/graph.db"), nil
	}
	db, err := graph.Open(ctx, repo)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	opts := graph.ReadOpts{Budget: defaultGraphBudget, Nodes: defaultGraphNodes}
	question := strings.TrimSpace(todo.Title + " " + todo.Body)

	out := make([]VerifiedRef, 0, len(refs))
	for _, r := range refs {
		sym := refSymbol(r)
		vr := VerifiedRef{Ref: r}
		if sym == "" {
			vr.SkipReason = "empty ref"
			out = append(out, vr)
			continue
		}
		if c360, err := db.Context360(ctx, sym, opts); err == nil {
			vr.Verified = true
			vr.Context360 = &c360
			out = append(out, vr)
			continue
		} else if smart, serr := db.Smart(ctx, strings.TrimSpace(question+" "+sym), opts); serr == nil && len(smart.Extra.Groups) > 0 {
			vr.Verified = true
			vr.Smart = &smart
			out = append(out, vr)
			continue
		} else {
			vr.SkipReason = err.Error()
		}
		out = append(out, vr)
	}
	return out, nil
}

func skippedVerifiedRefs(refs []string, reason string) []VerifiedRef {
	out := make([]VerifiedRef, 0, len(refs))
	for _, r := range refs {
		out = append(out, VerifiedRef{Ref: r, SkipReason: reason})
	}
	return out
}

func refSymbol(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	if i := strings.LastIndex(ref, ":"); i >= 0 && i < len(ref)-1 {
		return strings.TrimSpace(ref[i+1:])
	}
	return ref
}

func issueFields(ctx context.Context, repo, issueID string) (acceptance, status string, err error) {
	st, err := issuestore.Open(ctx, repo)
	if err != nil {
		return "", "", err
	}
	defer st.Close()
	iss, err := st.Get(ctx, issueID)
	if err != nil {
		return "", "", err
	}
	return iss.Acceptance, iss.Status, nil
}

func strPtrOrNil(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}

func renderMarkdown(pkt ContextPacket) string {
	var b strings.Builder
	b.WriteString("# Execution Context Packet\n\n")
	b.WriteString(fmt.Sprintf("**To-Do:** %s (%s)\n\n", pkt.Todo.Title, pkt.Todo.ID))
	if pkt.IssueStatus != "" {
		b.WriteString(fmt.Sprintf("**Issue status:** %s\n\n", pkt.IssueStatus))
	}
	if len(pkt.Lineage) > 0 {
		b.WriteString("## Lineage\n\n")
		for i := len(pkt.Lineage) - 1; i >= 0; i-- {
			th := pkt.Lineage[i]
			b.WriteString(fmt.Sprintf("- [%s] %s: %s\n", th.Kind, th.Title, th.ID))
			if strings.TrimSpace(th.Body) != "" {
				b.WriteString(fmt.Sprintf("  %s\n", th.Body))
			}
		}
		b.WriteString("\n")
	}
	if pkt.Decision != nil {
		b.WriteString("## Promoted decision (guardrails)\n\n")
		b.WriteString(fmt.Sprintf("- %s (%s)\n", pkt.Decision.Title, pkt.Decision.ThoughtID))
		if pkt.Decision.Reversibility != "" {
			b.WriteString(fmt.Sprintf("- Reversibility: %s\n", pkt.Decision.Reversibility))
		}
		if pkt.Decision.SelectedBranchID != nil {
			b.WriteString(fmt.Sprintf("- Selected branch: %s\n", *pkt.Decision.SelectedBranchID))
		}
		if strings.TrimSpace(pkt.Decision.DisagreeAndCommit) != "" {
			b.WriteString(fmt.Sprintf("- Disagree and commit: %s\n", pkt.Decision.DisagreeAndCommit))
		}
		b.WriteString("\n")
	}
	if len(pkt.ArchivedBranches) > 0 {
		b.WriteString("## Rejected branches (archived)\n\n")
		for _, br := range pkt.ArchivedBranches {
			b.WriteString(fmt.Sprintf("- %s: %s\n", br.Name, br.CommitRationale))
		}
		b.WriteString("\n")
	}
	if pkt.ParentFeature != nil {
		b.WriteString("## Parent feature\n\n")
		b.WriteString(fmt.Sprintf("**%s** (%s)\n\n", pkt.ParentFeature.Title, pkt.ParentFeature.ID))
		if strings.TrimSpace(pkt.ParentFeature.Body) != "" {
			b.WriteString(pkt.ParentFeature.Body + "\n\n")
		}
	}
	b.WriteString("## To-Do specification\n\n")
	b.WriteString(pkt.Todo.Body + "\n")
	if strings.TrimSpace(pkt.Todo.Acceptance) != "" {
		b.WriteString("\n### Acceptance\n\n")
		b.WriteString(pkt.Todo.Acceptance + "\n")
	}
	if len(pkt.VerifiedFileRefs) > 0 {
		b.WriteString("\n## Verified file refs\n\n")
		for _, v := range pkt.VerifiedFileRefs {
			b.WriteString(fmt.Sprintf("- `%s`", v.Ref))
			if v.Verified {
				b.WriteString(" (verified)\n")
			} else if v.SkipReason != "" {
				b.WriteString(fmt.Sprintf(" (%s)\n", v.SkipReason))
			} else {
				b.WriteString(" (unverified)\n")
			}
		}
	}
	return b.String()
}
