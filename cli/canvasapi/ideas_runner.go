package canvasapi

import (
	"context"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

const (
	ideaFirstRetryDelay  = time.Minute
	ideaMaxRetryDelay    = 5 * time.Minute
	ideaRunnerRetryWait  = 5 * time.Second
	ideaPendingLookahead = 24 * time.Hour
	// ideaIdleWait is the calm fallback timer while waiting for a wake signal.
	ideaIdleWait = 24 * time.Hour
)

// IdeasClock is the time source and wake timer of the ideas background runner.
type IdeasClock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

type systemIdeasClock struct{}

func (systemIdeasClock) Now() time.Time { return time.Now() }

func (systemIdeasClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// IdeasRunnerDeps are the injected dependencies and hooks of the runner.
type IdeasRunnerDeps struct {
	// Clock supplies the current time and wake timers. Nil uses the system clock.
	Clock IdeasClock
	// Prompt runs one restricted AI call. Nil uses runIdeaPrompt.
	Prompt func(ctx context.Context, provider, model, prompt string) (string, error)
	// OnChanged runs after the runner stored a change; it emits ideas:changed.
	OnChanged func()
}

// IdeasRunner enriches ideas in the background. It runs one call at a time,
// only after a quiet pause, only while AI is on and the notice was seen, and
// only while the provider is available and the daily limit is not reached.
type IdeasRunner struct {
	deps       IdeasRunnerDeps
	clock      IdeasClock
	activityCh chan struct{}
	wakeCh     chan struct{}
	failures   map[string]int
	retryAt    map[string]time.Time

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}

	// Loop-owned state, touched only by the runner goroutine.
	lastActivity time.Time
	localDue     bool
	backoffUntil time.Time
	runFailures  int
}

// NewIdeasRunner builds a stopped runner with the given dependencies.
func NewIdeasRunner(deps IdeasRunnerDeps) *IdeasRunner {
	if deps.Clock == nil {
		deps.Clock = systemIdeasClock{}
	}
	if deps.Prompt == nil {
		deps.Prompt = runIdeaPrompt
	}
	return &IdeasRunner{
		deps:       deps,
		clock:      deps.Clock,
		activityCh: make(chan struct{}, 1),
		wakeCh:     make(chan struct{}, 1),
		failures:   map[string]int{},
		retryAt:    map[string]time.Time{},
	}
}

// The facade wakes the current runner on sheet saves and settings changes.
var ideasRunnerHolder struct {
	mu     sync.Mutex
	runner *IdeasRunner
}

// SetIdeasRunner makes r the runner the facade wakes. Nil disables waking.
func SetIdeasRunner(r *IdeasRunner) {
	ideasRunnerHolder.mu.Lock()
	ideasRunnerHolder.runner = r
	ideasRunnerHolder.mu.Unlock()
}

func currentIdeasRunner() *IdeasRunner {
	ideasRunnerHolder.mu.Lock()
	defer ideasRunnerHolder.mu.Unlock()
	return ideasRunnerHolder.runner
}

func ideasActivity() {
	if r := currentIdeasRunner(); r != nil {
		r.Activity()
	}
}

func ideasWake() {
	if r := currentIdeasRunner(); r != nil {
		r.wake()
	}
}

// Start runs the background loop until Stop or until ctx is cancelled. Calling
// Start on a running runner is a no-op.
func (r *IdeasRunner) Start(ctx context.Context) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done != nil {
		return
	}
	runCtx, cancel := context.WithCancel(nonNilContext(ctx))
	done := make(chan struct{})
	r.cancel = cancel
	r.done = done
	go r.loop(runCtx, done)
}

// Stop cancels a running call and waits until the runner goroutine has ended.
// Restarting after Stop is not supported.
func (r *IdeasRunner) Stop() {
	r.mu.Lock()
	cancel, done := r.cancel, r.done
	r.mu.Unlock()
	if cancel == nil || done == nil {
		return
	}
	cancel()
	<-done
	r.mu.Lock()
	if r.done == done {
		r.cancel = nil
		r.done = nil
	}
	r.mu.Unlock()
}

// Activity records a sheet save: it restarts the local-tag and AI quiet timers.
func (r *IdeasRunner) Activity() { r.signal(r.activityCh) }

func (r *IdeasRunner) wake() { r.signal(r.wakeCh) }

func (r *IdeasRunner) signal(ch chan struct{}) {
	r.mu.Lock()
	running := r.done != nil
	r.mu.Unlock()
	if !running {
		return
	}
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (r *IdeasRunner) loop(ctx context.Context, done chan struct{}) {
	defer close(done)
	r.localDue = true
	r.lastActivity = time.Time{}
	if !r.prepare(ctx) {
		return
	}
	for {
		if ctx.Err() != nil {
			return
		}
		now := r.clock.Now()
		r.drain(now)
		wait, worked := r.work(ctx, now)
		if ctx.Err() != nil {
			return
		}
		if worked {
			continue
		}
		if r.wait(ctx, wait) == ideaWakeCancel {
			return
		}
	}
}

// prepare resets failed ideas and purges deleted ones once at start.
func (r *IdeasRunner) prepare(ctx context.Context) bool {
	for {
		err := canvasstore.ResetFailedIdeas(ctx)
		if err == nil {
			_, err = canvasstore.PurgeDeletedIdeas(ctx, r.clock.Now().Add(-ideas.PurgeAfter))
		}
		if err == nil {
			return true
		}
		if ctx.Err() != nil {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-r.clock.After(ideaRunnerRetryWait):
		}
	}
}

func (r *IdeasRunner) drain(now time.Time) {
	gotActivity := false
	for {
		select {
		case <-r.activityCh:
			gotActivity = true
			continue
		default:
		}
		break
	}
	if gotActivity {
		r.lastActivity = now
		r.localDue = true
	}
	select {
	case <-r.wakeCh:
	default:
	}
}

type ideaWakeKind int

const (
	ideaWakeCancel ideaWakeKind = iota
	ideaWakeTimer
	ideaWakeActivity
	ideaWakeSettings
)

// wait blocks until the delay elapses or a wake signal arrives. An activity
// wake restarts the quiet timers right here; the loop must not lose it.
func (r *IdeasRunner) wait(ctx context.Context, delay time.Duration) ideaWakeKind {
	if delay < 0 {
		delay = ideaIdleWait
	}
	if delay <= 0 {
		delay = time.Millisecond
	}
	select {
	case <-ctx.Done():
		return ideaWakeCancel
	case <-r.activityCh:
		r.lastActivity = r.clock.Now()
		r.localDue = true
		return ideaWakeActivity
	case <-r.wakeCh:
		return ideaWakeSettings
	case <-r.clock.After(delay):
		return ideaWakeTimer
	}
}

// work performs everything due now and returns how long to wait before the
// next check (-1 waits for a wake signal) and whether it did anything.
func (r *IdeasRunner) work(ctx context.Context, now time.Time) (time.Duration, bool) {
	settings, err := canvasstore.GetIdeaSettings(ctx)
	if err != nil {
		return ideaRunnerRetryWait, false
	}
	pendingDue, err := canvasstore.PendingIdeas(ctx, now, 0)
	if err != nil {
		return ideaRunnerRetryWait, false
	}
	localChanged, wait, localProceed := r.localPass(ctx, now, pendingDue)
	if !localProceed {
		return wait, false
	}
	if localChanged {
		pendingDue, err = canvasstore.PendingIdeas(ctx, now, 0)
		if err != nil {
			return ideaRunnerRetryWait, false
		}
	}
	if len(pendingDue) == 0 {
		return r.idleWait(ctx, now)
	}
	return r.aiStep(ctx, now, settings, pendingDue)
}

// localPass applies known tags after LocalTagQuiet. It returns whether tags
// changed, a wait to schedule when not yet due, and whether work may continue.
func (r *IdeasRunner) localPass(
	ctx context.Context, now time.Time, pending []ideas.Idea,
) (changed bool, wait time.Duration, proceed bool) {
	if !r.localDue {
		return false, 0, true
	}
	if len(pending) == 0 {
		r.localDue = false
		return false, 0, true
	}
	if delay := ideaQuietRemaining(now, r.lastActivity, ideas.LocalTagQuiet); delay > 0 {
		return false, delay, false
	}
	changed, err := r.applyLocalTags(ctx, pending)
	if err != nil {
		return false, ideaRunnerRetryWait, false
	}
	r.localDue = false
	if changed {
		r.notifyChanged()
	}
	return changed, 0, true
}

func (r *IdeasRunner) applyLocalTags(ctx context.Context, pending []ideas.Idea) (bool, error) {
	all, err := canvasstore.AIContextIdeas(ctx)
	if err != nil {
		return false, err
	}
	known := ideaKnownTags(all)
	if len(known) == 0 {
		return false, nil
	}
	touched := map[string]bool{}
	for _, idea := range pending {
		if idea.Private {
			continue
		}
		matched := ideas.MatchKnownTags(idea.Body, known)
		if len(matched) == 0 || ideaHasTags(idea.Tags, matched) {
			continue
		}
		if err := canvasstore.AddLocalIdeaTags(ctx, idea.ID, idea.Revision, matched); err != nil {
			return false, err
		}
		touched[idea.ID] = true
	}
	if len(touched) == 0 {
		return false, nil
	}
	after, err := canvasstore.AIContextIdeas(ctx)
	if err != nil {
		return false, err
	}
	return localTagsAdded(all, after, touched), nil
}

// idleWait keeps pending work that is waiting for a stored retry time on a
// timer; it never polls in a tight loop.
func (r *IdeasRunner) idleWait(ctx context.Context, now time.Time) (time.Duration, bool) {
	pending, err := canvasstore.PendingIdeas(ctx, now.Add(ideaPendingLookahead), 0)
	if err != nil {
		return ideaRunnerRetryWait, false
	}
	if len(pending) == 0 {
		r.retryAt = map[string]time.Time{}
		return -1, false
	}
	pendingIDs := make(map[string]bool, len(pending))
	for _, idea := range pending {
		pendingIDs[idea.ID] = true
	}
	wait := time.Duration(-1)
	for id, at := range r.retryAt {
		if !pendingIDs[id] {
			delete(r.retryAt, id)
			continue
		}
		if !at.After(now) {
			delete(r.retryAt, id)
			continue
		}
		if delay := at.Sub(now); wait < 0 || delay < wait {
			wait = delay
		}
	}
	if delay := r.backoffRemaining(now); delay > 0 && (wait < 0 || delay < wait) {
		wait = delay
	}
	if wait < 0 {
		return ideaMaxRetryDelay, false
	}
	return wait, false
}

func (r *IdeasRunner) aiStep(
	ctx context.Context, now time.Time, settings ideas.Settings, pendingDue []ideas.Idea,
) (time.Duration, bool) {
	if delay := ideaQuietRemaining(now, r.lastActivity, ideas.AIQuiet); delay > 0 {
		return delay, false
	}
	runsToday, err := canvasstore.CountIdeaAIRuns(ctx, ideaSinceLocalMidnight(now))
	if err != nil {
		return ideaRunnerRetryWait, false
	}
	if !settings.AIEnabled || !settings.NoticeSeen {
		return -1, false // saving the settings wakes the runner
	}
	provider, model, providerReason := resolveIdeaAI(ctx, settings)
	if providerReason != "" {
		// The provider may be installed or signed in at any time, without a signal.
		return ideaMaxRetryDelay, false
	}
	if runsToday >= settings.DailyLimit {
		return ideaMidnightWait(now), false
	}
	if delay := r.backoffRemaining(now); delay > 0 {
		return delay, false
	}
	if err := r.runAIBatch(ctx, now, pendingDue, provider, model); err != nil {
		if ctx.Err() != nil {
			return -1, true
		}
		return ideaRunnerRetryWait, false
	}
	return 0, true
}

func (r *IdeasRunner) runAIBatch(
	ctx context.Context, now time.Time, pending []ideas.Idea, provider, model string,
) error {
	eligible, ineligible := ideaSplitBatch(pending)
	if err := r.finishIneligible(ctx, ineligible); err != nil {
		return err
	}
	batch := ideaBatchLimit(eligible)
	if len(batch) == 0 {
		return nil
	}
	fresh, err := freshIdeaBatch(ctx, r.clock.Now(), batch)
	if err != nil {
		return err
	}
	if len(fresh) == 0 {
		return nil
	}
	all, err := canvasstore.AIContextIdeas(ctx)
	if err != nil {
		return err
	}
	links, err := canvasstore.AILinks(ctx)
	if err != nil {
		return err
	}
	input := ideaPromptInput(fresh, all, links)
	prompt := ideas.BuildPrompt(input)
	return r.callPrompt(ctx, fresh, input, prompt, provider, model)
}

func (r *IdeasRunner) finishIneligible(ctx context.Context, ineligible []ideas.Idea) error {
	if len(ineligible) == 0 {
		return nil
	}
	enrichments := make([]ideas.Enrichment, 0, len(ineligible))
	for _, idea := range ineligible {
		enrichments = append(enrichments, ideaIneligibleEnrichment(idea))
	}
	applied, err := canvasstore.ApplyIdeaEnrichments(ctx, enrichments)
	if err != nil {
		return err
	}
	for _, id := range applied {
		delete(r.failures, id)
		delete(r.retryAt, id)
	}
	if len(applied) > 0 {
		r.notifyChanged()
	}
	return nil
}

func (r *IdeasRunner) callPrompt(
	ctx context.Context, batch []ideas.Idea, input ideas.PromptInput,
	prompt, provider, model string,
) error {
	started := r.clock.Now()
	answer, callErr := r.deps.Prompt(ctx, provider, model, prompt)
	if callErr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return r.recordCallFailure(ctx, batch, started, ideaFailureReason(callErr))
	}
	enrichments, parseErr := ideas.ParseAnswer(answer, input)
	if parseErr != nil {
		return r.recordCallFailure(ctx, batch, started, ideaReasonUnreadable)
	}
	for i := range enrichments {
		enrichments[i].Provider, enrichments[i].Model = provider, model
	}
	accepted, applyErr := canvasstore.ApplyIdeaEnrichments(ctx, enrichments)
	if applyErr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return r.recordCallFailure(ctx, batch, started, ideaReasonSaveFailed)
	}
	return r.finishAnswer(ctx, batch, enrichments, accepted, started)
}

func (r *IdeasRunner) recordCallFailure(
	ctx context.Context, batch []ideas.Idea, started time.Time, reason string,
) error {
	ids := make([]string, 0, len(batch))
	attempt := r.runFailures
	for _, idea := range batch {
		ids = append(ids, idea.ID)
		if r.failures[idea.ID] > attempt {
			attempt = r.failures[idea.ID]
		}
	}
	nextAt := r.clock.Now().Add(ideaBackoffDelay(attempt))
	if err := canvasstore.MarkIdeaAIFailure(ctx, ids, nextAt); err != nil {
		return err
	}
	for _, id := range ids {
		r.failures[id]++
		r.retryAt[id] = nextAt
	}
	r.runFailures++
	r.backoffUntil = nextAt
	return canvasstore.RecordIdeaAIRun(ctx, started, len(batch), reason)
}

func (r *IdeasRunner) finishAnswer(
	ctx context.Context, batch []ideas.Idea, enrichments []ideas.Enrichment,
	accepted []string, started time.Time,
) error {
	r.runFailures = 0
	r.backoffUntil = time.Time{}
	answered := make(map[string]bool, len(enrichments))
	for _, e := range enrichments {
		answered[e.IdeaID] = true
	}
	unanswered := make([]string, 0, len(batch))
	for _, idea := range batch {
		if answered[idea.ID] {
			delete(r.failures, idea.ID)
			delete(r.retryAt, idea.ID)
			continue
		}
		unanswered = append(unanswered, idea.ID)
	}
	if len(unanswered) > 0 {
		if err := r.markUnanswered(ctx, unanswered); err != nil {
			return err
		}
	}
	if err := canvasstore.RecordIdeaAIRun(ctx, started, len(batch), ""); err != nil {
		return err
	}
	if len(accepted) > 0 {
		r.notifyChanged()
	}
	return nil
}

// markUnanswered counts a missing answer as a failed attempt so an idea the AI
// keeps skipping is not retried forever. A stale answer is not unanswered.
func (r *IdeasRunner) markUnanswered(ctx context.Context, ids []string) error {
	attempt := 0
	for _, id := range ids {
		if r.failures[id] > attempt {
			attempt = r.failures[id]
		}
	}
	nextAt := r.clock.Now().Add(ideaBackoffDelay(attempt))
	if err := canvasstore.MarkIdeaAIFailure(ctx, ids, nextAt); err != nil {
		return err
	}
	for _, id := range ids {
		r.failures[id]++
		r.retryAt[id] = nextAt
	}
	return nil
}

func (r *IdeasRunner) notifyChanged() {
	if r.deps.OnChanged != nil {
		r.deps.OnChanged()
	}
}

func (r *IdeasRunner) backoffRemaining(now time.Time) time.Duration {
	if r.backoffUntil.IsZero() || !now.Before(r.backoffUntil) {
		return 0
	}
	return r.backoffUntil.Sub(now)
}

func ideaQuietRemaining(now, lastActivity time.Time, quiet time.Duration) time.Duration {
	due := lastActivity.Add(quiet)
	if !now.Before(due) {
		return 0
	}
	return due.Sub(now)
}

func ideaBackoffDelay(attempt int) time.Duration {
	if attempt <= 0 {
		return ideaFirstRetryDelay
	}
	return ideaMaxRetryDelay
}

func ideaMidnightWait(now time.Time) time.Duration {
	wait := ideaNextLocalMidnight(now).Sub(now)
	if wait <= 0 {
		return time.Second
	}
	return wait
}
