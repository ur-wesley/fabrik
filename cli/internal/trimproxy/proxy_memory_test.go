package trimproxy

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRecordCCREnforcesTotalByteCap(t *testing.T) {
	m := NewManager()

	// Oversized single entry (>2 MiB) should not be retained.
	hugeID := m.recordCCR(strings.Repeat("x", maxCCREntryBytes+128), 10, 100)
	_, ok := m.Recover(hugeID)
	assert.False(t, ok, "oversized single CCR entry must not be stored")

	// Inserting 25 entries of 2 MiB each (50 MiB total) must cap retained total <= 32 MiB.
	var firstID, lastID string
	for i := 0; i < 25; i++ {
		payload := string(rune('a'+i)) + strings.Repeat("z", (2<<20)-16)
		id := m.recordCCR(payload, 5, 50)
		if i == 0 {
			firstID = id
		}
		lastID = id
	}
	_, hasFirst := m.Recover(firstID)
	_, hasLast := m.Recover(lastID)
	assert.False(t, hasFirst, "oldest CCR entries must be evicted when exceeding maxCCRTotalBytes")
	assert.True(t, hasLast)

	m.mu.RLock()
	total := 0
	for _, entry := range m.ccr {
		total += len(entry.Original)
	}
	m.mu.RUnlock()
	assert.LessOrEqual(t, total, maxCCRTotalBytes)
}
