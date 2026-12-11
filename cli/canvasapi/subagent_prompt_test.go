package canvasapi

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

// subagentQuestionRecorder records interactive answers for subagent question tests.
type subagentQuestionRecorder struct {
	answered map[string]map[string]any
	rejected []string
	mu       sync.Mutex
}

func newSubagentQuestionRecorder() *subagentQuestionRecorder {
	return &subagentQuestionRecorder{answered: map[string]map[string]any{}}
}

func (r *subagentQuestionRecorder) ReplyQuestion(
	_ context.Context, _ canvasacp.SessionHandle, formID string, answer map[string]any,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.answered[formID] = answer
	return nil
}

func (r *subagentQuestionRecorder) RejectQuestion(
	_ context.Context, _ canvasacp.SessionHandle, formID string,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rejected = append(r.rejected, formID)
	return nil
}

func (r *subagentQuestionRecorder) ReplyPermission(
	_ context.Context, _ canvasacp.SessionHandle, requestID, decision, message string,
) error {
	return nil
}

func subagentTestQuestion(id string) *canvasacp.QuestionRequest {
	return &canvasacp.QuestionRequest{
		ID:    id,
		Title: "Pick one?",
		Fields: []canvasacp.QuestionField{
			{
				Key: "choice", Title: "Choice?", Type: "select",
				Options: []canvasacp.QuestionOption{
					{Value: "A", Label: "Alpha"},
					{Value: "B", Label: "Beta"},
				},
			},
		},
	}
}

// TestSubagentQuestionForwardedThenDefaulted: when the forwarder fails (parent
// chat unreachable), the child run still answers with the safe default and
// never rejects the question.
func TestSubagentQuestionForwardedThenDefaulted(t *testing.T) {
	q := subagentTestQuestion("q-default")
	rec := newSubagentQuestionRecorder()
	fwdErr := fmt.Errorf("parent chat unreachable: %w", context.DeadlineExceeded)
	forward := func(context.Context, *canvasacp.QuestionRequest) (QuestionReply, error) {
		return nil, fwdErr
	}
	require.NoError(t, replySubagentChildQuestion(
		context.Background(), rec, canvasacp.SessionHandle{}, q, forward,
	))
	assert.Equal(t, map[string]any(defaultQuestionAnswer(q)), rec.answered["q-default"])
	assert.Empty(t, rec.rejected, "a defaulted subagent question must never be rejected")
}

// TestSubagentQuestionForwardedAnswer: when the parent chat answers, the child
// run receives exactly that answer.
func TestSubagentQuestionForwardedAnswer(t *testing.T) {
	q := subagentTestQuestion("q-answer")
	rec := newSubagentQuestionRecorder()
	forward := func(context.Context, *canvasacp.QuestionRequest) (QuestionReply, error) {
		return QuestionReply{"answer": "B"}, nil
	}
	require.NoError(t, replySubagentChildQuestion(
		context.Background(), rec, canvasacp.SessionHandle{}, q, forward,
	))
	assert.Equal(t, "B", rec.answered["q-answer"]["answer"])
	assert.Empty(t, rec.rejected)
}

// TestSubagentQuestionHostOffline: a host-offline forwarder error answers with
// the default and narrates it on the run's event callback.
func TestSubagentQuestionHostOffline(t *testing.T) {
	q := subagentTestQuestion("q-offline")
	ch := make(chan PatchEvent, 2)
	ch <- PatchEvent{Kind: canvasacp.EventKindQuestion, Question: q}
	close(ch)
	rec := newSubagentQuestionRecorder()
	var forwarded []PatchEvent
	offline := fmt.Errorf("fabrik: the Fabrik desktop/headless host is not running (host health probe failed)")
	forward := func(context.Context, *canvasacp.QuestionRequest) (QuestionReply, error) {
		return nil, offline
	}
	_, _, _, err := streamSubagentChildReply(
		context.Background(), rec, canvasacp.SessionHandle{}, ch,
		func(ev PatchEvent) { forwarded = append(forwarded, ev) }, forward,
	)
	require.NoError(t, err, "an unanswered subagent question must not fail the run")
	assert.Equal(t, map[string]any(defaultQuestionAnswer(q)), rec.answered["q-offline"])
	assert.Empty(t, rec.rejected)
	require.Len(t, forwarded, 1, "expected the auto-answer narration, got %+v", forwarded)
	assert.Equal(t, canvasacp.EventKindActivity, forwarded[0].Kind)
	assert.Equal(t, "Subagent question auto-answered", forwarded[0].Title)
	assert.Contains(t, forwarded[0].Detail, "A", "the narration names the chosen answer: %q", forwarded[0].Detail)
}

// TestDefaultQuestionAnswerPicksFirstOption: without a recommended marker the
// default answers every option field with its first option.
func TestDefaultQuestionAnswerPicksFirstOption(t *testing.T) {
	q := subagentTestQuestion("q-opt")
	assert.Equal(t, QuestionReply{"choice": "A"}, defaultQuestionAnswer(q))
}

// TestDefaultQuestionAnswerFreeText: fields without options, and questions
// without fields, fall back to the free-text assumption.
func TestDefaultQuestionAnswerFreeText(t *testing.T) {
	const want = "No answer from the user; proceed with your best judgment and state the assumption."
	assert.Equal(t, QuestionReply{"answer": want}, defaultQuestionAnswer(nil))
	assert.Equal(t, QuestionReply{"answer": want},
		defaultQuestionAnswer(&canvasacp.QuestionRequest{ID: "q-empty"}))
	q := &canvasacp.QuestionRequest{ID: "q-text", Fields: []canvasacp.QuestionField{
		{Key: "note", Title: "Note?", Type: "text"},
	}}
	assert.Equal(t, QuestionReply{"note": want}, defaultQuestionAnswer(q))
}

// TestSubagentPromptForwarderHostOffline: without host env the production
// forwarder fails fast so the caller falls back to the default answer.
func TestSubagentPromptForwarderHostOffline(t *testing.T) {
	t.Setenv("FABRIK_HOST_TOKEN", "")
	t.Setenv("FABRIK_SESSION_ID", "")
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	assert.Equal(t, 11*time.Minute, subagentPromptHostTimeout,
		"the prompt POST must outlast the 10-minute bridge wait")
	_, err := hostSubagentPromptForwarder("run-off")(context.Background(), subagentTestQuestion("q-x"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "FABRIK_HOST_TOKEN")
}

// TestSubagentPromptForwarderRoundTrip: the production forwarder POSTs the
// child question to /v1/subagent/prompt and returns the parent chat's answer.
func TestSubagentPromptForwarderRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", dir)
	ResetForTest()
	t.Cleanup(ResetForTest)
	h := NewHostDispatchHandler(HostDispatchDeps{})
	srv, err := hostipc.NewServer(dir, &h)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, srv.Close()) })
	token := srv.MintSession("sess-9", "board-9")
	t.Setenv("FABRIK_HOST_TOKEN", token)
	t.Setenv("FABRIK_SESSION_ID", "sess-9")

	prev := GetPromptBridge()
	SetPromptBridge(DefaultPromptBridge())
	t.Cleanup(func() { SetPromptBridge(prev) })
	replied := make(chan struct{})
	go func() {
		defer close(replied)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if pending := ListForwardedPrompts("board-9", "sess-9"); len(pending) > 0 {
				//nolint:errcheck // test helper: a failed reply fails the forward below.
				_ = GetPromptBridge().ReplyForwardedQuestion("run-9", "q-9", QuestionReply{"choice": "B"})
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	answer, err := hostSubagentPromptForwarder("run-9")(context.Background(), subagentTestQuestion("q-9"))
	require.NoError(t, err)
	assert.Equal(t, "B", answer["choice"])
	<-replied
}

// TestSubagentPromptForwarderPrefersCtxOverEnv: per-session creds carried by
// ctx (shared MCP daemon: process env has no token) still reach the host.
func TestSubagentPromptForwarderPrefersCtxOverEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", dir)
	t.Setenv("FABRIK_HOST_TOKEN", "")
	t.Setenv("FABRIK_SESSION_ID", "")
	t.Setenv("FABRIK_TURN_ID", "")
	ResetForTest()
	t.Cleanup(ResetForTest)
	h := NewHostDispatchHandler(HostDispatchDeps{})
	srv, err := hostipc.NewServer(dir, &h)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, srv.Close()) })
	token := srv.MintSession("sess-ctx", "board-ctx")

	prev := GetPromptBridge()
	SetPromptBridge(DefaultPromptBridge())
	t.Cleanup(func() { SetPromptBridge(prev) })
	replied := make(chan struct{})
	go func() {
		defer close(replied)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if pending := ListForwardedPrompts("board-ctx", "sess-ctx"); len(pending) > 0 {
				//nolint:errcheck // test helper: a failed reply fails the forward below.
				_ = GetPromptBridge().ReplyForwardedQuestion("run-ctx", "q-ctx", QuestionReply{"choice": "B"})
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	ctx := WithSubagentEnv(context.Background(), SubagentEnvOverride{
		HostToken: token, SessionID: "sess-ctx", BoardID: "board-ctx",
	})
	answer, err := hostSubagentPromptForwarder("run-ctx")(ctx, subagentTestQuestion("q-ctx"))
	require.NoError(t, err, "ctx-carried creds must reach the host even with an empty process env")
	assert.Equal(t, "B", answer["choice"])
	<-replied
}

// TestSubagentQuestionCancelAbortsWithoutDefault: cancelling the run while the
// forward blocks returns the context error and never replies a default.
func TestSubagentQuestionCancelAbortsWithoutDefault(t *testing.T) {
	q := subagentTestQuestion("q-cancel")
	rec := newSubagentQuestionRecorder()
	ctx, cancel := context.WithCancel(context.Background())
	forward := func(ctx context.Context, _ *canvasacp.QuestionRequest) (QuestionReply, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	done := make(chan error, 1)
	go func() {
		done <- replySubagentChildQuestion(ctx, rec, canvasacp.SessionHandle{}, q, forward)
	}()
	cancel()
	select {
	case err := <-done:
		require.Error(t, err)
		assert.ErrorIs(t, err, context.Canceled)
	case <-time.After(5 * time.Second):
		t.Fatal("cancel did not abort a blocked forward")
	}
	assert.Empty(t, rec.answered, "a cancelled run must not reply a default answer")
	assert.Empty(t, rec.rejected)
}

// TestDirectSubagentPromptForwarderInProcess: the host-process workflow path
// answers through the in-process bridge with no HTTP.
func TestDirectSubagentPromptForwarderInProcess(t *testing.T) {
	prev := GetPromptBridge()
	SetPromptBridge(NewPromptBridge(nil, 5*time.Second))
	t.Cleanup(func() { SetPromptBridge(prev) })
	q := subagentTestQuestion("q-direct")
	done := make(chan QuestionReply, 1)
	go func() {
		answer, err := directSubagentPromptForwarder("workflow:node-1", "b-direct", "sess-direct")(context.Background(), q)
		if err != nil {
			return
		}
		done <- answer
	}()
	require.Eventually(t, func() bool {
		return len(ListForwardedPrompts("b-direct", "sess-direct")) > 0
	}, 2*time.Second, 10*time.Millisecond)
	require.NoError(t, GetPromptBridge().ReplyForwardedQuestion("workflow:node-1", "q-direct", QuestionReply{"choice": "B"}))
	select {
	case answer := <-done:
		assert.Equal(t, "B", answer["choice"])
	case <-time.After(5 * time.Second):
		t.Fatal("in-process forward did not resolve")
	}
}
