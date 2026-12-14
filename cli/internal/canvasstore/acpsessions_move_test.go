package canvasstore

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupMoveBoards(t *testing.T) (context.Context, Board, Board) {
	t.Helper()
	ctx, source := setupBoard(t)
	project, err := CreateProject(ctx, "Target Project", "")
	require.NoError(t, err)
	target, err := CreateBoard(ctx, project.ID, "Target Main")
	require.NoError(t, err)
	return ctx, source, target
}

func TestMoveACPSessionBoardPreservesHistoryAndResetsProviderState(t *testing.T) {
	ctx, source, target := setupMoveBoards(t)
	sess, err := CreateACPSession(ctx, source.ID, "opencode", "m", `["th-scope"]`)
	require.NoError(t, err)
	require.NoError(t, UpdateACPSessionProviderID(ctx, sess.ID, "native-123"))
	_, err = RecordACPSessionUsage(ctx, sess.ID, ACPSessionTurnUsage{
		PromptCacheExpiresAt: "2026-12-14T12:00:00Z", PromptCacheTTLMS: 300000,
	})
	require.NoError(t, err)
	_, err = AppendChatMessage(ctx, sess.ID, "user", "keep this message", "", "")
	require.NoError(t, err)
	_, err = UpsertChatArtifact(ctx, UpsertChatArtifactInput{
		SessionID: sess.ID, Kind: "file", Title: "Plan", Path: "docs/plan.md",
	})
	require.NoError(t, err)
	render, err := InsertChatHTMLRender(ctx, ChatHTMLRender{
		SessionID: sess.ID, Title: "Chart", HTML: "<p>chart</p>", Height: 200,
	})
	require.NoError(t, err)
	_, err = EnqueueChatMessage(ctx, sess.ID, "queued follow-up", "")
	require.NoError(t, err)

	oldBoardID, updated, err := MoveACPSessionBoard(ctx, sess.ID, target.ID)
	require.NoError(t, err)
	assert.Equal(t, source.ID, oldBoardID)
	assert.Equal(t, target.ID, updated.BoardID)
	assert.Equal(t, "[]", updated.ScopeJSON)
	assert.Empty(t, updated.ProviderSessionID)
	assert.True(t, updated.ReplayPending)
	assert.Empty(t, updated.PromptCacheExpiresAt, "move clears the old project's warm prompt cache expiry")
	assert.Zero(t, updated.PromptCacheTTLMS, "move clears the old project's prompt cache TTL")

	msgs, err := ListChatMessages(ctx, sess.ID)
	require.NoError(t, err)
	require.Len(t, msgs, 1)
	assert.Equal(t, "keep this message", msgs[0].Body)

	artifacts, err := ListChatArtifacts(ctx, sess.ID)
	require.NoError(t, err)
	require.Len(t, artifacts, 1)
	assert.Equal(t, "docs/plan.md", artifacts[0].Path)

	gotRender, err := GetChatHTMLRender(ctx, sess.ID, render.ID)
	require.NoError(t, err)
	assert.Equal(t, "<p>chart</p>", gotRender.HTML)

	queue, err := ListChatQueue(ctx, sess.ID)
	require.NoError(t, err)
	require.Len(t, queue, 1)
	assert.Equal(t, "queued follow-up", queue[0].Body)
}

func TestMoveACPSessionBoardRejectsUnsafeMoves(t *testing.T) {
	ctx, source, target := setupMoveBoards(t)
	newSession := func(t *testing.T) ACPSession {
		t.Helper()
		s, err := CreateACPSession(ctx, source.ID, "opencode", "m", `{}`)
		require.NoError(t, err)
		return s
	}

	_, _, err := MoveACPSessionBoard(ctx, "", target.ID)
	require.Error(t, err)
	_, _, err = MoveACPSessionBoard(ctx, "cas-missing", target.ID)
	require.Error(t, err)
	_, _, err = MoveACPSessionBoard(ctx, "cas-missing", "")
	require.Error(t, err)

	same := newSession(t)
	_, _, err = MoveACPSessionBoard(ctx, same.ID, source.ID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already in this project")

	missingTarget := newSession(t)
	_, _, err = MoveACPSessionBoard(ctx, missingTarget.ID, "cb-missing")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")

	archived := newSession(t)
	_, err = SetACPSessionArchived(ctx, archived.ID, true)
	require.NoError(t, err)
	_, _, err = MoveACPSessionBoard(ctx, archived.ID, target.ID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "archived")

	worktree := newSession(t)
	_, err = SetACPSessionWorktree(ctx, worktree.ID, "/tmp/wt", "fabrik/wt", "main")
	require.NoError(t, err)
	_, _, err = MoveACPSessionBoard(ctx, worktree.ID, target.ID)
	require.Error(t, err)
	assert.Contains(t, strings.ToLower(err.Error()), "worktree")

	child := newSession(t)
	_, err = UpdateACPSessionThreadMeta(ctx, child.ID, "build", "cas-parent", "")
	require.NoError(t, err)
	_, _, err = MoveACPSessionBoard(ctx, child.ID, target.ID)
	require.Error(t, err)
	assert.Contains(t, strings.ToLower(err.Error()), "child")

	for _, s := range []ACPSession{same, missingTarget, archived, worktree, child} {
		stored, gerr := GetACPSession(ctx, s.ID)
		require.NoError(t, gerr)
		assert.Equal(t, source.ID, stored.BoardID, "rejected move must not change the board")
	}
}
