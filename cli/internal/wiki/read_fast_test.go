package wiki

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

// countingRunner counts every process call and optionally forces the git calls to overlap.
type countingRunner struct {
	calls   atomic.Int64
	barrier int // when >0, RunIn waits until this many callers are in flight
	mu      sync.Mutex
	waiting int
	release chan struct{}
	timeout atomic.Bool
}

func (c *countingRunner) LookPath(string) (string, error) { c.calls.Add(1); return "", nil }
func (c *countingRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	return c.RunIn(ctx, "", name, args...)
}
func (c *countingRunner) RunInteractive(ctx context.Context, dir, name string, args ...string) (string, error) {
	return c.RunIn(ctx, dir, name, args...)
}
func (c *countingRunner) RunIn(_ context.Context, _, _ string, args ...string) (string, error) {
	c.calls.Add(1)
	if c.barrier > 0 {
		c.mu.Lock()
		if c.release == nil {
			c.release = make(chan struct{})
		}
		c.waiting++
		if c.waiting == c.barrier {
			close(c.release)
		}
		rel := c.release
		c.mu.Unlock()
		select {
		case <-rel:
		case <-time.After(3 * time.Second):
			c.timeout.Store(true)
		}
	}
	for _, a := range args {
		if a == "HEAD" {
			return "0123456789abcdef\n", nil
		}
	}
	return "", nil
}

var _ exec.Runner = (*countingRunner)(nil)

func buildFixture(t *testing.T) (string, string) {
	t.Helper()
	repo := setupTestRepo(t)
	_, err := Build(context.Background(), nil, BuildOpts{RepoPath: repo, Mode: "deterministic"}, nil)
	require.NoError(t, err)
	outDir := ResolveOutDir(repo, "")
	return repo, outDir
}

func TestReadPageMakesNoGitOrExecCalls(t *testing.T) {
	invalidateWikiCaches()
	repo, _ := buildFixture(t)
	ctx := context.Background()
	rn := &countingRunner{}

	// Cold: no status was ever computed for this manifest -> Stale=false, zero calls.
	invalidateWikiCaches()
	page, err := ReadPage(ctx, rn, repo, "", "index")
	require.NoError(t, err)
	assert.False(t, page.Stale)
	assert.NotEmpty(t, page.Markdown)
	assert.EqualValues(t, 0, rn.calls.Load())

	// llms / llms-full are read without exec as well.
	_, err = ReadPage(ctx, rn, repo, "", "llms")
	require.NoError(t, err)
	_, err = ReadPage(ctx, rn, repo, "", "llms-full")
	require.NoError(t, err)
	assert.EqualValues(t, 0, rn.calls.Load())

	// Warm: a status exists (this one may run git), then ReadPage must add nothing.
	_, err = CheckStatus(ctx, rn, repo, "")
	require.NoError(t, err)
	before := rn.calls.Load()
	for i := 0; i < 20; i++ {
		_, err = ReadPage(ctx, rn, repo, "", "index")
		require.NoError(t, err)
	}
	assert.Equal(t, before, rn.calls.Load(), "ReadPage must not exec anything")
}

func TestReadPageReturnsCachedStaleness(t *testing.T) {
	invalidateWikiCaches()
	repo, _ := buildFixture(t)
	ctx := context.Background()
	rn := &countingRunner{}

	require.NoError(t, os.WriteFile(filepath.Join(repo, "pkg", "auth", "service.go"),
		[]byte("package auth\n\nfunc ValidateToken(token string) bool { return len(token) > 7 }\n"), 0o644))
	st, err := CheckStatus(ctx, rn, repo, "")
	require.NoError(t, err)
	require.True(t, st.Stale)

	var staleSlug string
	for _, p := range st.Pages {
		if p.Stale {
			staleSlug = p.Slug
			break
		}
	}
	require.NotEmpty(t, staleSlug)
	before := rn.calls.Load()
	page, err := ReadPage(ctx, rn, repo, "", staleSlug)
	require.NoError(t, err)
	assert.True(t, page.Stale)
	assert.NotEmpty(t, page.StaleReasons)
	assert.Equal(t, before, rn.calls.Load())
}

func TestCheckStatusCachesAndInvalidatesOnBuild(t *testing.T) {
	invalidateWikiCaches()
	repo, _ := buildFixture(t)
	ctx := context.Background()
	rn := &countingRunner{}

	_, err := CheckStatus(ctx, rn, repo, "")
	require.NoError(t, err)
	first := rn.calls.Load()
	assert.EqualValues(t, 5, first, "five git provenance commands")

	_, err = CheckStatus(ctx, rn, repo, "")
	require.NoError(t, err)
	_, err = ListManifest(ctx, rn, repo, "")
	require.NoError(t, err)
	assert.Equal(t, first, rn.calls.Load(), "second status within TTL and ListManifest reuse the cache")

	_, err = Build(ctx, nil, BuildOpts{RepoPath: repo, Mode: "deterministic"}, nil)
	require.NoError(t, err)
	_, err = CheckStatus(ctx, rn, repo, "")
	require.NoError(t, err)
	assert.Equal(t, first*2, rn.calls.Load(), "Build invalidates the status cache")
}

func TestCheckStatusSeesSourceChangeInsideTTL(t *testing.T) {
	invalidateWikiCaches()
	repo, _ := buildFixture(t)
	ctx := context.Background()
	rn := &countingRunner{}

	st, err := CheckStatus(ctx, rn, repo, "")
	require.NoError(t, err)
	require.False(t, st.StalePages > 0)
	require.NoError(t, os.WriteFile(filepath.Join(repo, "pkg", "auth", "service.go"),
		[]byte("package auth\n\nfunc ValidateToken(token string) bool { return false }\n"), 0o644))
	st, err = CheckStatus(ctx, rn, repo, "")
	require.NoError(t, err)
	assert.Contains(t, st.StaleFiles, "pkg/auth/service.go")
}

func TestGitProvenanceCommandsRunConcurrently(t *testing.T) {
	repo := setupTestRepo(t)
	rn := &countingRunner{barrier: 5}
	prov := CollectProvenance(context.Background(), rn, repo, "")
	assert.False(t, rn.timeout.Load(), "the five git commands never overlapped (ran serially)")
	assert.EqualValues(t, 5, rn.calls.Load())
	assert.Equal(t, "0123456789abcdef", prov.GitCommit)
	assert.Equal(t, "0123456", prov.GitShortCommit)
}

func TestHashFileCachedRehashesOnlyOnChange(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "a.txt")
	require.NoError(t, os.WriteFile(f, []byte("one"), 0o644))
	h1 := hashFileCached(dir, "a.txt")
	assert.Equal(t, HashFile(dir, "a.txt"), h1)

	// Poison the cache entry: an unchanged mtime/size must return the cached value untouched.
	wikiCacheMu.Lock()
	ent := hashCache[f]
	ent.sha = "cached-sentinel"
	hashCache[f] = ent
	wikiCacheMu.Unlock()
	assert.Equal(t, "cached-sentinel", hashFileCached(dir, "a.txt"))

	// A size change forces a re-hash.
	require.NoError(t, os.WriteFile(f, []byte("two-two"), 0o644))
	assert.Equal(t, HashFile(dir, "a.txt"), hashFileCached(dir, "a.txt"))
	assert.Equal(t, "", hashFileCached(dir, "missing.txt"))
}

func TestReadPageConcurrentRace(t *testing.T) {
	invalidateWikiCaches()
	repo, _ := buildFixture(t)
	rn := &countingRunner{}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ctx := context.Background()
			if i%4 == 0 {
				_, _ = CheckStatus(ctx, rn, repo, "")
			}
			if i%5 == 0 {
				invalidateWikiCaches()
			}
			_, err := ReadPage(ctx, rn, repo, "", "index")
			assert.NoError(t, err)
			_, err = ListManifest(ctx, rn, repo, "")
			assert.NoError(t, err)
		}(i)
	}
	wg.Wait()
}

func TestListManifestMakesNoExecCalls(t *testing.T) {
	invalidateWikiCaches()
	repo, _ := buildFixture(t)
	rn := &countingRunner{}
	invalidateWikiCaches()
	m, err := ListManifest(context.Background(), rn, repo, "")
	require.NoError(t, err)
	assert.NotEmpty(t, m.Pages)
	for _, p := range m.Pages {
		assert.False(t, p.Stale)
	}
	assert.EqualValues(t, 0, rn.calls.Load())
}
