package scheduler

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

type workerResult struct {
	err      error
	repoKey  string
	job      canvasstore.QueueJob
	parallel bool
}

type boardRunState struct {
	boardCtx            context.Context
	firstErr            error
	boardCancel         context.CancelFunc
	pool                *ParallelPool
	workerDoneCh        chan workerResult
	activeSeqRepos      map[string]bool
	boardID             string
	activeWorkers       int
	activeParCount      int
	dispatchedInSession int
}

// ProcessBoard drains ready queued sequential and parallel jobs for boardID.
func (q *SequentialQueue) ProcessBoard(ctx context.Context, boardID string) error {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return fmt.Errorf("fabrik: board id is required")
	}
	ctrl, ok := q.coord.tryBeginBoardProcess(boardID)
	if !ok {
		q.coord.notifyBoard(boardID)
		return nil
	}
	defer q.coord.endBoardProcess(boardID)

	if _, err := canvasstore.GetBoard(ctx, boardID); err != nil {
		return err
	}
	jobs, err := canvasstore.ListQueueJobs(ctx, boardID)
	if err != nil {
		return err
	}
	byID := indexJobsByID(jobs)
	q.recoverOrphanedRunning(ctx, jobs, byID)

	boardCtx, boardCancel := context.WithCancel(ctx)
	defer boardCancel()

	rs := &boardRunState{
		boardID: boardID, boardCtx: boardCtx, boardCancel: boardCancel,
		pool: q.ensurePool(), workerDoneCh: make(chan workerResult, 32),
		activeSeqRepos: map[string]bool{},
	}
	return q.runBoardLoop(ctx, ctrl, rs)
}

func (q *SequentialQueue) ensurePool() *ParallelPool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.pool == nil {
		q.pool = NewParallelPool(4)
	}
	return q.pool
}

func indexJobsByID(jobs []canvasstore.QueueJob) map[string]canvasstore.QueueJob {
	byID := make(map[string]canvasstore.QueueJob, len(jobs))
	for _, j := range jobs {
		byID[j.ID] = j
	}
	return byID
}

func (q *SequentialQueue) runBoardLoop(ctx context.Context, ctrl *boardController, rs *boardRunState) error {
	for {
		if ctx.Err() != nil {
			rs.boardCancel()
			q.drainActiveWorkers(ctx, rs)
			return ctx.Err()
		}
		jobs, err := canvasstore.ListQueueJobs(ctx, rs.boardID)
		if err != nil {
			q.drainActiveWorkers(ctx, rs)
			return err
		}
		byID := indexJobsByID(jobs)
		readySeq, readyPar, queuedTotal := partitionReadyJobs(jobs, byID)
		readySeq, readyPar, quotaDeferred := q.filterQuotaGuarded(ctx, rs.boardID, readySeq, readyPar)

		dispatchedAny := false
		if !q.coord.isBoardPaused(rs.boardID) {
			batchTotal := rs.dispatchedInSession + rs.activeWorkers + queuedTotal
			if q.dispatchParallelBatch(ctx, rs, readyPar, batchTotal) {
				dispatchedAny = true
			}
			if q.dispatchSequentialBatch(ctx, rs, readySeq, batchTotal) {
				dispatchedAny = true
			}
		}
		if dispatchedAny {
			continue
		}
		if rs.activeWorkers > 0 {
			select {
			case res := <-rs.workerDoneCh:
				q.handleWorkerDone(ctx, rs, res)
			case <-ctrl.wakeCh:
			case <-ctx.Done():
			}
			continue
		}
		if q.coord.isBoardPaused(rs.boardID) || queuedTotal == 0 {
			return rs.firstErr
		}
		if quotaDeferred > 0 {
			// Jobs waiting on a quota reset are not dependency cycles: only resolve failed
			// dependencies, then return. The recheck timer re-runs the board later.
			if q.resolveDependencyFailures(ctx, jobs, byID) == 0 {
				return rs.firstErr
			}
			continue
		}
		if q.resolveBlockedQueuedJobs(ctx, jobs, byID) == 0 {
			return rs.firstErr
		}
	}
}

func (q *SequentialQueue) drainActiveWorkers(ctx context.Context, rs *boardRunState) {
	for rs.activeWorkers > 0 {
		q.handleWorkerDone(ctx, rs, <-rs.workerDoneCh)
	}
}

func partitionReadyJobs(jobs []canvasstore.QueueJob,
	byID map[string]canvasstore.QueueJob) (readySeq, readyPar []canvasstore.QueueJob, queuedTotal int) {
	for _, j := range jobs {
		if j.Status != canvasstore.QueueStatusQueued {
			continue
		}
		queuedTotal++
		if !dependencyJobReady(j, byID) {
			continue
		}
		if isParallelExecutionJob(j) {
			readyPar = append(readyPar, j)
		} else {
			readySeq = append(readySeq, j)
		}
	}
	sort.SliceStable(readySeq, func(i, k int) bool { return queueJobOrderLess(readySeq[i], readySeq[k]) })
	sort.SliceStable(readyPar, func(i, k int) bool { return queueJobOrderLess(readyPar[i], readyPar[k]) })
	return readySeq, readyPar, queuedTotal
}

func (q *SequentialQueue) handleWorkerDone(ctx context.Context, rs *boardRunState, res workerResult) {
	rs.activeWorkers--
	if res.parallel {
		rs.activeParCount--
	} else {
		delete(rs.activeSeqRepos, res.repoKey)
	}
	if res.err == nil {
		return
	}
	latestJobs, lerr := canvasstore.ListQueueJobs(ctx, rs.boardID)
	if lerr != nil {
		return
	}
	latestByID := indexJobsByID(latestJobs)
	latestJob, ok := latestByID[res.job.ID]
	if !ok {
		latestJob = res.job
	}
	if errors.Is(res.err, context.Canceled) {
		if !q.coord.isBoardPaused(rs.boardID) && ctx.Err() == nil {
			q.cascadeDependents(ctx, cascadeSpec{
				byID: latestByID, targetStatus: canvasstore.QueueStatusCancelled,
				cause: "cancelled", rootJob: latestJob, includeSameRun: false,
			})
		}
		return
	}
	if !res.parallel && latestJob.Kind == canvasstore.QueueKindVerify {
		if q.maybeTriggerVerifyFixLoop(ctx, latestByID, latestJob, res.err) {
			return
		}
	}
	if rs.firstErr == nil {
		rs.firstErr = res.err
	}
	failFast := strings.EqualFold(strings.TrimSpace(latestJob.FailPolicy), canvasstore.QueueFailPolicyFailFast)
	q.cascadeDependents(ctx, cascadeSpec{
		byID: latestByID, targetStatus: canvasstore.QueueStatusFailed,
		cause: res.err.Error(), rootJob: latestJob, includeSameRun: failFast,
	})
}

const verifyFixBuildPrefix = "Fix: "

func countVerifyFixDepth(byID map[string]canvasstore.QueueJob, start canvasstore.QueueJob) int {
	visited := map[string]bool{start.ID: true}
	queue := append([]string(nil), effectiveJobDeps(start)...)
	fixes := 0
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if visited[id] {
			continue
		}
		visited[id] = true
		j, ok := byID[id]
		if !ok {
			continue
		}
		if j.Kind == canvasstore.QueueKindBuild && strings.HasPrefix(strings.TrimSpace(j.Title), verifyFixBuildPrefix) {
			fixes++
		}
		queue = append(queue, effectiveJobDeps(j)...)
	}
	return fixes
}

func (q *SequentialQueue) maybeTriggerVerifyFixLoop(ctx context.Context,
	byID map[string]canvasstore.QueueJob, failedVerify canvasstore.QueueJob, verifyErr error) bool {
	maxAttempts := q.getVerifyFixAttempts()
	if maxAttempts <= 0 || q.coord.isBoardPaused(failedVerify.BoardID) {
		return false
	}
	depth := countVerifyFixDepth(byID, failedVerify)
	if depth >= maxAttempts {
		return false
	}
	nextAttempt := depth + 1
	baseTitle := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(failedVerify.Title), "Verify:"))
	if baseTitle == "" {
		baseTitle = failedVerify.ID
	}
	fixTitle := fmt.Sprintf("%s%s (attempt %d)", verifyFixBuildPrefix, baseTitle, nextAttempt)
	fixBuild, err := canvasstore.CreateQueueJob(ctx, failedVerify.BoardID, canvasstore.QueueJobInput{
		RepoPath:         failedVerify.RepoPath,
		ThoughtID:        derefStr(failedVerify.ThoughtID),
		IssueID:          derefStr(failedVerify.IssueID),
		Title:            fixTitle,
		Kind:             canvasstore.QueueKindBuild,
		Lane:             canvasstore.QueueLaneSequential,
		Provider:         failedVerify.Provider,
		Model:            failedVerify.Model,
		Agent:            failedVerify.Agent,
		AllowedSubagents: failedVerify.AllowedSubagents,
		SubagentModels:   failedVerify.SubagentModels,
		Status:           canvasstore.QueueStatusQueued,
		RunID:            failedVerify.RunID,
		StepIndex:        failedVerify.StepIndex + 1,
		Wave:             failedVerify.Wave + 1,
		FailPolicy:       failedVerify.FailPolicy,
		Isolation:        failedVerify.Isolation,
	})
	if err != nil {
		return false
	}
	verifyTitle := strings.TrimSpace(failedVerify.Title)
	if verifyTitle == "" {
		verifyTitle = "Verify: " + baseTitle
	}
	reVerify, err := canvasstore.CreateQueueJob(ctx, failedVerify.BoardID, canvasstore.QueueJobInput{
		RepoPath:        failedVerify.RepoPath,
		ThoughtID:       derefStr(failedVerify.ThoughtID),
		IssueID:         derefStr(failedVerify.IssueID),
		Title:           verifyTitle,
		Kind:            canvasstore.QueueKindVerify,
		Lane:            canvasstore.QueueLaneSequential,
		Provider:        failedVerify.Provider,
		Model:           failedVerify.Model,
		Status:          canvasstore.QueueStatusQueued,
		RunID:           failedVerify.RunID,
		DependsOnJobID:  fixBuild.ID,
		DependsOnJobIDs: []string{fixBuild.ID},
		StepIndex:       failedVerify.StepIndex + 2,
		Wave:            failedVerify.Wave + 2,
		FailPolicy:      failedVerify.FailPolicy,
		Isolation:       canvasstore.QueueIsolationShared,
	})
	if err != nil {
		return false
	}
	q.emit(jobQueueEvent(fixBuild, QueueEventLog,
		fmt.Sprintf("verify failed (%v); queued fix-build %s -> verify %s", verifyErr, fixBuild.ID, reVerify.ID), 0, 0))
	return true
}

func (q *SequentialQueue) dispatchParallelBatch(ctx context.Context, rs *boardRunState,
	readyPar []canvasstore.QueueJob, batchTotal int) bool {
	dispatched := false
	for _, pj := range readyPar {
		if rs.activeParCount >= rs.pool.Concurrency() {
			break
		}
		claimed, okClaim, cerr := canvasstore.ClaimQueueJobForRun(ctx, pj.ID, "")
		if cerr != nil || !okClaim {
			continue
		}
		rs.dispatchedInSession++
		idx := rs.dispatchedInSession
		rs.activeWorkers++
		rs.activeParCount++
		dispatched = true

		jobCopy := claimed
		//nolint:contextcheck // rs.boardCtx derives from the request ctx in ProcessBoard; struct storage breaks traceability.
		serr := rs.pool.Submit(rs.boardCtx, jobCopy.Kind, func(pCtx context.Context) error {
			rerr := q.executeClaimedJob(pCtx, execJobRequest{
				job: jobCopy, queueIndex: idx, queueTotal: batchTotal, isParallel: true,
			})
			rs.workerDoneCh <- workerResult{job: jobCopy, parallel: true, err: rerr}
			return rerr
		})
		if serr != nil {
			rs.activeWorkers--
			rs.activeParCount--
			if _, uerr := canvasstore.UpdateQueueJob(ctx, jobCopy.ID, canvasstore.QueueJobUpdate{
				Status: canvasstore.QueueStatusFailed, ErrorText: serr.Error(),
			}); uerr != nil {
				_ = uerr // Fall through; the submit error remains primary.
			}
			if rs.firstErr == nil {
				rs.firstErr = serr
			}
		}
	}
	return dispatched
}

func (q *SequentialQueue) dispatchSequentialBatch(ctx context.Context, rs *boardRunState,
	readySeq []canvasstore.QueueJob, batchTotal int) bool {
	dispatched := false
	for _, sj := range readySeq {
		isWorktree := strings.EqualFold(strings.TrimSpace(sj.Isolation), canvasstore.QueueIsolationWorktree)
		repoKey := normalizeRepoKey(sj.RepoPath)
		if isWorktree {
			repoKey = "wt:" + sj.ID
		}
		if rs.activeSeqRepos[repoKey] {
			continue
		}
		claimed, okClaim, cerr := canvasstore.ClaimQueueJobForRun(ctx, sj.ID, "")
		if cerr != nil || !okClaim {
			continue
		}
		rs.dispatchedInSession++
		idx := rs.dispatchedInSession
		rs.activeWorkers++
		rs.activeSeqRepos[repoKey] = true
		dispatched = true

		jobCopy := claimed
		keyCopy := repoKey
		go q.runSequentialWorker(seqWorkerTask{
			boardCtx: rs.boardCtx, job: jobCopy, repoKey: keyCopy,
			idx: idx, total: batchTotal, prepareWT: isWorktree, doneCh: rs.workerDoneCh,
		})
	}
	return dispatched
}
