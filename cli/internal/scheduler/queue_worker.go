package scheduler

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// JobExecutor runs one queue job.
type JobExecutor func(ctx context.Context, job canvasstore.QueueJob) (logText, diffText string, err error)

// ImproveDeepScanner optionally augments static/graph improve scans with async ACP analysis.
type ImproveDeepScanner func(
	ctx context.Context, boardID, repoPath, provider, model string,
) ([]canvasstore.ImproveItem, error)

const defaultVerifyFixAttempts = 2

// SequentialQueue coordinates per-board dual-lane execution.
type SequentialQueue struct { //nolint:govet // fieldalignment: documented shape; layout churn not worth it.
	coord             *Coordinator
	onEvent           func(QueueEvent)
	exec              JobExecutor
	parallelExec      JobExecutor
	improveDeepScan   ImproveDeepScanner
	pool              *ParallelPool
	active            map[string]int
	maxSeen           map[string]int
	verifyFixAttempts int
	mu                sync.Mutex
	activeMu          sync.Mutex
	postBuildImprove  bool
	quota             *quotaGuard
}

// NewSequentialQueue builds a coordinator backed by the shared defaultCoordinator.
func NewSequentialQueue(onEvent func(QueueEvent), exec JobExecutor) *SequentialQueue {
	return NewSequentialQueueWithCoordinator(defaultCoordinator, onEvent, exec)
}

// NewSequentialQueueWithCoordinator builds a queue bound to an explicit Coordinator.
func NewSequentialQueueWithCoordinator(coord *Coordinator, onEvent func(QueueEvent),
	exec JobExecutor) *SequentialQueue {
	if coord == nil {
		coord = defaultCoordinator
	}
	q := &SequentialQueue{
		coord: coord, onEvent: onEvent, exec: exec, pool: NewParallelPool(4),
		verifyFixAttempts: defaultVerifyFixAttempts,
		active:            map[string]int{}, maxSeen: map[string]int{},
		quota: newDefaultQuotaGuard(),
	}
	q.quota.recheck = q.rerunDeferredBoard
	return q
}

func (q *SequentialQueue) SetVerifyFixAttempts(n int) {
	q.mu.Lock()
	if n < 0 {
		n = 0
	}
	q.verifyFixAttempts = n
	q.mu.Unlock()
}

func (q *SequentialQueue) getVerifyFixAttempts() int {
	q.mu.Lock()
	n := q.verifyFixAttempts
	q.mu.Unlock()
	return n
}

func (q *SequentialQueue) SetExecutor(exec JobExecutor) { q.mu.Lock(); q.exec = exec; q.mu.Unlock() }
func (q *SequentialQueue) SetParallelExecutor(exec JobExecutor) {
	q.mu.Lock()
	q.parallelExec = exec
	q.mu.Unlock()
}

func (q *SequentialQueue) SetImproveDeepScanner(fn ImproveDeepScanner) {
	q.mu.Lock()
	q.improveDeepScan = fn
	q.mu.Unlock()
}

func (q *SequentialQueue) SetPostBuildImprove(enabled bool) {
	q.mu.Lock()
	q.postBuildImprove = enabled
	q.mu.Unlock()
}
func (q *SequentialQueue) SetParallelPool(pool *ParallelPool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if pool == nil {
		q.pool = NewParallelPool(4)
		return
	}
	q.pool = pool
}

func (q *SequentialQueue) MaxActiveSeen(repo string) int {
	q.activeMu.Lock()
	defer q.activeMu.Unlock()
	return q.maxSeen[normalizeRepoKey(repo)]
}

func (q *SequentialQueue) emit(ev QueueEvent) {
	if q.onEvent != nil {
		q.onEvent(ev)
	}
}

func (q *SequentialQueue) trackStart(repo string) {
	key := normalizeRepoKey(repo)
	q.activeMu.Lock()
	q.active[key]++
	if q.active[key] > q.maxSeen[key] {
		q.maxSeen[key] = q.active[key]
	}
	q.activeMu.Unlock()
}

func (q *SequentialQueue) trackEnd(repo string) {
	key := normalizeRepoKey(repo)
	q.activeMu.Lock()
	q.active[key]--
	q.activeMu.Unlock()
}

// Enqueue persists one build/verify job on the sequential lane.
func Enqueue(ctx context.Context, boardID string, in canvasstore.QueueJobInput) (canvasstore.QueueJob, error) {
	kind, err := canvasstore.NormalizeQueueKind(in.Kind)
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	if !IsSequentialKind(kind) {
		return canvasstore.QueueJob{}, fmt.Errorf("fabrik: kind %q is not sequential (want build|verify)", in.Kind)
	}
	lane := strings.TrimSpace(in.Lane)
	if lane == "" {
		lane = canvasstore.QueueLaneSequential
	}
	if lane != canvasstore.QueueLaneSequential {
		return canvasstore.QueueJob{}, fmt.Errorf("fabrik: sequential queue requires lane %q",
			canvasstore.QueueLaneSequential)
	}
	in.Kind, in.Lane = kind, lane
	ensureQueueBuildLinks(ctx, boardID, &in)
	if strings.TrimSpace(in.Title) == "" {
		in.Title = ResolveQueueJobTitle(ctx, ResolveTitleInput{
			BoardID: boardID, RepoPath: in.RepoPath, ThoughtID: in.ThoughtID, IssueID: in.IssueID, Kind: kind,
		})
	}
	job, err := canvasstore.CreateQueueJob(ctx, boardID, in)
	if err == nil {
		defaultCoordinator.notifyBoard(boardID)
	}
	return job, err
}

// EnqueueParallel persists one parallel-lane job (discuss|thread|improve|drop-triage).
func EnqueueParallel(ctx context.Context, boardID string, in canvasstore.QueueJobInput) (canvasstore.QueueJob, error) {
	kind, err := canvasstore.NormalizeQueueKind(in.Kind)
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	if !IsParallelKind(kind) {
		return canvasstore.QueueJob{}, fmt.Errorf("fabrik: kind %q is not parallel-capable (want %s)",
			in.Kind, "thread|discuss|improve|drop-triage")
	}
	lane := strings.TrimSpace(in.Lane)
	if lane == "" {
		lane = canvasstore.QueueLaneParallel
	}
	if lane != canvasstore.QueueLaneParallel {
		return canvasstore.QueueJob{}, fmt.Errorf("fabrik: parallel queue requires lane %q", canvasstore.QueueLaneParallel)
	}
	in.Kind, in.Lane, in.Isolation = kind, lane, canvasstore.QueueIsolationShared
	if strings.TrimSpace(in.RepoPath) == "" {
		in.RepoPath = resolveBoardRepoPath(ctx, boardID, "")
	}
	if strings.TrimSpace(in.Title) == "" {
		in.Title = ResolveQueueJobTitle(ctx, ResolveTitleInput{
			BoardID: boardID, RepoPath: in.RepoPath, ThoughtID: in.ThoughtID, IssueID: in.IssueID, Kind: kind,
		})
	}
	job, err := canvasstore.CreateQueueJob(ctx, boardID, in)
	if err == nil {
		defaultCoordinator.notifyBoard(boardID)
	}
	return job, err
}

// EnqueueAuto routes job creation to sequential or parallel based on kind and lane.
func EnqueueAuto(ctx context.Context, boardID string, in canvasstore.QueueJobInput) (canvasstore.QueueJob, error) {
	kind, err := canvasstore.NormalizeQueueKind(in.Kind)
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	lane := strings.TrimSpace(in.Lane)
	if lane == "" {
		lane = canvasstore.DefaultLaneForKind(kind)
	}
	in.Kind, in.Lane = kind, lane
	if IsParallelKind(kind) && lane == canvasstore.QueueLaneParallel {
		return EnqueueParallel(ctx, boardID, in)
	}
	return Enqueue(ctx, boardID, in)
}

// ClaimIssueForJob claims the Fabrik-native issue linked to a build job.
func ClaimIssueForJob(ctx context.Context, repoPath, issueID, by string) error {
	repoPath, issueID = strings.TrimSpace(repoPath), strings.TrimSpace(issueID)
	if repoPath == "" || issueID == "" {
		return nil
	}
	if by == "" {
		by = "canvas-queue"
	}
	st, err := issuestore.Open(ctx, repoPath)
	if err != nil {
		return err
	}
	defer closeQuiet(st)
	_, err = st.Claim(ctx, issueID, by)
	return err
}

// CloseIssueForJob closes the linked issue with a reason note.
func CloseIssueForJob(ctx context.Context, repoPath, issueID, reason, by string) error {
	repoPath, issueID = strings.TrimSpace(repoPath), strings.TrimSpace(issueID)
	if repoPath == "" || issueID == "" {
		return nil
	}
	if strings.TrimSpace(reason) == "" {
		reason = "queue job done"
	}
	st, err := issuestore.Open(ctx, repoPath)
	if err != nil {
		return err
	}
	defer closeQuiet(st)
	if strings.TrimSpace(by) == "" {
		_, err = st.CloseIssue(ctx, issueID, reason)
	} else {
		_, err = st.CloseIssueBy(ctx, issueID, reason, by, false)
	}
	return err
}

// NoteIssueForJob appends a note to the linked issue (best-effort).
func NoteIssueForJob(ctx context.Context, repoPath, issueID, body string) error {
	repoPath, issueID = strings.TrimSpace(repoPath), strings.TrimSpace(issueID)
	if repoPath == "" || issueID == "" || strings.TrimSpace(body) == "" {
		return nil
	}
	st, err := issuestore.Open(ctx, repoPath)
	if err != nil {
		return err
	}
	defer closeQuiet(st)
	_, err = st.Note(ctx, issueID, body)
	return err
}

func effectiveJobDeps(job canvasstore.QueueJob) []string {
	if len(job.DependsOnJobIDs) > 0 {
		return job.DependsOnJobIDs
	}
	if dep := strings.TrimSpace(job.DependsOnJobID); dep != "" {
		return []string{dep}
	}
	return nil
}

func dependencyJobReady(job canvasstore.QueueJob, byID map[string]canvasstore.QueueJob) bool {
	for _, dep := range effectiveJobDeps(job) {
		prev, ok := byID[dep]
		if !ok || prev.Status != canvasstore.QueueStatusDone {
			return false
		}
	}
	return true
}

func queueJobOrderLess(a, b canvasstore.QueueJob) bool {
	if a.Wave != b.Wave {
		return a.Wave < b.Wave
	}
	if a.StepIndex != b.StepIndex {
		return a.StepIndex < b.StepIndex
	}
	if a.Position != b.Position {
		return a.Position < b.Position
	}
	if a.CreatedAt != b.CreatedAt {
		return a.CreatedAt < b.CreatedAt
	}
	return a.ID < b.ID
}

func isParallelExecutionJob(j canvasstore.QueueJob) bool {
	return strings.EqualFold(strings.TrimSpace(j.Lane), canvasstore.QueueLaneParallel) || IsParallelKind(j.Kind)
}

func jobQueueEvent(job canvasstore.QueueJob, evType, msg string, idx, total int) QueueEvent {
	return QueueEvent{
		JobID: job.ID, BoardID: job.BoardID, RepoPath: job.RepoPath, Kind: job.Kind, Lane: job.Lane,
		Status: job.Status, Event: evType, Message: msg, Provider: job.Provider, Model: job.Model,
		Agent: job.Agent, AllowedSubagents: job.AllowedSubagents, SubagentModels: job.SubagentModels,
		RunID: job.RunID, Wave: job.Wave, BlockedByJobID: job.BlockedByJobID,
		DependsOnJobIDs: job.DependsOnJobIDs, QueueIndex: idx, QueueTotal: total,
		TokensIn: job.TokensIn, TokensOut: job.TokensOut, Job: job,
	}
}
