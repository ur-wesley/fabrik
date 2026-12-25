package mcpserver

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// newPoolTestRepo creates a repo whose .fabrik/issues.db holds one issue.
func newPoolTestRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))
	ctx := context.Background()
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	_, err = st.Create(ctx, issuestore.CreateInput{
		Title: "pooled issue", Body: "body", Kind: "task", Status: "open",
	})
	require.NoError(t, err)
	require.NoError(t, st.Close())
	return repo
}

func poolEntryForTest(t *testing.T, root string) *pooledIssueDB {
	t.Helper()
	issuePoolMu.Lock()
	defer issuePoolMu.Unlock()
	return issuePoolByRoot[root]
}

// TestPooledIssueStoreCloseSafety proves a handler's deferred st.Close() only
// returns its borrowed connection: the shared handle survives and the next call
// reuses it, so warm MCP reads skip migrations, sql.Open and the schema probe.
func TestPooledIssueStoreCloseSafety(t *testing.T) {
	t.Setenv(issuePoolEnv, "on")
	CloseIssueStorePool()
	// defer closes the pool before the fixture temp dir is removed.
	defer CloseIssueStorePool()

	repo := newPoolTestRepo(t)
	ctx := context.Background()

	first, err := openIssueStore(ctx, repo)
	require.NoError(t, err)
	pooled := poolEntryForTest(t, repo)
	require.NotNil(t, pooled, "pooling must be active for this repo")
	require.NotSame(t, pooled.db, first.DB, "handouts borrow a connection, they do not own the pool")

	issues, err := first.List(ctx, "")
	require.NoError(t, err)
	require.Len(t, issues, 1)

	closeQuiet(first)
	// The pooled handle is untouched by the handout close ...
	require.NoError(t, pooled.db.PingContext(ctx))
	assert.Error(t, first.DB.PingContext(ctx), "the handout handle itself is closed")

	second, err := openIssueStore(ctx, repo)
	require.NoError(t, err)
	assert.Same(t, pooled, poolEntryForTest(t, repo), "warm call must reuse the pooled handle")

	created, err := second.Create(ctx, issuestore.CreateInput{
		Title: "written through the shim", Body: "body", Kind: "task", Status: "open",
	})
	require.NoError(t, err)
	assert.NotEmpty(t, created.ID)
	closeQuiet(second)

	var count int
	require.NoError(t, pooled.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM issues`).Scan(&count))
	assert.Equal(t, 2, count)

	// A drained pool reopens on demand.
	CloseIssueStorePool()
	assert.Nil(t, poolEntryForTest(t, repo))
	third, err := openIssueStore(ctx, repo)
	require.NoError(t, err)
	assert.NotNil(t, poolEntryForTest(t, repo))
	closeQuiet(third)
}

// TestPooledIssueStoreInvalidation proves a replaced database file drops the
// stale handle instead of serving it.
func TestPooledIssueStoreStaleDetection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "issues.db")
	require.NoError(t, os.WriteFile(path, []byte("first"), 0o600))
	info, err := os.Stat(path)
	require.NoError(t, err)
	pooled := &pooledIssueDB{path: path, info: info}
	require.False(t, pooled.stale())

	// Both files exist before the swap, so the file system cannot reuse the first inode.
	replacement := path + ".new"
	require.NoError(t, os.WriteFile(replacement, []byte("second"), 0o600))
	require.NoError(t, os.Rename(replacement, path))
	assert.True(t, pooled.stale(), "a replaced file must be detected")

	require.NoError(t, os.Remove(path))
	assert.True(t, pooled.stale(), "a deleted file must be detected")
}

// TestIssueStorePoolEligibility pins the policy: throwaway temp repos never pin
// handles, the env var can force either way.
func TestIssueStorePoolEligibility(t *testing.T) {
	t.Setenv(issuePoolEnv, "")
	assert.False(t, issueStorePoolEligible(t.TempDir()), "temp repos must not pin handles")

	t.Setenv(issuePoolEnv, "on")
	assert.True(t, issueStorePoolEligible(t.TempDir()))

	t.Setenv(issuePoolEnv, "off")
	assert.False(t, issueStorePoolEligible(t.TempDir()))
}

// TestOpenIssueStoreFallsBackWhenPoolDisabled keeps the classic per-call handle
// path available for hosts that opt out.
func TestOpenIssueStoreFallsBackWhenPoolDisabled(t *testing.T) {
	t.Setenv(issuePoolEnv, "off")
	CloseIssueStorePool()
	t.Cleanup(CloseIssueStorePool)

	repo := newPoolTestRepo(t)
	ctx := context.Background()

	first, err := openIssueStore(ctx, repo)
	require.NoError(t, err)
	second, err := openIssueStore(ctx, repo)
	require.NoError(t, err)
	assert.NotSame(t, first.DB, second.DB, "unpooled callers own their handle")
	closeQuiet(first)
	closeQuiet(second)
	assert.Nil(t, poolEntryForTest(t, repo))
}

func BenchmarkOpenIssueStoreWarm(b *testing.B) {
	repo := b.TempDir()
	require.NoError(b, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))
	ctx := context.Background()
	st, err := issuestore.Open(ctx, repo)
	if err != nil {
		b.Fatal(err)
	}
	if _, err := st.Create(ctx, issuestore.CreateInput{
		Title: "bench", Body: "body", Kind: "task", Status: "open",
	}); err != nil {
		b.Fatal(err)
	}
	if err := st.Close(); err != nil {
		b.Fatal(err)
	}

	b.Run("pooled", func(b *testing.B) {
		b.Setenv(issuePoolEnv, "on")
		CloseIssueStorePool()
		b.Cleanup(CloseIssueStorePool)
		if _, openErr := openIssueStore(ctx, repo); openErr != nil {
			b.Fatal(openErr)
		}
		b.ResetTimer()
		for range b.N {
			warm, openErr := openIssueStore(ctx, repo)
			if openErr != nil {
				b.Fatal(openErr)
			}
			if _, listErr := warm.Ready(ctx); listErr != nil {
				b.Fatal(listErr)
			}
			closeQuiet(warm)
		}
	})

	b.Run("unpooled", func(b *testing.B) {
		b.Setenv(issuePoolEnv, "off")
		CloseIssueStorePool()
		b.ResetTimer()
		for range b.N {
			warm, openErr := openIssueStore(ctx, repo)
			if openErr != nil {
				b.Fatal(openErr)
			}
			if _, listErr := warm.Ready(ctx); listErr != nil {
				b.Fatal(listErr)
			}
			closeQuiet(warm)
		}
	})
}
