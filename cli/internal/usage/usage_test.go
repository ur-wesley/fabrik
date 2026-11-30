package usage

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/memory"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func TestRecordAndSummary(t *testing.T) {
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	t.Setenv("FABRIK_USAGE", "on")
	ctx := context.Background()

	_, err := memory.SessionStart(ctx, "cursor")
	require.NoError(t, err)
	sid, err := memory.OpenSessionID(ctx, "cursor")
	require.NoError(t, err)
	require.NotEmpty(t, sid)

	require.NoError(t, Record(ctx, Event{Host: "cursor", Kind: "question", Preview: "hello", Project: t.TempDir()}))
	require.NoError(t, Record(ctx, Event{Host: "cursor", Kind: "tool", Name: "Read", Status: "ok"}))

	sum, err := SummaryQuery(ctx, SummaryOptions{SessionID: sid})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, sum.QuestionCount, 1)
}

func TestDisabled(t *testing.T) {
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	t.Setenv("FABRIK_USAGE", "off")
	ctx := context.Background()
	require.NoError(t, Record(ctx, Event{Host: "cursor", Kind: "question"}))

	path, err := store.MemoryDBPath()
	require.NoError(t, err)
	st, err := os.Stat(path)
	if err != nil {
		return
	}
	_ = st
}

func TestMigration003(t *testing.T) {
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	ctx := context.Background()
	db, err := memory.DB(ctx)
	require.NoError(t, err)
	memory.CloseDB(db)
	path, err := store.MemoryDBPath()
	require.NoError(t, err)
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(b), "usage_events")
	_ = filepath.Base(path)
}
