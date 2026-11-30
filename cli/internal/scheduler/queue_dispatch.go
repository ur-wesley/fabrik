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
	if rs.firstErr == nil {
		rs.firstErr = res.err
	}
	failFast := strings.EqualFold(strings.TrimSpace(latestJob.FailPolicy), canvasstore.QueueFailPolicyFailFast)
	q.cascadeDependents(ctx, cascadeSpec{
		byID: latestByID, targetStatus: canvasstore.QueueStatusFailed,
		cause: res.err.Error(), rootJob: latestJob, includeSameRun: failFast,
	})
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
