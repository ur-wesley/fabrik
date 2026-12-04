package canvasstore

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func artifactTestSession(t *testing.T) (context.Context, string) {
	t.Helper()
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	return ctx, sess.ID
}

func TestUpsertChatArtifactCreatesRevisionOne(t *testing.T) {
	ctx, sid := artifactTestSession(t)
	a, err := UpsertChatArtifact(ctx, UpsertChatArtifactInput{
		SessionID: sid, MessageID: "ccm-1", Kind: "file", Title: "Plan",
		Summary: "Summary", Path: "docs/plan.md", AbsPath: "/repo/docs/plan.md",
		Scope: "", MimeType: "text/markdown", RequestFeedback: true,
	})
	require.NoError(t, err)
	assert.True(t, len(a.ID) > 4 && a.ID[:4] == "cca-", "id %q has cca- prefix", a.ID)
	assert.Equal(t, sid, a.SessionID)
	assert.Equal(t, "ccm-1", a.MessageID)
	assert.Equal(t, "file", a.Kind)
	assert.Equal(t, "Plan", a.Title)
	assert.Equal(t, "Summary", a.Summary)
	assert.Equal(t, "docs/plan.md", a.Path)
	assert.Equal(t, "/repo/docs/plan.md", a.AbsPath)
	assert.Equal(t, "repo", a.Scope)
	assert.Equal(t, "text/markdown", a.MimeType)
	assert.True(t, a.RequestFeedback)
	assert.Equal(t, 1, a.Revision)
	assert.NotEmpty(t, a.CreatedAt)
	assert.NotEmpty(t, a.UpdatedAt)
}

func TestUpsertChatArtifactBumpsRevisionPreservesID(t *testing.T) {
	ctx, sid := artifactTestSession(t)
	first, err := UpsertChatArtifact(ctx, UpsertChatArtifactInput{
		SessionID: sid, MessageID: "ccm-1", Kind: "file", Title: "Plan",
		Summary: "Summary", Path: "docs/plan.md", AbsPath: "/repo/docs/plan.md",
		Scope: "repo", MimeType: "text/markdown", RequestFeedback: true,
	})
	require.NoError(t, err)

	second, err := UpsertChatArtifact(ctx, UpsertChatArtifactInput{
		SessionID: sid, MessageID: "ccm-2", Kind: "file", Title: "Plan v2",
		Summary: "", Path: "docs/plan.md", AbsPath: "", Scope: "repo",
		MimeType: "", RequestFeedback: false,
	})
	require.NoError(t, err)
	assert.Equal(t, first.ID, second.ID)
	assert.Equal(t, first.CreatedAt, second.CreatedAt)
	assert.Equal(t, 2, second.Revision)
	assert.Equal(t, "Plan v2", second.Title)
	assert.Equal(t, "Summary", second.Summary)
	assert.Equal(t, "/repo/docs/plan.md", second.AbsPath)
	assert.Equal(t, "text/markdown", second.MimeType)
	assert.Equal(t, "ccm-2", second.MessageID)
	assert.False(t, second.RequestFeedback)
}

func TestListChatArtifactsOrderingAndEmpty(t *testing.T) {
	ctx, board := setupBoard(t)
	sess, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	empty, err := ListChatArtifacts(ctx, sess.ID)
	require.NoError(t, err)
	require.NotNil(t, empty)
	assert.Empty(t, empty)

	first, err := UpsertChatArtifact(ctx, UpsertChatArtifactInput{
		SessionID: sess.ID, Kind: "file", Title: "First", Path: "a.md",
	})
	require.NoError(t, err)
	time.Sleep(10 * time.Millisecond)
	second, err := UpsertChatArtifact(ctx, UpsertChatArtifactInput{
		SessionID: sess.ID, Kind: "file", Title: "Second", Path: "b.md",
	})
	require.NoError(t, err)

	all, err := ListChatArtifacts(ctx, sess.ID)
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Equal(t, second.ID, all[0].ID)
	assert.Equal(t, first.ID, all[1].ID)
}

func TestGetChatArtifactEnforcesSessionScope(t *testing.T) {
	ctx, board := setupBoard(t)
	s1, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	s2, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	a, err := UpsertChatArtifact(ctx, UpsertChatArtifactInput{
		SessionID: s1.ID, Kind: "file", Title: "Plan", Path: "docs/plan.md",
	})
	require.NoError(t, err)

	got, ok, err := GetChatArtifact(ctx, s1.ID, a.ID)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, a.ID, got.ID)

	_, ok, err = GetChatArtifact(ctx, s2.ID, a.ID)
	require.NoError(t, err)
	assert.False(t, ok)

	_, ok, err = GetChatArtifact(ctx, s1.ID, "cca-missing")
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestChatArtifactsCascadeOnSessionDelete(t *testing.T) {
	ctx, sid := artifactTestSession(t)
	a, err := UpsertChatArtifact(ctx, UpsertChatArtifactInput{
		SessionID: sid, Kind: "file", Title: "Plan", Path: "docs/plan.md",
	})
	require.NoError(t, err)

	require.NoError(t, DeleteACPSession(ctx, sid))

	all, err := ListChatArtifacts(ctx, sid)
	require.NoError(t, err)
	assert.Empty(t, all)

	_, ok, err := GetChatArtifact(ctx, sid, a.ID)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestUpsertChatArtifactValidation(t *testing.T) {
	ctx, sid := artifactTestSession(t)

	_, err := UpsertChatArtifact(ctx, UpsertChatArtifactInput{
		SessionID: "cas-does-not-exist", Kind: "file", Path: "a.md",
	})
	require.Error(t, err)

	_, err = UpsertChatArtifact(ctx, UpsertChatArtifactInput{
		SessionID: "", Kind: "file", Path: "a.md",
	})
	require.Error(t, err)

	_, err = UpsertChatArtifact(ctx, UpsertChatArtifactInput{
		SessionID: sid, Kind: "", Path: "a.md",
	})
	require.Error(t, err)

	_, err = UpsertChatArtifact(ctx, UpsertChatArtifactInput{
		SessionID: sid, Kind: "file", Path: "",
	})
	require.Error(t, err)

	_, err = UpsertChatArtifact(ctx, UpsertChatArtifactInput{
		SessionID: sid, Kind: "file", Path: "a.md", Scope: "bogus",
	})
	require.Error(t, err)
}
