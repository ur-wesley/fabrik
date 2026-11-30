package mcpserver

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCanvasQueueProcessDisabledForAgents(t *testing.T) {
	t.Setenv("FABRIK_MCP_AGENT", "1")

	_, err := CanvasQueue(context.Background(), canvasQueueIn{Action: "process", BoardID: "board-1"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "canvas_queue process is disabled for agents")
	assert.Contains(t, err.Error(), "Build it")
}

func TestCanvasQueueProcessNeedsBoardWithoutAgentMarker(t *testing.T) {
	t.Setenv("FABRIK_MCP_AGENT", "")

	_, err := CanvasQueue(context.Background(), canvasQueueIn{Action: "process"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "queue process needs board_id")
	assert.NotContains(t, err.Error(), "disabled for agents")
}
