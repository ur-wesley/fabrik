package canvasapi

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// StreamChatWithGitAccess must keep the documented signature.
var _ func(string, string, string, func(PatchEvent, int, string), bool) (ChatSendOut, error) = StreamChatWithGitAccess

// setupAgentChat starts one full-access Chat thread on a scripted OpenCode
// provider and returns its session.
func setupAgentChat(t *testing.T) (ACPSession, *scriptedChatProvider) {
	t.Helper()
	_, b := setupToolsTestBoard(t)
	ResetForTest()
	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]",
		StartChatOptions{Agent: "general", AccessMode: "full"})
	require.NoError(t, err)
	prov := &scriptedChatProvider{}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle:   SessionHandle{ID: "agent-1", Provider: canvasacp.ProviderOpenCode, BoardID: b.ID, Model: "fake-default"},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	t.Cleanup(func() { clearChatImplementation(sess.ID, "") })
	// The execution resume starts from a fresh provider entry, so the scripted
	// provider must be the one that serves it too.
	prev := liveProviderFor
	liveProviderFor = func(context.Context, string, string) (canvasacp.ACPProvider, error) { return prov, nil }
	t.Cleanup(func() { liveProviderFor = prev })
	return sess, prov
}

// TestAgentTurnResumesImplementationOnce proves the proposal/continuation path:
// the first agent-led turn asks for implementation, the host resumes the same
// user message once in execution policy, and only one assistant message is
// persisted.
func TestAgentTurnResumesImplementationOnce(t *testing.T) {
	sess, prov := setupAgentChat(t)
	var handles []SessionHandle
	var grants []bool
	prov.onSend = func(ctx context.Context, h SessionHandle, msg string, out chan<- PatchEvent) {
		handles = append(handles, h)
		if len(handles) == 1 {
			active, gitWrite, err := canvasstore.AgentTurn(background(), sess.ID, h.HostTurnID)
			assert.NoError(t, err)
			assert.True(t, active)
			grants = append(grants, gitWrite)
			registerChatImplementation(sess.ID, h.HostTurnID)
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "I'll commit the grouped changes locally."}
			return
		}
		out <- PatchEvent{
			Kind:  canvasacp.EventKindText,
			Reply: "Committed abc1234 feat: add a\nCommitted def5678 test: cover a",
		}
	}

	res, err := StreamChatWithGitAccess(sess.ID, commitEverythingMessage, "", nil, true)
	require.NoError(t, err)
	require.Len(t, handles, 2, "one agent turn plus exactly one execution resume")

	require.Equal(t, canvasacp.TurnPolicyAgent, handles[0].TurnPolicy)
	require.Equal(t, "", handles[1].TurnPolicy, "the resume runs the regular execution policy")
	require.Equal(t, handles[0].HostTurnID, handles[1].HostTurnID, "the resume uses the same turn")
	require.Equal(t, "general", handles[1].Agent, "the same primary agent continues")
	require.Equal(t, []bool{true}, grants, "the send's Git ceiling reaches the agent turn")

	body := strings.Join(res.Replies, "\n")
	require.Contains(t, body, "I'll commit the grouped changes locally.")
	require.Contains(t, body, "Committed abc1234")

	msgs, err := canvasstore.ListChatMessages(t.Context(), sess.ID)
	require.NoError(t, err)
	var users, assistants int
	for _, msg := range msgs {
		switch msg.Role {
		case "user":
			users++
		case "assistant":
			assistants++
		}
	}
	require.Equal(t, 1, users, "the user message is persisted once")
	require.Equal(t, 1, assistants, "the agent and execution turns share one assistant message")
	require.Contains(t, msgs[len(msgs)-1].Body, "Committed def5678")
}

// TestAgentTurnHonorsGitWriteFalse proves the per-send remote Git ceiling is
// recorded on the agent grant.
func TestAgentTurnHonorsGitWriteFalse(t *testing.T) {
	sess, prov := setupAgentChat(t)
	var gotGitWrite *bool
	prov.onSend = func(ctx context.Context, h SessionHandle, msg string, out chan<- PatchEvent) {
		active, gitWrite, err := canvasstore.AgentTurn(background(), sess.ID, h.HostTurnID)
		assert.NoError(t, err)
		assert.True(t, active)
		gotGitWrite = &gitWrite
		out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "ok"}
	}

	_, err := StreamChatWithGitAccess(sess.ID, "Show me what is staged.", "", nil, false)
	require.NoError(t, err)
	require.NotNil(t, gotGitWrite)
	require.False(t, *gotGitWrite)
}

// TestAgentTurnDoesNotResumeAfterStreamError proves a failed provider drain
// clears the pending implementation request and never promotes.
func TestAgentTurnDoesNotResumeAfterStreamError(t *testing.T) {
	sess, prov := setupAgentChat(t)
	var handles []SessionHandle
	var turnID string
	prov.onSend = func(ctx context.Context, h SessionHandle, msg string, out chan<- PatchEvent) {
		handles = append(handles, h)
		turnID = h.HostTurnID
		registerChatImplementation(sess.ID, h.HostTurnID)
		out <- PatchEvent{Kind: canvasacp.EventKindError, Title: "provider failed", Detail: "boom"}
	}

	_, err := StreamChatWithGitAccess(sess.ID, commitEverythingMessage, "", nil, true)
	require.Error(t, err)
	require.Len(t, handles, 1, "a failed agent turn never resumes")
	require.False(t, consumeChatImplementation(sess.ID, turnID), "the pending request is cleared on exit")
}

// TestAgentTurnDoesNotResumeAfterAccessRevoked proves a read-only downgrade
// between the proposal and the resume stops promotion.
func TestAgentTurnDoesNotResumeAfterAccessRevoked(t *testing.T) {
	sess, prov := setupAgentChat(t)
	var handles []SessionHandle
	prov.onSend = func(ctx context.Context, h SessionHandle, msg string, out chan<- PatchEvent) {
		handles = append(handles, h)
		registerChatImplementation(sess.ID, h.HostTurnID)
		_, uerr := canvasstore.SetACPSessionAccessMode(background(), sess.ID, canvasstore.AccessModeReadOnly)
		assert.NoError(t, uerr)
		out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "I'll prepare the change."}
	}

	_, err := StreamChatWithGitAccess(sess.ID, commitEverythingMessage, "", nil, true)
	require.NoError(t, err)
	require.Len(t, handles, 1, "revoked access must not resume in execution policy")
	stored, err := GetACPSession(sess.ID)
	require.NoError(t, err)
	require.Equal(t, canvasstore.AccessModeReadOnly, stored.AccessMode)
}

// TestAgentTurnDoesNotResumeAfterNewerMessage proves a newer user message makes
// the grant stale, so a late resume cannot widen an old turn.
func TestAgentTurnDoesNotResumeAfterNewerMessage(t *testing.T) {
	sess, prov := setupAgentChat(t)
	var handles []SessionHandle
	prov.onSend = func(ctx context.Context, h SessionHandle, msg string, out chan<- PatchEvent) {
		handles = append(handles, h)
		registerChatImplementation(sess.ID, h.HostTurnID)
		_, aerr := canvasstore.AppendChatMessage(background(), sess.ID, "user", "never mind, newer request", "", "")
		assert.NoError(t, aerr)
		out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "I'll prepare the change."}
	}

	_, err := StreamChatWithGitAccess(sess.ID, commitEverythingMessage, "", nil, true)
	require.NoError(t, err)
	require.Len(t, handles, 1, "a stale turn never resumes")
}

// TestAgentTurnCancellationDropsImplementation proves a cancelled turn clears
// its pending continuation and never resumes.
func TestAgentTurnCancellationDropsImplementation(t *testing.T) {
	sess, prov := setupAgentChat(t)
	var handles []SessionHandle
	var turnID string
	prov.onSend = func(ctx context.Context, h SessionHandle, msg string, out chan<- PatchEvent) {
		handles = append(handles, h)
		turnID = h.HostTurnID
		registerChatImplementation(sess.ID, h.HostTurnID)
		defaultActiveTurns.cancel(sess.ID)
		out <- PatchEvent{Kind: canvasacp.EventKindActivity, Title: "Cancelled", Status: "cancelled"}
	}

	_, err := StreamChatWithGitAccess(sess.ID, commitEverythingMessage, "", nil, true)
	require.NoError(t, err)
	require.Len(t, handles, 1, "a cancelled turn never resumes")
	require.False(t, consumeChatImplementation(sess.ID, turnID), "the pending request is cleared on exit")
}
