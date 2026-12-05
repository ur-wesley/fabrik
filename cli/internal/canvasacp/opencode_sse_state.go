package canvasacp

import (
	"strings"
	"time"
)

//nolint:gochecknoglobals // overridable in unit tests to verify parent-idle SSE grace timeout cleanly.
var openCodeAsyncParentGrace = 45 * time.Second

type openCodeSSEState struct {
	toolNames              map[string]string
	toolInputs             map[string]string
	toolStartAt            map[string]time.Time
	childParentTask        map[string]string
	childAgent             map[string]string
	activeChildren         map[string]struct{}
	allChildrenDoneAt      time.Time
	parentSessionID        string
	awaitingParentFollowUp bool
	parentActiveAfterKids  bool
}

func newOpenCodeSSEState(parentSessionID string) *openCodeSSEState {
	return &openCodeSSEState{
		parentSessionID: parentSessionID,
		toolNames:       map[string]string{},
		toolInputs:      map[string]string{},
		toolStartAt:     map[string]time.Time{},
		childParentTask: map[string]string{},
		childAgent:      map[string]string{},
		activeChildren:  map[string]struct{}{},
	}
}

func (st *openCodeSSEState) allowsSession(sessionID string) bool {
	if sessionID == "" || sessionID == st.parentSessionID {
		return true
	}
	_, ok := st.activeChildren[sessionID]
	return ok
}

func (st *openCodeSSEState) trackChild(id string) {
	id = strings.TrimSpace(id)
	if id == "" || id == st.parentSessionID {
		return
	}
	st.activeChildren[id] = struct{}{}
	st.awaitingParentFollowUp = true
}

func (st *openCodeSSEState) untrackChild(id string) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	if _, ok := st.activeChildren[id]; !ok {
		return
	}
	delete(st.activeChildren, id)
	if len(st.activeChildren) == 0 {
		st.allChildrenDoneAt = time.Now()
	}
}

func (st *openCodeSSEState) noteParentActivity() {
	if st.awaitingParentFollowUp && len(st.activeChildren) == 0 {
		st.parentActiveAfterKids = true
	}
}

func (st *openCodeSSEState) finishTurnOnParentIdle() bool {
	if len(st.activeChildren) > 0 {
		return false
	}
	if !st.awaitingParentFollowUp || st.parentActiveAfterKids {
		return true
	}
	return !st.allChildrenDoneAt.IsZero() && time.Since(st.allChildrenDoneAt) >= openCodeAsyncParentGrace
}

func (st *openCodeSSEState) graceRemaining() (time.Duration, bool) {
	if len(st.activeChildren) > 0 || !st.awaitingParentFollowUp ||
		st.parentActiveAfterKids || st.allChildrenDoneAt.IsZero() {
		return 0, false
	}
	rem := openCodeAsyncParentGrace - time.Since(st.allChildrenDoneAt)
	if rem < 0 {
		rem = 0
	}
	return rem, true
}

func extractAsyncChildSessionID(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	lower := strings.ToLower(text)
	const needle = "sessionid:"
	if i := strings.Index(lower, needle); i >= 0 {
		rest := strings.TrimSpace(text[i+len(needle):])
		if j := strings.IndexAny(rest, " \t\n\r\"',)"); j >= 0 {
			rest = rest[:j]
		}
		if strings.HasPrefix(rest, "ses_") {
			return rest
		}
	}
	for _, tok := range strings.Fields(text) {
		if strings.HasPrefix(tok, "ses_") {
			return strings.Trim(tok, "\"',)")
		}
	}
	return ""
}

func isOpenCodeDelegationTool(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "subagent", "task", "delegate":
		return true
	default:
		return false
	}
}
