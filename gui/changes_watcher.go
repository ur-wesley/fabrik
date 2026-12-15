package main

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

// CanvasBoardChangedEvent is the payload of the canvas-changed control-plane
// event: one entry per board with fresh outbox rows since the last flush.
type CanvasBoardChangedEvent struct {
	BoardID   string   `json:"board_id"`
	LatestSeq int64    `json:"latest_seq"`
	Kinds     []string `json:"kinds"`
	EntityIDs []string `json:"entity_ids"`
}

// Watcher timing: Notify wakes the loop instantly (hostipc canvas.notify),
// the 1s ticker polls LatestChangeSeq for external CLI/MCP writes that
// bypassed hostipc, and changes batch within a 50ms debounce window per
// board before emitting.
const (
	changesWatcherPollInterval = time.Second
	changesWatcherDebounce     = 50 * time.Millisecond
	changesWatcherFetchLimit   = 500
	changesWatcherNotifyBuf    = 64
)

// watcherLifecycle is the single-mutex lifecycle state of a changesWatcher.
type watcherLifecycle int

const (
	watcherNotStarted watcherLifecycle = iota
	watcherRunning
	watcherStopping
	watcherStopped
)

// changesWatcher tails canvas_changes by seq (Wave 4, E11): it starts at
// canvasapi.LatestChangeSeq so historical rows never replay, wakes
// instantly on Notify(boardID) from hostipc canvas.notify, falls back to a
// 1s LatestChangeSeq poll, batches mutations within a 50ms debounce window
// per board_id, and emits canvasapi.CanvasEventBoardChanged ("canvas-changed")
// via the host emit function. Stop is idempotent and drains the loop.
type changesWatcher struct {
	emit      canvasapi.EmitFunc
	pollEvery time.Duration
	debounce  time.Duration

	notifyCh chan string
	stopCh   chan struct{}
	doneCh   chan struct{}

	mu      sync.Mutex
	lastSeq int64
	armed   bool
	state   watcherLifecycle
}

// newChangesWatcher builds a watcher around emit (nil emit drops events).
// lastSeq is seeded on Start, not here, so tests can seed the store first.
func newChangesWatcher(emit canvasapi.EmitFunc) *changesWatcher {
	return &changesWatcher{
		emit:      emit,
		pollEvery: changesWatcherPollInterval,
		debounce:  changesWatcherDebounce,
		notifyCh:  make(chan string, changesWatcherNotifyBuf),
		stopCh:    make(chan struct{}),
		doneCh:    make(chan struct{}),
	}
}

// Notify wakes the watcher immediately (non-blocking): hostipc calls this on
// POST /v1/notify/changes. boardID is a hint only; the flush always scans the
// global outbox tail so batched multi-board writes emit together.
func (w *changesWatcher) Notify(boardID string) {
	select {
	case w.notifyCh <- boardID:
	default:
	}
}

// Start seeds lastSeq at the current outbox tip (no historical replay) and
// launches the poll/debounce loop. It is a no-op when already started or
// after Stop.
func (w *changesWatcher) Start(ctx context.Context) {
	w.mu.Lock()
	if w.state != watcherNotStarted {
		w.mu.Unlock()
		return
	}
	w.state = watcherRunning
	if ctx == nil {
		ctx = context.Background()
	}
	if seq, err := canvasapi.LatestChangeSeq(); err == nil {
		w.lastSeq = seq
	}
	w.mu.Unlock()
	go w.run(ctx)
}

// Stop shuts the loop down and waits for it. It is safe to call more than
// once and before Start; doneCh is closed exactly once on every interleaving.
func (w *changesWatcher) Stop() {
	w.mu.Lock()
	switch w.state {
	case watcherNotStarted:
		w.state = watcherStopped
		close(w.stopCh)
		close(w.doneCh)
		w.mu.Unlock()
		return
	case watcherRunning:
		w.state = watcherStopping
		close(w.stopCh)
		w.mu.Unlock()
	case watcherStopping, watcherStopped:
		w.mu.Unlock()
	}
	<-w.doneCh
}

func (w *changesWatcher) run(ctx context.Context) {
	defer func() {
		w.mu.Lock()
		w.state = watcherStopped
		close(w.doneCh)
		w.mu.Unlock()
	}()
	ticker := time.NewTicker(w.pollEvery)
	defer ticker.Stop()
	var debounce *time.Timer
	var debounceCh <-chan time.Time
	arm := func() {
		w.mu.Lock()
		// Never re-arm while a flush is already scheduled: the pending
		// flush fetches everything since lastSeq, so re-arming only pushes
		// the batch window out (and, when the poll interval matches the
		// debounce, starves the flush forever).
		if w.armed {
			w.mu.Unlock()
			return
		}
		w.armed = true
		w.mu.Unlock()
		if debounce == nil {
			debounce = time.NewTimer(w.debounce)
		} else {
			if !debounce.Stop() {
				select {
				case <-debounce.C:
				default:
				}
			}
			debounce.Reset(w.debounce)
		}
		debounceCh = debounce.C
	}
	defer func() {
		if debounce != nil {
			debounce.Stop()
		}
	}()
	for {
		select {
		case <-w.stopCh:
			return
		case <-ctx.Done():
			return
		case <-w.notifyCh:
			arm()
		case <-ticker.C:
			if w.advanced(ctx) {
				arm()
			}
		case <-debounceCh:
			debounceCh = nil
			w.mu.Lock()
			w.armed = false
			w.mu.Unlock()
			if w.flush(ctx) {
				// Rows landed while the batch was building: schedule
				// another flush instead of waiting for the next wake.
				arm()
			}
		}
	}
}

// advanced reports whether the outbox tip moved past lastSeq (fallback poll
// for writers that bypassed hostipc).
func (w *changesWatcher) advanced(ctx context.Context) bool {
	seq, err := canvasapi.LatestChangeSeq()
	if err != nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return seq > w.lastSeq
}

// flush fetches every change since lastSeq, groups by board, emits one
// canvas-changed event per board, and advances lastSeq past the batch tip
// (even when emit is nil) so a slow consumer never replays rows. It reports
// whether fresh rows landed after the batch was read, in which case the
// caller schedules another flush instead of waiting for the next wake.
func (w *changesWatcher) flush(ctx context.Context) bool {
	w.mu.Lock()
	since := w.lastSeq
	w.mu.Unlock()
	changes, err := canvasapi.ListChangesSinceAll(since, changesWatcherFetchLimit)
	if err != nil || len(changes) == 0 {
		return w.advanced(ctx)
	}
	tip := since
	byBoard := map[string][]canvasapi.CanvasChange{}
	for _, c := range changes {
		if c.Seq > tip {
			tip = c.Seq
		}
		bid := strings.TrimSpace(c.BoardID)
		if bid == "" {
			continue
		}
		byBoard[bid] = append(byBoard[bid], c)
	}
	for boardID, rows := range byBoard {
		kindSet := map[string]bool{}
		var kinds []string
		var entityIDs []string
		var latest int64
		for _, c := range rows {
			if k := strings.TrimSpace(c.Entity); k != "" && !kindSet[k] {
				kindSet[k] = true
				kinds = append(kinds, k)
			}
			if id := strings.TrimSpace(c.EntityID); id != "" {
				entityIDs = append(entityIDs, id)
			}
			if c.Seq > latest {
				latest = c.Seq
			}
		}
		sort.Strings(kinds)
		if w.emit != nil {
			func() {
				defer func() { _ = recover() }()
				w.emit(canvasapi.CanvasEventBoardChanged, boardID, "", map[string]any{
					"board_id":   boardID,
					"latest_seq": latest,
					"kinds":      kinds,
					"entity_ids": entityIDs,
				})
			}()
		}
	}
	w.mu.Lock()
	if tip > w.lastSeq {
		w.lastSeq = tip
	}
	w.mu.Unlock()
	return w.advanced(ctx)
}

