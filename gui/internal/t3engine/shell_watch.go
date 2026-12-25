package t3engine

import (
	"context"
	"encoding/json"
	"sort"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/events"
)

// EventShellChanged carries coalesced shell changes. Projects is the full
// current project list; ThreadIDs holds the thread ids touched since the last
// emit, or every thread id after a fresh snapshot (reconnect/resync).
const EventShellChanged = "t3-shell-changed"

// ShellChangedProject is one project in the shell-changed event.
type ShellChangedProject struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Path  string `json:"path"`
}

// ShellChangedEvent is the coalesced payload of EventShellChanged.
type ShellChangedEvent struct {
	Projects  []ShellChangedProject `json:"projects"`
	ThreadIDs []string              `json:"threadIds"`
}

// ShellEndpointSource yields the current T3 endpoint without starting T3.
// *Supervisor implements it.
type ShellEndpointSource interface {
	CurrentEndpoint() (Endpoint, bool)
}

const (
	shellWatchPollInterval     = 150 * time.Millisecond
	shellWatchCoalesceInterval = 250 * time.Millisecond
	shellWatchMinBackoff       = 250 * time.Millisecond
	shellWatchMaxBackoff       = 5 * time.Second
)

// ShellWatcher keeps one persistent orchestration.subscribeShell subscription
// while T3 is up, reconnects with backoff and emits coalesced shell changes at
// most about four times a second. It never starts T3.
type ShellWatcher struct {
	source   ShellEndpointSource
	emitter  events.Emitter
	poll     time.Duration
	coalesce time.Duration
	minBack  time.Duration
	maxBack  time.Duration
}

// NewShellWatcher builds a watcher over source. emitter receives
// EventShellChanged; nil discards events.
func NewShellWatcher(source ShellEndpointSource, emitter events.Emitter) *ShellWatcher {
	if emitter == nil {
		emitter = events.Nop()
	}
	return &ShellWatcher{
		source:   source,
		emitter:  emitter,
		poll:     shellWatchPollInterval,
		coalesce: shellWatchCoalesceInterval,
		minBack:  shellWatchMinBackoff,
		maxBack:  shellWatchMaxBackoff,
	}
}

type shellWatchState struct {
	mu             sync.Mutex
	projects       map[string]ShellChangedProject
	threads        map[string]struct{}
	pendingThreads map[string]struct{}
	full           bool
	dirty          bool
}

// Start launches the watcher goroutines until ctx is cancelled.
func (w *ShellWatcher) Start(ctx context.Context) {
	if w == nil || w.source == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	state := &shellWatchState{
		projects:       make(map[string]ShellChangedProject),
		threads:        make(map[string]struct{}),
		pendingThreads: make(map[string]struct{}),
	}
	go w.emitLoop(ctx, state)
	go w.subscribeLoop(ctx, state)
}

func (w *ShellWatcher) subscribeLoop(ctx context.Context, state *shellWatchState) {
	backoff := w.minBack
	for ctx.Err() == nil {
		ep, ok := w.source.CurrentEndpoint()
		if !ok {
			if !sleepCtx(ctx, w.poll) {
				return
			}
			continue
		}
		if w.subscribeOnce(ctx, state, ep) {
			backoff = w.minBack
		}
		if ctx.Err() != nil {
			return
		}
		if !sleepCtx(ctx, backoff) {
			return
		}
		backoff = min(backoff*2, w.maxBack)
	}
}

// subscribeOnce follows the shell stream until it ends and reports whether it
// delivered a snapshot. Its errors only mean "reconnect": T3 stops and restarts
// on its own schedule.
func (w *ShellWatcher) subscribeOnce(ctx context.Context, state *shellWatchState, ep Endpoint) bool {
	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	client := NewRPCClient()
	defer func() { _ = client.Close() }()
	if err := client.Connect(subCtx, ep.WSURL, ep.Token); err != nil {
		return false
	}
	gotSnapshot := false
	_ = client.Subscribe(subCtx, MethodOrchestrationSubscribeShell, map[string]any{},
		func(raw json.RawMessage) error {
			if w.handleItem(state, raw) {
				gotSnapshot = true
			}
			return nil
		})
	return gotSnapshot
}

// handleItem applies one shell stream item and reports whether it was a
// snapshot (so the caller can reset its backoff).
func (w *ShellWatcher) handleItem(state *shellWatchState, raw json.RawMessage) bool {
	var item ShellStreamItem
	if err := json.Unmarshal(raw, &item); err != nil {
		return false
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	switch item.Kind {
	case "snapshot":
		if item.Snapshot == nil {
			return false
		}
		state.projects = make(map[string]ShellChangedProject)
		state.threads = make(map[string]struct{})
		state.pendingThreads = make(map[string]struct{})
		for _, p := range item.Snapshot.Projects {
			state.projects[p.ID] = ShellChangedProject{ID: p.ID, Title: p.Title, Path: p.WorkspaceRoot}
		}
		for _, t := range item.Snapshot.Threads {
			state.threads[t.ID] = struct{}{}
			state.pendingThreads[t.ID] = struct{}{}
		}
		for _, t := range item.Snapshot.ArchivedThreads {
			state.threads[t.ID] = struct{}{}
			state.pendingThreads[t.ID] = struct{}{}
		}
		state.full = true
		state.dirty = true
		return true
	case "project.updated":
		if item.Project != nil {
			p := item.Project
			state.projects[p.ID] = ShellChangedProject{ID: p.ID, Title: p.Title, Path: p.WorkspaceRoot}
			state.dirty = true
		}
	case "project.removed":
		if item.ProjectID != "" {
			delete(state.projects, item.ProjectID)
			state.dirty = true
		}
	case "thread.updated":
		if item.Thread != nil {
			id := item.Thread.ID
			state.threads[id] = struct{}{}
			state.pendingThreads[id] = struct{}{}
			state.dirty = true
		}
	case "thread.patched":
		if item.ThreadID != "" {
			state.threads[item.ThreadID] = struct{}{}
			state.pendingThreads[item.ThreadID] = struct{}{}
			state.dirty = true
		}
	case "thread.removed":
		if item.ThreadID != "" {
			delete(state.threads, item.ThreadID)
			state.pendingThreads[item.ThreadID] = struct{}{}
			state.dirty = true
		}
	}
	return false
}

func (w *ShellWatcher) emitLoop(ctx context.Context, state *shellWatchState) {
	ticker := time.NewTicker(w.coalesce)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ev, ok := takeShellEvent(state)
			if ok {
				w.emitter.Emit(EventShellChanged, ev)
			}
		}
	}
}

func takeShellEvent(state *shellWatchState) (ShellChangedEvent, bool) {
	state.mu.Lock()
	defer state.mu.Unlock()
	if !state.dirty {
		return ShellChangedEvent{}, false
	}
	projects := make([]ShellChangedProject, 0, len(state.projects))
	for _, p := range state.projects {
		projects = append(projects, p)
	}
	sort.Slice(projects, func(i, j int) bool {
		if projects[i].Title != projects[j].Title {
			return projects[i].Title < projects[j].Title
		}
		return projects[i].ID < projects[j].ID
	})
	touched := state.pendingThreads
	if state.full {
		touched = state.threads
	}
	ids := make([]string, 0, len(touched))
	for id := range touched {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	ev := ShellChangedEvent{Projects: projects, ThreadIDs: ids}
	state.dirty = false
	state.full = false
	state.pendingThreads = make(map[string]struct{})
	return ev, true
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
