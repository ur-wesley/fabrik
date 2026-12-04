package connectors

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionPoolEvictionAndReap(t *testing.T) {
	p := &sessionPool{entries: make(map[string]*pooledSession)}
	now := time.Now()
	for i := 0; i < maxPooledMCPSessions+2; i++ {
		k := fmt.Sprintf("srv-%d", i)
		p.entries[k] = &pooledSession{
			key:      k,
			lastUsed: now.Add(time.Duration(i) * time.Second),
		}
	}

	evicted := p.evictLRULocked(maxPooledMCPSessions)
	require.Len(t, evicted, 3, "evictLRULocked(limit) makes room for the incoming entry")
	assert.Len(t, p.entries, maxPooledMCPSessions-1)

	// Mark one remaining entry expired and verify reapExpiredLocked removes it.
	for _, entry := range p.entries {
		entry.lastUsed = now.Add(-poolIdleTTL - time.Second)
		break
	}
	expired := p.reapExpiredLocked(now)
	assert.Len(t, expired, 1)
}
