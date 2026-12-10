package canvasapi

import (
	"context"
	"log"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
)

// Wakeup aliases.
type (
	IssueWakeup      = canvasstore.IssueWakeup
	IssueWakeupInput = canvasstore.IssueWakeupInput
	IssueWakeupRun   = canvasstore.IssueWakeupRun
	WakeupEvent      = scheduler.WakeupEvent
	TriageSnooze     = canvasstore.TriageSnooze
)

// CreateIssueWakeup creates a wakeup rule.
func CreateIssueWakeup(ctx context.Context, in canvasstore.IssueWakeupInput) (canvasstore.IssueWakeup, error) {
	return scheduler.CreateWakeup(ctx, in)
}

// GetIssueWakeup fetches one wakeup.
func GetIssueWakeup(ctx context.Context, id string) (canvasstore.IssueWakeup, error) {
	return canvasstore.GetIssueWakeup(ctx, id)
}

// ListIssueWakeups lists wakeups for an issue.
func ListIssueWakeups(ctx context.Context, repoPath, issueID string) ([]canvasstore.IssueWakeup, error) {
	return canvasstore.ListIssueWakeups(ctx, repoPath, issueID)
}

// ToggleIssueWakeup enables/disables a wakeup.
func ToggleIssueWakeup(ctx context.Context, id string, enabled bool) (canvasstore.IssueWakeup, error) {
	return canvasstore.ToggleIssueWakeup(ctx, id, enabled)
}

// DeleteIssueWakeup removes a wakeup.
func DeleteIssueWakeup(ctx context.Context, id string) error {
	return canvasstore.DeleteIssueWakeup(ctx, id)
}

// ListWakeupRuns lists firing history.
func ListWakeupRuns(ctx context.Context, wakeupID string) ([]canvasstore.IssueWakeupRun, error) {
	return canvasstore.ListWakeupRuns(ctx, wakeupID)
}

// RecordWakeupCheckin logs a silent check-in.
func RecordWakeupCheckin(ctx context.Context, wakeupID, note string) (canvasstore.IssueWakeupRun, error) {
	return scheduler.RecordWakeupCheckin(ctx, wakeupID, note)
}

// RecordWakeupRun appends a firing record.
func RecordWakeupRun(ctx context.Context, wakeupID, jobID, outcome, note string) (canvasstore.IssueWakeupRun, error) {
	return canvasstore.RecordWakeupRun(ctx, wakeupID, jobID, outcome, note)
}

// EnqueueWakeupNow enqueues a wakeup job immediately.
func EnqueueWakeupNow(ctx context.Context, w canvasstore.IssueWakeup) (canvasstore.QueueJob, error) {
	return scheduler.EnqueueWakeupNow(ctx, w)
}

// ProcessDueWakeups fires due wakeups.
func ProcessDueWakeups(ctx context.Context) ([]scheduler.WakeupEvent, error) {
	return scheduler.ProcessDueWakeups(ctx)
}

// DisableWakeupsForIssue disables all wakeups on an issue.
func DisableWakeupsForIssue(ctx context.Context, repoPath, issueID string) error {
	return canvasstore.DisableWakeupsForIssue(ctx, repoPath, issueID)
}

// EvaluateChildStageBarrier wakes the parent assignee when a stage completes.
func EvaluateChildStageBarrier(ctx context.Context, repoPath, closedIssueID string) error {
	return scheduler.EvaluateChildStageBarrier(ctx, repoPath, closedIssueID)
}

// EvaluateBlockerCleared wakes issues whose blockers are all closed.
func EvaluateBlockerCleared(ctx context.Context, repoPath, closedIssueID string) error {
	return scheduler.EvaluateBlockerCleared(ctx, repoPath, closedIssueID)
}

// EvaluateColumnHandoff applies a workflow handoff rule.
func EvaluateColumnHandoff(
	ctx context.Context,
	repoPath, issueID, newStatus string,
	cancelPrevious bool,
) (scheduler.ColumnHandoffResult, error) {
	return scheduler.EvaluateColumnHandoff(ctx, repoPath, issueID, newStatus, cancelPrevious)
}

// UsageAndErrorAnalytics aliases.
type (
	UsageAnalyticsFilter   = canvasstore.UsageAnalyticsFilter
	UsageAndErrorAnalytics = canvasstore.UsageAndErrorAnalytics
)

// QueryUsageAndErrorAnalytics aggregates usage + errors.
func QueryUsageAndErrorAnalytics(
	ctx context.Context,
	filter canvasstore.UsageAnalyticsFilter,
) (canvasstore.UsageAndErrorAnalytics, error) {
	return canvasstore.QueryUsageAndErrorAnalytics(ctx, filter)
}

// NextAlert is one Next inbox item (failed run or squad escalation).
type NextAlert struct {
	Kind         string `json:"kind"`
	Key          string `json:"key"`
	Title        string `json:"title"`
	RepoPath     string `json:"repo_path"`
	IssueID      string `json:"issue_id"`
	JobID        string `json:"job_id"`
	FailureCode  string `json:"failure_code"`
	FailureClass string `json:"failure_class"`
	CreatedAt    string `json:"created_at"`
}

// ListNextAlerts returns non-retryable failed runs + squad escalations, minus snoozed.
func ListNextAlerts(ctx context.Context, repoPath string) ([]NextAlert, error) {
	now := canvasstore.NowKey()
	snoozed, serr := canvasstore.ListActiveTriageSnoozes(ctx, now)
	if serr != nil {
		// An unreadable snooze list only means nothing is filtered out.
		log.Printf("canvasapi: read active triage snoozes: %v", serr)
	}
	snoozedSet := map[string]bool{}
	for _, s := range snoozed {
		snoozedSet[s.ItemKey] = true
	}
	var out []NextAlert
	// Failed runs.
	jobs, err := canvasstore.ListFailedJobsForAlerts(ctx, repoPath, now)
	if err == nil {
		for _, j := range jobs {
			code, class, auto, _, _ := scheduler.ClassifyRunFailure(j.ErrorText)
			if auto {
				continue
			}
			if strings.TrimSpace(code) == "" {
				code = j.FailureCode
			}
			key := "failed-run:" + j.ID
			if snoozedSet[key] {
				continue
			}
			out = append(out, NextAlert{
				Kind: "failed_run", Key: key, Title: j.Title, RepoPath: j.RepoPath,
				IssueID: strVal(j.IssueID), JobID: j.ID, FailureCode: code, FailureClass: class,
				CreatedAt: j.CreatedAt,
			})
		}
	}
	// Squad escalations.
	acts, err := canvasstore.ListRecentEscalations(ctx, repoPath, now)
	if err == nil {
		for _, a := range acts {
			key := "escalation:" + a.ID
			if snoozedSet[key] {
				continue
			}
			out = append(out, NextAlert{
				Kind: "escalation", Key: key, Title: a.Reason, RepoPath: a.RepoPath,
				IssueID: a.IssueID, JobID: a.RunID, CreatedAt: a.CreatedAt,
			})
		}
	}
	if out == nil {
		out = []NextAlert{}
	}
	return out, nil
}

// SnoozeTriageItem snoozes a Next inbox item.
func SnoozeTriageItem(ctx context.Context, itemKey, snoozedUntil string) error {
	return canvasstore.SetTriageSnooze(ctx, itemKey, snoozedUntil)
}

// UnsnoozeTriageItem clears a snooze.
func UnsnoozeTriageItem(ctx context.Context, itemKey string) error {
	return canvasstore.ClearTriageSnooze(ctx, itemKey)
}

func strVal(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
