package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
)

// AppDirName is the OS AppData / config folder name for Fabrik's global files.
const AppDirName = "io.w4y.fabrik"

const legacyMigrationMarker = ".migrated_from_home"

var (
	//nolint:gochecknoglobals // process-wide migration cache, guarded by mutex
	legacyMigrateMu sync.Mutex
	//nolint:gochecknoglobals // process-wide migration cache, guarded by mutex
	legacyMigratedDirs = map[string]bool{}
)

// ResetLegacyMigrationForTest clears the in-process migration cache for unit tests.
func ResetLegacyMigrationForTest() {
	legacyMigrateMu.Lock()
	legacyMigratedDirs = map[string]bool{}
	legacyMigrateMu.Unlock()
}

// DefaultGlobalDir returns $FABRIK_DATA_DIR if set, else <UserConfigDir>/io.w4y.fabrik.
// On first access without an explicit override, it non-destructively copies any
// existing global files from legacy ~/.fabrik into <UserConfigDir>/io.w4y.fabrik.
func DefaultGlobalDir() (string, error) {
	if override := strings.TrimSpace(os.Getenv("FABRIK_DATA_DIR")); override != "" {
		return filepath.Clean(override), nil
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(cfgDir) == "" {
		home, herr := os.UserHomeDir()
		if herr != nil || strings.TrimSpace(home) == "" {
			if err != nil {
				return "", err
			}
			return "", herr
		}
		cfgDir = filepath.Join(home, ".config")
	}
	target := filepath.Join(cfgDir, AppDirName)
	if migErr := ensureMigratedFromLegacyHomeDir(target); migErr != nil {
		// Migration is non-fatal for callers; the marker is not written so the
		// next access retries rather than abandoning the copy permanently.
		log.Printf("fabrik: legacy home migration: %v", migErr)
	}
	return target, nil
}

func ensureMigratedFromLegacyHomeDir(targetDir string) error {
	cleanTarget := filepath.Clean(targetDir)
	legacyMigrateMu.Lock()
	defer legacyMigrateMu.Unlock()
	if legacyMigratedDirs[cleanTarget] {
		return nil
	}

	markerPath := filepath.Join(cleanTarget, legacyMigrationMarker)
	if _, err := os.Stat(markerPath); err == nil {
		legacyMigratedDirs[cleanTarget] = true
		return nil
	}

	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return nil
	}
	legacyDir := filepath.Clean(filepath.Join(home, ".fabrik"))
	if legacyDir == cleanTarget {
		return nil
	}
	info, err := os.Stat(legacyDir)
	if err != nil || !info.IsDir() {
		return nil
	}
	if mkdirErr := os.MkdirAll(cleanTarget, fileutil.DirPerm); mkdirErr != nil {
		return mkdirErr
	}

	var copyErr error
	recordErr := func(err error) {
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			return
		}
		if copyErr == nil {
			copyErr = err
		}
	}

	legacyFiles := []string{
		"canvas.db", "canvas.db-wal", "canvas.db-shm",
		"memory.db", "memory.db-wal", "memory.db-shm",
		"quick-reach.db", "quick-reach.db-wal", "quick-reach.db-shm",
		"gui-cli.json", "listen.json", "settings.toml",
	}
	for _, name := range legacyFiles {
		src := filepath.Join(legacyDir, name)
		dst := filepath.Join(cleanTarget, name)
		recordErr(copyFileIfAbsent(src, dst))
	}

	legacyDirs := []string{"bin", "plugins", "flows", "home", "canvas-runtime", "cache"}
	for _, name := range legacyDirs {
		src := filepath.Join(legacyDir, name)
		dst := filepath.Join(cleanTarget, name)
		recordErr(copyDirIfAbsent(src, dst))
	}

	if copyErr != nil {
		// Do not poison the in-process success cache and do not stamp the
		// marker: a later call (or process) must retry the incomplete copy.
		return fmt.Errorf("copy legacy files from %s: %w", legacyDir, copyErr)
	}

	markerBody := "migrated_from=" + legacyDir + "\nmigrated_at=" + time.Now().UTC().Format(time.RFC3339) + "\n"
	if writeErr := os.WriteFile(markerPath, []byte(markerBody), fileutil.ConfigPerm); writeErr != nil {
		return writeErr
	}
	legacyMigratedDirs[cleanTarget] = true
	return nil
}

func copyFileIfAbsent(src, dst string) (retErr error) {
	srcInfo, statErr := os.Stat(src)
	if statErr != nil {
		return statErr
	}
	if srcInfo.IsDir() {
		return fmt.Errorf("legacy source %s is a directory", src)
	}
	if dstInfo, statErr := os.Stat(dst); statErr == nil {
		if dstInfo.IsDir() {
			return fmt.Errorf("destination %s is a directory", dst)
		}
		return nil
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}
	if mkdirErr := os.MkdirAll(filepath.Dir(dst), fileutil.DirPerm); mkdirErr != nil {
		return mkdirErr
	}
	cleanSrc := filepath.Clean(src)
	//nolint:gosec // G304: migration copies explicit legacy paths
	in, err := os.Open(cleanSrc)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := in.Close(); cerr != nil && retErr == nil {
			retErr = cerr
		}
	}()

	tmp := dst + ".migrating"
	cleanTmp := filepath.Clean(tmp)
	//nolint:gosec // G304: migration staging file in our own dir
	out, err := os.OpenFile(cleanTmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, srcInfo.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		closeErr := out.Close()
		removeErr := os.Remove(tmp)
		if closeErr != nil {
			return closeErr
		}
		if removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
			return removeErr
		}
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()    //nolint:errcheck // preserve sync error
		_ = os.Remove(tmp) //nolint:errcheck // best-effort cleanup
		return err
	}
	if err := out.Close(); err != nil {
		if removeErr := os.Remove(tmp); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
			return removeErr
		}
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp) //nolint:errcheck // best-effort cleanup
		return err
	}
	return nil
}

func copyDirIfAbsent(srcRoot, dstRoot string) error {
	info, err := os.Stat(srcRoot)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("legacy source %s is not a directory", srcRoot)
	}
	return filepath.WalkDir(srcRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, relErr := filepath.Rel(srcRoot, path)
		if relErr != nil {
			return relErr
		}
		dst := filepath.Join(dstRoot, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, fileutil.DirPerm)
		}
		return copyFileIfAbsent(path, dst)
	})
}

// FabrikDir returns $FABRIK_MEMORY_DIR if set, else <UserConfigDir>/io.w4y.fabrik.
func FabrikDir() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("FABRIK_MEMORY_DIR")); dir != "" {
		return filepath.Clean(dir), nil
	}
	return DefaultGlobalDir()
}

// MemoryDBPath returns <AppData>/io.w4y.fabrik/memory.db or FABRIK_MEMORY_DIR/memory.db.
func MemoryDBPath() (string, error) {
	dir, err := FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "memory.db"), nil
}

// ListenJSONPath returns <AppData>/io.w4y.fabrik/listen.json or FABRIK_MEMORY_DIR/listen.json.
func ListenJSONPath() (string, error) {
	dir, err := FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "listen.json"), nil
}

// MCPDaemonJSONPath returns <AppData>/io.w4y.fabrik/mcp-daemon.json or
// FABRIK_MEMORY_DIR/mcp-daemon.json for shared MCP daemon discovery.
func MCPDaemonJSONPath() (string, error) {
	dir, err := FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "mcp-daemon.json"), nil
}

// PluginsDir returns <AppData>/io.w4y.fabrik/plugins or FABRIK_MEMORY_DIR/plugins.
func PluginsDir() (string, error) {
	dir, err := FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "plugins"), nil
}

// QuickReachDBPath returns $FABRIK_QUICK_REACH_DB if set, else <AppData>/io.w4y.fabrik/quick-reach.db.
func QuickReachDBPath() (string, error) {
	if override := strings.TrimSpace(os.Getenv("FABRIK_QUICK_REACH_DB")); override != "" {
		return filepath.Clean(override), nil
	}
	dir, err := DefaultGlobalDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "quick-reach.db"), nil
}

// HomeChangesetsDir returns $FABRIK_HOME_DIR if set, else <AppData>/io.w4y.fabrik/home.
func HomeChangesetsDir() (string, error) {
	if override := strings.TrimSpace(os.Getenv("FABRIK_HOME_DIR")); override != "" {
		return filepath.Clean(override), nil
	}
	dir, err := FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "home"), nil
}

// CustomCLIConfigPath returns <AppData>/io.w4y.fabrik/gui-cli.json.
func CustomCLIConfigPath() (string, error) {
	dir, err := FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gui-cli.json"), nil
}

// ManagedCLIBinPath returns <AppData>/io.w4y.fabrik/bin/<baseName>.
func ManagedCLIBinPath(baseName string) (string, error) {
	dir, err := FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "bin", baseName), nil
}

// WebView2DataDir returns <UserCacheDir>/io.w4y.fabrik/webview2 (or <AppData>/io.w4y.fabrik/webview2).
func WebView2DataDir() (string, error) {
	if cacheDir, err := os.UserCacheDir(); err == nil && strings.TrimSpace(cacheDir) != "" {
		return filepath.Join(cacheDir, AppDirName, "webview2"), nil
	}
	dir, err := DefaultGlobalDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "webview2"), nil
}

// RepoRoot finds the Fabrik repo that owns issues for start (git worktrees share main .fabrik/issues.db).
func RepoRoot(start string) (string, bool) {
	return RepoRootContext(context.Background(), start)
}

// RepoRootContext finds the Fabrik repo that owns issues for start, bounding git lookups with ctx.
//
// Resolution order matches git first, then the filesystem: a standard checkout is
// answered by walking ancestors for `.fabrik/issues.db` and `.git` (no subprocess),
// and git is only spawned for linked worktrees/submodules whose `.git` is a pointer
// file. Positive results are memoised for repoRootCacheTTL.
func RepoRootContext(ctx context.Context, start string) (string, bool) {
	abs, err := filepath.Abs(start)
	if err != nil {
		return "", false
	}
	abs = filepath.Clean(abs)
	if root, hit := cachedRepoRoot(abs); hit {
		return root, true
	}
	root, ok, needGit := localRepoRoot(abs)
	if needGit {
		// Linked worktree/submodule: ask git, then fall back to the ancestor walk.
		if gitRoot, gitOK := repoRootFromGitContext(ctx, abs); gitOK {
			root, ok = gitRoot, true
		}
		if !ok {
			// Transient git failure (missing binary, cancelled ctx): do not cache.
			return "", false
		}
	}
	if !ok || root == "" {
		return "", false
	}
	root = filepath.Clean(root)
	cacheRepoRoot(abs, root)
	return root, true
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

// CanvasDir returns FABRIK_CANVAS_DIR or <UserConfigDir>/io.w4y.fabrik.
// The global canvas sidecar always lives here; NEVER inside a repo.
func CanvasDir() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("FABRIK_CANVAS_DIR")); dir != "" {
		return filepath.Clean(dir), nil
	}
	return DefaultGlobalDir()
}

// CanvasDBPath returns FABRIK_CANVAS_DIR/canvas.db or <AppData>/io.w4y.fabrik/canvas.db.
func CanvasDBPath() (string, error) {
	dir, err := CanvasDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "canvas.db"), nil
}

// SettingsTOMLPath returns FABRIK_CANVAS_DIR/settings.toml or <AppData>/io.w4y.fabrik/settings.toml.
func SettingsTOMLPath() (string, error) {
	dir, err := CanvasDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.toml"), nil
}

// GlobalFlowsDir returns <AppData>/io.w4y.fabrik/flows for machine-global workflow blueprints.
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

// FlowDaemonJSONPath returns <AppData>/io.w4y.fabrik/flow-daemon.json for active trigger daemon discovery.
func FlowDaemonJSONPath() (string, error) {
	dir, err := FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "flow-daemon.json"), nil
}

// UnkernelCacheDir returns ~/.fabrik/cache/unkernel for on-demand GPL artifacts.
func UnkernelCacheDir() (string, error) {
	dir, err := FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "cache", "unkernel"), nil
}
