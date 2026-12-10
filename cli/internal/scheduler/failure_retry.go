package scheduler

import (
	"context"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// HandleJobFailure classifies errText, persists failure_code, and either
// enqueues a smart retry or escalates terminal squad failures. Returns the
// retry job when one was enqueued.
// reopenLinkedIssue parks a failed run's linked active issue back to open.
func reopenLinkedIssue(ctx context.Context, job canvasstore.QueueJob, code string) {
	iid := derefStr(job.IssueID)
	if iid == "" || strings.TrimSpace(job.RepoPath) == "" {
		return
	}
	st, serr := openIssueStoreFor(job.RepoPath, ctx)
	if serr != nil {
		return
	}
	defer closeQuiet(st)
	cur, gerr := st.Get(ctx, iid)
	if gerr != nil {
		return
	}
	if !strings.EqualFold(strings.TrimSpace(cur.Status), "active") {
		return
	}
	//nolint:errcheck // best-effort issue transition.
	_, _ = st.Transition(ctx, iid, "open", "system", "run failed: "+code, true)
}

func HandleJobFailure(ctx context.Context, job canvasstore.QueueJob, errText string) (canvasstore.QueueJob, bool) {
	code, _, autoRetry, maxAttempts, backoffMs := ClassifyRunFailure(errText)
	if strings.TrimSpace(code) == "" {
		code = "agent_error.unknown"
	}
	// Persist the canonical failure code (best-effort).
	updated := job
	if u, uerr := canvasstore.UpdateQueueJob(ctx, job.ID, canvasstore.QueueJobUpdate{FailureCode: code}); uerr == nil {
		updated = u
	} else {
		updated.FailureCode = code
	}
	attempt := updated.Attempt
	if attempt == 0 {
		attempt = job.Attempt
		if attempt == 0 {
			attempt = 1
		}
	}
	maxAtt := updated.MaxAttempts
	if maxAtt == 0 {
		maxAtt = job.MaxAttempts
	}
	if maxAttempts > 0 {
		maxAtt = maxAttempts
	}
	if maxAtt < 1 {
		maxAtt = 1
	}
	if autoRetry && attempt < maxAtt {
		if backoffMs > 0 {
			select {
			case <-ctx.Done():
				return canvasstore.QueueJob{}, false
			case <-time.After(time.Duration(backoffMs) * time.Millisecond):
			}
		}
		retry, rerr := canvasstore.CreateQueueJob(ctx, updated.BoardID, canvasstore.QueueJobInput{
			Title: updated.Title, RepoPath: updated.RepoPath, Kind: updated.Kind, Status: canvasstore.QueueStatusQueued,
			IssueID: derefStr(updated.IssueID), ThoughtID: derefThought(updated),
			Agent: updated.Agent, AgentProfileID: updated.AgentProfileID, SquadID: updated.SquadID,
			IsLeaderRun: updated.IsLeaderRun, TriggerKind: "retry", TriggerRefID: updated.ID,
			WorkflowStep: updated.WorkflowStep, SessionID: updated.SessionID,
			Provider: updated.Provider, Model: updated.Model,
			Attempt: attempt + 1, MaxAttempts: maxAtt, RetryOfJobID: updated.ID,
		})
		if rerr == nil {
			//nolint:errcheck // best-effort bookkeeping update.
			_, _ = canvasstore.UpdateQueueJob(ctx, updated.ID, canvasstore.QueueJobUpdate{FailureCode: code})
			return retry, true
		}
	}
	// Terminal: escalate squad runs and park linked active issues back to open.
	if strings.TrimSpace(updated.SquadID) != "" {
		//nolint:errcheck // best-effort escalation.
		_, _ = EscalateSquadRunFailure(ctx, updated.SquadID, strings.TrimSpace(updated.RepoPath),
			derefStr(updated.IssueID), strings.TrimSpace(updated.AgentProfileID),
			strings.TrimSpace(updated.RunID), errText)
	}
	reopenLinkedIssue(ctx, updated, code)
	return canvasstore.QueueJob{}, false
}
