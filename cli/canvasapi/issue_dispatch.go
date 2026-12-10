package canvasapi

import (
	"context"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
)

// IssueTriggerPreview mirrors scheduler.TriggerPreview for canvasapi callers.
type IssueTriggerPreview = scheduler.TriggerPreview

// PreviewIssueCommentTriggers dry-runs comment routing.
func PreviewIssueCommentTriggers(
	ctx context.Context,
	repoPath, issueID, body string,
	isNote bool,
) (scheduler.TriggerPreview, error) {
	return scheduler.PreviewCommentTriggers(ctx, repoPath, issueID, body, isNote)
}

// DispatchIssueAssigned enqueues a run for an assigned issue.
func DispatchIssueAssigned(ctx context.Context, repoPath, issueID string) (canvasstore.QueueJob, error) {
	return scheduler.DispatchIssueAssigned(ctx, repoPath, issueID)
}

// DispatchIssueComment routes a comment to runs.
func DispatchIssueComment(
	ctx context.Context,
	repoPath, issueID string,
	comment issuestore.Comment,
	opts scheduler.DispatchCommentOptions,
) ([]canvasstore.QueueJob, error) {
	return scheduler.DispatchIssueComment(ctx, repoPath, issueID, comment, opts)
}

// RetryIssueRun retries a job.
func RetryIssueRun(ctx context.Context, jobID string, fresh bool) (canvasstore.QueueJob, error) {
	return scheduler.RetryIssueRun(ctx, jobID, fresh)
}

// SteerIssueRun delivers a mid-run supplement.
func SteerIssueRun(ctx context.Context, jobID, text string) error {
	return scheduler.SteerActiveJob(ctx, jobID, text)
}

// RunIssueQuickAction runs a quick action.
func RunIssueQuickAction(
	ctx context.Context,
	actionID, repoPath, issueID string,
	dryRun bool,
) (canvasstore.QueueJob, error) {
	return scheduler.RunQuickAction(ctx, actionID, repoPath, issueID, dryRun)
}

// ListIssueRuns lists queue jobs for an issue.
func ListIssueRuns(ctx context.Context, repoPath, issueID string) ([]canvasstore.QueueJob, error) {
	return canvasstore.ListQueueJobsByIssue(ctx, repoPath, issueID)
}

// GetRunContextReceipt fetches a run receipt.
func GetRunContextReceipt(ctx context.Context, jobID string) (canvasstore.RunContextReceipt, error) {
	return canvasstore.GetRunContextReceipt(ctx, jobID)
}
