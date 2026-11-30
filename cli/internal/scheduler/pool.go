package scheduler

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// Parallel-capable queue kinds (docs/CANVAS.md §5.3): thread, discuss,
// improve and drop-triage run concurrently; build/verify are sequential.
func IsParallelKind(kind string) bool {
	k, err := canvasstore.NormalizeQueueKind(kind)
	if err != nil {
		return false
	}
	switch k {
	case canvasstore.QueueKindThread,
		canvasstore.QueueKindDiscuss,
		canvasstore.QueueKindImprove,
		canvasstore.QueueKindDropTriage:
		return true
	default:
		return false
	}
}

// IsSequentialKind reports whether kind belongs on the strict FIFO lane.
func IsSequentialKind(kind string) bool {
	k, err := canvasstore.NormalizeQueueKind(kind)
	if err != nil {
		return false
	}
	return k == canvasstore.QueueKindBuild || k == canvasstore.QueueKindVerify
}

// ParallelPool is a bounded worker pool for read-only / discuss-style jobs.
// Configure concurrency via NewParallelPool; Submit rejects build/verify
// kinds so sequential work can never slip onto the parallel lane.
type ParallelPool struct {
	concurrency int
	sem         chan struct{}
	wg          sync.WaitGroup
	mu          sync.Mutex
	errs        []error
	cur         int
	maxSeen     int
}

// NewParallelPool builds a pool with n concurrent slots (n <= 0 => 4).
func NewParallelPool(concurrency int) *ParallelPool {
	if concurrency <= 0 {
		concurrency = 4
	}
	return &ParallelPool{
		concurrency: concurrency,
		sem:         make(chan struct{}, concurrency),
	}
}

// Concurrency returns the configured slot count.
func (p *ParallelPool) Concurrency() int { return p.concurrency }

// MaxSeen returns the peak concurrent executions observed so far.
func (p *ParallelPool) MaxSeen() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.maxSeen
}

// Errors returns a copy of the job errors collected so far.
func (p *ParallelPool) Errors() []error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]error(nil), p.errs...)
}

// Submit enqueues one parallel job. kind must be thread|discuss|improve|
// drop-triage; build|verify are rejected. fn runs on a pooled goroutine.
func (p *ParallelPool) Submit(ctx context.Context, kind string, fn func(ctx context.Context) error) error {
	if !IsParallelKind(kind) {
		return fmt.Errorf("fabrik: kind %q is not parallel-capable (want thread|discuss|improve|drop-triage)", strings.TrimSpace(kind))
	}
	if fn == nil {
		return fmt.Errorf("fabrik: job func is required")
	}
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		select {
		case <-ctx.Done():
			p.mu.Lock()
			p.errs = append(p.errs, ctx.Err())
			p.mu.Unlock()
			return
		case p.sem <- struct{}{}:
		}
		p.mu.Lock()
		p.cur++
		if p.cur > p.maxSeen {
			p.maxSeen = p.cur
		}
		p.mu.Unlock()
		defer func() {
			<-p.sem
			p.mu.Lock()
			p.cur--
			p.mu.Unlock()
		}()
		if err := fn(ctx); err != nil {
			p.mu.Lock()
			p.errs = append(p.errs, err)
			p.mu.Unlock()
		}
	}()
	return nil
}

// Wait blocks until all submitted jobs finish and returns the collected
// errors (nil slice when clean).
func (p *ParallelPool) Wait() []error {
	p.wg.Wait()
	return p.Errors()
}
