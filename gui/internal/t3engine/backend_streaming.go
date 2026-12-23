package t3engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

const (
	maxActiveTurnEvents      = 500
	subscriptionReadyTimeout = 10 * time.Second
	subscriptionDrainTimeout = 2 * time.Second
)

var errTurnStreamDone = errors.New("t3engine: turn stream terminal")

// activeTurn holds a live or most-recently-completed turn's buffered events so
// a remounting UI can reconcile streamed activity.
type activeTurn struct {
	threadID  string
	turnID    string
	boardID   string
	repoPath  string
	title     string
	provider  string
	startedAt time.Time

	mu          sync.Mutex
	cancel      context.CancelFunc
	interrupted bool
	done        bool
	runID       string
	lastIndex   int
	events      []canvasapi.PatchEvent
	replyOrder  []string
	replyText   map[string]string
}

func newActiveTurn(
	threadID, turnID, boardID, repoPath, title, provider string,
) *activeTurn {
	return &activeTurn{
		threadID:  threadID,
		turnID:    turnID,
		boardID:   boardID,
		repoPath:  repoPath,
		title:     title,
		provider:  provider,
		startedAt: time.Now().UTC(),
		lastIndex: -1,
		replyText: map[string]string{},
	}
}

func (t *activeTurn) emitPatch(ev canvasapi.PatchEvent) int {
	t.mu.Lock()
	idx := t.lastIndex + 1
	t.lastIndex = idx
	if len(t.events) < maxActiveTurnEvents {
		t.events = append(t.events, ev)
	}
	t.mu.Unlock()
	return idx
}

func (t *activeTurn) setReply(id, text string) {
	if strings.TrimSpace(id) == "" {
		id = "assistant"
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.replyText[id]; !ok {
		t.replyOrder = append(t.replyOrder, id)
	}
	t.replyText[id] = text
}

func (t *activeTurn) replies() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]string, 0, len(t.replyOrder))
	for _, id := range t.replyOrder {
		if text := strings.TrimSpace(t.replyText[id]); text != "" {
			out = append(out, t.replyText[id])
		}
	}
	return out
}

func (t *activeTurn) eventsCopy() []canvasapi.PatchEvent {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]canvasapi.PatchEvent(nil), t.events...)
}

func (t *activeTurn) patchCount() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.events)
}

func (b *Backend) emitPatch(turn *activeTurn, ev canvasapi.PatchEvent) int {
	idx := turn.emitPatch(ev)
	b.emit(EventChatPatch, ChatPatchEvent{
		SessionID: turn.threadID,
		TurnID:    turn.turnID,
		BoardID:   turn.boardID,
		RepoPath:  turn.repoPath,
		Title:     turn.title,
		Event:     ev,
		Index:     idx,
	})
	return idx
}

func (b *Backend) finishTurn(threadID string, turn *activeTurn) {
	turn.mu.Lock()
	turn.done = true
	turn.cancel = nil
	turn.mu.Unlock()
	b.turnsMu.Lock()
	if b.activeTurns[threadID] == turn {
		delete(b.activeTurns, threadID)
	}
	b.lastTurns[threadID] = turn
	b.turnsMu.Unlock()
}

func (b *Backend) cancelAllActiveTurns() {
	b.turnsMu.Lock()
	turns := make([]*activeTurn, 0, len(b.activeTurns))
	for _, t := range b.activeTurns {
		turns = append(turns, t)
	}
	b.turnsMu.Unlock()
	for _, t := range turns {
		t.mu.Lock()
		cancel := t.cancel
		t.mu.Unlock()
		if cancel != nil {
			cancel()
		}
	}
}

func (b *Backend) markTurnInterrupted(threadID string) {
	b.turnsMu.Lock()
	turn := b.activeTurns[threadID]
	b.turnsMu.Unlock()
	if turn == nil {
		return
	}
	turn.mu.Lock()
	turn.interrupted = true
	cancel := turn.cancel
	turn.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (b *Backend) waitSubDone(subDone <-chan error) {
	select {
	case err := <-subDone:
		_ = err
	case <-time.After(subscriptionDrainTimeout):
	}
}

// ActiveTurn returns the live or last completed turn snapshot for threadID.
func (b *Backend) ActiveTurn(threadID string) canvasapi.ActiveChatTurn {
	tid := strings.TrimSpace(threadID)
	b.turnsMu.Lock()
	turn := b.activeTurns[tid]
	if turn == nil {
		turn = b.lastTurns[tid]
	}
	b.turnsMu.Unlock()
	if turn == nil {
		return canvasapi.ActiveChatTurn{Events: []canvasapi.PatchEvent{}}
	}
	turn.mu.Lock()
	defer turn.mu.Unlock()
	events := append([]canvasapi.PatchEvent{}, turn.events...)
	started := ""
	if !turn.startedAt.IsZero() {
		started = turn.startedAt.Format(time.RFC3339Nano)
	}
	return canvasapi.ActiveChatTurn{
		TurnID:    turn.turnID,
		StartedAt: started,
		Events:    events,
		LastIndex: turn.lastIndex,
		Active:    !turn.done,
	}
}

// ListActiveSessions lists sessions with an in-flight turn, oldest first.
func (b *Backend) ListActiveSessions() []ActiveSession {
	b.turnsMu.Lock()
	turns := make([]*activeTurn, 0, len(b.activeTurns))
	for _, turn := range b.activeTurns {
		turns = append(turns, turn)
	}
	b.turnsMu.Unlock()
	out := make([]ActiveSession, 0, len(turns))
	for _, turn := range turns {
		turn.mu.Lock()
		done := turn.done
		turn.mu.Unlock()
		if done {
			continue
		}
		out = append(out, ActiveSession{
			SessionID: turn.threadID,
			BoardID:   turn.boardID,
			RepoPath:  turn.repoPath,
			Title:     turn.title,
			Provider:  turn.provider,
			StartedAt: turn.startedAt,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].StartedAt.Before(out[j].StartedAt)
		}
		return out[i].SessionID < out[j].SessionID
	})
	return out
}

type turnStreamState struct {
	mu                 sync.Mutex
	terminal           string
	termCh             chan struct{}
	termOnce           sync.Once
	readyCh            chan struct{}
	readyOnce          sync.Once
	lastText           map[string]string
	lastRuntime        map[string]string
	textAccum          map[string]string
	msgID              string
	initialActiveRunID string
}

func newTurnStreamState(msgID string) *turnStreamState {
	return &turnStreamState{
		termCh:      make(chan struct{}),
		readyCh:     make(chan struct{}),
		lastText:    map[string]string{},
		lastRuntime: map[string]string{},
		textAccum:   map[string]string{},
		msgID:       msgID,
	}
}

func (s *turnStreamState) markReady() {
	s.readyOnce.Do(func() { close(s.readyCh) })
}

func (s *turnStreamState) setTerminal(status string) {
	s.mu.Lock()
	if s.terminal == "" {
		s.terminal = status
	}
	s.mu.Unlock()
	s.termOnce.Do(func() { close(s.termCh) })
}

func (s *turnStreamState) terminalStatus() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.terminal
}

func (s *turnStreamState) emitTurnItem(
	b *Backend,
	turn *activeTurn,
	item ProjectionTurnItem,
) {
	events := MapTurnItemToPatchEvents(item)
	id := mapFirstNonEmpty(item.ID, item.MessageID)
	for _, ev := range events {
		if ev.Kind == "text" || ev.Kind == "thinking" {
			key := ev.Kind + ":" + id
			sig := ev.Status + "\x00" + ev.Reply + "\x00" + ev.Detail
			s.mu.Lock()
			if s.lastText[key] == sig {
				s.mu.Unlock()
				continue
			}
			s.lastText[key] = sig
			s.mu.Unlock()
		}
		b.emitPatch(turn, ev)
	}
	if strings.EqualFold(strings.TrimSpace(item.Type), "assistant_message") {
		if id == "" {
			id = "assistant"
		}
		streaming := item.Streaming != nil && *item.Streaming
		if strings.TrimSpace(item.Text) != "" || !streaming {
			turn.setReply(id, item.Text)
		}
	}
}

func (s *turnStreamState) handleTextDelta(b *Backend, turn *activeTurn, item ThreadStreamItem) {
	if item.Chunk == "" && (item.Done == nil || !*item.Done) {
		return
	}
	target := strings.TrimSpace(item.Target)
	id := mapFirstNonEmpty(item.ID, item.MirrorItemID)
	key := target + ":" + id
	s.mu.Lock()
	accum := s.textAccum[key] + item.Chunk
	s.textAccum[key] = accum
	status := "running"
	if item.Done != nil && *item.Done {
		status = "completed"
	}
	sig := status + "\x00" + accum
	dk := "delta:" + key
	if s.lastText[dk] == sig {
		s.mu.Unlock()
		return
	}
	s.lastText[dk] = sig
	s.mu.Unlock()

	ev := canvasapi.PatchEvent{
		Kind:   "text",
		Status: status,
		Reply:  accum,
		TS:     parseRFC3339Millis(mapFirstNonEmpty(item.UpdatedAt, item.OccurredAt)),
	}
	if target == "plan" {
		ev.Tool = "proposed_plan"
	}
	b.emitPatch(turn, ev)
	if id != "" && target != "plan" {
		turn.setReply(id, accum)
	}
}

func (s *turnStreamState) handleConversationMessage(
	b *Backend,
	turn *activeTurn,
	msg ConversationMessage,
) {
	if !strings.EqualFold(strings.TrimSpace(msg.Role), "assistant") {
		return
	}
	streaming := msg.Streaming
	item := ProjectionTurnItem{
		ID:        msg.ID,
		ThreadID:  msg.ThreadID,
		Type:      "assistant_message",
		Text:      msg.Text,
		Streaming: &streaming,
		StartedAt: msg.CreatedAt,
		UpdatedAt: mapFirstNonEmpty(msg.UpdatedAt, msg.CreatedAt),
	}
	if streaming {
		item.Status = "running"
	} else {
		item.Status = "completed"
	}
	s.emitTurnItem(b, turn, item)
}

func (s *turnStreamState) handleRuntimeRequest(
	b *Backend,
	turn *activeTurn,
	req RuntimeRequest,
) {
	if strings.TrimSpace(req.ID) == "" {
		return
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status != "" && status != "pending" {
		return
	}
	sig := strings.ToLower(strings.TrimSpace(req.Kind)) + "\x00" + status
	s.mu.Lock()
	if s.lastRuntime[req.ID] == sig {
		s.mu.Unlock()
		return
	}
	s.lastRuntime[req.ID] = sig
	s.mu.Unlock()
	typ := "approval_request"
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if strings.Contains(kind, "user_input") || strings.Contains(kind, "question") {
		typ = "user_input_request"
	}
	item := ProjectionTurnItem{
		ID:          req.ID,
		ThreadID:    turn.threadID,
		Type:        typ,
		RequestID:   req.ID,
		RequestKind: req.Kind,
		Status:      req.Status,
	}
	s.emitTurnItem(b, turn, item)
}

// Run reached a terminal status: signal the waiting SendStream and stop the
// subscription loop.
func (s *turnStreamState) markTerminal(status string) error {
	s.setTerminal(strings.ToLower(strings.TrimSpace(status)))
	return errTurnStreamDone
}

func (s *turnStreamState) handleRun(turn *activeTurn, run ProjectionRun) error {
	id := strings.TrimSpace(run.ID)
	userMsgID := strings.TrimSpace(run.UserMessageID)
	s.mu.Lock()
	initialActiveRunID := s.initialActiveRunID
	s.mu.Unlock()
	switch {
	case s.msgID != "" && userMsgID != "" && userMsgID == s.msgID:
		if id != "" {
			turn.mu.Lock()
			turn.runID = id
			turn.mu.Unlock()
		}
	case s.msgID != "" && userMsgID != "" && userMsgID != s.msgID:
		// Ignore transitions for runs belonging to a different user message.
		return nil
	case initialActiveRunID != "" && id == initialActiveRunID:
		// Ignore terminal transitions for the run that was already active
		// before our message was dispatched.
		return nil
	case id != "" && userMsgID == "":
		// Backward compatibility when the server omits userMessageId.
		turn.mu.Lock()
		turn.runID = id
		turn.mu.Unlock()
	}
	if isTerminalRunStatus(run.Status) {
		return s.markTerminal(run.Status)
	}
	return nil
}

func isTerminalRunStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "failed", "cancelled", "interrupted", "rolled_back":
		return true
	default:
		return false
	}
}

func isActiveRunStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "preparing", "starting", "running", "waiting":
		return true
	default:
		return false
	}
}

func (s *turnStreamState) handleRaw(b *Backend, turn *activeTurn, raw json.RawMessage) error {
	var item ThreadStreamItem
	if err := json.Unmarshal(raw, &item); err != nil {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(item.Kind)) {
	case "snapshot":
		if item.Projection != nil {
			if rid := strings.TrimSpace(item.Projection.Thread.ActiveRunID); rid != "" {
				turn.mu.Lock()
				if turn.runID == "" {
					turn.runID = rid
				}
				turn.mu.Unlock()
				s.mu.Lock()
				if s.initialActiveRunID == "" {
					s.initialActiveRunID = rid
				}
				s.mu.Unlock()
			}
		}
		return nil
	case "text-delta":
		s.handleTextDelta(b, turn, item)
		return nil
	case "event":
		var env struct {
			Type    string          `json:"type"`
			Payload json.RawMessage `json:"payload"`
		}
		if len(item.Event) == 0 || json.Unmarshal(item.Event, &env) != nil {
			return nil
		}
		switch strings.TrimSpace(env.Type) {
		case "turn-item.updated":
			var ti ProjectionTurnItem
			if json.Unmarshal(env.Payload, &ti) == nil {
				s.emitTurnItem(b, turn, ti)
			}
		case "message.updated":
			var msg ConversationMessage
			if json.Unmarshal(env.Payload, &msg) == nil {
				s.handleConversationMessage(b, turn, msg)
			}
		case "runtime-request.updated":
			var req RuntimeRequest
			if json.Unmarshal(env.Payload, &req) == nil {
				s.handleRuntimeRequest(b, turn, req)
			}
		case "run.updated", "run.created":
			var run ProjectionRun
			if json.Unmarshal(env.Payload, &run) == nil {
				return s.handleRun(turn, run)
			}
		}
		return nil
	default:
		return nil
	}
}

func decodeAttachments(raw string) ([]json.RawMessage, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return []json.RawMessage{}, nil
	}
	var list []json.RawMessage
	if err := json.Unmarshal([]byte(trimmed), &list); err != nil {
		return nil, fmt.Errorf("t3engine: invalid attachments json: %w", err)
	}
	if list == nil {
		list = []json.RawMessage{}
	}
	return list, nil
}

func parseRFC3339Millis(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.000Z"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed.UnixMilli()
		}
	}
	return 0
}

// SendStream subscribes to thread events, dispatches a message.dispatch command
// and translates the live stream into canvas-chat-patch events until the run
// reaches a terminal state.
func (b *Backend) SendStream(
	ctx context.Context,
	threadID, message, attachmentsJSON string,
) (*canvasapi.ChatSendOut, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	attachments, err := decodeAttachments(attachmentsJSON)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(message) == "" && len(attachments) == 0 {
		return nil, errors.New("t3engine: message is required")
	}
	boardID, repoPath, title, provider := b.sessionContext(ctx, tid)
	turnID := time.Now().UTC().Format(time.RFC3339Nano)
	turn := newActiveTurn(tid, turnID, boardID, repoPath, title, provider)

	b.turnsMu.Lock()
	if b.activeTurns[tid] != nil {
		b.turnsMu.Unlock()
		return nil, canvasapi.ErrTurnInFlight
	}
	b.activeTurns[tid] = turn
	b.turnsMu.Unlock()

	finished := false
	finish := func() {
		if finished {
			return
		}
		finished = true
		b.finishTurn(tid, turn)
	}
	defer finish()

	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	turn.mu.Lock()
	turn.cancel = cancel
	turn.mu.Unlock()

	msgID := uuid.NewString()
	state := newTurnStreamState(msgID)
	subDone := make(chan error, 1)
	go func() {
		subErr := b.rpcSubscribe(subCtx, MethodOrchestrationSubscribeThread,
			map[string]any{"threadId": tid},
			func(raw json.RawMessage) error {
				err := state.handleRaw(b, turn, raw)
				state.markReady()
				return err
			})
		subDone <- subErr
	}()

	readyTimer := time.NewTimer(subscriptionReadyTimeout)
	defer readyTimer.Stop()
	select {
	case <-state.readyCh:
	case err := <-subDone:
		subErr := err
		if subErr != nil && !errors.Is(subErr, errTurnStreamDone) &&
			!errors.Is(subErr, errStreamComplete) && !errors.Is(subErr, context.Canceled) {
			finish()
			b.emit(EventChatError, ChatErrorEvent{
				SessionID: tid, BoardID: boardID, RepoPath: repoPath, Title: title,
				Error: subErr.Error(), Rejected: true,
			})
			return nil, subErr
		}
		if state.terminalStatus() == "" {
			finish()
			rerr := errors.New("t3engine: thread subscription closed before first item")
			b.emit(EventChatError, ChatErrorEvent{
				SessionID: tid, BoardID: boardID, RepoPath: repoPath, Title: title,
				Error: rerr.Error(), Rejected: true,
			})
			return nil, rerr
		}
	case <-readyTimer.C:
		cancel()
		finish()
		rerr := errors.New("t3engine: timed out waiting for thread subscription")
		b.emit(EventChatError, ChatErrorEvent{
			SessionID: tid, BoardID: boardID, RepoPath: repoPath, Title: title,
			Error: rerr.Error(), Rejected: true,
		})
		return nil, rerr
	case <-ctx.Done():
		cancel()
		finish()
		b.emit(EventChatError, ChatErrorEvent{
			SessionID: tid, BoardID: boardID, RepoPath: repoPath, Title: title,
			Error: ctx.Err().Error(), Rejected: true,
		})
		return nil, ctx.Err()
	}

	state.mu.Lock()
	initialActiveRunID := state.initialActiveRunID
	state.mu.Unlock()
	dispatchMode := map[string]any{"type": "start_immediately"}
	if initialActiveRunID != "" {
		dispatchMode = map[string]any{"type": "queue_after_active"}
	}
	cmd := map[string]any{
		"type":           "message.dispatch",
		"commandId":      uuid.NewString(),
		"threadId":       tid,
		"messageId":      msgID,
		"text":           message,
		"attachments":    attachments,
		"deliveryIntent": "auto",
		"dispatchMode":   dispatchMode,
		"createdBy":      "user",
		"creationSource": "web",
	}
	if err := b.dispatch(ctx, cmd); err != nil {
		cancel()
		b.waitSubDone(subDone)
		finish()
		b.emit(EventChatError, ChatErrorEvent{
			SessionID: tid, BoardID: boardID, RepoPath: repoPath, Title: title,
			Error: err.Error(), Rejected: true,
		})
		return nil, err
	}

	var subErr, ctxErr error
	subDoneRead := false
	select {
	case <-state.termCh:
	case err := <-subDone:
		subDoneRead = true
		if err != nil && !errors.Is(err, errTurnStreamDone) &&
			!errors.Is(err, errStreamComplete) && !errors.Is(err, context.Canceled) {
			subErr = err
		}
	case <-ctx.Done():
		ctxErr = ctx.Err()
	}

	cancel()
	if !subDoneRead {
		b.waitSubDone(subDone)
	}
	terminal := state.terminalStatus()
	turn.mu.Lock()
	interrupted := turn.interrupted
	turn.mu.Unlock()
	if terminal == "" && !interrupted && subErr == nil && ctxErr == nil {
		subErr = errors.New("t3engine: thread stream ended before a terminal run status")
	}

	events := turn.eventsCopy()
	if events == nil {
		events = []canvasapi.PatchEvent{}
	}
	replies := turn.replies()
	if replies == nil {
		replies = []string{}
	}
	sessCtx, sessCancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	sess, _ := b.GetSession(sessCtx, tid)
	sessCancel()
	if sess == nil {
		sess = &canvasapi.ACPSession{ID: tid, Title: title, Provider: provider, BoardID: boardID}
	}
	out := &canvasapi.ChatSendOut{Events: events, Replies: replies, Session: *sess}

	failed := terminal == "failed" || subErr != nil || (ctxErr != nil && !interrupted)
	finish()
	if failed {
		msg := ""
		if terminal == "failed" {
			msg = "t3 turn failed"
		} else if subErr != nil {
			msg = subErr.Error()
		} else if ctxErr != nil {
			msg = ctxErr.Error()
		}
		outTurnID := turnID
		rejected := false
		if turn.patchCount() == 0 {
			outTurnID = ""
			rejected = true
		}
		b.emit(EventChatError, ChatErrorEvent{
			SessionID: tid, TurnID: outTurnID, BoardID: boardID, RepoPath: repoPath,
			Title: title, Error: msg, Rejected: rejected,
		})
		if subErr != nil {
			return nil, subErr
		}
		if ctxErr != nil && !interrupted {
			return nil, ctxErr
		}
		return nil, errors.New("t3engine: " + msg)
	}

	b.emit(EventChatDone, ChatDoneEvent{
		SessionID: tid, TurnID: turnID, BoardID: boardID, RepoPath: repoPath,
		Title: title, Replies: replies,
	})
	return out, nil
}

// Interrupt stops the active run on a thread and cancels its local stream.
func (b *Backend) Interrupt(ctx context.Context, threadID string) error {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return errors.New("t3engine: thread id is required")
	}
	runID, err := b.resolveActiveRunID(ctx, tid)
	if err != nil {
		return err
	}
	if runID == "" {
		return errors.New("t3engine: no active run to interrupt")
	}
	if err := b.dispatch(ctx, map[string]any{
		"type":      "run.interrupt",
		"commandId": uuid.NewString(),
		"threadId":  tid,
		"runId":     runID,
	}); err != nil {
		return err
	}
	b.markTurnInterrupted(tid)
	return nil
}

// Cancel stops a thread (and its delegated tasks) and cancels its local stream.
func (b *Backend) Cancel(ctx context.Context, threadID string) error {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return errors.New("t3engine: thread id is required")
	}
	if err := b.dispatch(ctx, map[string]any{
		"type":      "thread.stop",
		"commandId": uuid.NewString(),
		"threadId":  tid,
	}); err != nil {
		return err
	}
	b.markTurnInterrupted(tid)
	return nil
}

// History returns the thread's transcript mapped to Fabrik chat messages.
func (b *Backend) History(
	ctx context.Context,
	threadID string,
	limit int,
) ([]canvasapi.ChatMessage, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	proj, err := b.getThreadProjection(ctx, tid)
	if err != nil {
		return nil, err
	}
	out := MapProjectionToHistory(proj, limit)
	if out == nil {
		out = []canvasapi.ChatMessage{}
	}
	return out, nil
}

// extendedRun decodes queue-related fields absent from the pinned minimal
// ProjectionRun mirror.
type extendedRun struct {
	ProjectionRun
	QueuePosition *int   `json:"queuePosition"`
	QueueHeld     *bool  `json:"queueHeld"`
	ExplicitQueue *bool  `json:"explicitQueue"`
	RootNodeID    string `json:"rootNodeId"`
}

type extendedMessage struct {
	ConversationMessage
	Attachments json.RawMessage `json:"attachments"`
}

type threadCheckpoint struct {
	ID                 string                  `json:"id"`
	ThreadID           string                  `json:"threadId"`
	ScopeID            string                  `json:"scopeId"`
	RunID              string                  `json:"runId"`
	NodeID             string                  `json:"nodeId"`
	ParentCheckpointID string                  `json:"parentCheckpointId"`
	OrdinalWithinScope int                     `json:"ordinalWithinScope"`
	AppRunOrdinal      *int                    `json:"appRunOrdinal"`
	Ref                string                  `json:"ref"`
	Status             string                  `json:"status"`
	Files              []CheckpointFileSummary `json:"files"`
	CapturedAt         string                  `json:"capturedAt"`
}

type threadCheckpointScope struct {
	ID             string `json:"id"`
	ThreadID       string `json:"threadId"`
	RunID          string `json:"runId"`
	Kind           string `json:"kind"`
	Cwd            string `json:"cwd"`
	RepositoryPath string `json:"repositoryPath"`
	Label          string `json:"label"`
}

type threadNode struct {
	ID         string `json:"id"`
	ThreadID   string `json:"threadId"`
	RunID      string `json:"runId"`
	Kind       string `json:"kind"`
	Status     string `json:"status"`
	RootNodeID string `json:"rootNodeId"`
}

type extendedProjection struct {
	Thread           ThreadShell             `json:"thread"`
	Runs             []extendedRun           `json:"runs"`
	RuntimeRequests  []RuntimeRequest        `json:"runtimeRequests"`
	Messages         []extendedMessage       `json:"messages"`
	TurnItems        []ProjectionTurnItem    `json:"turnItems"`
	VisibleTurnItems []ProjectedTurnItem     `json:"visibleTurnItems"`
	Checkpoints      []threadCheckpoint      `json:"checkpoints"`
	CheckpointScopes []threadCheckpointScope `json:"checkpointScopes"`
	Nodes            []threadNode            `json:"nodes"`
	UpdatedAt        string                  `json:"updatedAt"`
}

func (b *Backend) getExtendedProjection(
	ctx context.Context,
	threadID string,
) (extendedProjection, error) {
	var proj extendedProjection
	err := b.rpcCall(ctx, MethodOrchestrationGetThreadProjection,
		map[string]any{"threadId": threadID}, &proj)
	return proj, err
}

func (b *Backend) resolveActiveRunID(ctx context.Context, threadID string) (string, error) {
	b.turnsMu.Lock()
	turn := b.activeTurns[threadID]
	b.turnsMu.Unlock()
	if turn != nil {
		turn.mu.Lock()
		rid := strings.TrimSpace(turn.runID)
		turn.mu.Unlock()
		if rid != "" {
			return rid, nil
		}
	}
	proj, err := b.getExtendedProjection(ctx, threadID)
	if err != nil {
		return "", err
	}
	if rid := strings.TrimSpace(proj.Thread.ActiveRunID); rid != "" {
		return rid, nil
	}
	for i := len(proj.Runs) - 1; i >= 0; i-- {
		if isActiveRunStatus(proj.Runs[i].Status) {
			return strings.TrimSpace(proj.Runs[i].ID), nil
		}
	}
	return "", nil
}
