package scheduler

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

type boardController struct {
	wakeCh  chan struct{}
	running bool
	paused  bool
}

// Coordinator owns in-memory pause flags, active job cancellation handles,
// and per-repository exclusion locks without relying on package global maps.
type Coordinator struct {
	activeCancels   map[string]context.CancelFunc
	activeJobBoards map[string]string
	activeHandles   map[string]activeHandle
	boardStates     map[string]*boardController
	repoLocks       map[string]*sync.Mutex
	activeCancelsMu sync.Mutex
	boardStatesMu   sync.Mutex
	repoLocksMu     sync.Mutex
}

type activeHandle struct {
	provider string
	handleID string
}

// NewCoordinator allocates an isolated runtime Coordinator.
func NewCoordinator() *Coordinator {
	return &Coordinator{
		activeCancels:   map[string]context.CancelFunc{},
		activeJobBoards: map[string]string{},
		activeHandles:   map[string]activeHandle{},
		boardStates:     map[string]*boardController{},
		repoLocks:       map[string]*sync.Mutex{},
	}
}

var defaultCoordinator = NewCoordinator() //nolint:gochecknoglobals // process-wide singleton.

func (c *Coordinator) getOrCreateBoardControllerLocked(boardID string) *boardController {
	ctrl, ok := c.boardStates[boardID]
	if !ok {
		ctrl = &boardController{wakeCh: make(chan struct{}, 1)}
		c.boardStates[boardID] = ctrl
	}
	return ctrl
}

func (c *Coordinator) notifyBoard(boardID string) {
	bid := strings.TrimSpace(boardID)
	if bid == "" {
		return
	}
	c.boardStatesMu.Lock()
	ctrl := c.boardStates[bid]
	c.boardStatesMu.Unlock()
	if ctrl == nil {
		return
	}
	select {
	case ctrl.wakeCh <- struct{}{}:
	default:
	}
}

func (c *Coordinator) registerActiveCancel(jobID, boardID string, cancel context.CancelFunc) {
	c.activeCancelsMu.Lock()
	c.activeCancels[jobID] = cancel
	c.activeJobBoards[jobID] = boardID
	c.activeCancelsMu.Unlock()
}

func (c *Coordinator) unregisterActiveCancel(jobID string) {
	c.activeCancelsMu.Lock()
	delete(c.activeCancels, jobID)
	delete(c.activeJobBoards, jobID)
	delete(c.activeHandles, jobID)
	c.activeCancelsMu.Unlock()
}

// RegisterActiveHandle records the live (provider, handleID) for mid-run steering.
func (c *Coordinator) registerActiveHandle(jobID, provider, handleID string) {
	c.activeCancelsMu.Lock()
	c.activeHandles[jobID] = activeHandle{provider: provider, handleID: handleID}
	c.activeCancelsMu.Unlock()
}

func (c *Coordinator) activeHandleFor(jobID string) (activeHandle, bool) {
	c.activeCancelsMu.Lock()
	defer c.activeCancelsMu.Unlock()
	h, ok := c.activeHandles[jobID]
	return h, ok
}

func (c *Coordinator) cancelActiveJob(jobID string) bool {
	id := strings.TrimSpace(jobID)
	if id == "" {
		return false
	}
	c.activeCancelsMu.Lock()
	cancel := c.activeCancels[id]
	c.activeCancelsMu.Unlock()
	if cancel == nil {
		return false
	}
	cancel()
	return true
}

func (c *Coordinator) isBoardPaused(boardID string) bool {
	bid := strings.TrimSpace(boardID)
	if bid == "" {
		return false
	}
	c.boardStatesMu.Lock()
	ctrl := c.boardStates[bid]
	paused := ctrl != nil && ctrl.paused
	c.boardStatesMu.Unlock()
	return paused
}

func (c *Coordinator) tryBeginBoardProcess(boardID string) (*boardController, bool) {
	c.boardStatesMu.Lock()
	defer c.boardStatesMu.Unlock()
	ctrl := c.getOrCreateBoardControllerLocked(boardID)
	if ctrl.running {
		return nil, false
	}
	ctrl.running = true
	return ctrl, true
}

func (c *Coordinator) endBoardProcess(boardID string) {
	c.boardStatesMu.Lock()
	if ctrl, ok := c.boardStates[boardID]; ok {
		ctrl.running = false
	}
	c.boardStatesMu.Unlock()
}

func (c *Coordinator) isOrphanRunning(jobID string) bool {
	c.activeCancelsMu.Lock()
	_, ok := c.activeCancels[jobID]
	c.activeCancelsMu.Unlock()
	return !ok
}

func (c *Coordinator) repoLock(repo string) *sync.Mutex {
	key := normalizeRepoKey(repo)
	c.repoLocksMu.Lock()
	defer c.repoLocksMu.Unlock()
	if l, ok := c.repoLocks[key]; ok {
		return l
	}
	l := &sync.Mutex{}
	c.repoLocks[key] = l
	return l
}

// CancelActiveJob aborts a currently running queue job by ID.
func CancelActiveJob(jobID string) bool {
	return defaultCoordinator.cancelActiveJob(jobID)
}

// RegisterActiveHandle records a live (provider, handleID) for steering.
func RegisterActiveHandle(jobID, provider, handleID string) {
	defaultCoordinator.registerActiveHandle(jobID, provider, handleID)
}

// UnregisterActiveHandle drops a live handle.
func UnregisterActiveHandle(jobID string) {
	defaultCoordinator.activeCancelsMu.Lock()
	delete(defaultCoordinator.activeHandles, jobID)
	defaultCoordinator.activeCancelsMu.Unlock()
}

// IsBoardPaused reports whether dispatching for boardID is currently paused.
func IsBoardPaused(boardID string) bool {
	return defaultCoordinator.isBoardPaused(boardID)
}

// GetBoardQueueState returns the live coordinator state and counts for boardID.
func GetBoardQueueState(ctx context.Context, boardID string) (BoardQueueState, error) {
	bid := strings.TrimSpace(boardID)
	if bid == "" {
		return BoardQueueState{}, fmt.Errorf("fabrik: board id is required")
	}
	jobs, err := canvasstore.ListQueueJobs(ctx, bid)
	if err != nil {
		return BoardQueueState{}, err
	}
	runningCount, queuedCount := 0, 0
	for _, j := range jobs {
		switch j.Status {
		case canvasstore.QueueStatusRunning:
			runningCount++
		case canvasstore.QueueStatusQueued:
			queuedCount++
		}
	}
	defaultCoordinator.boardStatesMu.Lock()
	ctrl := defaultCoordinator.boardStates[bid]
	paused := ctrl != nil && ctrl.paused
	running := ctrl != nil && ctrl.running
	defaultCoordinator.boardStatesMu.Unlock()
	return BoardQueueState{
		BoardID:      bid,
		Paused:       paused,
		Running:      running || runningCount > 0,
		RunningCount: runningCount,
		QueuedCount:  queuedCount,
	}, nil
}

// PauseBoard pauses dispatching new queued jobs for boardID.
func PauseBoard(ctx context.Context, boardID string, cancelActive bool) (BoardQueueState, error) {
	bid := strings.TrimSpace(boardID)
	if bid == "" {
		return BoardQueueState{}, fmt.Errorf("fabrik: board id is required")
	}
	if _, err := canvasstore.GetBoard(ctx, bid); err != nil {
		return BoardQueueState{}, err
	}
	defaultCoordinator.boardStatesMu.Lock()
	ctrl := defaultCoordinator.getOrCreateBoardControllerLocked(bid)
	ctrl.paused = true
	defaultCoordinator.boardStatesMu.Unlock()
	defaultCoordinator.notifyBoard(bid)

	if cancelActive {
		var toCancel []string
		defaultCoordinator.activeCancelsMu.Lock()
		for jid, jb := range defaultCoordinator.activeJobBoards {
			if jb == bid {
				toCancel = append(toCancel, jid)
			}
		}
		defaultCoordinator.activeCancelsMu.Unlock()
		for _, jid := range toCancel {
			defaultCoordinator.cancelActiveJob(jid)
		}
	}
	return GetBoardQueueState(ctx, bid)
}

// ResumeBoard clears pause state for boardID and wakes any active coordinator.
func ResumeBoard(ctx context.Context, boardID string) (BoardQueueState, error) {
	bid := strings.TrimSpace(boardID)
	if bid == "" {
		return BoardQueueState{}, fmt.Errorf("fabrik: board id is required")
	}
	if _, err := canvasstore.GetBoard(ctx, bid); err != nil {
		return BoardQueueState{}, err
	}
	defaultCoordinator.boardStatesMu.Lock()
	ctrl := defaultCoordinator.getOrCreateBoardControllerLocked(bid)
	ctrl.paused = false
	defaultCoordinator.boardStatesMu.Unlock()
	defaultCoordinator.notifyBoard(bid)
	return GetBoardQueueState(ctx, bid)
}

// RecoverOrphanedRunningJobs marks stale running jobs as failed and cascades blockers.
func RecoverOrphanedRunningJobs(ctx context.Context) (int, error) {
	running, err := canvasstore.ListRunningQueueJobs(ctx)
	if err != nil || len(running) == 0 {
		return 0, err
	}
	boards := map[string]bool{}
	for _, j := range running {
		if defaultCoordinator.isOrphanRunning(j.ID) {
			boards[j.BoardID] = true
		}
	}
	recovered := 0
	q := NewSequentialQueue(nil, nil)
	for bid := range boards {
		jobs, lerr := canvasstore.ListQueueJobs(ctx, bid)
		if lerr != nil {
			continue
		}
		byID := map[string]canvasstore.QueueJob{}
		for _, j := range jobs {
			byID[j.ID] = j
		}
		recovered += q.recoverOrphanedRunning(ctx, jobs, byID)
	}
	return recovered, nil
}

// ShutdownAllActiveJobs cancels all currently active jobs and marks lingering running jobs cancelled.
func ShutdownAllActiveJobs(ctx context.Context) int {
	defaultCoordinator.activeCancelsMu.Lock()
	ids := make([]string, 0, len(defaultCoordinator.activeCancels))
	cancels := make([]context.CancelFunc, 0, len(defaultCoordinator.activeCancels))
	for id, fn := range defaultCoordinator.activeCancels {
		ids = append(ids, id)
		if fn != nil {
			cancels = append(cancels, fn)
		}
	}
	defaultCoordinator.activeCancelsMu.Unlock()

	for _, fn := range cancels {
		fn()
	}
	if len(ids) == 0 {
		return 0
	}
	deadline := time.Now().Add(2 * time.Second)
waitLoop:
	for time.Now().Before(deadline) {
		defaultCoordinator.activeCancelsMu.Lock()
		rem := len(defaultCoordinator.activeCancels)
		defaultCoordinator.activeCancelsMu.Unlock()
		if rem == 0 {
			break
		}
		select {
		case <-ctx.Done():
			break waitLoop
		case <-time.After(25 * time.Millisecond):
		}
	}
	for _, id := range ids {
		if _, _, cerr := canvasstore.CancelQueueJobIfActive(ctx, id, "cancelled: application shutdown"); cerr != nil {
			_ = cerr // Best-effort shutdown sweep; continue cancelling the rest.
		}
	}
	return len(ids)
}

func normalizeRepoKey(repo string) string {
	r := strings.TrimSpace(repo)
	if r == "" {
		return "_default"
	}
	if abs, err := filepath.Abs(r); err == nil {
		r = abs
	}
	r = filepath.Clean(r)
	if runtime.GOOS == "windows" {
		r = strings.ToLower(r)
	}
	return r
}
