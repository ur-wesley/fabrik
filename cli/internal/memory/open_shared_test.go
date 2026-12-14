package memory

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// TestSharedPoolWarmOpenSkipsMigrationAndOpen proves the shared-pool check runs
// before ApplySQLite: the second DB() call returns the same handle without
// touching migrations or opening a new connection.
func TestSharedPoolWarmOpenSkipsMigrationAndOpen(t *testing.T) {
	ResetSharedPoolForTest()
	EnableSharedPool(true)
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	// defer beats t.Cleanup, so the pool closes before the temp dir is removed.
	defer ResetSharedPoolForTest()

	ctx := context.Background()
	before := migrationRunsForTest()

	cold, err := DB(ctx)
	require.NoError(t, err)
	require.NotNil(t, cold)
	require.Equal(t, before+1, migrationRunsForTest(), "cold open runs migrations once")

	warm, err := DB(ctx)
	require.NoError(t, err)
	assert.Same(t, cold, warm, "warm open reuses the shared handle")
	assert.Equal(t, before+1, migrationRunsForTest(), "warm open must not run ApplySQLite")

	// A read through the shared handle still works and finds the migrated schema.
	var n int
	require.NoError(t, warm.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&n))
	assert.Greater(t, n, 0)
}

// TestSharedPoolSkipsMigrationEvenWhenPoolDisabled covers long-lived single
// handle callers: migrations run once per path, later opens reuse the cache.
func TestSharedPoolSkipsMigrationEvenWhenPoolDisabled(t *testing.T) {
	ResetSharedPoolForTest()
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())

	ctx := context.Background()
	before := migrationRunsForTest()
	first, err := DB(ctx)
	require.NoError(t, err)
	CloseDB(first)

	second, err := DB(ctx)
	require.NoError(t, err)
	CloseDB(second)
	assert.Equal(t, before+1, migrationRunsForTest(), "migrations run once per path")
	assert.NotSame(t, first, second, "non-shared callers still get their own handle")
}

// TestSharedPoolFollowsMemoryDirOverride keeps FABRIK_MEMORY_DIR test isolation:
// switching the directory drops the stale handle instead of serving it.
func TestSharedPoolFollowsMemoryDirOverride(t *testing.T) {
	ResetSharedPoolForTest()
	EnableSharedPool(true)
	defer ResetSharedPoolForTest()

	dirA := t.TempDir()
	dirB := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", dirA)

	ctx := context.Background()
	dbA, err := DB(ctx)
	require.NoError(t, err)
	require.NoError(t, dbA.PingContext(ctx))

	t.Setenv("FABRIK_MEMORY_DIR", dirB)
	dbB, err := DB(ctx)
	require.NoError(t, err)
	require.NotSame(t, dbA, dbB, "a new memory dir must not reuse the old handle")
	require.NoError(t, dbB.PingContext(ctx))

	// The stale handle was closed with the swap.
	assert.Error(t, dbA.PingContext(ctx))

	_, err = os.Stat(filepath.Join(dirB, "memory.db"))
	require.NoError(t, err)
}

// TestMigrationsRerunWhenDatabaseDisappears guards the cache invalidation rule:
// a deleted database file must be migrated again when it is recreated.
func TestMigrationsRerunWhenDatabaseDisappears(t *testing.T) {
	ResetSharedPoolForTest()
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	ctx := context.Background()

	db, err := DB(ctx)
	require.NoError(t, err)
	CloseDB(db)
	after := migrationRunsForTest()

	path, err := store.MemoryDBPath()
	require.NoError(t, err)
	require.NoError(t, os.Remove(path))
	// WAL sidecars would resurrect the old database; drop them too.
	for _, suffix := range []string{"-wal", "-shm"} {
		if rmErr := os.Remove(path + suffix); rmErr != nil && !os.IsNotExist(rmErr) {
			require.NoError(t, rmErr)
		}
	}

	recreated, err := DB(ctx)
	require.NoError(t, err)
	CloseDB(recreated)
	assert.Greater(t, migrationRunsForTest(), after, "recreated file must be migrated")
}

func BenchmarkWarmDBOpenSharedPool(b *testing.B) {
	ResetSharedPoolForTest()
	EnableSharedPool(true)
	b.Setenv("FABRIK_MEMORY_DIR", b.TempDir())
	b.Cleanup(ResetSharedPoolForTest)

	ctx := context.Background()
	if _, err := DB(ctx); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for range b.N {
		if _, err := DB(ctx); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkColdDBOpen measures the pre-optimization work: ApplySQLite + open +
// ping on every call, with both caches cleared per iteration.
func BenchmarkColdDBOpen(b *testing.B) {
	b.Setenv("FABRIK_MEMORY_DIR", b.TempDir())
	ctx := context.Background()
	b.ResetTimer()
	for range b.N {
		ResetSharedPoolForTest()
		db, err := DB(ctx)
		if err != nil {
			b.Fatal(err)
		}
		CloseDB(db)
	}
}
