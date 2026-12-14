package usage

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

// TestRecordMCPToolDropsWhenQueueFull proves the MCP tool response path never
// blocks: with the writer wedged, a burst beyond the queue capacity is dropped
// and counted instead of stalling the caller.
func TestRecordMCPToolDropsWhenQueueFull(t *testing.T) {
	ResetMCPUsageForTest()
	t.Cleanup(ResetMCPUsageForTest)
	t.Setenv("FABRIK_USAGE", "on")

	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int64
	SetMCPUsageWriterForTest(func(ctx context.Context, ev Event) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release
	})

	ctx := context.Background()
	require.NoError(t, RecordMCPTool(ctx, "warmup", 0, false, t.TempDir(), "fabrik"))
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("background writer never started")
	}

	start := time.Now()
	for range mcpUsageQueueCapacity + 64 {
		require.NoError(t, RecordMCPTool(ctx, "issue_ready", time.Millisecond, false, "", "fabrik"))
	}
	elapsed := time.Since(start)
	assert.Less(t, elapsed, 5*time.Second, "enqueueing must not block on the wedged writer")
	assert.Greater(t, DroppedMCPUsage(), uint64(0), "a full queue must drop, not block")

	close(release)
	flushCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, FlushMCPUsage(flushCtx))
}

// TestRecordMCPToolWritesInBackground proves the queued event reaches SQLite and
// that FlushMCPUsage makes the write deterministic for callers and tests.
func TestRecordMCPToolWritesInBackground(t *testing.T) {
	ResetMCPUsageForTest()
	t.Cleanup(ResetMCPUsageForTest)
	t.Setenv("FABRIK_USAGE", "on")
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())

	ctx := context.Background()
	require.NoError(t, RecordMCPTool(ctx, "issue_show", 12*time.Millisecond, true, t.TempDir(), "fabrik"))

	flushCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	require.NoError(t, FlushMCPUsage(flushCtx))

	db, err := memory.DB(ctx)
	require.NoError(t, err)
	defer memory.CloseDB(db)
	var name, status, host string
	err = db.QueryRowContext(ctx,
		`SELECT name, status, host FROM usage_events ORDER BY created_at DESC LIMIT 1`).
		Scan(&name, &status, &host)
	require.NoError(t, err)
	assert.Equal(t, "issue_show", name)
	assert.Equal(t, "error", status)
	assert.Equal(t, "fabrik-mcp", host)
}

// TestRecordMCPToolDisabledSkipsQueue keeps FABRIK_USAGE=off a true no-op.
func TestRecordMCPToolDisabledSkipsQueue(t *testing.T) {
	ResetMCPUsageForTest()
	t.Cleanup(ResetMCPUsageForTest)
	t.Setenv("FABRIK_USAGE", "off")

	var calls atomic.Int64
	SetMCPUsageWriterForTest(func(ctx context.Context, ev Event) { calls.Add(1) })

	require.NoError(t, RecordMCPTool(context.Background(), "issue_ready", 0, false, "", "fabrik"))
	flushCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	require.NoError(t, FlushMCPUsage(flushCtx))
	assert.Zero(t, calls.Load(), "disabled usage must not reach the writer")
	assert.Zero(t, DroppedMCPUsage())
}

func BenchmarkRecordMCPToolEnqueue(b *testing.B) {
	ResetMCPUsageForTest()
	b.Cleanup(ResetMCPUsageForTest)
	b.Setenv("FABRIK_USAGE", "on")
	SetMCPUsageWriterForTest(func(ctx context.Context, ev Event) {})

	ctx := context.Background()
	b.ResetTimer()
	for range b.N {
		//nolint:errcheck // benchmark: enqueue only
		_ = RecordMCPTool(ctx, "issue_ready", time.Millisecond, false, "", "fabrik")
	}
	b.StopTimer()
	flushCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	//nolint:errcheck // benchmark teardown
	_ = FlushMCPUsage(flushCtx)
}
