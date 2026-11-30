package scheduler

import (
	"context"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func runBuiltinParallelJob(ctx context.Context, job canvasstore.QueueJob,
	fallback JobExecutor) (string, string, error) {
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
		items, err := ScanImproveItems(ctx, job.BoardID, job.RepoPath)
		if err != nil {
			return "", "", err
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Scanned %d improve item(s).\n", len(items))
		for _, it := range items {
			loc := strings.TrimSpace(it.FilePath)
			if loc != "" && it.LineStart > 0 {
				loc = fmt.Sprintf("%s:%d", loc, it.LineStart)
			}
			if loc != "" {
				fmt.Fprintf(&b, "- [%s] %s (%s)\n", it.Category, it.Title, loc)
			} else {
				fmt.Fprintf(&b, "- [%s] %s\n", it.Category, it.Title)
			}
		}
		return strings.TrimSpace(b.String()), "", nil

	default:
		if fallback != nil {
			return fallback(ctx, job)
		}
		return fmt.Sprintf("completed parallel %s job", kind), "", nil
	}
}
