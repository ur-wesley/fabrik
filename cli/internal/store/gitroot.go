package store

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

// repoRootCacheTTL bounds how long one resolved repo root is reused. Repo roots
// move rarely (worktree add/remove), so a short window removes the repeated
// `git.exe` spawn from every MCP tool call without pinning stale answers.
const repoRootCacheTTL = 5 * time.Second

type repoRootCacheEntry struct {
	root    string
	expires time.Time
}

var (
	//nolint:gochecknoglobals // process-wide repo-root cache keyed by cleaned abs path.
	repoRootCache sync.Map
	//nolint:gochecknoglobals // counts git subprocess spawns for tests/benchmarks.
	gitSpawnCount atomic.Int64
)

func cacheRepoRoot(abs, root string) {
	repoRootCache.Store(abs, repoRootCacheEntry{root: root, expires: time.Now().Add(repoRootCacheTTL)})
}

func cachedRepoRoot(abs string) (string, bool) {
	raw, ok := repoRootCache.Load(abs)
	if !ok {
		return "", false
	}
	entry, ok := raw.(repoRootCacheEntry)
	if !ok || time.Now().After(entry.expires) {
		repoRootCache.Delete(abs)
		return "", false
	}
	return entry.root, true
}

// ResetRepoRootCacheForTest clears the process-wide repo-root cache so tests can
// create, delete and recreate repositories at the same path.
func ResetRepoRootCacheForTest() {
	repoRootCache.Range(func(key, _ any) bool {
		repoRootCache.Delete(key)
		return true
	})
}

// GitSpawnCountForTest reports how many git subprocesses this process spawned
// while resolving repo roots. Tests and benchmarks assert warm calls stay at 0.
func GitSpawnCountForTest() int64 {
	return gitSpawnCount.Load()
}

func gitTopLevelContext(ctx context.Context, start string) (string, error) {
	gitSpawnCount.Add(1)
	//nolint:gosec // G204: git with our own repo path arg
	cmd := exec.CommandContext(ctx, "git", "-C", start, "rev-parse", "--show-toplevel")
	iexec.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func gitMainWorktreeContext(ctx context.Context, start string) (string, error) {
	gitSpawnCount.Add(1)
	//nolint:gosec // G204: git with our own repo path arg
	cmd := exec.CommandContext(ctx, "git", "-C", start, "worktree", "list", "--porcelain")
	iexec.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if strings.HasPrefix(line, "worktree ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "worktree ")), nil
		}
	}
	return "", errors.New("no worktree")
}

func hasIssuesDB(dir string) bool {
	//nolint:gosec // G703: dir is a resolved git repository root.
	st, err := os.Stat(filepath.Join(dir, ".fabrik", "issues.db"))
	return err == nil && !st.IsDir()
}

func hasIssueStore(dir string) bool {
	return hasIssuesDB(dir)
}

func repoRootFromGitContext(ctx context.Context, start string) (string, bool) {
	top, err := gitTopLevelContext(ctx, start)
	if err != nil {
		return "", false
	}
	if hasIssueStore(top) {
		return top, true
	}
	main, err := gitMainWorktreeContext(ctx, start)
	if err == nil && main != "" && main != top && hasIssueStore(main) {
		return main, true
	}
	return "", false
}

// localRepoRoot resolves the owning repo from the filesystem alone, so the
// common case (a standard checkout) never spawns git. It walks the ancestors of
// abs once, checking for .fabrik/issues.db and .git:
//
//   - a .git directory marks a standard checkout whose root is that directory,
//     mirroring `git rev-parse --show-toplevel`;
//   - a .git file marks a linked worktree or submodule, whose owning repo only
//     git can name authoritatively (needGit).
//
// candidate is the nearest ancestor owning an issues store; it is the same
// answer the old ancestor walk produced, and the fallback when git resolution
// finds nothing.
func localRepoRoot(abs string) (root string, ok bool, needGit bool) {
	candidate, candidateOK := "", false
	for dir := abs; ; {
		if !candidateOK && hasIssueStore(dir) {
			candidate, candidateOK = dir, true
		}
		gitPath := filepath.Join(dir, ".git")
		if info, err := os.Stat(gitPath); err == nil {
			if !info.IsDir() {
				// Linked worktree/submodule: resolve the owning repo without a
				// subprocess when the standard `.git` pointer layout confirms it.
				if mainRoot, mainOK := gitFileMainRoot(dir, gitPath); mainOK {
					return mainRoot, true, false
				}
				return candidate, candidateOK, true
			}
			if hasIssueStore(dir) {
				// Standard checkout root that owns the store: git would have
				// returned exactly this directory.
				return dir, true, false
			}
			// A standard checkout without its own store: git adds nothing, so
			// keep walking for an enclosing store (nested repos).
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return candidate, candidateOK, false
		}
		dir = parent
	}
}

// gitFileMainRoot resolves the main repository of a linked worktree or
// submodule from its `.git` file (“gitdir: <main>/.git/worktrees|<modules>/<x>“).
// It reports false for any layout it does not recognize, leaving git as the
// authority.
func gitFileMainRoot(dir, gitPath string) (string, bool) {
	// A linked worktree can still own its own issues store.
	if hasIssueStore(dir) {
		return dir, true
	}
	//nolint:gosec // G304: reading a .git pointer file inside the walked dir
	raw, err := os.ReadFile(filepath.Clean(gitPath))
	if err != nil {
		return "", false
	}
	pointer := strings.TrimSpace(string(raw))
	const prefix = "gitdir:"
	if !strings.HasPrefix(pointer, prefix) {
		return "", false
	}
	gitDir := strings.TrimSpace(strings.TrimPrefix(pointer, prefix))
	if gitDir == "" {
		return "", false
	}
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(dir, gitDir)
	}
	gitDir = filepath.Clean(gitDir)
	for filepath.Base(gitDir) != ".git" {
		parent := filepath.Dir(gitDir)
		if parent == gitDir {
			return "", false
		}
		gitDir = parent
	}
	mainRoot := filepath.Dir(gitDir)
	if !hasIssueStore(mainRoot) {
		return "", false
	}
	return mainRoot, true
}
