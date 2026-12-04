package scheduler

import (
	"context"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func runBuiltinParallelJob(ctx context.Context, job canvasstore.QueueJob,
	fallback JobExecutor, deepScan ImproveDeepScanner) (string, string, error) {
	kind := strings.ToLower(strings.TrimSpace(job.Kind))
	switch kind {
	case canvasstore.QueueKindDropTriage:
		suggestions, err := TriageDropItems(ctx, job.BoardID)
		if err != nil {
			return "", "", err
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Triaged %d drop item(s).\n", len(suggestions))
		for _, sg := range suggestions {
			target := ""
			if sg.TargetThoughtID != nil {
				target = " -> " + *sg.TargetThoughtID
			}
			fmt.Fprintf(&b, "- [%s] %s%s (%s)\n", sg.Action, sg.DropItemID, target, sg.Rationale)
		}
		return strings.TrimSpace(b.String()), "", nil

	case canvasstore.QueueKindImprove:
		return runParallelImproveJob(ctx, job, deepScan)

	default:
		if fallback != nil {
			return fallback(ctx, job)
		}
		return fmt.Sprintf("completed parallel %s job", kind), "", nil
	}
}

func runParallelImproveJob(ctx context.Context, job canvasstore.QueueJob,
	deepScan ImproveDeepScanner) (string, string, error) {
	items, err := ScanImproveItems(ctx, job.BoardID, job.RepoPath)
	if err != nil {
		return "", "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Scanned %d static/graph improve item(s).\n", len(items))
	writeImproveSummaryLines(&b, items)
	if deepScan != nil && isExistingDir(strings.TrimSpace(job.RepoPath)) {
		deepItems, derr := deepScan(ctx, job.BoardID, job.RepoPath, job.Provider, job.Model)
		if derr != nil {
			fmt.Fprintf(&b, "AI deep scan skipped (fallback to static/graph): %v\n", derr)
		} else {
			fmt.Fprintf(&b, "AI deep scan added %d improve item(s).\n", len(deepItems))
			writeImproveSummaryLines(&b, deepItems)
		}
	}
	return strings.TrimSpace(b.String()), "", nil
}

func writeImproveSummaryLines(b *strings.Builder, items []canvasstore.ImproveItem) {
	for _, it := range items {
		loc := strings.TrimSpace(it.FilePath)
		if loc != "" && it.LineStart > 0 {
			loc = fmt.Sprintf("%s:%d", loc, it.LineStart)
		}
		if loc != "" {
			fmt.Fprintf(b, "- [%s] %s (%s)\n", it.Category, it.Title, loc)
		} else {
			fmt.Fprintf(b, "- [%s] %s\n", it.Category, it.Title)
		}
	}
}
