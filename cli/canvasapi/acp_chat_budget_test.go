package canvasapi

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
)

// TestActiveTurnStoreEventCap drops events past 500 per turn.
func TestActiveTurnStoreEventCap(t *testing.T) {
	s := &activeTurnStore{turns: map[string]*inFlightChatTurn{}, lastTurn: map[string]string{}}
	turn, err := s.begin("s-cap", func() {})
	require.NoError(t, err)
	for i := 0; i < maxActiveTurnEvents+100; i++ {
		s.appendEvent("s-cap", turn, PatchEvent{
			Kind:   canvasacp.EventKindActivity,
			Title:  "tick",
			Status: "running",
		}, i)
	}
	assert.Len(t, turn.events, maxActiveTurnEvents)
	assert.Equal(t, maxActiveTurnEvents+99, turn.lastIndex,
		"indexes keep advancing after the buffer is full")
}

// TestActiveTurnStoreByteBudget drops events past the 2 MB serialized cap.
func TestActiveTurnStoreByteBudget(t *testing.T) {
	s := &activeTurnStore{turns: map[string]*inFlightChatTurn{}, lastTurn: map[string]string{}}
	turn, err := s.begin("s-bytes", func() {})
	require.NoError(t, err)
	big := strings.Repeat("y", 256*1024)
	for i := 0; i < 20; i++ {
		s.appendEvent("s-bytes", turn, PatchEvent{
			Kind:   canvasacp.EventKindActivity,
			Title:  "log",
			Status: "running",
			Detail: big,
		}, i)
	}
	assert.Less(t, len(turn.events), 20, "the byte budget must stop a runaway stream")
	assert.Greater(t, len(turn.events), 0, "the first chunks still buffer")
	assert.LessOrEqual(t, turn.bytesUsed, maxActiveTurnBytes)
}

// TestActiveTurnStoreCoalescedTextCountsBytes ensures coalesced text replies
// grow the byte budget instead of bypassing it.
func TestActiveTurnStoreCoalescedTextCountsBytes(t *testing.T) {
	s := &activeTurnStore{turns: map[string]*inFlightChatTurn{}, lastTurn: map[string]string{}}
	turn, err := s.begin("s-coal", func() {})
	require.NoError(t, err)
	chunk := strings.Repeat("z", 256*1024)
	s.appendEvent("s-coal", turn, PatchEvent{Kind: canvasacp.EventKindText, Reply: "hi"}, 0)
	for i := 1; i <= 20; i++ {
		s.appendEvent("s-coal", turn, PatchEvent{Kind: canvasacp.EventKindText, Reply: chunk}, i)
	}
	assert.LessOrEqual(t, turn.bytesUsed, maxActiveTurnBytes)
}
