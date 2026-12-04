package flowtrigger

import (
	"context"
	"sync"
)

// FabrikEvent represents an in-process or relayed Fabrik domain event (issues, canvas thoughts/decisions).
type FabrikEvent struct {
	Name      string         `json:"name"` // issue.created|issue.ready|issue.claimed|issue.closed|canvas.thought_created|canvas.decision_made
	RepoPath  string         `json:"repo_path,omitempty"`
	ProjectID string         `json:"project_id,omitempty"`
	IssueID   string         `json:"issue_id,omitempty"`
	IssueKind string         `json:"issue_kind,omitempty"`
	BoardID   string         `json:"board_id,omitempty"`
	ThoughtID string         `json:"thought_id,omitempty"`
	Priority  int            `json:"priority,omitempty"`
	Payload   map[string]any `json:"payload,omitempty"`
}

// EventBus fans out FabrikEvent notifications to active in-process subscribers.
type EventBus struct {
	mu   sync.RWMutex
	next int
	subs map[int]func(context.Context, FabrikEvent)
}

//nolint:gochecknoglobals // shared process-wide event bus for Fabrik domain trigger emission.
var defaultBus = &EventBus{subs: map[int]func(context.Context, FabrikEvent){}}

func DefaultBus() *EventBus {
	return defaultBus
}

func (b *EventBus) Subscribe(fn func(context.Context, FabrikEvent)) func() {
	b.mu.Lock()
	b.next++
	id := b.next
	b.subs[id] = fn
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		delete(b.subs, id)
		b.mu.Unlock()
	}
}

func (b *EventBus) Publish(ctx context.Context, ev FabrikEvent) {
	b.mu.RLock()
	fns := make([]func(context.Context, FabrikEvent), 0, len(b.subs))
	for _, fn := range b.subs {
		fns = append(fns, fn)
	}
	b.mu.RUnlock()
	for _, fn := range fns {
		fn(ctx, ev)
	}
}
