package scheduler

import (
	"context"
	"errors"
	"log"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

type seqWorkerTask struct {
	boardCtx  context.Context
	doneCh    chan<- workerResult
	repoKey   string
	job       canvasstore.QueueJob
	idx       int
	total     int
	prepareWT bool
}

type execJobRequest struct {
	wt         *jobWorktree
	job        canvasstore.QueueJob
	queueIndex int
	queueTotal int
	isParallel bool
}

type jobOutcomeInput struct {
	runCtx     context.Context
	runErr     error
	logText    string
	diffText   string
	job        canvasstore.QueueJob
	tokIn      int
	tokOut     int
	idx        int
	total      int
	isParallel bool
}

func (q *SequentialQueue) runSequentialWorker(task seqWorkerTask) {
	job := task.job
	wt, job, stop := q.prepareWorkerWorktree(task, job)
	if stop {
		return
	}
	rerr := q.executeClaimedJob(task.boardCtx, execJobRequest{
		job: job, queueIndex: task.idx, queueTotal: task.total, isParallel: false, wt: wt,
	})
	task.doneCh <- workerResult{job: job, repoKey: task.repoKey, err: rerr}
}

// prepareWorkerWorktree sets up the job worktree. stop=true means the worker
// already reported a fatal result and must return.
func (q *SequentialQueue) prepareWorkerWorktree(task seqWorkerTask,
	job canvasstore.QueueJob) (*jobWorktree, canvasstore.QueueJob, bool) {
	if !task.prepareWT {
		return nil, job, false
	}
	prepared, werr := prepareJobWorktree(task.boardCtx, job.RepoPath, job.ID)
	if werr != nil {
		failed, uerr := canvasstore.UpdateQueueJob(task.boardCtx, job.ID, canvasstore.QueueJobUpdate{
			Status: canvasstore.QueueStatusFailed, ErrorText: werr.Error(),
		})
		if uerr != nil {
			failed = job
		}
		q.emit(jobQueueEvent(failed, QueueEventFailed, werr.Error(), task.idx, task.total))
		task.doneCh <- workerResult{job: failed, repoKey: task.repoKey, err: werr}
		return nil, job, true
	}
	wt := prepared
	if updated, uerr := canvasstore.UpdateQueueJob(task.boardCtx, job.ID, canvasstore.QueueJobUpdate{
		WorktreePath: wt.worktreePath, HasWorktreePath: true,
	}); uerr == nil {
		job = updated
	} else {
		job.WorktreePath = wt.worktreePath
	}
	return wt, job, false
}

func (q *SequentialQueue) executeClaimedJob(ctx context.Context, req execJobRequest) error {
	running := req.job
	effectiveRepo := running.RepoPath
	if req.wt != nil && strings.TrimSpace(req.wt.worktreePath) != "" {
		effectiveRepo = req.wt.worktreePath
		running.WorktreePath = req.wt.worktreePath
	} else if strings.TrimSpace(running.WorktreePath) != "" {
		effectiveRepo = running.WorktreePath
	}
	if !req.isParallel {
		lock := q.coord.repoLock(effectiveRepo)
		lock.Lock()
		defer lock.Unlock()
		q.trackStart(effectiveRepo)
		defer q.trackEnd(effectiveRepo)
	}

	evRunning := jobQueueEvent(running, QueueEventRunning, "", req.queueIndex, req.queueTotal)
	evRunning.Phase = "starting"
	q.emit(evRunning)
	q.maybeClaimBuildIssue(ctx, running, req.queueIndex, req.queueTotal, req.isParallel)

	runCtx, cancel := context.WithCancel(ctx)
	q.coord.registerActiveCancel(running.ID, running.BoardID, cancel)
	q.coord.registerActiveHandle(running.ID, running.Provider, running.ProviderSessionID)
	defer func() {
		q.coord.unregisterActiveCancel(running.ID)
		cancel()
	}()

	tracker := &tokenTracker{}
	runCtx = context.WithValue(runCtx, queueTokensKey{}, tracker)
	runCtx = context.WithValue(runCtx, queueEmitterKey{}, func(ev QueueEvent) {
		if ev.QueueIndex == 0 {
			ev.QueueIndex = req.queueIndex
		}
		if ev.QueueTotal == 0 {
			ev.QueueTotal = req.queueTotal
		}
		if ev.Lane == "" {
			ev.Lane = running.Lane
		}
		if ev.RunID == "" {
			ev.RunID = running.RunID
		}
		q.emit(ev)
	})

	logText, diffText, runErr := q.invokeExecutor(runCtx, running, req.isParallel, req.wt)
	tokIn, tokOut := tracker.snapshot()
	outcome := jobOutcomeInput{
		job: running, logText: logText, diffText: diffText,
		tokIn: tokIn, tokOut: tokOut, idx: req.queueIndex, total: req.queueTotal,
		isParallel: req.isParallel, runCtx: runCtx, runErr: runErr,
	}
	q.emitJobArtifacts(outcome)
	return q.persistJobOutcome(ctx, outcome)
}

func (q *SequentialQueue) maybeClaimBuildIssue(ctx context.Context, job canvasstore.QueueJob,
	idx, total int, isParallel bool) {
	if isParallel || job.Kind != canvasstore.QueueKindBuild {
		return
	}
	iid, repo := derefStr(job.IssueID), strings.TrimSpace(job.RepoPath)
	if iid == "" || repo == "" {
		return
	}
	if cerr := ClaimIssueForJob(ctx, repo, iid, "canvas-queue"); cerr != nil {
		q.emit(jobQueueEvent(job, QueueEventLog, "claim: "+cerr.Error(), idx, total))
		return
	}
	q.emit(jobQueueEvent(job, QueueEventIssueClaimed, iid, idx, total))
}

func (q *SequentialQueue) invokeExecutor(runCtx context.Context, job canvasstore.QueueJob,
	isParallel bool, wt *jobWorktree) (string, string, error) {
	q.mu.Lock()
	seqExec, parExec, deepScan := q.exec, q.parallelExec, q.improveDeepScan
	q.mu.Unlock()
	if seqExec == nil {
		seqExec = func(_ context.Context, _ canvasstore.QueueJob) (string, string, error) { return "ok", "", nil }
	}
	if parExec == nil {
		parExec = seqExec
	}
	var logText, diffText string
	var runErr error
	if isParallel {
		logText, diffText, runErr = runBuiltinParallelJob(runCtx, job, parExec, deepScan)
	} else {
		logText, diffText, runErr = seqExec(runCtx, job)
	}
	if wt != nil {
		diffText, logText = finalizeWorktreeDiff(runCtx, wt, diffText, logText)
	}
	return logText, diffText, runErr
}

// finalizeWorktreeDiff captures the worktree diff and branch note into outputs.
func finalizeWorktreeDiff(runCtx context.Context, wt *jobWorktree, diffText, logText string) (string, string) {
	wtDiff, branchNote := wt.finalize(runCtx)
	if strings.TrimSpace(diffText) == "" && strings.TrimSpace(wtDiff) != "" {
		diffText = wtDiff
	}
	if branchNote != "" {
		if strings.TrimSpace(logText) != "" {
			logText = strings.TrimSpace(logText) + "\n" + branchNote
		} else {
			logText = branchNote
		}
	}
	return diffText, logText
}

func (q *SequentialQueue) emitJobArtifacts(in jobOutcomeInput) {
	if strings.TrimSpace(in.logText) != "" {
		ev := jobQueueEvent(in.job, QueueEventLog, in.logText, in.idx, in.total)
		ev.TokensIn, ev.TokensOut = in.tokIn, in.tokOut
		q.emit(ev)
	}
	if strings.TrimSpace(in.diffText) != "" {
		ev := jobQueueEvent(in.job, QueueEventDiff, in.diffText, in.idx, in.total)
		ev.TokensIn, ev.TokensOut = in.tokIn, in.tokOut
		q.emit(ev)
	}
}

// finishCancelledJob persists a cancelled outcome, reporting whether it applied.
func (q *SequentialQueue) finishCancelledJob(ctx context.Context, in jobOutcomeInput, hasTokens bool) (bool, error) {
	if !errors.Is(in.runErr, context.Canceled) && in.runCtx.Err() != context.Canceled {
		return false, nil
	}
	cancelled, uerr := canvasstore.UpdateQueueJob(ctx, in.job.ID, canvasstore.QueueJobUpdate{
		Status: canvasstore.QueueStatusCancelled, LogText: in.logText, DiffText: in.diffText,
		HasTokens: hasTokens, TokensIn: in.tokIn, TokensOut: in.tokOut,
	})
	if uerr != nil {
		return true, uerr
	}
	recordQueueJobUsage(ctx, in.job, in.tokIn, in.tokOut)
	q.emit(jobQueueEvent(cancelled, QueueEventCancelled, "cancelled", in.idx, in.total))
	return true, nil
}

func (q *SequentialQueue) persistJobOutcome(ctx context.Context, in jobOutcomeInput) error {
	hasTokens := in.tokIn > 0 || in.tokOut > 0
	if in.runErr != nil {
		cancelled, cerr := q.finishCancelledJob(ctx, in, hasTokens)
		if cerr != nil {
			return cerr
		}
		if cancelled {
			return in.runErr
		}
		failed, uerr := canvasstore.UpdateQueueJob(ctx, in.job.ID, canvasstore.QueueJobUpdate{
			Status: canvasstore.QueueStatusFailed, LogText: in.logText, DiffText: in.diffText, ErrorText: in.runErr.Error(),
			HasTokens: hasTokens, TokensIn: in.tokIn, TokensOut: in.tokOut,
		})
		if uerr != nil {
			return uerr
		}
		recordQueueJobUsage(ctx, in.job, in.tokIn, in.tokOut)
		if retryJob, retried := HandleJobFailure(ctx, failed, in.runErr.Error()); retried {
			q.emit(jobQueueEvent(retryJob, QueueEventLog, "auto-retry "+retryJob.ID, in.idx, in.total))
		}
		q.emit(jobQueueEvent(failed, QueueEventFailed, in.runErr.Error(), in.idx, in.total))
		return in.runErr
	}
	done, uerr := canvasstore.UpdateQueueJob(ctx, in.job.ID, canvasstore.QueueJobUpdate{
		Status: canvasstore.QueueStatusDone, LogText: in.logText, DiffText: in.diffText,
		HasTokens: hasTokens, TokensIn: in.tokIn, TokensOut: in.tokOut,
	})
	if uerr != nil {
		return uerr
	}
	recordQueueJobUsage(ctx, in.job, in.tokIn, in.tokOut)
	q.emit(jobQueueEvent(done, QueueEventDone, "", in.idx, in.total))

	q.recordDoneIssue(ctx, in, done)
	q.maybeTriggerPostBuildImprove(ctx, in, done)
	return nil
}

func (q *SequentialQueue) maybeTriggerPostBuildImprove(
	ctx context.Context, in jobOutcomeInput, done canvasstore.QueueJob,
) {
	q.mu.Lock()
	enabled := q.postBuildImprove
	q.mu.Unlock()
	if !enabled || in.isParallel || !isExistingDir(strings.TrimSpace(done.RepoPath)) {
		return
	}
	if done.Kind != canvasstore.QueueKindBuild && done.Kind != canvasstore.QueueKindVerify {
		return
	}
	jobs, err := canvasstore.ListQueueJobs(ctx, done.BoardID)
	if err != nil {
		return
	}
	for _, j := range jobs {
		if j.ID == done.ID {
			continue
		}
		active := j.Status == canvasstore.QueueStatusQueued || j.Status == canvasstore.QueueStatusRunning
		if !active {
			continue
		}
		if j.Kind == canvasstore.QueueKindImprove ||
			j.Kind == canvasstore.QueueKindBuild ||
			j.Kind == canvasstore.QueueKindVerify {
			return
		}
	}
	created, err := EnqueueParallel(ctx, done.BoardID, canvasstore.QueueJobInput{
		RepoPath: done.RepoPath,
		Kind:     canvasstore.QueueKindImprove,
		Title:    "Post-build improve scan",
		Provider: done.Provider,
		Model:    done.Model,
	})
	if err == nil {
		q.emit(jobQueueEvent(created, QueueEventLog, "queued post-build improve scan", 0, 0))
	}
}

// recordDoneIssue closes verify issues (including all claimed subtree task issues)
// or notes build completion on the linked issue.
func (q *SequentialQueue) recordDoneIssue(ctx context.Context, in jobOutcomeInput, done canvasstore.QueueJob) {
	if in.isParallel || strings.TrimSpace(done.RepoPath) == "" {
		return
	}
	if done.Kind == canvasstore.QueueKindVerify {
		q.closeVerifiedSubtreeIssues(ctx, in, done)
		return
	}
	iid := derefStr(done.IssueID)
	if iid == "" {
		return
	}
	if cerr := NoteIssueForJob(ctx, done.RepoPath, iid, "build "+done.ID+" done"); cerr != nil {
		q.emit(jobQueueEvent(done, QueueEventLog, "note: "+cerr.Error(), in.idx, in.total))
	}
}

func (q *SequentialQueue) closeVerifiedSubtreeIssues(
	ctx context.Context, in jobOutcomeInput, done canvasstore.QueueJob,
) {
	seen := map[string]bool{}
	type target struct {
		repo string
		id   string
	}
	var targets []target
	addTarget := func(repo, id string) {
		id = strings.TrimSpace(id)
		repo = strings.TrimSpace(repo)
		if repo == "" {
			repo = strings.TrimSpace(done.RepoPath)
		}
		if id == "" || repo == "" || seen[id] {
			return
		}
		seen[id] = true
		targets = append(targets, target{repo: repo, id: id})
	}
	addTarget(done.RepoPath, derefStr(done.IssueID))
	addRunSubtreeTargets(ctx, done, addTarget)
	for _, t := range targets {
		if cerr := CloseIssueForJob(ctx, t.repo, t.id, "verify passed", "canvas-queue"); cerr != nil {
			q.emit(jobQueueEvent(done, QueueEventLog, "close: "+cerr.Error(), in.idx, in.total))
			continue
		}
		q.emit(jobQueueEvent(done, QueueEventIssueClosed, t.id, in.idx, in.total))
	}
}

// addRunSubtreeTargets adds every successful build step sharing done.RunID.
func addRunSubtreeTargets(ctx context.Context, done canvasstore.QueueJob, addTarget func(repo, id string)) {
	runID := strings.TrimSpace(done.RunID)
	if runID == "" {
		return
	}
	jobs, err := canvasstore.ListQueueJobs(ctx, done.BoardID)
	if err != nil {
		return
	}
	for _, step := range jobs {
		if strings.TrimSpace(step.RunID) != runID {
			continue
		}
		if step.Kind != canvasstore.QueueKindBuild || step.Status != canvasstore.QueueStatusDone {
			continue
		}
		addTarget(step.RepoPath, derefStr(step.IssueID))
	}
}

// recordQueueJobUsage appends one usage insights event for a finished queue job.
// Tokens are the job's final totals (written once, at the terminal transition), so
// each job yields exactly one event. Best-effort: failures are logged only.
func recordQueueJobUsage(ctx context.Context, job canvasstore.QueueJob, tokIn, tokOut int) {
	// Jobs may carry no explicit provider/model; record the effective ones, not "unknown".
	provider, model := canvasstore.ResolveQueueProviderModel(ctx, job.Provider, job.Model)
	err := canvasstore.RecordTokenUsageEvent(ctx, canvasstore.TokenUsageEvent{
		Provider:       provider,
		Model:          model,
		Source:         canvasstore.TokenUsageSourceQueue,
		SessionID:      job.OriginSessionID,
		TokensIn:       tokIn,
		TokensOut:      tokOut,
		CacheRead:      job.CacheRead,
		CacheWrite:     job.CacheWrite,
		CostUSD:        job.CostUSD,
		AgentProfileID: strings.TrimSpace(job.AgentProfileID),
		SquadID:        strings.TrimSpace(job.SquadID),
		IssueID:        derefStr(job.IssueID),
		JobID:          strings.TrimSpace(job.ID),
		RepoPath:       strings.TrimSpace(job.RepoPath),
	})
	if err != nil {
		log.Printf("usage insights: record queue job usage failed: %v", err)
	}
}
