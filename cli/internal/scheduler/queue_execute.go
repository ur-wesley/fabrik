package scheduler

import (
	"context"
	"errors"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

type seqWorkerTask struct {
	boardCtx  context.Context
	job       canvasstore.QueueJob
	repoKey   string
	idx       int
	total     int
	prepareWT bool
	doneCh    chan<- workerResult
}

type execJobRequest struct {
	job        canvasstore.QueueJob
	queueIndex int
	queueTotal int
	isParallel bool
	wt         *jobWorktree
}

type jobOutcomeInput struct {
	job        canvasstore.QueueJob
	logText    string
	diffText   string
	tokIn      int
	tokOut     int
	idx        int
	total      int
	isParallel bool
	runCtx     context.Context
	runErr     error
}

func (q *SequentialQueue) runSequentialWorker(task seqWorkerTask) {
	job := task.job
	var wt *jobWorktree
	if task.prepareWT {
		prepared, werr := prepareJobWorktree(task.boardCtx, job.RepoPath, job.ID)
		if werr != nil {
			failed, _ := canvasstore.UpdateQueueJob(context.Background(), job.ID, canvasstore.QueueJobUpdate{
				Status: canvasstore.QueueStatusFailed, ErrorText: werr.Error(),
			})
			q.emit(jobQueueEvent(failed, QueueEventFailed, werr.Error(), task.idx, task.total))
			task.doneCh <- workerResult{job: failed, repoKey: task.repoKey, err: werr}
			return
		}
		wt = prepared
		if updated, uerr := canvasstore.UpdateQueueJob(context.Background(), job.ID, canvasstore.QueueJobUpdate{
			WorktreePath: wt.worktreePath, HasWorktreePath: true,
		}); uerr == nil {
			job = updated
		} else {
			job.WorktreePath = wt.worktreePath
		}
	}
	rerr := q.executeClaimedJob(task.boardCtx, execJobRequest{
		job: job, queueIndex: task.idx, queueTotal: task.total, isParallel: false, wt: wt,
	})
	task.doneCh <- workerResult{job: job, repoKey: task.repoKey, err: rerr}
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

func (q *SequentialQueue) maybeClaimBuildIssue(ctx context.Context, job canvasstore.QueueJob, idx, total int, isParallel bool) {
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

func (q *SequentialQueue) invokeExecutor(runCtx context.Context, job canvasstore.QueueJob, isParallel bool, wt *jobWorktree) (string, string, error) {
	q.mu.Lock()
	seqExec, parExec := q.exec, q.parallelExec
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
		logText, diffText, runErr = runBuiltinParallelJob(runCtx, job, parExec)
	} else {
		logText, diffText, runErr = seqExec(runCtx, job)
	}
	if wt != nil {
		wtDiff, branchNote := wt.finalize(context.Background())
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
	}
	return logText, diffText, runErr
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

func (q *SequentialQueue) persistJobOutcome(ctx context.Context, in jobOutcomeInput) error {
	hasTokens := in.tokIn > 0 || in.tokOut > 0
	if in.runErr != nil {
		if errors.Is(in.runErr, context.Canceled) || in.runCtx.Err() == context.Canceled {
			cancelled, uerr := canvasstore.UpdateQueueJob(context.Background(), in.job.ID, canvasstore.QueueJobUpdate{
				Status: canvasstore.QueueStatusCancelled, LogText: in.logText, DiffText: in.diffText,
				HasTokens: hasTokens, TokensIn: in.tokIn, TokensOut: in.tokOut,
			})
			if uerr != nil {
				return uerr
			}
			q.emit(jobQueueEvent(cancelled, QueueEventCancelled, "cancelled", in.idx, in.total))
			return in.runErr
		}
		failed, uerr := canvasstore.UpdateQueueJob(context.Background(), in.job.ID, canvasstore.QueueJobUpdate{
			Status: canvasstore.QueueStatusFailed, LogText: in.logText, DiffText: in.diffText, ErrorText: in.runErr.Error(),
			HasTokens: hasTokens, TokensIn: in.tokIn, TokensOut: in.tokOut,
		})
		if uerr != nil {
			return uerr
		}
		q.emit(jobQueueEvent(failed, QueueEventFailed, in.runErr.Error(), in.idx, in.total))
		return in.runErr
	}
	done, uerr := canvasstore.UpdateQueueJob(context.Background(), in.job.ID, canvasstore.QueueJobUpdate{
		Status: canvasstore.QueueStatusDone, LogText: in.logText, DiffText: in.diffText,
		HasTokens: hasTokens, TokensIn: in.tokIn, TokensOut: in.tokOut,
	})
	if uerr != nil {
		return uerr
	}
	q.emit(jobQueueEvent(done, QueueEventDone, "", in.idx, in.total))

	if !in.isParallel && derefStr(done.IssueID) != "" && strings.TrimSpace(done.RepoPath) != "" {
		iid := derefStr(done.IssueID)
		if done.Kind == canvasstore.QueueKindVerify {
			if cerr := CloseIssueForJob(ctx, done.RepoPath, iid, "verify passed", "canvas-queue"); cerr != nil {
				q.emit(jobQueueEvent(done, QueueEventLog, "close: "+cerr.Error(), in.idx, in.total))
			} else {
				q.emit(jobQueueEvent(done, QueueEventIssueClosed, iid, in.idx, in.total))
			}
		} else {
			_ = NoteIssueForJob(ctx, done.RepoPath, iid, "build "+done.ID+" done")
		}
	}
	return nil
}
