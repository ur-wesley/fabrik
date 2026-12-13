package canvasstore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupAgentTurn(t *testing.T) (context.Context, ACPSession, ChatMessage) {
	t.Helper()
	ctx, b := setupBoard(t)
	sess, err := CreateACPSessionWithOptions(ctx, b.ID, "opencode", "m", "[]", CreateACPSessionOptions{})
	require.NoError(t, err)
	msg, err := AppendChatMessage(ctx, sess.ID, "user", "git commit everything", "", "")
	require.NoError(t, err)
	return ctx, sess, msg
}

func TestAgentTurnRequiresGrantedToolsTurn(t *testing.T) {
	ctx, sess, msg := setupAgentTurn(t)

	require.NoError(t, BeginChatPolicy(ctx, sess.ID, "turn-1", msg.ID, "tools"))
	active, gitWrite, err := AgentTurn(ctx, sess.ID, "turn-1")
	require.NoError(t, err)
	assert.False(t, active, "a plain tools turn is not an agent turn")
	assert.False(t, gitWrite)

	require.NoError(t, BeginAgentTurn(ctx, sess.ID, "turn-1", msg.ID, true))
	active, gitWrite, err = AgentTurn(ctx, sess.ID, "turn-1")
	require.NoError(t, err)
	assert.True(t, active)
	assert.True(t, gitWrite)

	active, _, err = AgentTurn(ctx, sess.ID, "turn-2")
	require.NoError(t, err)
	assert.False(t, active, "another turn id never reuses the grant")

	require.Error(t, BeginAgentTurn(ctx, sess.ID, "turn-2", msg.ID, true), "stale turn id")
	require.Error(t, BeginAgentTurn(ctx, sess.ID, "turn-1", "ccm-other", true), "mismatched message")
}

func TestBeginAgentTurnRejectsReadTurnAndUnmanagedTurn(t *testing.T) {
	ctx, sess, msg := setupAgentTurn(t)

	require.Error(t, BeginAgentTurn(ctx, sess.ID, "turn-1", msg.ID, true), "no policy yet")

	require.NoError(t, BeginChatPolicy(ctx, sess.ID, "turn-1", msg.ID, "read"))
	require.Error(t, BeginAgentTurn(ctx, sess.ID, "turn-1", msg.ID, true), "read-only turn")

	require.NoError(t, BeginChatPolicy(ctx, sess.ID, "turn-1", msg.ID, "execute"))
	require.Error(t, BeginAgentTurn(ctx, sess.ID, "turn-1", msg.ID, true), "execute is not an ordinary agent turn")
}

func TestAgentTurnInvalidation(t *testing.T) {
	t.Run("newer user message", func(t *testing.T) {
		ctx, sess, msg := setupAgentTurn(t)
		require.NoError(t, BeginChatPolicy(ctx, sess.ID, "turn-1", msg.ID, "tools"))
		require.NoError(t, BeginAgentTurn(ctx, sess.ID, "turn-1", msg.ID, true))

		_, err := AppendChatMessage(ctx, sess.ID, "user", "and how do I commit?", "", "")
		require.NoError(t, err)
		active, gitWrite, err := AgentTurn(ctx, sess.ID, "turn-1")
		require.NoError(t, err)
		assert.False(t, active, "the grant belongs to the previous user message")
		assert.False(t, gitWrite)
	})

	t.Run("end chat policy", func(t *testing.T) {
		ctx, sess, msg := setupAgentTurn(t)
		require.NoError(t, BeginChatPolicy(ctx, sess.ID, "turn-1", msg.ID, "tools"))
		require.NoError(t, BeginAgentTurn(ctx, sess.ID, "turn-1", msg.ID, true))

		require.NoError(t, EndChatPolicy(ctx, sess.ID, "turn-1"))
		active, _, err := AgentTurn(ctx, sess.ID, "turn-1")
		require.NoError(t, err)
		assert.False(t, active)
	})

	t.Run("policy replacement", func(t *testing.T) {
		ctx, sess, msg := setupAgentTurn(t)
		require.NoError(t, BeginChatPolicy(ctx, sess.ID, "turn-1", msg.ID, "tools"))
		require.NoError(t, BeginAgentTurn(ctx, sess.ID, "turn-1", msg.ID, true))

		require.NoError(t, BeginChatPolicy(ctx, sess.ID, "turn-2", msg.ID, "tools"))
		active, _, err := AgentTurn(ctx, sess.ID, "turn-2")
		require.NoError(t, err)
		assert.False(t, active, "a replacement turn starts without a grant")

		active, _, err = AgentTurn(ctx, sess.ID, "turn-1")
		require.NoError(t, err)
		assert.False(t, active)
	})

	t.Run("execute continuation", func(t *testing.T) {
		ctx, sess, msg := setupAgentTurn(t)
		require.NoError(t, BeginChatPolicy(ctx, sess.ID, "turn-1", msg.ID, "tools"))
		require.NoError(t, BeginAgentTurn(ctx, sess.ID, "turn-1", msg.ID, true))

		require.NoError(t, BeginChatPolicy(ctx, sess.ID, "turn-1", msg.ID, "execute"))
		active, gitWrite, err := AgentTurn(ctx, sess.ID, "turn-1")
		require.NoError(t, err)
		assert.False(t, active, "execute revokes the old agent scope")
		assert.False(t, gitWrite)
	})

	t.Run("identical republish keeps grant", func(t *testing.T) {
		ctx, sess, msg := setupAgentTurn(t)
		require.NoError(t, BeginChatPolicy(ctx, sess.ID, "turn-1", msg.ID, "tools"))
		require.NoError(t, BeginAgentTurn(ctx, sess.ID, "turn-1", msg.ID, false))
		require.NoError(t, BeginChatPolicy(ctx, sess.ID, "turn-1", msg.ID, "tools"))

		active, gitWrite, err := AgentTurn(ctx, sess.ID, "turn-1")
		require.NoError(t, err)
		assert.True(t, active)
		assert.False(t, gitWrite)
	})
}

func TestClaimAgentActionIsIdempotent(t *testing.T) {
	ctx, sess, msg := setupAgentTurn(t)
	require.NoError(t, BeginChatPolicy(ctx, sess.ID, "turn-1", msg.ID, "tools"))

	_, _, err := ClaimAgentAction(ctx, sess.ID, "turn-1", "git_commit", "group-1")
	require.Error(t, err, "a claim needs an agent turn")

	require.NoError(t, BeginAgentTurn(ctx, sess.ID, "turn-1", msg.ID, true))

	won, prior, err := ClaimAgentAction(ctx, sess.ID, "turn-1", "git_commit", "group-1")
	require.NoError(t, err)
	assert.True(t, won)
	assert.Empty(t, prior)

	won, prior, err = ClaimAgentAction(ctx, sess.ID, "turn-1", "git_commit", "group-1")
	require.NoError(t, err)
	assert.False(t, won, "a replay never wins the same action")
	assert.Empty(t, prior, "an in-progress action reports no prior result")

	_, _, err = ClaimAgentAction(ctx, sess.ID, "turn-1", "git_commit", "group-2")
	require.Error(t, err, "a competing key for the same operation is rejected")

	require.Error(t, FinishAgentAction(ctx, sess.ID, "turn-1", "git_commit", "group-2", "x"))
	require.Error(t, FinishAgentAction(ctx, sess.ID, "turn-9", "git_commit", "group-1", "x"))
	require.Error(t, FinishAgentAction(ctx, sess.ID, "turn-1", "git_push", "group-1", "x"))

	require.NoError(t, FinishAgentAction(ctx, sess.ID, "turn-1", "git_commit", "group-1", "abc1234"))

	won, prior, err = ClaimAgentAction(ctx, sess.ID, "turn-1", "git_commit", "group-1")
	require.NoError(t, err)
	assert.False(t, won)
	assert.Equal(t, "abc1234", prior, "a finished action replays its recorded result")

	require.NoError(t, FinishAgentAction(ctx, sess.ID, "turn-1", "git_commit", "group-1", "abc1234"))
	require.Error(t, FinishAgentAction(ctx, sess.ID, "turn-1", "git_commit", "group-1", "def5678"),
		"a conflicting result cannot overwrite the record")
}

func TestAgentActionScopeFollowsTurnMessageAndSession(t *testing.T) {
	ctx, b := setupBoard(t)
	first, err := CreateACPSessionWithOptions(ctx, b.ID, "opencode", "m", "[]", CreateACPSessionOptions{})
	require.NoError(t, err)
	second, err := CreateACPSessionWithOptions(ctx, b.ID, "opencode", "m", "[]", CreateACPSessionOptions{})
	require.NoError(t, err)
	msg, err := AppendChatMessage(ctx, first.ID, "user", "commit everything", "", "")
	require.NoError(t, err)
	require.NoError(t, BeginChatPolicy(ctx, first.ID, "turn-1", msg.ID, "tools"))
	require.NoError(t, BeginAgentTurn(ctx, first.ID, "turn-1", msg.ID, true))
	won, _, err := ClaimAgentAction(ctx, first.ID, "turn-1", "git_commit", "group-1")
	require.NoError(t, err)
	require.True(t, won)

	// The same turn id in another session has no grant and no action.
	_, _, err = ClaimAgentAction(ctx, second.ID, "turn-1", "git_commit", "group-1")
	require.Error(t, err)

	// A finished turn is stale for new claims, even before a new message arrives.
	require.NoError(t, EndChatPolicy(ctx, first.ID, "turn-1"))
	_, _, err = ClaimAgentAction(ctx, first.ID, "turn-1", "git_commit", "group-1")
	require.Error(t, err)

	// A new user message opens a new scope with its own action record.
	next, err := AppendChatMessage(ctx, first.ID, "user", "commit the rest", "", "")
	require.NoError(t, err)
	require.NoError(t, BeginChatPolicy(ctx, first.ID, "turn-2", next.ID, "tools"))
	require.NoError(t, BeginAgentTurn(ctx, first.ID, "turn-2", next.ID, true))
	won, prior, err := ClaimAgentAction(ctx, first.ID, "turn-2", "git_commit", "group-1")
	require.NoError(t, err)
	assert.True(t, won)
	assert.Empty(t, prior, "the previous message's result never leaks into the new turn")
}

func TestFinishAgentActionKeepsPartialRecord(t *testing.T) {
	ctx, sess, msg := setupAgentTurn(t)
	require.NoError(t, BeginChatPolicy(ctx, sess.ID, "turn-1", msg.ID, "tools"))
	require.NoError(t, BeginAgentTurn(ctx, sess.ID, "turn-1", msg.ID, true))

	won, _, err := ClaimAgentAction(ctx, sess.ID, "turn-1", "git_commit:group-1", "plan-1")
	require.NoError(t, err)
	require.True(t, won)
	require.NoError(t, FinishAgentAction(ctx, sess.ID, "turn-1", "git_commit:group-1", "plan-1", "sha-1"))

	// A second group in the same turn is a separate operation with its own key.
	won, prior, err := ClaimAgentAction(ctx, sess.ID, "turn-1", "git_commit:group-2", "plan-1")
	require.NoError(t, err)
	assert.True(t, won)
	assert.Empty(t, prior)
	require.NoError(t, FinishAgentAction(ctx, sess.ID, "turn-1", "git_commit:group-2", "plan-1", "sha-2"))

	// The completed turn is stale for new claims: no duplicate commit after a retry.
	require.NoError(t, EndChatPolicy(ctx, sess.ID, "turn-1"))
	won, prior, err = ClaimAgentAction(ctx, sess.ID, "turn-1", "git_commit:group-2", "plan-1")
	require.Error(t, err)
	assert.False(t, won)
	assert.Empty(t, prior)
}
