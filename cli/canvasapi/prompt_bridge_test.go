package canvasapi

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestPromptBridgeQuestionRoundTrip(t *testing.T) {
	bridge := NewPromptBridge(func(name, bid, sid string, p map[string]any) {
		assert.Equal(t, CanvasEventChatPromptForwarded, name)
	}, 5*time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	type result struct {
		reply QuestionReply
		err   error
	}
	out := make(chan result, 1)
	go func() {
		reply, err := bridge.ForwardQuestion(ctx, ForwardedPromptRequest{
			BoardID: "b1", OriginSessionID: "cas-parent", SourceKind: "job",
			SourceID: "job-1", RequestID: "q-1",
			Question: &canvasacp.QuestionRequest{ID: "q-1", Title: "Pick one?"},
		})
		out <- result{reply: reply, err: err}
	}()
	time.Sleep(50 * time.Millisecond)
	pending := bridge.ListForwardedPrompts("b1", "cas-parent")
	require.Len(t, pending, 1)
	assert.Equal(t, "q-1", pending[0].RequestID)
	require.NoError(t, bridge.ReplyForwardedQuestion("job-1", "q-1", QuestionReply{"choice": "a"}))
	res := <-out
	require.NoError(t, res.err)
	assert.Equal(t, "a", res.reply["choice"])
	assert.Empty(t, bridge.ListForwardedPrompts("b1", "cas-parent"))
}

func TestPromptBridgePermissionRoundTrip(t *testing.T) {
	bridge := NewPromptBridge(nil, 5*time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	type result struct {
		err   error
		reply PermissionReply
	}
	out := make(chan result, 1)
	go func() {
		reply, err := bridge.ForwardPermission(ctx, ForwardedPromptRequest{
			BoardID: "b1", OriginSessionID: "cas-parent", SourceKind: "delegate",
			SourceID: "task-1", RequestID: "perm-1",
			Permission: &canvasacp.PermissionRequest{ID: "perm-1", Action: "bash"},
		})
		out <- result{reply: reply, err: err}
	}()
	time.Sleep(50 * time.Millisecond)
	require.NoError(t, bridge.ReplyForwardedPermission("task-1", "perm-1", PermissionReply{Decision: "once"}))
	res := <-out
	require.NoError(t, res.err)
	assert.Equal(t, "once", res.reply.Decision)
}

func TestPromptBridgeTimeout(t *testing.T) {
	bridge := NewPromptBridge(nil, 60*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err := bridge.ForwardQuestion(ctx, ForwardedPromptRequest{
		BoardID: "b1", OriginSessionID: "cas-parent", SourceKind: "job",
		SourceID: "job-t", RequestID: "q-t",
		Question: &canvasacp.QuestionRequest{ID: "q-t", Title: "?"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "timed out")
}

func TestPromptBridgeCancelForSource(t *testing.T) {
	bridge := NewPromptBridge(nil, 5*time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := bridge.ForwardQuestion(ctx, ForwardedPromptRequest{
			BoardID: "b1", OriginSessionID: "cas-parent", SourceKind: "job",
			SourceID: "job-c", RequestID: "q-c",
			Question: &canvasacp.QuestionRequest{ID: "q-c"},
		})
		done <- err
	}()
	time.Sleep(50 * time.Millisecond)
	bridge.CancelForSource("job-c")
	select {
	case err := <-done:
		require.Error(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("cancel did not unblock waiter")
	}
}

// fakeInteractive records headless control replies for fallback tests.
type fakeInteractive struct {
	questionRejected []string
	questionAnswered map[string]map[string]any
	permReplied      []string
}

func (f *fakeInteractive) ReplyQuestion(
	_ context.Context, _ canvasacp.SessionHandle, formID string, answer map[string]any,
) error {
	if f.questionAnswered == nil {
		f.questionAnswered = map[string]map[string]any{}
	}
	f.questionAnswered[formID] = answer
	return nil
}
func (f *fakeInteractive) RejectQuestion(_ context.Context, _ canvasacp.SessionHandle, formID string) error {
	f.questionRejected = append(f.questionRejected, formID)
	return nil
}
func (f *fakeInteractive) ReplyPermission(
	_ context.Context, _ canvasacp.SessionHandle, requestID, decision, message string,
) error {
	f.permReplied = append(f.permReplied, requestID+":"+decision)
	return nil
}

func TestHeadlessFallbackWithoutOriginSession(t *testing.T) {
	prev := GetPromptBridge()
	SetPromptBridge(NewPromptBridge(nil, time.Second))
	defer SetPromptBridge(prev)
	fake := &fakeInteractive{}
	handle := canvasacp.SessionHandle{AccessMode: "full"}
	job := canvasstore.QueueJob{ID: "job-x", BoardID: "b1"}
	ev := canvasacp.PatchEvent{
		Kind:     canvasacp.EventKindQuestion,
		Question: &canvasacp.QuestionRequest{ID: "q-headless"},
	}
	handled, err := handleHeadlessQueueControlEvent(context.Background(), fake, handle, ev, job)
	assert.True(t, handled)
	require.Error(t, err, "headless question with no origin session must still fail the job")
	assert.Contains(t, fake.questionRejected, "q-headless")
}
