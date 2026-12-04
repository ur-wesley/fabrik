package canvasacp

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenCodeServerCappedStderr(t *testing.T) {
	b := lockedBuffer{max: maxOpenCodeStderrBytes}
	chunk := bytes.Repeat([]byte("a"), 40<<10)
	_, err := b.Write(chunk)
	require.NoError(t, err)
	tail := bytes.Repeat([]byte("b"), 40<<10)
	_, err = b.Write(tail)
	require.NoError(t, err)

	got := b.String()
	assert.LessOrEqual(t, len(got), maxOpenCodeStderrBytes)
	assert.True(t, bytes.HasSuffix([]byte(got), tail))
}

func TestOpenCodeAdapterCloseWorkDirAndLRUEviction(t *testing.T) {
	adapter := NewOpenCodeAdapter(nil)
	defer adapter.Close()

	srv1 := httptest.NewServer(http.NotFoundHandler())
	defer srv1.Close()

	c1 := newOpenCodeServerClient(srv1.URL, "")
	c1.workDir = "/repo/wt-1"
	c1.lastUsed = time.Now().Add(-5 * time.Minute)

	c2 := newOpenCodeServerClient(srv1.URL, "")
	c2.workDir = "/repo/wt-2"
	c2.lastUsed = time.Now().Add(-3 * time.Minute)
	c2.beginTurn() // active turn must not be evicted

	c3 := newOpenCodeServerClient(srv1.URL, "")
	c3.workDir = "/repo/wt-3"
	c3.lastUsed = time.Now().Add(-1 * time.Minute)

	adapter.mu.Lock()
	adapter.servers[openCodeServerKey(c1.workDir, "cfg1")] = c1
	adapter.servers[openCodeServerKey(c2.workDir, "cfg2")] = c2
	adapter.servers[openCodeServerKey(c3.workDir, "cfg3")] = c3
	evicted := adapter.collectLRUEvictionsLocked(maxOpenCodeServers)
	adapter.mu.Unlock()

	require.Len(t, evicted, 1)
	assert.Equal(t, c1, evicted[0], "oldest idle server should be evicted while active c2 is spared")
	for _, s := range evicted {
		s.Close()
	}

	c2.endTurn()
	adapter.CloseWorkDir("/repo/wt-2")

	adapter.mu.Lock()
	_, hasWT2 := adapter.servers[openCodeServerKey(c2.workDir, "cfg2")]
	_, hasWT3 := adapter.servers[openCodeServerKey(c3.workDir, "cfg3")]
	adapter.mu.Unlock()
	assert.False(t, hasWT2)
	assert.True(t, hasWT3)
}
