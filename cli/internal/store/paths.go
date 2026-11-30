package store

import (
	"os"
	"path/filepath"
)

// FabrikDir returns ~/.fabrik or FABRIK_MEMORY_DIR.
func FabrikDir() (string, error) {
	dir := os.Getenv("FABRIK_MEMORY_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".fabrik")
	}
	return dir, nil
}

// MemoryDBPath returns ~/.fabrik/memory.db or FABRIK_MEMORY_DIR/memory.db.
func MemoryDBPath() (string, error) {
	dir, err := FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "memory.db"), nil
}

// ListenJSONPath returns ~/.fabrik/listen.json or FABRIK_MEMORY_DIR/listen.json.
func ListenJSONPath() (string, error) {
	dir, err := FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "listen.json"), nil
}

// PluginsDir returns ~/.fabrik/plugins or FABRIK_MEMORY_DIR/plugins.
func PluginsDir() (string, error) {
	dir, err := FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "plugins"), nil
}

// RepoRoot finds the Fabrik repo that owns issues for start (git worktrees share main .fabrik/issues.db).
func RepoRoot(start string) (string, bool) {
	abs, err := filepath.Abs(start)
	if err != nil {
		return "", false
	}
	if root, ok := repoRootFromGit(abs); ok {
		return root, true
	}
	for {
		if hasIssueStore(abs) {
			return abs, true
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return "", false
		}
		abs = parent
	}
}

// GraphDBPath returns .fabrik/graph.db under repo root.
func GraphDBPath(repoRoot string) string {
	return filepath.Join(repoRoot, ".fabrik", "graph.db")
}

// IssuesDBPath returns .fabrik/issues.db under repo root (SQLite issue store).
func IssuesDBPath(repoRoot string) string {
	return filepath.Join(repoRoot, ".fabrik", "issues.db")
}

// WikiDir returns the default .fabrik/wiki directory under repo root.
func WikiDir(repoRoot string) string {
	return filepath.Join(repoRoot, ".fabrik", "wiki")
}

// CanvasDir returns FABRIK_CANVAS_DIR or ~/.fabrik.
// The global canvas sidecar always lives here; NEVER inside a repo.
func CanvasDir() (string, error) {
	dir := os.Getenv("FABRIK_CANVAS_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".fabrik")
	}
	return dir, nil
}

// CanvasDBPath returns FABRIK_CANVAS_DIR/canvas.db or ~/.fabrik/canvas.db.
func CanvasDBPath() (string, error) {
	dir, err := CanvasDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "canvas.db"), nil
}

// GlobalFlowsDir returns ~/.fabrik/flows for machine-global workflow blueprints.
func GlobalFlowsDir() (string, error) {
	dir, err := FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "flows"), nil
}

// RepoFlowsDir returns .fabrik/flows under repo root.
func RepoFlowsDir(repoRoot string) string {
	return filepath.Join(repoRoot, ".fabrik", "flows")
}

// UnkernelCacheDir returns ~/.fabrik/cache/unkernel for on-demand GPL artifacts.
func UnkernelCacheDir() (string, error) {
	dir, err := FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "cache", "unkernel"), nil
}
