package canvashandoff

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSyncBoardIssueStatusEmpty(t *testing.T) {
	ctx, boardID, _ := setupHandoffBoard(t, "")
	res, err := SyncBoardIssueStatusDetail(ctx, boardID)
	require.NoError(t, err)
	assert.Empty(t, res.ByThought)
	assert.NotNil(t, res.ByThought)
}
