package canvasapi

import (
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/wiki"
)

// buildWikiEditPrompt asks the writer to update an existing page from source diffs instead of rewriting it.
func buildWikiEditPrompt(req wiki.PageSynthesisRequest) string {
	page := req.Page
	var b strings.Builder
	b.WriteString("Update one existing page of a code wiki for `" + req.RepoName + "`. " +
		"The cited source files changed since the page was written. Edit the page; do not rewrite it.\n\n")
	b.WriteString("## Page context\n\n")
	b.WriteString("- Title: " + page.Title + "\n")
	b.WriteString("- Output file: `" + page.RelPath + "` (kind `" + page.Kind + "`)\n")
	if page.Summary != "" {
		b.WriteString("- Role: " + page.Summary + "\n")
	}
	b.WriteString("\n## CURRENT PAGE\n\n````markdown\n" + strings.TrimRight(req.CurrentBody, "\n") + "\n````\n\n")

	b.WriteString("## Source changes\n\n")
	if len(req.Changes) == 0 {
		b.WriteString("No per-file changes were recorded; re-read the cited files and fix anything stale.\n\n")
	}
	for _, c := range req.Changes {
		status := "modified"
		switch {
		case c.Substantial:
			status = "substantial"
		case c.Added:
			status = "added"
		case c.Deleted:
			status = "deleted"
		}
		fmt.Fprintf(&b, "### `%s` (%s)\n\n", c.Path, status)
		if c.Deleted {
			b.WriteString("This file no longer exists. Remove references to it.\n\n")
			continue
		}
		if c.Substantial || c.Binary || strings.TrimSpace(c.Diff) == "" {
			b.WriteString("No diff available, re-read this file.\n\n")
			continue
		}
		b.WriteString("```diff\n" + strings.TrimRight(c.Diff, "\n") + "\n```\n\n")
	}

	b.WriteString("## Rules\n\n")
	b.WriteString("- Cite only what you read; every symbol and path you name must exist.\n")
	b.WriteString("- When editing, keep unchanged sections verbatim, character for character.\n")
	b.WriteString("- Update only the statements, diagrams, tables and `Sources:` lines affected by the changes.\n")
	b.WriteString("- Fix `path:line` ranges for changed files so they match the current code.\n")
	b.WriteString("- Document new user-facing behaviour or exported symbols that appear in the diffs.\n")
	b.WriteString("- Remove references to deleted code.\n")
	b.WriteString("- Keep the page readable. Text you add or change must follow this style contract:\n")
	b.WriteString(strings.ReplaceAll(wikiStyleContract, "   - ", "  - "))
	b.WriteString("- Output the complete page only, starting with `# " + page.Title + "`, " +
		"with no preamble and no sign-off.\n")
	if req.RetryFeedback != "" {
		b.WriteString("\nYour previous answer was rejected: " + req.RetryFeedback + "\n")
	}
	return b.String()
}
