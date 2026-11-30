package canvasstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestACPSessionLastMessageAtAndCount(t *testing.T) {
	ctx, b := setupBoard(t)

	empty, err := CreateACPSession(ctx, b.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	assert.Equal(t, empty.CreatedAt, empty.LastMessageAt)
	assert.Equal(t, 0, empty.MessageCount)

	got, err := GetACPSession(ctx, empty.ID)
	require.NoError(t, err)
	assert.Equal(t, got.CreatedAt, got.LastMessageAt)
	assert.Equal(t, 0, got.MessageCount)

	withMsgs, err := CreateACPSession(ctx, b.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	m1, err := AppendChatMessage(ctx, withMsgs.ID, "user", "hello", "", "")
	require.NoError(t, err)
	m2, err := AppendChatMessage(ctx, withMsgs.ID, "assistant", "hi", "", "")
	require.NoError(t, err)

	got, err = GetACPSession(ctx, withMsgs.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, got.MessageCount)
	assert.Equal(t, m2.CreatedAt, got.LastMessageAt)
	assert.GreaterOrEqual(t, got.LastMessageAt, m1.CreatedAt)

	listed, err := ListACPSessions(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, listed, 2)
	byID := map[string]ACPSession{listed[0].ID: listed[0], listed[1].ID: listed[1]}
	assert.Equal(t, 0, byID[empty.ID].MessageCount)
	assert.Equal(t, byID[empty.ID].CreatedAt, byID[empty.ID].LastMessageAt)
	assert.Equal(t, 2, byID[withMsgs.ID].MessageCount)
	assert.Equal(t, m2.CreatedAt, byID[withMsgs.ID].LastMessageAt)
}
