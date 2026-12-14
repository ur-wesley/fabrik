package main

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

// CanvasChatQueueEvent carries a session's queued messages and whether the queue is paused. StartedID names the item
// a drain just popped and sent, so a window can mark it sent instead of pending.
type CanvasChatQueueEvent struct {
	SessionID string                `json:"session_id"`
	Items     []CanvasChatQueueItem `json:"items"`
	Paused    bool                  `json:"paused"`
	StartedID string                `json:"started_id,omitempty"`
	CanSteer  bool                  `json:"can_steer"`
}

// chat queue RPC seams, replaced by tests to drive outcome branches.
//
//nolint:gochecknoglobals // test seams for chat queue steering RPCs.
var (
	steerChatSmart           = canvasapi.SteerChatSmart
	steerDirectWithGitAccess = canvasapi.SteerDirectWithGitAccess
	reorderQueuedChat        = canvasapi.ReorderQueuedChat
)

// Enqueue appends a message to a session's queue and starts draining it when no turn is running. The request's
// trusted Git ceiling is stored with the row, so this message keeps it no matter which sender's drain pops it later.
func (s *ChatService) Enqueue(ctx context.Context, sessionID, message, attachmentsJSON string) (*CanvasChatQueueItem, error) {
	sid := strings.TrimSpace(sessionID)
	item, startNow, err := canvasapi.EnqueueChatWithGitAccess(sid, message, attachmentsJSON, allowAgentGitWrite(ctx))
	if err != nil {
		return nil, err
	}
	s.emitQueue(sid, "")
	if startNow {
		s.drainQueueAsync(sid)
	}
	return &item, nil
}

// ListQueue returns a session's queued messages in send order.
func (s *ChatService) ListQueue(sessionID string) (*CanvasChatQueueEvent, error) {
	ev, err := s.queueEvent(strings.TrimSpace(sessionID), "")
	if err != nil {
		return nil, err
	}
	return &ev, nil
}

// EditQueued rewrites a queued message body, keeping its place in the queue. The edit can only keep or narrow the
// item's stored Git ceiling: a trusted local edit keeps it, a remote edit without CapGitWrite lowers it.
func (s *ChatService) EditQueued(ctx context.Context, sessionID, queueID, message string) (*CanvasChatQueueItem, error) {
	sid := strings.TrimSpace(sessionID)
	item, err := canvasapi.EditQueuedChatWithGitAccess(sid, queueID, message, allowAgentGitWrite(ctx))
	if err != nil {
		return nil, err
	}
	s.emitQueue(sid, "")
	return &item, nil
}

// RemoveQueued drops a single queued message.
func (s *ChatService) RemoveQueued(sessionID, queueID string) error {
	sid := strings.TrimSpace(sessionID)
	if err := canvasapi.RemoveQueuedChat(sid, queueID); err != nil {
		return err
	}
	s.emitQueue(sid, "")
	return nil
}

// Steer moves a queued message to the head and interrupts the running turn without pausing the queue. ctx is the
// caller's request context only: the drain runs each message with its own stored Git ceiling.
func (s *ChatService) Steer(ctx context.Context, sessionID, queueID string) error {
	sid := strings.TrimSpace(sessionID)
	outcome, err := steerChatSmart(ctx, sid, queueID)
	if err != nil {
		return err
	}
	s.emitQueue(sid, "")
	if outcome.StartNow {
		s.drainQueueAsync(sid)
	}
	return nil
}

// SteerDirect steers a message directly, injecting it into a live turn when possible or queueing it otherwise.
func (s *ChatService) SteerDirect(
	ctx context.Context, sessionID, message, attachmentsJSON string,
) (*canvasapi.SteerOutcome, error) {
	sid := strings.TrimSpace(sessionID)
	outcome, err := steerDirectWithGitAccess(ctx, sid, message, attachmentsJSON, allowAgentGitWrite(ctx))
	if err != nil {
		return nil, err
	}
	if outcome.Mode != "live_injected" {
		s.emitQueue(sid, "")
	}
	if outcome.StartNow {
		s.drainQueueAsync(sid)
	}
	return &outcome, nil
}

// ReorderQueued moves a queued message before another queued message (or to the end when beforeQueueID is empty).
func (s *ChatService) ReorderQueued(sessionID, queueID, beforeQueueID string) error {
	sid := strings.TrimSpace(sessionID)
	if err := reorderQueuedChat(sid, queueID, beforeQueueID); err != nil {
		return err
	}
	s.emitQueue(sid, "")
	return nil
}

// ResumeQueue clears the queue pause and drains the queue when the session is idle. ctx is the caller's request context
// only: every drained message keeps the Git ceiling it was queued with.
func (s *ChatService) ResumeQueue(ctx context.Context, sessionID string) error {
	sid := strings.TrimSpace(sessionID)
	startNow, err := canvasapi.ResumeChatQueue(sid)
	if err != nil {
		return err
	}
	s.emitQueue(sid, "")
	if startNow {
		s.drainQueueAsync(sid)
	}
	return nil
}

// queueEvent reads a session's queue into a canvas-chat-queue payload. startedID is set for the item a drain just
// popped.
func (s *ChatService) queueEvent(sessionID, startedID string) (CanvasChatQueueEvent, error) {
	items, err := canvasapi.ListChatQueue(sessionID)
	if err != nil {
		return CanvasChatQueueEvent{}, err
	}
	paused := false
	canSteer := false
	if sess, sessErr := canvasapi.GetACPSession(sessionID); sessErr == nil {
		paused = sess.QueuePaused
		canSteer = canvasapi.ActiveSteeringForProvider(sess.Provider)
	}
	return CanvasChatQueueEvent{
		SessionID: sessionID,
		Items:     nonNilSlice(items),
		Paused:    paused,
		StartedID: startedID,
		CanSteer:  canSteer,
	}, nil
}

// emitQueue publishes a session's full queue after a change. A failed read is logged and emits nothing: the change
// itself already succeeded and the window re-reads the queue on its next RPC.
func (s *ChatService) emitQueue(sessionID, startedID string) {
	ev, err := s.queueEvent(sessionID, startedID)
	if err != nil {
		log.Printf("debug: chat: queue event for session %s skipped: %v", sessionID, err)
		return
	}
	s.emit.Emit(CanvasEventChatQueue, ev)
}

// drainQueueAsync starts the session's drain loop in the background. The drain reads each popped item's stored Git
// ceiling, never the permission of the request that happened to start it.
func (s *ChatService) drainQueueAsync(sessionID string) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return
	}
	s.drainWG.Add(1)
	go func() {
		defer s.drainWG.Done()
		s.drainQueue(sid)
	}()
}

// waitQueueDrains blocks until every background drain started so far has finished. Tests use it before tearing down the
// canvas store a drain still reads; production never calls it.
func (s *ChatService) waitQueueDrains() {
	s.drainWG.Wait()
}

// drainQueuedAfterChange starts the session's drain when a queued message is still waiting. A history change holds the
// session's turn slot, so a message queued behind it never started; with an empty queue this must not spawn a drain at
// all, because that background drain would outlive the change and touch the session store for nothing.
func (s *ChatService) drainQueuedAfterChange(sessionID string) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return
	}
	items, err := canvasapi.ListChatQueue(sid)
	if err != nil {
		log.Printf("debug: chat: queue check for session %s skipped: %v", sid, err)
		return
	}
	if len(items) == 0 {
		return
	}
	s.drainQueueAsync(sid)
}

// drainQueue sends every queued message of a session, head first, until the queue is empty, paused, or a turn fails.
// One mutex per session serialises the drains, so a second trigger waits for the running drain instead of starting a
// competing turn: NextQueuedTurn checks "no active turn" before it pops, which only holds while exactly one drain
// works on the session.
func (s *ChatService) drainQueue(sessionID string) {
	lock := s.queueLock(sessionID)
	lock.Lock()
	defer lock.Unlock()
	s.drainQueueWith(sessionID, func(sid, body, attachmentsJSON string, gitWrite bool) error {
		_, err := s.sendStream(sid, body, attachmentsJSON, sendFromDrain, gitWrite)
		return err
	})
}

// queueSendFunc starts the turn of one queued message, with that message's own stored Git ceiling, and reports its
// outcome.
type queueSendFunc func(sessionID, body, attachmentsJSON string, gitWrite bool) error

// drainQueueWith runs the drain loop with send as its turn starter. The caller holds the session's drain lock.
func (s *ChatService) drainQueueWith(sessionID string, send queueSendFunc) {
	for {
		item, ok, err := canvasapi.NextQueuedTurn(sessionID)
		if err != nil {
			log.Printf("debug: chat: queue drain for session %s stopped: %v", sessionID, err)
			return
		}
		if !ok {
			return
		}
		s.emitQueue(sessionID, item.ID)
		if sendErr := send(sessionID, item.Body, item.AttachmentsJSON, item.GitWrite); sendErr != nil {
			if errors.Is(sendErr, canvasapi.ErrTurnInFlight) {
				// A direct send grabbed the turn after the pop, so this message never ran. Put it back at the head and
				// let the running turn's end trigger the next drain.
				if _, requeueErr := canvasapi.RequeueChatAtFront(sessionID, item); requeueErr != nil {
					log.Printf("debug: chat: queue drain for session %s could not re-queue %s: %v", sessionID, item.ID, requeueErr)
				}
			} // else: the failed turn paused the queue in canvasapi, so the event below carries paused=true.
			s.emitQueue(sessionID, "")
			return
		}
	}
}

// queueLock returns the drain mutex of one session, creating it on first use.
func (s *ChatService) queueLock(sessionID string) *sync.Mutex {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	if s.queueLocks == nil {
		s.queueLocks = map[string]*sync.Mutex{}
	}
	lock, ok := s.queueLocks[sessionID]
	if !ok {
		lock = &sync.Mutex{}
		s.queueLocks[sessionID] = lock
	}
	return lock
}
