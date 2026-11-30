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
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Blocked by:")
	if len(i.Blockers) == 0 {
		fmt.Fprintln(w, "(none)")
	} else {
		for _, b := range i.Blockers {
			fmt.Fprintf(w, "%s  %s  %s\n", b.ID, b.Status, b.Title)
		}
	}
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Blocks:")
	if len(i.Blocking) == 0 {
		fmt.Fprintln(w, "(none)")
	} else {
		for _, b := range i.Blocking {
			fmt.Fprintf(w, "%s  %s  %s\n", b.ID, b.Status, b.Title)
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
}
