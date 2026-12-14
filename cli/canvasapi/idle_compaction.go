package canvasapi

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// Idle compaction constants mirror t3code's IdleCompaction.ts: Claude Code's
// idle compaction defaults to a 200K context floor and starts two minutes
// before the prompt cache expires.
const (
	CompactionSuggestionMinTokens = 200_000
	IdleCompactionLead            = 2 * time.Minute
)

// IdleCompactionInput holds the session facts the pure idle-window decision
// needs.
type IdleCompactionInput struct {
	PromptCacheExpiresAt string
	Provider             string
	LastUserMessage      string
	LastContextTokens    int
	Archived             bool
	ActiveTurn           bool
	HasPendingPrompt     bool
	HasQueuedMessages    bool
	HasRunningDelegates  bool
}

// IdleCompactionWindow is the interval around prompt-cache expiry in which an
// idle Claude session should compact.
type IdleCompactionWindow struct {
	StartAt time.Time
	EndAt   time.Time
}

// ComputeIdleCompactionWindow decides when an idle Claude session should
// compact, or nil when it should not. Compacting after the prompt cache expires
// pays a full uncached re-read, so the window ends at expiry and starts two
// minutes earlier.
func ComputeIdleCompactionWindow(input IdleCompactionInput, now time.Time) *IdleCompactionWindow {
	if input.Archived || input.ActiveTurn || input.HasPendingPrompt ||
		input.HasQueuedMessages || input.HasRunningDelegates {
		return nil
	}
	if !isClaudeCompactionProvider(input.Provider) {
		return nil
	}
	if input.LastContextTokens < CompactionSuggestionMinTokens {
		return nil
	}
	msg := strings.ToLower(strings.TrimSpace(input.LastUserMessage))
	if msg == "/compact" || strings.HasPrefix(msg, "/compact ") {
		return nil
	}
	raw := strings.TrimSpace(input.PromptCacheExpiresAt)
	if raw == "" {
		return nil
	}
	expiresAt, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil
	}
	if !now.Before(expiresAt) {
		return nil
	}
	return &IdleCompactionWindow{
		StartAt: expiresAt.Add(-IdleCompactionLead),
		EndAt:   expiresAt,
	}
}

// isClaudeCompactionProvider reports whether provider names a Claude backend
// (the built-in driver or a named Claude instance).
func isClaudeCompactionProvider(provider string) bool {
	p := strings.ToLower(strings.TrimSpace(provider))
	return p == canvasstore.ACPProviderClaude ||
		strings.HasPrefix(p, canvasstore.ACPProviderClaude+":")
}

// IdleCompactionService arms per-session timers that compact an idle Claude
// session shortly before its prompt cache expires.
type IdleCompactionService struct {
	mu        sync.Mutex
	timers    map[string]context.CancelFunc
	timerSeq  map[string]uint64
	nextSeq   uint64
	rootCtx   context.Context
	cancel    context.CancelFunc
	compactFn func(sessionID string) error
	nowFn     func() time.Time
}

// NewIdleCompactionService constructs an idle compaction service. Start arms
// its lifetime context; the methods are also safe before Start.
func NewIdleCompactionService() *IdleCompactionService {
	return &IdleCompactionService{
		timers:   map[string]context.CancelFunc{},
		timerSeq: map[string]uint64{},
	}
}

// Start creates the service lifetime context. Timers derive from ctx and stop
// when it is cancelled.
func (s *IdleCompactionService) Start(ctx context.Context) {
	if s == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timers == nil {
		s.timers = map[string]context.CancelFunc{}
	}
	if s.timerSeq == nil {
		s.timerSeq = map[string]uint64{}
	}
	if s.cancel != nil {
		s.cancel()
	}
	for sid, cancel := range s.timers {
		if cancel != nil {
			cancel()
		}
		delete(s.timers, sid)
		delete(s.timerSeq, sid)
	}
	s.rootCtx, s.cancel = context.WithCancel(ctx)
}

// Stop cancels every pending timer and the service lifetime context.
func (s *IdleCompactionService) Stop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	cancel := s.cancel
	s.cancel = nil
	s.rootCtx = nil
	pending := make([]context.CancelFunc, 0, len(s.timers))
	for sid, c := range s.timers {
		if c != nil {
			pending = append(pending, c)
		}
		delete(s.timers, sid)
		delete(s.timerSeq, sid)
	}
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	for _, c := range pending {
		c()
	}
}

// Cancel cancels a session's pending idle compaction timer.
func (s *IdleCompactionService) Cancel(sessionID string) {
	if s == nil {
		return
	}
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return
	}
	s.mu.Lock()
	cancel := s.timers[sid]
	delete(s.timers, sid)
	delete(s.timerSeq, sid)
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *IdleCompactionService) currentTime() time.Time {
	if s != nil && s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

func (s *IdleCompactionService) compactSession(sessionID string) error {
	if s != nil && s.compactFn != nil {
		return s.compactFn(sessionID)
	}
	_, err := CompactChatWithOptions(sessionID, CompactChatOptions{
		AllowReplayFallback: false,
		Trigger:             "idle",
	})
	return err
}

// OnTurnCompleted evaluates the idle compaction window for a session whose
// turn just finished and schedules a timer when compaction should happen
// before the prompt cache expires. The timer re-validates fresh session state
// and guards before calling compact.
func (s *IdleCompactionService) OnTurnCompleted(
	ctx context.Context, sess ACPSession, lastUserMsg string,
) {
	if s == nil {
		return
	}
	sid := strings.TrimSpace(sess.ID)
	if sid == "" {
		return
	}
	ctx = nonNilContext(ctx)
	s.Cancel(sid)
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return
	}
	if canvasstore.ResolveIdleCompaction(cfg.ACP, sess.Provider) != canvasstore.IdleCompactionBeforeCacheExpires {
		return
	}
	input := s.idleCompactionInput(ctx, sess, lastUserMsg, false)
	now := s.currentTime()
	window := ComputeIdleCompactionWindow(input, now)
	if window == nil {
		return
	}
	s.schedule(sid, lastUserMsg, window, now)
}

// idleCompactionInput builds the pure window input from a session and the
// current store guards.
func (s *IdleCompactionService) idleCompactionInput(
	ctx context.Context, sess ACPSession, lastUserMsg string, checkActive bool,
) IdleCompactionInput {
	active := false
	if checkActive {
		active = GetActiveChatTurn(sess.ID).Active
	}
	return IdleCompactionInput{
		Archived:             strings.TrimSpace(sess.ArchivedAt) != "",
		Provider:             sess.Provider,
		LastContextTokens:    sess.LastContextTokens,
		LastUserMessage:      lastUserMsg,
		ActiveTurn:           active,
		HasPendingPrompt:     len(ListForwardedPrompts(sess.BoardID, sess.ID)) > 0,
		HasQueuedMessages:    sessionHasQueuedMessages(ctx, sess.ID),
		HasRunningDelegates:  sessionHasRunningDelegates(ctx, sess.ID),
		PromptCacheExpiresAt: sess.PromptCacheExpiresAt,
	}
}

func sessionHasQueuedMessages(ctx context.Context, sessionID string) bool {
	items, err := canvasstore.ListChatQueue(ctx, sessionID)
	if err != nil {
		log.Printf("canvasapi: idle compaction queued-message check for session %s: %v", sessionID, err)
		return true
	}
	return len(items) > 0
}

func sessionHasRunningDelegates(ctx context.Context, sessionID string) bool {
	tasks, err := canvasstore.ListDelegatedTasksByParent(ctx, sessionID)
	if err != nil {
		log.Printf("canvasapi: idle compaction delegate check for session %s: %v", sessionID, err)
		return true
	}
	for _, task := range tasks {
		if strings.EqualFold(strings.TrimSpace(task.Status), canvasstore.DelegatedStatusRunning) {
			return true
		}
	}
	return false
}

func (s *IdleCompactionService) schedule(
	sid, lastUserMsg string, window *IdleCompactionWindow, now time.Time,
) {
	delay := window.StartAt.Sub(now)
	if delay < 0 {
		delay = 0
	}
	s.mu.Lock()
	if s.timers == nil {
		s.timers = map[string]context.CancelFunc{}
	}
	if s.timerSeq == nil {
		s.timerSeq = map[string]uint64{}
	}
	base := s.rootCtx
	if base == nil {
		base = context.Background()
	}
	timerCtx, cancel := context.WithCancel(base)
	s.nextSeq++
	seq := s.nextSeq
	s.timerSeq[sid] = seq
	s.timers[sid] = cancel
	s.mu.Unlock()

	go s.waitAndCompact(timerCtx, cancel, sid, lastUserMsg, seq, delay)
}

func (s *IdleCompactionService) waitAndCompact(
	timerCtx context.Context,
	cancel context.CancelFunc,
	sid, lastUserMsg string,
	seq uint64,
	delay time.Duration,
) {
	defer cancel()
	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timerCtx.Done():
			return
		case <-timer.C:
		}
	} else {
		select {
		case <-timerCtx.Done():
			return
		default:
		}
	}

	s.mu.Lock()
	cur, ok := s.timerSeq[sid]
	if !ok || cur != seq {
		s.mu.Unlock()
		return
	}
	delete(s.timers, sid)
	delete(s.timerSeq, sid)
	s.mu.Unlock()
	if timerCtx.Err() != nil {
		return
	}
	s.revalidateAndCompact(timerCtx, sid, lastUserMsg)
}

// revalidateAndCompact reloads fresh session/config/guards after the wait and
// compacts only when the idle window still applies.
func (s *IdleCompactionService) revalidateAndCompact(
	ctx context.Context, sid, lastUserMsg string,
) {
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return
	}
	fresh, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return
	}
	if canvasstore.ResolveIdleCompaction(cfg.ACP, fresh.Provider) != canvasstore.IdleCompactionBeforeCacheExpires {
		return
	}
	// OnTurnCompleted fires inside finalizeChatTurn before the turn's deferred
	// cleanup releases the active-turn slot. Give that cleanup a brief chance
	// to finish before treating an active turn as a real guard.
	for attempt := 0; attempt < 10 && GetActiveChatTurn(sid).Active; attempt++ {
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
	input := s.idleCompactionInput(ctx, fresh, lastUserMsg, true)
	now := s.currentTime()
	if ComputeIdleCompactionWindow(input, now) == nil {
		return
	}
	if ctx.Err() != nil {
		return
	}
	_ = s.compactSession(sid)
}
