package t3engine

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

func attachmentsFromRaw(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	return trimmed
}

func (b *Backend) queueItemsFromProjection(proj extendedProjection) []canvasapi.ChatQueueItem {
	bodyByMsg := map[string]extendedMessage{}
	for _, m := range proj.Messages {
		bodyByMsg[m.ID] = m
	}
	out := make([]canvasapi.ChatQueueItem, 0)
	position := 0
	for _, run := range proj.Runs {
		status := strings.ToLower(strings.TrimSpace(run.Status))
		if status != "queued" {
			continue
		}
		msg := bodyByMsg[run.UserMessageID]
		pos := position
		if run.QueuePosition != nil {
			pos = *run.QueuePosition
		}
		createdAt := mapFirstNonEmpty(run.RequestedAt, msg.CreatedAt, proj.Thread.UpdatedAt)
		out = append(out, canvasapi.ChatQueueItem{
			ID:              strings.TrimSpace(run.ID),
			SessionID:       strings.TrimSpace(proj.Thread.ID),
			Body:            msg.Text,
			AttachmentsJSON: attachmentsFromRaw(msg.Attachments),
			Source:          "user",
			CreatedAt:       createdAt,
			Position:        pos,
		})
		position++
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Position != out[j].Position {
			return out[i].Position < out[j].Position
		}
		return out[i].CreatedAt < out[j].CreatedAt
	})
	return out
}

// Enqueue appends a message to a thread's queue via message.dispatch.
func (b *Backend) Enqueue(
	ctx context.Context,
	threadID, message, attachmentsJSON string,
) (*canvasapi.ChatQueueItem, error) {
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
	msgID := uuid.NewString()
	cmd := map[string]any{
		"type":           "message.dispatch",
		"commandId":      uuid.NewString(),
		"threadId":       tid,
		"messageId":      msgID,
		"text":           message,
		"attachments":    attachments,
		"explicitQueue":  true,
		"dispatchMode":   map[string]any{"type": "queue_after_active"},
		"createdBy":      "user",
		"creationSource": "web",
	}
	if err := b.dispatch(ctx, cmd); err != nil {
		return nil, err
	}
	item := &canvasapi.ChatQueueItem{
		ID:              msgID,
		SessionID:       tid,
		Body:            message,
		AttachmentsJSON: attachmentsJSON,
		Source:          "user",
		CreatedAt:       metaNow(),
	}
	if proj, perr := b.getExtendedProjection(ctx, tid); perr == nil {
		for i := range proj.Runs {
			if proj.Runs[i].UserMessageID == msgID {
				item.ID = strings.TrimSpace(proj.Runs[i].ID)
				item.Position = i
				item.CreatedAt = mapFirstNonEmpty(proj.Runs[i].RequestedAt, item.CreatedAt)
				break
			}
		}
	}
	return item, nil
}

// ListQueue lists the thread's queued runs mapped to Fabrik queue items.
func (b *Backend) ListQueue(
	ctx context.Context,
	threadID string,
) ([]canvasapi.ChatQueueItem, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	proj, err := b.getExtendedProjection(ctx, tid)
	if err != nil {
		return nil, err
	}
	return b.queueItemsFromProjection(proj), nil
}

// EditQueued rewrites a queued run's message text.
func (b *Backend) EditQueued(
	ctx context.Context,
	threadID, queueID, message string,
) (*canvasapi.ChatQueueItem, error) {
	tid := strings.TrimSpace(threadID)
	qid := strings.TrimSpace(queueID)
	if tid == "" || qid == "" {
		return nil, errors.New("t3engine: thread id and queue id are required")
	}
	if err := b.dispatch(ctx, map[string]any{
		"type":      "queued-run.edit",
		"commandId": uuid.NewString(),
		"threadId":  tid,
		"runId":     qid,
		"text":      message,
	}); err != nil {
		return nil, err
	}
	return &canvasapi.ChatQueueItem{
		ID: qid, SessionID: tid, Body: message, Source: "user", CreatedAt: metaNow(),
	}, nil
}

// RemoveQueued cancels a queued run.
func (b *Backend) RemoveQueued(ctx context.Context, threadID, queueID string) error {
	tid := strings.TrimSpace(threadID)
	qid := strings.TrimSpace(queueID)
	if tid == "" || qid == "" {
		return errors.New("t3engine: thread id and queue id are required")
	}
	return b.dispatch(ctx, map[string]any{
		"type":      "queued-run.cancel",
		"commandId": uuid.NewString(),
		"threadId":  tid,
		"runId":     qid,
	})
}

// Steer promotes a queued run into the running turn (or starts it when idle).
func (b *Backend) Steer(ctx context.Context, threadID, queueID string) error {
	tid := strings.TrimSpace(threadID)
	qid := strings.TrimSpace(queueID)
	if tid == "" || qid == "" {
		return errors.New("t3engine: thread id and queue id are required")
	}
	targetRunID, err := b.resolveActiveRunID(ctx, tid)
	if err != nil {
		return err
	}
	if targetRunID == "" {
		return b.dispatch(ctx, map[string]any{
			"type":      "queued-run.start",
			"commandId": uuid.NewString(),
			"threadId":  tid,
			"runId":     qid,
		})
	}
	return b.dispatch(ctx, map[string]any{
		"type":        "queued-message.promote-to-steer",
		"commandId":   uuid.NewString(),
		"threadId":    tid,
		"queuedRunId": qid,
		"targetRunId": targetRunID,
	})
}

// SteerDirect dispatches a message that steers an active run or starts a new one.
func (b *Backend) SteerDirect(
	ctx context.Context,
	threadID, message, attachmentsJSON string,
) (*canvasapi.SteerOutcome, error) {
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
	targetRunID, err := b.resolveActiveRunID(ctx, tid)
	if err != nil {
		return nil, err
	}
	cmd := map[string]any{
		"type":           "message.dispatch",
		"commandId":      uuid.NewString(),
		"threadId":       tid,
		"messageId":      uuid.NewString(),
		"text":           message,
		"attachments":    attachments,
		"createdBy":      "user",
		"creationSource": "web",
	}
	if targetRunID != "" {
		cmd["deliveryIntent"] = "steer"
		cmd["dispatchMode"] = map[string]any{"type": "steer_active", "targetRunId": targetRunID}
		if err := b.dispatch(ctx, cmd); err != nil {
			return nil, err
		}
		return &canvasapi.SteerOutcome{Mode: "live_injected", StartNow: false}, nil
	}
	cmd["deliveryIntent"] = "auto"
	cmd["dispatchMode"] = map[string]any{"type": "start_immediately"}
	if err := b.dispatch(ctx, cmd); err != nil {
		return nil, err
	}
	return &canvasapi.SteerOutcome{Mode: "started", StartNow: true}, nil
}

// ReorderQueued moves a queued run before another queued run (or to the tail).
func (b *Backend) ReorderQueued(
	ctx context.Context,
	threadID, queueID, beforeQueueID string,
) error {
	tid := strings.TrimSpace(threadID)
	qid := strings.TrimSpace(queueID)
	if tid == "" || qid == "" {
		return errors.New("t3engine: thread id and queue id are required")
	}
	var before any
	if strings.TrimSpace(beforeQueueID) != "" {
		before = strings.TrimSpace(beforeQueueID)
	}
	return b.dispatch(ctx, map[string]any{
		"type":        "queued-run.reorder",
		"commandId":   uuid.NewString(),
		"threadId":    tid,
		"runId":       qid,
		"beforeRunId": before,
	})
}

// ResumeQueue clears the queue pause and allows queued runs to start.
func (b *Backend) ResumeQueue(ctx context.Context, threadID string) error {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return errors.New("t3engine: thread id is required")
	}
	return b.dispatch(ctx, map[string]any{
		"type":      "queue.resume",
		"commandId": uuid.NewString(),
		"threadId":  tid,
	})
}
