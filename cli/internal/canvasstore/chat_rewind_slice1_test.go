package canvasstore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSlice1VariablePrecisionOrdering: messages with variable-precision
// RFC3339Nano timestamps must stay in insertion (rowid) order.
func TestSlice1VariablePrecisionOrdering(t *testing.T) {
	ctx, sid := checkpointTestSession(t)
	u1, err := AppendChatMessage(ctx, sid, "user", "u1", "", "")
	require.NoError(t, err)
	a1, err := AppendChatMessage(ctx, sid, "assistant", "a1", "", "")
	require.NoError(t, err)
	u2, err := AppendChatMessage(ctx, sid, "user", "u2", "", "")
	require.NoError(t, err)

	// Craft lexicographically-inverted timestamps: rowid order is u1,a1,u2
	// but lexicographic created_at order would be a1,u2,u1.
	setCreatedAt(t, ctx, u1.ID, "2026-01-01T00:00:00Z")
	setCreatedAt(t, ctx, a1.ID, "2026-01-01T00:00:00.15Z")
	setCreatedAt(t, ctx, u2.ID, "2026-01-01T00:00:00.1Z")

	msgs, err := ListChatMessages(ctx, sid)
	require.NoError(t, err)
	require.Len(t, msgs, 3)
	assert.Equal(t, u1.ID, msgs[0].ID)
	assert.Equal(t, a1.ID, msgs[1].ID)
	assert.Equal(t, u2.ID, msgs[2].ID)

	// Delete from a1 must cut a1+u2 by rowid, not by timestamp comparison.
	n, err := DeleteChatMessagesFrom(ctx, sid, a1.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, n)
	rest, err := ListChatMessages(ctx, sid)
	require.NoError(t, err)
	require.Len(t, rest, 1)
	assert.Equal(t, u1.ID, rest[0].ID)
}

// TestSlice1CopyUpToVariablePrecision: copy must follow rowid order.
func TestSlice1CopyUpToVariablePrecision(t *testing.T) {
	ctx, board := setupBoard(t)
	from, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	to, err := CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	u1, err := AppendChatMessage(ctx, from.ID, "user", "u1", "", "")
	require.NoError(t, err)
	a1, err := AppendChatMessage(ctx, from.ID, "assistant", "a1", "", "")
	require.NoError(t, err)
	u2, err := AppendChatMessage(ctx, from.ID, "user", "u2", "", "")
	require.NoError(t, err)

	setCreatedAt(t, ctx, u1.ID, "2026-01-01T00:00:00Z")
	setCreatedAt(t, ctx, a1.ID, "2026-01-01T00:00:00.15Z")
	setCreatedAt(t, ctx, u2.ID, "2026-01-01T00:00:00.1Z")

	n, err := CopyChatMessagesUpTo(ctx, from.ID, to.ID, u1.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, n)
	copied, err := ListChatMessages(ctx, to.ID)
	require.NoError(t, err)
	require.Len(t, copied, 2)
	assert.Equal(t, "u1", copied[0].Body)
	assert.Equal(t, "a1", copied[1].Body)
}

// TestSlice1DeleteCleansOrphanedArtifacts: artifacts of cut messages go away,
// earlier turns' artifacts stay.
func TestSlice1DeleteCleansOrphanedArtifacts(t *testing.T) {
	ctx, sid := checkpointTestSession(t)
	u1, err := AppendChatMessage(ctx, sid, "user", "u1", "", "")
	require.NoError(t, err)
	u2, err := AppendChatMessage(ctx, sid, "user", "u2", "", "")
	require.NoError(t, err)

	_, err = UpsertChatArtifact(ctx, UpsertChatArtifactInput{
		SessionID: sid, MessageID: u1.ID, Kind: "file", Title: "keep", Path: "keep.md",
	})
	require.NoError(t, err)
	_, err = UpsertChatArtifact(ctx, UpsertChatArtifactInput{
		SessionID: sid, MessageID: u2.ID, Kind: "file", Title: "cut", Path: "cut.md",
	})
	require.NoError(t, err)

	_, err = DeleteChatMessagesFrom(ctx, sid, u2.ID)
	require.NoError(t, err)

	all, err := ListChatArtifacts(ctx, sid)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, "keep.md", all[0].Path)
}

// TestSlice1ListChatMessagesFrom: returns the tail from a message in rowid order.
func TestSlice1ListChatMessagesFrom(t *testing.T) {
	ctx, sid := checkpointTestSession(t)
	u1, err := AppendChatMessage(ctx, sid, "user", "u1", "", "")
	require.NoError(t, err)
	_, err = AppendChatMessage(ctx, sid, "assistant", "a1", "", "")
	require.NoError(t, err)
	u2, err := AppendChatMessage(ctx, sid, "user", "u2", "", "")
	require.NoError(t, err)

	setCreatedAt(t, ctx, u1.ID, "2026-01-01T00:00:00Z")
	setCreatedAt(t, ctx, u2.ID, "2026-01-01T00:00:00.1Z")

	tail, err := ListChatMessagesFrom(ctx, sid, u1.ID)
	require.NoError(t, err)
	require.Len(t, tail, 3)
	assert.Equal(t, u1.ID, tail[0].ID)
	assert.Equal(t, u2.ID, tail[2].ID)
}

func setCreatedAt(t *testing.T, ctx context.Context, msgID, ts string) {
	t.Helper()
	db, err := ensureDB(ctx)
	require.NoError(t, err)
	defer releaseDB(db)
	_, err = execWrite(ctx, db, `UPDATE canvas_chat_messages SET created_at = ? WHERE id = ?`, ts, msgID)
	require.NoError(t, err)
}
