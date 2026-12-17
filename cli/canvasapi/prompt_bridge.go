package canvasapi

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
)

// QuestionReply is the user's answer to a forwarded interactive question.
type QuestionReply = map[string]any

// PermissionReply is the user's answer to a forwarded permission prompt.
type PermissionReply struct {
	Decision string `json:"decision"`
	Message  string `json:"message,omitempty"`
}

// ForwardedPromptRequest is one pending question or permission forwarded from
// a queue job or delegated child into its parent chat thread (E13).
type ForwardedPromptRequest struct {
	Question   *canvasacp.QuestionRequest   `json:"question,omitempty"`
	Permission *canvasacp.PermissionRequest `json:"permission,omitempty"`
	BoardID    string                       `json:"board_id"`
	// OriginSessionID is the parent chat thread that renders the card.
	OriginSessionID string `json:"origin_session_id"`
	// SourceKind is "job", "delegate" or "subagent"; SourceID is the job, task
	// or run id.
	SourceKind string `json:"source_kind"`
	SourceID   string `json:"source_id"`
	// Kind is "question" or "permission".
	Kind string `json:"kind"`
	// RequestID is the provider-native question/permission id.
	RequestID string `json:"request_id"`
}

type forwardedEntry struct {
	created  time.Time
	done     chan struct{}
	qReply   QuestionReply
	req      ForwardedPromptRequest
	pReply   PermissionReply
	reason   string
	resolved bool
	rejected bool
}

// ForwardedPrompt is the public view of a pending forwarded prompt.
type ForwardedPrompt struct {
	ForwardedPromptRequest
	CreatedAt string `json:"created_at"`
}

// PromptBridge registers pending child/job questions & permissions against an
// origin session, emits CanvasEventChatPromptForwarded, and blocks until the
// user replies, ctx is done, or the timeout fires (E13).
type PromptBridge struct {
	emit    EmitFunc
	pending map[string]*forwardedEntry
	timeout time.Duration
	mu      sync.Mutex
}

// NewPromptBridge builds a bridge with an explicit timeout.
func NewPromptBridge(emit EmitFunc, timeout time.Duration) *PromptBridge {
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	return &PromptBridge{emit: emit, timeout: timeout, pending: map[string]*forwardedEntry{}}
}

// DefaultPromptBridge builds the package default (10 minute timeout).
func DefaultPromptBridge() *PromptBridge {
	return NewPromptBridge(nil, 10*time.Minute)
}

//nolint:gochecknoglobals // package default bridge for the queue executor path.
var defaultPromptBridge = DefaultPromptBridge()

// SetPromptBridge installs the process-wide bridge used by the queue executor.
// Tests install a fast-timeout bridge and restore nil afterwards.
func SetPromptBridge(pb *PromptBridge) {
	defaultPromptBridge = pb
}

// GetPromptBridge returns the process-wide bridge (may be nil).
func GetPromptBridge() *PromptBridge {
	return defaultPromptBridge
}

func bridgeKey(sourceID, requestID string) string {
	return strings.TrimSpace(sourceID) + ":" + strings.TrimSpace(requestID)
}

func (b *PromptBridge) register(req ForwardedPromptRequest) (*forwardedEntry, error) {
	req.OriginSessionID = strings.TrimSpace(req.OriginSessionID)
	req.RequestID = strings.TrimSpace(req.RequestID)
	req.SourceID = strings.TrimSpace(req.SourceID)
	if req.OriginSessionID == "" || req.RequestID == "" || req.SourceID == "" {
		return nil, fmt.Errorf("fabrik: origin session, source and request id are required")
	}
	key := bridgeKey(req.SourceID, req.RequestID)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pending == nil {
		b.pending = map[string]*forwardedEntry{}
	}
	if existing, ok := b.pending[key]; ok {
		return existing, nil
	}
	entry := &forwardedEntry{req: req, created: time.Now().UTC(), done: make(chan struct{})}
	b.pending[key] = entry
	return entry, nil
}

func (b *PromptBridge) emitForwarded(entry *forwardedEntry) {
	if b.emit == nil {
		return
	}
	b.emit(CanvasEventChatPromptForwarded, entry.req.BoardID, entry.req.OriginSessionID, map[string]any{
		"request_id":  entry.req.RequestID,
		"source_kind": entry.req.SourceKind,
		"source_id":   entry.req.SourceID,
		"kind":        entry.req.Kind,
	})
}

func (b *PromptBridge) wait(ctx context.Context, entry *forwardedEntry) error {
	timer := time.NewTimer(b.timeout)
	defer timer.Stop()
	select {
	case <-entry.done:
		if entry.rejected {
			reason := strings.TrimSpace(entry.reason)
			if reason == "" {
				reason = "prompt cancelled"
			}
			return fmt.Errorf("fabrik: %s", reason)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		b.mu.Lock()
		key := bridgeKey(entry.req.SourceID, entry.req.RequestID)
		if cur, ok := b.pending[key]; ok && cur == entry {
			delete(b.pending, key)
		}
		b.mu.Unlock()
		return fmt.Errorf("fabrik: forwarded prompt %s timed out", entry.req.RequestID)
	}
}

func (b *PromptBridge) take(key string) (*forwardedEntry, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	entry, ok := b.pending[key]
	if !ok {
		return nil, false
	}
	delete(b.pending, key)
	return entry, true
}

// ForwardQuestion registers a pending question, emits the forwarded event,
// and blocks for the user's answer.
func (b *PromptBridge) ForwardQuestion(ctx context.Context, req ForwardedPromptRequest) (QuestionReply, error) {
	req.Kind = "question"
	entry, err := b.register(req)
	if err != nil {
		return nil, err
	}
	b.emitForwarded(entry)
	if err := b.wait(ctx, entry); err != nil {
		return nil, err
	}
	if entry.qReply == nil {
		return QuestionReply{}, nil
	}
	return entry.qReply, nil
}

// ForwardPermission registers a pending permission, emits the forwarded
// event, and blocks for the user's decision.
func (b *PromptBridge) ForwardPermission(ctx context.Context, req ForwardedPromptRequest) (PermissionReply, error) {
	req.Kind = "permission"
	entry, err := b.register(req)
	if err != nil {
		return PermissionReply{}, err
	}
	b.emitForwarded(entry)
	if err := b.wait(ctx, entry); err != nil {
		return PermissionReply{}, err
	}
	return entry.pReply, nil
}

// ReplyForwardedQuestion resolves a pending question.
func (b *PromptBridge) ReplyForwardedQuestion(sourceID, requestID string, reply QuestionReply) error {
	key := bridgeKey(sourceID, requestID)
	entry, ok := b.take(key)
	if !ok {
		return fmt.Errorf("fabrik: forwarded prompt %s not found", strings.TrimSpace(requestID))
	}
	entry.qReply = reply
	entry.resolved = true
	close(entry.done)
	return nil
}

// ReplyForwardedPermission resolves a pending permission.
func (b *PromptBridge) ReplyForwardedPermission(sourceID, requestID string, reply PermissionReply) error {
	key := bridgeKey(sourceID, requestID)
	entry, ok := b.take(key)
	if !ok {
		return fmt.Errorf("fabrik: forwarded prompt %s not found", strings.TrimSpace(requestID))
	}
	entry.pReply = reply
	entry.resolved = true
	close(entry.done)
	return nil
}

// ListForwardedPrompts returns pending prompts for a board/session using the
// process-wide bridge. Nil bridge or no matches yields an empty slice.
func ListForwardedPrompts(boardID, sessionID string) []ForwardedPrompt {
	b := GetPromptBridge()
	if b == nil {
		return []ForwardedPrompt{}
	}
	out := b.ListForwardedPrompts(boardID, sessionID)
	if out == nil {
		return []ForwardedPrompt{}
	}
	return out
}

// findForwardedByOrigin locates a pending prompt by (board, origin session,
// request id) so remote/GUI replies can name the parent thread instead of the
// internal job/task source id.
func findForwardedByOrigin(boardID, sessionID, requestID string) (ForwardedPrompt, error) {
	b := GetPromptBridge()
	if b == nil {
		return ForwardedPrompt{}, fmt.Errorf("fabrik: prompt bridge is not configured")
	}
	requestID = strings.TrimSpace(requestID)
	if requestID == "" {
		return ForwardedPrompt{}, fmt.Errorf("fabrik: request id is required")
	}
	for _, p := range b.ListForwardedPrompts(boardID, sessionID) {
		if strings.TrimSpace(p.RequestID) == requestID {
			return p, nil
		}
	}
	return ForwardedPrompt{}, fmt.Errorf("fabrik: forwarded prompt %s not found", requestID)
}

// ReplyForwardedQuestionByOrigin resolves a pending question addressed by its
// parent (board, session, request id). answers[i] maps onto the question
// field order: one value becomes the field value, several become a list. When
// the question carries no field metadata, answers are stored under "answers".
func ReplyForwardedQuestionByOrigin(boardID, sessionID, requestID string, answers [][]string) error {
	p, err := findForwardedByOrigin(boardID, sessionID, requestID)
	if err != nil {
		return err
	}
	reply := QuestionReply{}
	if p.Question != nil && len(p.Question.Fields) > 0 {
		for i := 0; i < len(p.Question.Fields) && i < len(answers); i++ {
			field := p.Question.Fields[i]
			ans := answers[i]
			if len(ans) == 0 {
				continue
			}
			vals := append([]string(nil), ans...)
			if len(vals) == 1 {
				reply[field.Key] = vals[0]
			} else {
				reply[field.Key] = vals
			}
		}
	} else {
		flat := []string{}
		for _, group := range answers {
			flat = append(flat, group...)
		}
		reply["answers"] = flat
	}
	b := GetPromptBridge()
	if b == nil {
		return fmt.Errorf("fabrik: prompt bridge is not configured")
	}
	return b.ReplyForwardedQuestion(p.SourceID, p.RequestID, reply)
}

// ReplyForwardedPermissionByOrigin resolves a pending permission addressed by
// its parent (board, session, request id). outcome is "once", "always" or
// "reject" (empty defaults to "once").
func ReplyForwardedPermissionByOrigin(boardID, sessionID, requestID, outcome string) error {
	p, err := findForwardedByOrigin(boardID, sessionID, requestID)
	if err != nil {
		return err
	}
	decision := strings.ToLower(strings.TrimSpace(outcome))
	switch decision {
	case "", "once", "always", "reject":
		if decision == "" {
			decision = "once"
		}
	default:
		return fmt.Errorf("fabrik: invalid permission outcome %q (want once|always|reject)", outcome)
	}
	b := GetPromptBridge()
	if b == nil {
		return fmt.Errorf("fabrik: prompt bridge is not configured")
	}
	return b.ReplyForwardedPermission(p.SourceID, p.RequestID, PermissionReply{Decision: decision})
}

// ListForwardedPromptsByBridge returns pending prompts for a board/session
// from this bridge instance.
func (b *PromptBridge) ListForwardedPrompts(boardID, sessionID string) []ForwardedPrompt {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []ForwardedPrompt{}
	for _, entry := range b.pending {
		if strings.TrimSpace(boardID) != "" && strings.TrimSpace(entry.req.BoardID) != strings.TrimSpace(boardID) {
			continue
		}
		if strings.TrimSpace(sessionID) != "" &&
			strings.TrimSpace(entry.req.OriginSessionID) != strings.TrimSpace(sessionID) {
			continue
		}
		out = append(out, ForwardedPrompt{
			ForwardedPromptRequest: entry.req,
			CreatedAt:              entry.created.Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	return out
}

// CancelForSource rejects every pending prompt for a job/task source.
func (b *PromptBridge) CancelForSource(sourceID string) {
	sourceID = strings.TrimSpace(sourceID)
	if sourceID == "" {
		return
	}
	b.mu.Lock()
	var victims []*forwardedEntry
	for key, entry := range b.pending {
		if strings.TrimSpace(entry.req.SourceID) == sourceID {
			delete(b.pending, key)
			entry.rejected = true
			entry.reason = "source cancelled"
			victims = append(victims, entry)
		}
	}
	b.mu.Unlock()
	for _, entry := range victims {
		close(entry.done)
	}
}
