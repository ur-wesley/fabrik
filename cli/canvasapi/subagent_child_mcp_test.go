package canvasapi

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// permissionRecorder records the answers a child stream hands back to its
// provider.
type permissionRecorder struct {
	replies []permissionAnswer
	rejectQ []string
	mu      sync.Mutex
}

// permissionAnswer is one recorded ReplyPermission call.
type permissionAnswer struct {
	requestID string
	decision  string
	message   string
}

func (r *permissionRecorder) ReplyQuestion(context.Context, canvasacp.SessionHandle, string, map[string]any) error {
	return nil
}

func (r *permissionRecorder) RejectQuestion(_ context.Context, _ canvasacp.SessionHandle, formID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rejectQ = append(r.rejectQ, formID)
	return nil
}

func (r *permissionRecorder) ReplyPermission(
	_ context.Context, _ canvasacp.SessionHandle, requestID, decision, message string,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.replies = append(r.replies, permissionAnswer{requestID: requestID, decision: decision, message: message})
	return nil
}

// answers returns the recorded permission answers.
func (r *permissionRecorder) answers() []permissionAnswer {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]permissionAnswer(nil), r.replies...)
}

// runChildPermission drains one child stream carrying perms through the child
// reply helper and returns the forwarded events.
func runChildPermission(
	t *testing.T, mode string, rec *permissionRecorder, perms ...*canvasacp.PermissionRequest,
) []PatchEvent {
	t.Helper()
	ch := make(chan PatchEvent, len(perms)+1)
	for _, perm := range perms {
		ch <- PatchEvent{Kind: canvasacp.EventKindPermission, Permission: perm}
	}
	ch <- PatchEvent{Kind: canvasacp.EventKindToolStart, TaskID: "t1", Title: "read"}
	close(ch)

	var forwarded []PatchEvent
	handle := canvasacp.SessionHandle{AccessMode: mode}
	reply, tokensIn, tokensOut, err := streamSubagentChildReply(
		context.Background(), rec, handle, ch,
		func(ev PatchEvent) { forwarded = append(forwarded, ev) }, nil,
	)
	require.NoError(t, err)
	require.NotEmpty(t, reply, "the child turn still logs the events it ran")
	assert.Zero(t, tokensIn, "permission prompts carry no usage")
	assert.Zero(t, tokensOut, "permission prompts carry no usage")
	return forwarded
}

// TestSubagentChildPermissionReadOnlyRejectsWrite: a read-only child must be
// told no for edit/execute requests instead of being auto-approved.
func TestSubagentChildPermissionReadOnlyRejectsWrite(t *testing.T) {
	rec := &permissionRecorder{}
	forwarded := runChildPermission(t, canvasstore.AccessModeReadOnly, rec,
		&canvasacp.PermissionRequest{ID: "p1", Action: "edit", Resources: []string{"main.go"}},
		&canvasacp.PermissionRequest{ID: "p2", Action: "execute", Command: "go test ./..."},
		&canvasacp.PermissionRequest{ID: "p3", Action: "write"},
	)

	answers := rec.answers()
	require.Len(t, answers, 3)
	for _, ans := range answers {
		assert.Equal(t, "reject", ans.decision, "request %s must be rejected", ans.requestID)
	}
	require.Len(t, forwarded, 1, "answered control events never reach the parent turn")
	assert.Equal(t, canvasacp.EventKindToolStart, forwarded[0].Kind)
}

// TestSubagentChildPermissionReadOnlyAllowsReads: a read-only child keeps
// working for read/search requests.
func TestSubagentChildPermissionReadOnlyAllowsReads(t *testing.T) {
	rec := &permissionRecorder{}
	runChildPermission(t, canvasstore.AccessModeReadOnly, rec,
		&canvasacp.PermissionRequest{ID: "p1", Action: "read", Resources: []string{"main.go"}},
	)

	answers := rec.answers()
	require.Len(t, answers, 1)
	assert.Equal(t, "once", answers[0].decision)
}

// TestSubagentChildPermissionWriteChildAllowsOnce: a write-capable child is
// never blocked waiting for a human, so every request is allowed once.
func TestSubagentChildPermissionWriteChildAllowsOnce(t *testing.T) {
	rec := &permissionRecorder{}
	runChildPermission(t, canvasstore.AccessModeFull, rec,
		&canvasacp.PermissionRequest{ID: "p1", Action: "edit", Resources: []string{"main.go"}},
		&canvasacp.PermissionRequest{ID: "p2", Action: "execute", Command: "go build ./..."},
	)

	answers := rec.answers()
	require.Len(t, answers, 2)
	for _, ans := range answers {
		assert.Equal(t, "once", ans.decision, "write child %s runs headless", ans.requestID)
	}
}

// TestSubagentChildPermissionNeedsWrite: the classifier covers the action names
// the ACP, opencode, and claude drivers emit.
func TestSubagentChildPermissionNeedsWrite(t *testing.T) {
	write := []*canvasacp.PermissionRequest{
		{Action: "edit"},
		{Action: "Execute"},
		{Action: "write"},
		{Action: "delete"},
		{Action: "move"},
		{Action: "bash"},
		{Action: "tool", Edit: &canvasacp.ToolEditEvent{}},
		{Action: "tool", Command: "rm -rf build"},
		{Action: "Bash(go test)"},
	}
	for _, perm := range write {
		assert.True(t, subagentPermissionNeedsWrite(perm), "action %q writes", perm.Action)
	}
	read := []*canvasacp.PermissionRequest{
		{Action: "read"},
		{Action: "search"},
		{Action: "think"},
		{Action: "fetch"},
		{Action: "glob"},
		{},
	}
	for _, perm := range read {
		assert.False(t, subagentPermissionNeedsWrite(perm), "action %q is read-only", perm.Action)
	}
}
