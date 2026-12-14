package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeIssueStore marks dir as a Fabrik repo root.
func writeIssueStore(t *testing.T, dir string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".fabrik"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".fabrik", "issues.db"), nil, 0o600))
}

func TestRepoRootStandardCheckoutSkipsGit(t *testing.T) {
	ResetRepoRootCacheForTest()
	t.Cleanup(ResetRepoRootCacheForTest)

	repo := filepath.Join(t.TempDir(), "repo")
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".git"), 0o755))
	writeIssueStore(t, repo)
	sub := filepath.Join(repo, "cli", "internal", "deep")
	require.NoError(t, os.MkdirAll(sub, 0o755))

	spawns := GitSpawnCountForTest()
	root, ok := RepoRootContext(context.Background(), sub)
	require.True(t, ok)
	assert.Equal(t, filepath.Clean(repo), root)
	assert.Equal(t, spawns, GitSpawnCountForTest(), "standard checkout must resolve without git")

	// Warm calls are served from the TTL cache as well.
	warmRoot, warmOK := RepoRootContext(context.Background(), sub)
	require.True(t, warmOK)
	assert.Equal(t, root, warmRoot)
	assert.Equal(t, spawns, GitSpawnCountForTest(), "cached lookup must not spawn git")
}

func TestRepoRootLinkedWorktreeGitFileSkipsGit(t *testing.T) {
	ResetRepoRootCacheForTest()
	t.Cleanup(ResetRepoRootCacheForTest)

	base := t.TempDir()
	mainRepo := filepath.Join(base, "main")
	require.NoError(t, os.MkdirAll(filepath.Join(mainRepo, ".git", "worktrees", "wt"), 0o755))
	writeIssueStore(t, mainRepo)

	worktree := filepath.Join(base, "wt")
	sub := filepath.Join(worktree, "pkg")
	require.NoError(t, os.MkdirAll(sub, 0o755))
	pointer := "gitdir: " + filepath.Join(mainRepo, ".git", "worktrees", "wt") + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(worktree, ".git"), []byte(pointer), 0o600))

	spawns := GitSpawnCountForTest()
	root, ok := RepoRootContext(context.Background(), sub)
	require.True(t, ok)
	assert.Equal(t, filepath.Clean(mainRepo), root, "worktree resolves to the repo owning the store")
	assert.Equal(t, spawns, GitSpawnCountForTest(), "standard worktree layout must not spawn git")
}

func TestRepoRootWorktreeOwnStoreWins(t *testing.T) {
	ResetRepoRootCacheForTest()
	t.Cleanup(ResetRepoRootCacheForTest)

	base := t.TempDir()
	mainRepo := filepath.Join(base, "main")
	require.NoError(t, os.MkdirAll(filepath.Join(mainRepo, ".git", "worktrees", "wt"), 0o755))
	writeIssueStore(t, mainRepo)

	worktree := filepath.Join(base, "wt")
	require.NoError(t, os.MkdirAll(worktree, 0o755))
	writeIssueStore(t, worktree)
	pointer := "gitdir: " + filepath.Join(mainRepo, ".git", "worktrees", "wt") + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(worktree, ".git"), []byte(pointer), 0o600))

	root, ok := RepoRootContext(context.Background(), worktree)
	require.True(t, ok)
	assert.Equal(t, filepath.Clean(worktree), root)
}

func TestRepoRootNestedStorePrecedence(t *testing.T) {
	ResetRepoRootCacheForTest()
	t.Cleanup(ResetRepoRootCacheForTest)

	outer := filepath.Join(t.TempDir(), "outer")
	require.NoError(t, os.MkdirAll(filepath.Join(outer, ".git"), 0o755))
	writeIssueStore(t, outer)

	inner := filepath.Join(outer, "inner")
	writeIssueStore(t, inner)

	// git's top level is outer, and outer owns a store, so outer wins over the
	// deeper ancestor store.
	root, ok := RepoRootContext(context.Background(), filepath.Join(inner, "src"))
	require.True(t, ok)
	assert.Equal(t, filepath.Clean(outer), root)

	// Without a store at the checkout root the nearest ancestor store wins.
	ResetRepoRootCacheForTest()
	bare := filepath.Join(t.TempDir(), "bare")
	require.NoError(t, os.MkdirAll(filepath.Join(bare, ".git"), 0o755))
	inside := filepath.Join(bare, "inside")
	writeIssueStore(t, inside)
	root, ok = RepoRootContext(context.Background(), filepath.Join(inside, "src"))
	require.True(t, ok)
	assert.Equal(t, filepath.Clean(inside), root)
}

func TestRepoRootCacheExpires(t *testing.T) {
	ResetRepoRootCacheForTest()
	t.Cleanup(ResetRepoRootCacheForTest)

	repo := filepath.Join(t.TempDir(), "repo")
	writeIssueStore(t, repo)

	root, ok := RepoRootContext(context.Background(), repo)
	require.True(t, ok)
	require.Equal(t, filepath.Clean(repo), root)

	cached, hit := cachedRepoRoot(filepath.Clean(repo))
	require.True(t, hit)
	require.Equal(t, root, cached)

	// Force expiry without sleeping through the TTL.
	repoRootCache.Store(filepath.Clean(repo), repoRootCacheEntry{
		root:    root,
		expires: time.Now().Add(-time.Second),
	})
	_, hit = cachedRepoRoot(filepath.Clean(repo))
	assert.False(t, hit, "expired entry must be dropped")
}

func BenchmarkRepoRootWarm(b *testing.B) {
	ResetRepoRootCacheForTest()
	b.Cleanup(ResetRepoRootCacheForTest)

	repo := filepath.Join(b.TempDir(), "repo")
	require.NoError(b, os.MkdirAll(filepath.Join(repo, ".git"), 0o755))
	require.NoError(b, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))
	require.NoError(b, os.WriteFile(filepath.Join(repo, ".fabrik", "issues.db"), nil, 0o600))
	sub := filepath.Join(repo, "cli", "internal")
	require.NoError(b, os.MkdirAll(sub, 0o755))

	ctx := context.Background()
	b.ResetTimer()
	for range b.N {
		if _, ok := RepoRootContext(ctx, sub); !ok {
			b.Fatal("expected a repo root")
		}
	}
}

// BenchmarkRepoRootLocalWalk measures the TTL-cache-miss path, which still
// answers from the filesystem without spawning git.
func BenchmarkRepoRootLocalWalk(b *testing.B) {
	repo := filepath.Join(b.TempDir(), "repo")
	require.NoError(b, os.MkdirAll(filepath.Join(repo, ".git"), 0o755))
	require.NoError(b, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))
	require.NoError(b, os.WriteFile(filepath.Join(repo, ".fabrik", "issues.db"), nil, 0o600))
	sub := filepath.Join(repo, "cli", "internal")
	require.NoError(b, os.MkdirAll(sub, 0o755))

	b.Cleanup(ResetRepoRootCacheForTest)
	ctx := context.Background()
	b.ResetTimer()
	for range b.N {
		ResetRepoRootCacheForTest()
		if _, ok := RepoRootContext(ctx, sub); !ok {
			b.Fatal("expected a repo root")
		}
	}
}

// BenchmarkGitTopLevel records what one `git rev-parse --show-toplevel` spawn
// costs on this machine, i.e. the per-call work the fast path removes.
func BenchmarkGitTopLevel(b *testing.B) {
	dir, err := os.Getwd()
	require.NoError(b, err)
	ctx := context.Background()
	b.ResetTimer()
	for range b.N {
		if _, err := gitTopLevelContext(ctx, dir); err != nil {
			b.Fatal(err)
		}
	}
}
