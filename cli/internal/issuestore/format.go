package issuestore

import (
	"fmt"
	"io"
	"strings"
)

//nolint:errcheck // best-effort CLI output; write errors have no caller to report to.
func PrintIssueLine(w io.Writer, i Issue) {
	labels := ""
	if len(i.Labels) > 0 {
		labels = " [" + strings.Join(i.Labels, ",") + "]"
	}
	fmt.Fprintf(w, "%s  %-13s p%d  %-7s  %s%s\n", i.ID, i.Status, i.Priority, i.Kind, i.Title, labels)
}

func refIsBlocks(r IssueRef) bool {
	return r.DepKind == "" || r.DepKind == "blocks"
}

func splitRefs(refs []IssueRef) (blocks, relates []IssueRef) {
	for _, r := range refs {
		if refIsBlocks(r) {
			blocks = append(blocks, r)
		} else {
			relates = append(relates, r)
		}
	}
	return blocks, relates
}

//nolint:errcheck // best-effort CLI output; write errors have no caller to report to.
func PrintShowText(w io.Writer, i Issue) {
	fmt.Fprintf(w, "%s  %s  p%d  %s\n", i.ID, i.Status, i.Priority, i.Kind)
	if i.ParentID != nil && *i.ParentID != "" {
		fmt.Fprintf(w, "Parent: %s\n", *i.ParentID)
	}
	if len(i.Labels) > 0 {
		fmt.Fprintf(w, "Labels: %s\n", strings.Join(i.Labels, ", "))
	}
	if i.Reporter != nil && *i.Reporter != "" {
		fmt.Fprintf(w, "Reporter: %s\n", *i.Reporter)
	}
	if i.Assignee != nil && *i.Assignee != "" {
		fmt.Fprintf(w, "Assignee: %s\n", *i.Assignee)
	}
	if i.StartedAt != nil && *i.StartedAt != "" {
		fmt.Fprintf(w, "StartedAt: %s\n", *i.StartedAt)
	}
	if i.ClosedAt != nil && *i.ClosedAt != "" {
		fmt.Fprintf(w, "ClosedAt: %s\n", *i.ClosedAt)
	}
	fmt.Fprintf(w, "%s\n\n", i.Title)
	if i.Body == "" {
		fmt.Fprintln(w, "(none)")
	} else {
		fmt.Fprintln(w, i.Body)
	}
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Acceptance:")
	if i.Acceptance == "" {
		fmt.Fprintln(w, "(none)")
	} else {
		fmt.Fprintln(w, i.Acceptance)
	}
	if len(i.Children) > 0 {
		fmt.Fprintln(w, "")
		fmt.Fprintln(w, "Children:")
		for _, c := range i.Children {
			fmt.Fprintf(w, "%s  %-13s p%d  %s  %s\n", c.ID, c.Status, c.Priority, c.Kind, c.Title)
		}
	}
	blockerBlocks, blockerRelates := splitRefs(i.Blockers)
	blockingBlocks, blockingRelates := splitRefs(i.Blocking)

	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Blocked by:")
	if len(blockerBlocks) == 0 {
		fmt.Fprintln(w, "(none)")
	} else {
		for _, b := range blockerBlocks {
			fmt.Fprintf(w, "%s  %s  %s\n", b.ID, b.Status, b.Title)
		}
	}
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Blocks:")
	if len(blockingBlocks) == 0 {
		fmt.Fprintln(w, "(none)")
	} else {
		for _, b := range blockingBlocks {
			fmt.Fprintf(w, "%s  %s  %s\n", b.ID, b.Status, b.Title)
		}
	}
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Relates:")
	seenRelates := map[string]bool{}
	var relates []IssueRef
	for _, group := range [][]IssueRef{blockerRelates, blockingRelates} {
		for _, r := range group {
			if seenRelates[r.ID] {
				continue
			}
			seenRelates[r.ID] = true
			relates = append(relates, r)
		}
	}
	if len(relates) == 0 {
		fmt.Fprintln(w, "(none)")
	} else {
		for _, r := range relates {
			fmt.Fprintf(w, "%s  %s  %s\n", r.ID, r.Status, r.Title)
		}
	}
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Notes:")
	if len(i.Notes) == 0 {
		fmt.Fprintln(w, "(none)")
	} else {
		for _, n := range i.Notes {
			fmt.Fprintf(w, "%s  %s  %s\n", n.ID, n.CreatedAt, n.Body)
		}
	}
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Comments:")
	if len(i.Comments) == 0 {
		fmt.Fprintln(w, "(none)")
	} else {
		for _, c := range i.Comments {
			fmt.Fprintf(w, "%s  %s  %s\n", c.ID, c.CreatedAt, c.Body)
		}
	}
}
