package main

import (
	"context"
	"strings"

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

// Enqueue appends a message to a session's queue via the t3 engine.
func (s *ChatService) Enqueue(ctx context.Context, sessionID, message, attachmentsJSON string) (*CanvasChatQueueItem, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	sid := strings.TrimSpace(sessionID)
	item, err := b.Enqueue(s.requestCtx(ctx), sid, message, attachmentsJSON)
	if err != nil {
		return nil, err
	}
	s.emitT3Queue(b, sid)
	return item, nil
}

// ListQueue returns a session's queued messages in send order.
func (s *ChatService) ListQueue(sessionID string) (*CanvasChatQueueEvent, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	ev, err := s.t3QueueEvent(b, strings.TrimSpace(sessionID))
	if err != nil {
		return nil, err
	}
	return &ev, nil
}

// EditQueued rewrites a queued message body, keeping its place in the queue.
func (s *ChatService) EditQueued(ctx context.Context, sessionID, queueID, message string) (*CanvasChatQueueItem, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	sid := strings.TrimSpace(sessionID)
	item, err := b.EditQueued(s.requestCtx(ctx), sid, queueID, message)
	if err != nil {
		return nil, err
	}
	s.emitT3Queue(b, sid)
	return item, nil
}

// RemoveQueued drops a single queued message.
func (s *ChatService) RemoveQueued(sessionID, queueID string) error {
	b, err := s.requireT3()
	if err != nil {
		return err
	}
	sid := strings.TrimSpace(sessionID)
	if err := b.RemoveQueued(s.bgCtx(), sid, queueID); err != nil {
		return err
	}
	s.emitT3Queue(b, sid)
	return nil
}

// Steer moves a queued message to the head and steers or starts the running turn.
func (s *ChatService) Steer(ctx context.Context, sessionID, queueID string) error {
	b, err := s.requireT3()
	if err != nil {
		return err
	}
	sid := strings.TrimSpace(sessionID)
	if err := b.Steer(s.requestCtx(ctx), sid, queueID); err != nil {
		return err
	}
	s.emitT3Queue(b, sid)
	return nil
}

// SteerDirect steers a message directly, injecting it into a live turn when possible or starting it otherwise.
func (s *ChatService) SteerDirect(
	ctx context.Context, sessionID, message, attachmentsJSON string,
) (*canvasapi.SteerOutcome, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	sid := strings.TrimSpace(sessionID)
	outcome, err := b.SteerDirect(s.requestCtx(ctx), sid, message, attachmentsJSON)
	if err != nil {
		return nil, err
	}
	if outcome.Mode != "live_injected" {
		s.emitT3Queue(b, sid)
	}
	return outcome, nil
}

// ReorderQueued moves a queued message before another queued message (or to the end when beforeQueueID is empty).
func (s *ChatService) ReorderQueued(sessionID, queueID, beforeQueueID string) error {
	b, err := s.requireT3()
	if err != nil {
		return err
	}
	sid := strings.TrimSpace(sessionID)
	if err := b.ReorderQueued(s.bgCtx(), sid, queueID, beforeQueueID); err != nil {
		return err
	}
	s.emitT3Queue(b, sid)
	return nil
}

// ResumeQueue clears the queue pause so queued messages can run.
func (s *ChatService) ResumeQueue(ctx context.Context, sessionID string) error {
	b, err := s.requireT3()
	if err != nil {
		return err
	}
	sid := strings.TrimSpace(sessionID)
	if err := b.ResumeQueue(s.requestCtx(ctx), sid); err != nil {
		return err
	}
	s.emitT3Queue(b, sid)
	return nil
}
