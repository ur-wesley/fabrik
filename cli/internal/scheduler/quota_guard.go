package scheduler

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

const (
	// quotaGuardMaxSnapshotAge is how old a persisted snapshot may be and still block jobs.
	quotaGuardMaxSnapshotAge = 30 * time.Minute
	// quotaGuardRecheckEvery is how often a board with deferred jobs re-evaluates the guard.
	quotaGuardRecheckEvery = time.Minute
)

// quotaBlock is one quota window that currently holds a job back.
type quotaBlock struct { //nolint:govet // fieldalignment: documented shape; layout churn not worth it.
	quotaProvider string
	window        string
	percentLeft   int
	minPercent    int
	resetsAt      string
}

// quotaGuard decides whether queued jobs may be claimed given persisted quota snapshots.
// All external reads are injected so the policy can be tested without a database.
type quotaGuard struct { //nolint:govet // fieldalignment: documented shape; layout churn not worth it.
	now        func() time.Time
	resolve    func(ctx context.Context, provider, model string) (string, string)
	minPercent func(ctx context.Context, acpProvider string) int
	snapshots  func(ctx context.Context, quotaProvider string) ([]canvasstore.QuotaSnapshot, error)
	notify     func(ctx context.Context, in canvasstore.NotificationInput) error
	// recheck re-runs a board whose jobs were deferred. Wired to ProcessBoard by the queue.
	recheck      func(boardID string)
	recheckEvery time.Duration

	mu      sync.Mutex
	pending map[string]bool
}

func newDefaultQuotaGuard() *quotaGuard {
	return &quotaGuard{
		now:        time.Now,
		resolve:    canvasstore.ResolveQueueProviderModel,
		minPercent: canvasstore.QuotaGuardMinFor,
		snapshots:  canvasstore.LatestQuotaSnapshots,
		notify: func(ctx context.Context, in canvasstore.NotificationInput) error {
			_, err := canvasstore.CreateNotification(ctx, in)
			return err
		},
		pending:      map[string]bool{},
		recheckEvery: quotaGuardRecheckEvery,
	}
}

// blocksFor returns the quota windows that block job right now. An empty result means the
// job may run. Missing, stale or unparsable data never blocks (fail open).
func (g *quotaGuard) blocksFor(ctx context.Context, job canvasstore.QueueJob) ([]quotaBlock, error) {
	acp, model := g.resolve(ctx, job.Provider, job.Model)
	minPct := g.minPercent(ctx, acp)
	if minPct <= 0 {
		return nil, nil
	}
	now := g.now().UTC()
	var out []quotaBlock
	for _, qp := range canvasstore.QuotaProviderIDsFor(acp, model) {
		snaps, err := g.snapshots(ctx, qp)
		if err != nil {
			return nil, err
		}
		for _, s := range snaps {
			if s.WindowSeconds <= 0 || s.PercentLeft >= minPct {
				continue
			}
			captured, ok := canvasstore.ParseQuotaSnapshotTime(s.CapturedAt)
			if !ok || now.Sub(captured) > quotaGuardMaxSnapshotAge {
				continue
			}
			if resets := strings.TrimSpace(s.ResetsAt); resets != "" {
				resetAt, err := time.Parse(time.RFC3339Nano, resets)
				if err != nil || !resetAt.After(now) {
					continue
				}
			}
			out = append(out, quotaBlock{
				quotaProvider: qp, window: s.WindowLabel, percentLeft: s.PercentLeft,
				minPercent: minPct, resetsAt: strings.TrimSpace(s.ResetsAt),
			})
		}
	}
	return out, nil
}

// notifyBlock creates at most one notification per (provider, window, resets_at); the
// dedupe key is enforced by canvasstore.CreateNotification. Best-effort.
func (g *quotaGuard) notifyBlock(ctx context.Context, job canvasstore.QueueJob, b quotaBlock) {
	resumes := "when the window resets"
	if b.resetsAt != "" {
		resumes = "after reset " + b.resetsAt
	}
	msg := fmt.Sprintf("Queue paused for %s: %s at %d%% left (guard: %d%%). Resumes %s.",
		b.quotaProvider, b.window, b.percentLeft, b.minPercent, resumes)
	err := g.notify(ctx, canvasstore.NotificationInput{
		DedupeKey: fmt.Sprintf("quota-guard:%s:%s:%s", b.quotaProvider, b.window, b.resetsAt),
		Kind:      canvasstore.NotificationKindQuota,
		Source:    canvasstore.NotificationSourceQueue,
		Title:     msg,
		Subtitle:  b.quotaProvider,
		BoardID:   job.BoardID,
		RepoPath:  job.RepoPath,
	})
	if err != nil {
		log.Printf("quota guard: notify failed: %v", err)
	}
}

// filterQuotaGuarded removes jobs blocked by the quota guard from the ready lists and
// schedules a board re-check if any job was deferred and returns the deferred count.
// Deferred jobs stay queued and are not claimed; the board loop then returns, so no busy-wait happens.
func (q *SequentialQueue) filterQuotaGuarded(ctx context.Context, boardID string,
	readySeq, readyPar []canvasstore.QueueJob) ([]canvasstore.QueueJob, []canvasstore.QueueJob, int) {
	g := q.quota
	if g == nil || (len(readySeq) == 0 && len(readyPar) == 0) {
		return readySeq, readyPar, 0
	}
	deferred := 0
	keep := func(jobs []canvasstore.QueueJob) []canvasstore.QueueJob {
		var out []canvasstore.QueueJob
		for _, j := range jobs {
			blocks, err := g.blocksFor(ctx, j)
			if err != nil {
				log.Printf("quota guard: snapshot lookup failed for job %s: %v", j.ID, err)
			}
			if len(blocks) == 0 {
				out = append(out, j)
				continue
			}
			deferred++
			for _, b := range blocks {
				g.notifyBlock(ctx, j, b)
			}
		}
		return out
	}
	readySeq = keep(readySeq)
	readyPar = keep(readyPar)
	if deferred > 0 {
		g.scheduleRecheck(boardID)
	}
	return readySeq, readyPar, deferred
}

// scheduleRecheck re-runs the board after quotaGuardRecheckEvery, at most one pending
// timer per board. The timer is the only wake-up for deferred jobs, so the board loop
// returns instead of spinning.
func (g *quotaGuard) scheduleRecheck(boardID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.pending[boardID] {
		return
	}
	if g.recheck == nil {
		return
	}
	g.pending[boardID] = true
	time.AfterFunc(g.recheckEvery, func() {
		g.mu.Lock()
		delete(g.pending, boardID)
		g.mu.Unlock()
		g.recheck(boardID)
	})
}

// rerunDeferredBoard is the recheck timer's callback. A board that is already processing
// ignores the call and is woken instead.
func (q *SequentialQueue) rerunDeferredBoard(boardID string) {
	if err := q.ProcessBoard(context.Background(), boardID); err != nil {
		log.Printf("quota guard: board %s re-run failed: %v", boardID, err)
	}
}
