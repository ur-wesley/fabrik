package canvasapi

import (
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// Wave 4 control-plane hooks: the GUI/headless host registers its live emit
// function and ChatContinuationService once at startup so run/delegate
// completions wake origin threads even when the completing code path lives in
// canvasapi (thread_delegate goroutine, scheduler executor). Without a host
// (plain CLI runs) emit is a no-op and the continuation is a passive instance
// that only persists summaries.

//nolint:gochecknoglobals // process-wide hooks are intentionally global and mutex-guarded.
var controlPlaneHooks = struct {
	sync.RWMutex
	emit         EmitFunc
	continuation *ChatContinuationService
}{}

// SetControlPlaneHooks installs the host's emit function and continuation
// service. Either may be nil (unit tests pass a recording emit and no-op
// drain). Delegate/run completions use these instead of ad-hoc instances.
func SetControlPlaneHooks(emit EmitFunc, cont *ChatContinuationService) {
	controlPlaneHooks.Lock()
	controlPlaneHooks.emit = emit
	controlPlaneHooks.continuation = cont
	controlPlaneHooks.Unlock()
}

// controlEmit returns the registered emit function, or nil when no host
// registered one.
func controlEmit() EmitFunc {
	controlPlaneHooks.RLock()
	defer controlPlaneHooks.RUnlock()
	return controlPlaneHooks.emit
}

// controlContinuation returns the registered continuation service, or a
// passive instance (nil emit, nil drain) when no host registered one.
func controlContinuation() *ChatContinuationService {
	controlPlaneHooks.RLock()
	defer controlPlaneHooks.RUnlock()
	if controlPlaneHooks.continuation != nil {
		return controlPlaneHooks.continuation
	}
	return NewChatContinuationService(nil, nil)
}

// emitControlEvent publishes a control-plane event with board_id and
// session_id carried inside the payload so remote scoping (ResBoard /
// ResChatSession via board_id/session_id keys) attributes it without extra
// lookups. Nil emit is a safe no-op.
func emitControlEvent(name, boardID, sessionID string, payload map[string]any) {
	emit := controlEmit()
	if emit == nil {
		return
	}
	if payload == nil {
		payload = map[string]any{}
	}
	if strings.TrimSpace(boardID) != "" {
		if _, ok := payload["board_id"]; !ok {
			payload["board_id"] = strings.TrimSpace(boardID)
		}
	}
	if strings.TrimSpace(sessionID) != "" {
		if _, ok := payload["session_id"]; !ok {
			payload["session_id"] = strings.TrimSpace(sessionID)
		}
	}
	func() {
		defer func() { _ = recover() }()
		emit(name, strings.TrimSpace(boardID), strings.TrimSpace(sessionID), payload)
	}()
}

// emitDelegateUpdated publishes a canvas-delegate-updated event for a
// delegated task transition. GUI layers subscribe to this instead of polling
// ListDelegatedTasks.
func emitDelegateUpdated(boardID, parentSessionID string, task canvasstore.DelegatedTask) {
	emitControlEvent(CanvasEventDelegateUpdated, boardID, parentSessionID, map[string]any{
		"task_id":          strings.TrimSpace(task.ID),
		"status":           strings.TrimSpace(task.Status),
		"agent":            strings.TrimSpace(task.Agent),
		"child_session_id": strings.TrimSpace(task.ChildSessionID),
		"summary":          truncateFirstLine(strings.TrimSpace(task.Summary), 400),
		"error_text":       truncateFirstLine(strings.TrimSpace(task.ErrorText), 240),
	})
}
