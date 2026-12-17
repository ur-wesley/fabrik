package export

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// GlobalSyncStatus describes the Tier 2 personal sync repo.
type GlobalSyncStatusInfo struct {
	Dir        string   `json:"dir"`
	Remote     string   `json:"remote"`
	Branch     string   `json:"branch"`
	Include    []string `json:"include"`
	Enabled    bool     `json:"enabled"`
	RepoExists bool     `json:"repo_exists"`
	Dirty      bool     `json:"dirty"`
}

// GlobalSyncResult is the outcome of one Tier 2 pull/push/sync.
type GlobalSyncResult struct {
	Imported     []string `json:"imported"`
	Exported     []string `json:"exported"`
	Observations int      `json:"observations"`
	Canvas       int      `json:"canvas"`
	Flows        int      `json:"flows"`
	Pulled       bool     `json:"pulled"`
	Pushed       bool     `json:"pushed"`
	Committed    bool     `json:"committed"`
}

// GlobalSyncInit points the personal sync repo at remote (and optionally dir),
// creating or cloning the managed repository as needed.
func GlobalSyncInit(ctx context.Context, remote, dir string) (GlobalSyncStatusInfo, error) {
	cfg, err := store.LoadGlobalSyncConfig()
	if err != nil {
		return GlobalSyncStatusInfo{}, err
	}
	cfg.Enabled = true
	if strings.TrimSpace(remote) != "" {
		cfg.Remote = strings.TrimSpace(remote)
	}
	if strings.TrimSpace(dir) != "" {
		cfg.Dir = strings.TrimSpace(dir)
	}
	if strings.TrimSpace(cfg.Dir) == "" {
		cfg.Dir, err = store.GlobalSyncRepoDir()
		if err != nil {
			return GlobalSyncStatusInfo{}, err
		}
	}
	if strings.TrimSpace(cfg.Branch) == "" {
		cfg.Branch = "main"
	}
	if len(cfg.Include) == 0 {
		cfg.Include = store.DefaultGlobalSyncInclude()
	}
	if err := ensureGlobalRepo(ctx, cfg); err != nil {
		return GlobalSyncStatusInfo{}, err
	}
	if err := store.SaveGlobalSyncConfig(cfg); err != nil {
		return GlobalSyncStatusInfo{}, err
	}
	return globalStatusFromConfig(ctx, cfg), nil
}

// GlobalSyncPull pulls the personal sync repo and merges global observations,
// canvas records, and flows into this machine. Quick Reach is never touched.
func GlobalSyncPull(ctx context.Context) (GlobalSyncResult, error) {
	cfg, err := loadEnabledGlobalConfig()
	if err != nil {
		return GlobalSyncResult{}, err
	}
	res := GlobalSyncResult{}
	if pulled, perr := globalPull(ctx, cfg); perr != nil {
		return res, perr
	} else {
		res.Pulled = pulled
	}
	if err := importGlobalData(ctx, cfg, &res); err != nil {
		return res, err
	}
	return res, nil
}

// GlobalSyncPush exports global observations, canvas records, and flows, then
// commits and pushes the personal sync repo.
func GlobalSyncPush(ctx context.Context) (GlobalSyncResult, error) {
	cfg, err := loadEnabledGlobalConfig()
	if err != nil {
		return GlobalSyncResult{}, err
	}
	if err := ensureGlobalRepo(ctx, cfg); err != nil {
		return GlobalSyncResult{}, err
	}
	res := GlobalSyncResult{}
	for attempt := 0; attempt < 3; attempt++ {
		var expRes GlobalSyncResult
		if err := exportGlobalData(ctx, cfg, &expRes); err != nil {
			return res, err
		}
		res.Exported = expRes.Exported
		res.Observations = expRes.Observations
		res.Canvas = expRes.Canvas
		res.Flows = expRes.Flows
		paths := existingGlobalPaths(cfg.Dir)
		committed, cerr := commitPaths(ctx, cfg.Dir, paths, "sync: export global fabrik data")
		if cerr != nil {
			return res, cerr
		}
		res.Committed = res.Committed || committed
		pushed, perr := pushHead(ctx, cfg.Dir, "origin", cfg.Branch)
		if perr == nil {
			res.Pushed = pushed || res.Committed
			return res, nil
		}
		if !isNonFastForwardPush(perr) || attempt == 2 {
			return res, perr
		}
		merged, merr := mergeGlobalRemoteForPush(ctx, cfg)
		if merr != nil {
			return res, merr
		}
		res.Committed = res.Committed || merged
	}
	return res, fmt.Errorf("fabrik: global sync push: remote kept advancing")
}

// GlobalSync pulls then pushes the personal sync repo.
func GlobalSync(ctx context.Context) (GlobalSyncResult, error) {
	pulled, err := GlobalSyncPull(ctx)
	if err != nil {
		return GlobalSyncResult{}, err
	}
	pushed, err := GlobalSyncPush(ctx)
	if err != nil {
		return GlobalSyncResult{}, err
	}
	pushed.Pulled = pulled.Pulled
	pushed.Imported = pulled.Imported
	pushed.Observations = pulled.Observations
	pushed.Canvas = pulled.Canvas
	pushed.Flows = pulled.Flows
	return pushed, nil
}

// GlobalSyncStatus reports the personal sync repo configuration and state.
func GlobalSyncStatus(ctx context.Context) (GlobalSyncStatusInfo, error) {
	cfg, err := store.LoadGlobalSyncConfig()
	if err != nil {
		return GlobalSyncStatusInfo{}, err
	}
	return globalStatusFromConfig(ctx, cfg), nil
}

func loadEnabledGlobalConfig() (store.GlobalSyncConfig, error) {
	cfg, err := store.LoadGlobalSyncConfig()
	if err != nil {
		return cfg, err
	}
	if !cfg.Enabled {
		return cfg, errors.New("fabrik: global sync disabled (fabrik sync global init <remote>)")
	}
	if strings.TrimSpace(cfg.Dir) == "" {
		cfg.Dir, err = store.GlobalSyncRepoDir()
		if err != nil {
			return cfg, err
		}
	}
	return cfg, nil
}

func globalStatusFromConfig(ctx context.Context, cfg store.GlobalSyncConfig) GlobalSyncStatusInfo {
	status := GlobalSyncStatusInfo{
		Enabled: cfg.Enabled,
		Dir:     cfg.Dir,
		Remote:  cfg.Remote,
		Branch:  cfg.Branch,
		Include: append([]string(nil), cfg.Include...),
	}
	if _, err := os.Stat(filepath.Join(cfg.Dir, ".git")); err == nil {
		status.RepoExists = true
		if out, serr := runGit(ctx, cfg.Dir, "status", "--porcelain"); serr == nil {
			status.Dirty = strings.TrimSpace(out) != ""
		}
	}
	return status
}

func ensureGlobalRepo(ctx context.Context, cfg store.GlobalSyncConfig) error {
	dir := cfg.Dir
	if strings.TrimSpace(dir) == "" {
		return errors.New("fabrik: global sync dir is required")
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return setGlobalRemote(ctx, dir, cfg.Remote)
	}
	if remote := strings.TrimSpace(cfg.Remote); remote != "" {
		if err := os.MkdirAll(filepath.Dir(dir), 0o750); err != nil {
			return err
		}
		if _, cerr := runGit(ctx, filepath.Dir(dir), "clone", remote, dir); cerr != nil {
			return fmt.Errorf("fabrik: clone global sync repo %s: %w", remote, cerr)
		}
		return nil
	}
	// Explicit local-only mode (no remote configured): never initialize an
	// unrelated non-empty directory as a sync repo.
	if entries, readErr := os.ReadDir(dir); readErr == nil {
		if len(entries) > 0 {
			return fmt.Errorf("fabrik: global sync dir %s is not empty and is not a git repo", dir)
		}
	} else if !errors.Is(readErr, fs.ErrNotExist) {
		return readErr
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	if _, ierr := runGit(ctx, dir, "init"); ierr != nil {
		return ierr
	}
	return nil
}

func globalPull(ctx context.Context, cfg store.GlobalSyncConfig) (bool, error) {
	if _, err := os.Stat(filepath.Join(cfg.Dir, ".git")); err != nil {
		return false, fmt.Errorf("fabrik: global sync repo missing at %s", cfg.Dir)
	}
	out, err := runGit(ctx, cfg.Dir,
		"-c", "user.name=fabrik", "-c", "user.email=fabrik@local",
		"pull", "--no-rebase", "origin", cfg.Branch)
	if err != nil {
		if isMissingRemoteRef(err) {
			return false, nil
		}
		if rerr := resolveGlobalPullConflict(ctx, cfg, err); rerr != nil {
			return false, rerr
		}
		return true, nil
	}
	return !isUpToDateOutput(out), nil
}

func isGlobalJSONLSnapshot(path string) bool {
	p := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(path)), "./")
	if !strings.HasSuffix(strings.ToLower(p), ".jsonl") {
		return false
	}
	return strings.HasPrefix(p, "memory/") || strings.HasPrefix(p, "canvas/")
}

func resolveGlobalPullConflict(ctx context.Context, cfg store.GlobalSyncConfig, pullErr error) error {
	conflicts, lerr := listConflictedPaths(ctx, cfg.Dir)
	if lerr != nil || len(conflicts) == 0 {
		abortMergeQuiet(ctx, cfg.Dir)
		return pullErr
	}
	for _, p := range conflicts {
		if !isGlobalJSONLSnapshot(p) {
			abortMergeQuiet(ctx, cfg.Dir)
			return pullErr
		}
	}
	ref, ok := resolveMergeHead(ctx, cfg.Dir)
	if !ok {
		abortMergeQuiet(ctx, cfg.Dir)
		return pullErr
	}
	if err := resolveGlobalMergeState(ctx, cfg, ref, conflicts); err != nil {
		abortMergeQuiet(ctx, cfg.Dir)
		return err
	}
	return nil
}

func resolveGlobalMergeState(
	ctx context.Context, cfg store.GlobalSyncConfig, ref string, conflicts []string,
) error {
	oursTmp, err := os.MkdirTemp("", "fabrik-global-ours-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(oursTmp) }() //nolint:errcheck // best-effort temp cleanup
	theirsTmp, err := os.MkdirTemp("", "fabrik-global-theirs-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(theirsTmp) }() //nolint:errcheck // best-effort temp cleanup
	specs := []string{"memory", "canvas", "flows"}
	if extractErr := extractRefFiles(ctx, cfg.Dir, "HEAD", specs, oursTmp); extractErr != nil {
		return extractErr
	}
	if extractErr := extractRefFiles(ctx, cfg.Dir, ref, specs, theirsTmp); extractErr != nil {
		return extractErr
	}
	oursCfg := cfg
	oursCfg.Dir = oursTmp
	var impRes GlobalSyncResult
	if importErr := importGlobalData(ctx, oursCfg, &impRes); importErr != nil {
		return importErr
	}
	theirsCfg := cfg
	theirsCfg.Dir = theirsTmp
	if importErr := importGlobalData(ctx, theirsCfg, &impRes); importErr != nil {
		return importErr
	}
	include := includeSet(cfg.Include)
	var expRes GlobalSyncResult
	if exportErr := exportGlobalData(ctx, cfg, &expRes); exportErr != nil {
		return exportErr
	}
	exportedPath := func(p string) bool {
		switch p {
		case "memory/observations.jsonl":
			return include["memory"]
		case "canvas/canvas.jsonl":
			return include["canvas"]
		}
		return false
	}
	if finalizeErr := finalizeGlobalMergeState(ctx, cfg, theirsTmp, include, conflicts, exportedPath); finalizeErr != nil {
		return finalizeErr
	}
	if _, commitErr := commitMergeState(ctx, cfg.Dir, "sync: merge global fabrik snapshots"); commitErr != nil {
		return commitErr
	}
	remaining, err := listConflictedPaths(ctx, cfg.Dir)
	if err != nil {
		return err
	}
	if len(remaining) > 0 {
		return fmt.Errorf("fabrik: unresolved conflicts remain: %s", strings.Join(remaining, ", "))
	}
	return nil
}

func finalizeGlobalMergeState(
	ctx context.Context, cfg store.GlobalSyncConfig, theirsTmp string,
	include map[string]bool, conflicts []string, exportedPath func(string) bool,
) error {
	for p := range exportedPathSet(include) {
		if addErr := gitAddIfExists(ctx, cfg.Dir, p); addErr != nil {
			return addErr
		}
	}
	for _, p := range conflicts {
		if applyErr := applyGlobalConflictFile(ctx, cfg.Dir, theirsTmp, p, exportedPath(p)); applyErr != nil {
			return applyErr
		}
	}
	if include["flows"] {
		if _, statErr := os.Stat(filepath.Join(cfg.Dir, "flows")); statErr == nil {
			if _, addErr := runGit(ctx, cfg.Dir, "add", "-A", "--", "flows"); addErr != nil {
				return addErr
			}
		}
	}
	return nil
}

func gitAddIfExists(ctx context.Context, dir, path string) error {
	if _, statErr := os.Stat(filepath.Join(dir, filepath.FromSlash(path))); statErr == nil {
		_, addErr := runGit(ctx, dir, "add", "--", path)
		return addErr
	}
	return nil
}

func applyGlobalConflictFile(ctx context.Context, dir, theirsTmp, p string, exported bool) error {
	if !exported {
		src := filepath.Join(theirsTmp, filepath.FromSlash(p))
		dst := filepath.Join(dir, filepath.FromSlash(p))
		if _, statErr := os.Stat(src); statErr == nil {
			if copyErr := copyFile(src, dst); copyErr != nil {
				return copyErr
			}
		} else if rmErr := os.Remove(filepath.Clean(dst)); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
			return rmErr
		}
	}
	_, addErr := runGit(ctx, dir, "add", "-A", "--", p)
	return addErr
}

func exportedPathSet(include map[string]bool) map[string]bool {
	out := map[string]bool{}
	if include["memory"] {
		out["memory/observations.jsonl"] = true
	}
	if include["canvas"] {
		out["canvas/canvas.jsonl"] = true
	}
	return out
}

func mergeGlobalRemoteForPush(ctx context.Context, cfg store.GlobalSyncConfig) (bool, error) {
	ref, ok := fetchRemoteRef(ctx, cfg.Dir, "origin", cfg.Branch)
	if !ok {
		return false, fmt.Errorf("fabrik: fetch global remote failed")
	}
	_, mergeErr := runGit(ctx, cfg.Dir,
		"-c", "user.name=fabrik", "-c", "user.email=fabrik@local",
		"merge", "--no-edit", ref)
	if mergeErr != nil {
		conflicts, lerr := listConflictedPaths(ctx, cfg.Dir)
		if lerr != nil || len(conflicts) == 0 {
			abortMergeQuiet(ctx, cfg.Dir)
			return false, mergeErr
		}
		for _, p := range conflicts {
			if !isGlobalJSONLSnapshot(p) {
				abortMergeQuiet(ctx, cfg.Dir)
				return false, mergeErr
			}
		}
		if err := resolveGlobalMergeState(ctx, cfg, ref, conflicts); err != nil {
			abortMergeQuiet(ctx, cfg.Dir)
			return false, err
		}
		return true, nil
	}
	var impRes GlobalSyncResult
	if err := importGlobalData(ctx, cfg, &impRes); err != nil {
		return false, err
	}
	var expRes GlobalSyncResult
	if err := exportGlobalData(ctx, cfg, &expRes); err != nil {
		return false, err
	}
	committed, err := commitPaths(ctx, cfg.Dir, existingGlobalPaths(cfg.Dir),
		"sync: merge global fabrik snapshots")
	return committed, err
}

func importGlobalData(ctx context.Context, cfg store.GlobalSyncConfig, res *GlobalSyncResult) error {
	include := includeSet(cfg.Include)
	if include["memory"] {
		path := filepath.Join(cfg.Dir, "memory", "observations.jsonl")
		if _, err := os.Stat(path); err == nil {
			imported, ierr := memory.ImportObservationsFile(ctx, path, "")
			if ierr != nil {
				return ierr
			}
			res.Observations += imported.Observations
			res.Imported = append(res.Imported, "memory")
		}
	}
	if include["canvas"] {
		path := filepath.Join(cfg.Dir, "canvas", "canvas.jsonl")
		if _, err := os.Stat(path); err == nil {
			n, ierr := canvasstore.ImportGlobalCanvas(ctx, path)
			if ierr != nil {
				return ierr
			}
			res.Canvas += n
			res.Imported = append(res.Imported, "canvas")
		}
	}
	if include["flows"] {
		if err := importGlobalFlows(ctx, cfg.Dir, res); err != nil {
			return err
		}
	}
	return nil
}

// setGlobalRemote points an existing global sync clone at remote, adding the
// origin remote when it is not configured yet.
func setGlobalRemote(ctx context.Context, dir, remote string) error {
	if strings.TrimSpace(remote) == "" {
		return nil
	}
	if _, serr := runGit(ctx, dir, "remote", "set-url", "origin", remote); serr == nil {
		return nil
	}
	_, aerr := runGit(ctx, dir, "remote", "add", "origin", remote)
	return aerr
}

func importGlobalFlows(ctx context.Context, syncDir string, res *GlobalSyncResult) error {
	dir := filepath.Join(syncDir, "flows")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		if _, serr := canvasstore.SyncWorkflowFromYAML(
			ctx, filepath.Join(dir, entry.Name()), "",
			canvasstore.WorkflowScopeGlobal, "",
		); serr != nil {
			return serr
		}
		count++
	}
	res.Flows += count
	if count > 0 {
		res.Imported = append(res.Imported, "flows")
	}
	return nil
}

func exportGlobalData(ctx context.Context, cfg store.GlobalSyncConfig, res *GlobalSyncResult) error {
	include := includeSet(cfg.Include)
	if include["memory"] {
		obs, err := Observations(ctx)
		if err != nil {
			return err
		}
		dst := filepath.Join(cfg.Dir, "memory", "observations.jsonl")
		if err := copyFile(obs.Path, dst); err != nil {
			return err
		}
		res.Observations = obs.Count
		res.Exported = append(res.Exported, "memory")
	}
	if include["canvas"] {
		dst := filepath.Join(cfg.Dir, "canvas", "canvas.jsonl")
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return err
		}
		n, err := canvasstore.ExportGlobalCanvas(ctx, dst)
		if err != nil {
			return err
		}
		res.Canvas = n
		res.Exported = append(res.Exported, "canvas")
	}
	if include["flows"] {
		count, err := copyGlobalFlows(cfg.Dir)
		if err != nil {
			return err
		}
		res.Flows = count
		if count > 0 {
			res.Exported = append(res.Exported, "flows")
		}
	}
	return nil
}

func copyGlobalFlows(syncDir string) (int, error) {
	srcDir, err := store.GlobalFlowsDir()
	if err != nil {
		return 0, err
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	dstDir := filepath.Join(syncDir, "flows")
	count := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		if cerr := copyFile(filepath.Join(srcDir, entry.Name()), filepath.Join(dstDir, entry.Name())); cerr != nil {
			return count, cerr
		}
		count++
	}
	return count, nil
}

func existingGlobalPaths(dir string) []string {
	var out []string
	for _, name := range []string{"memory", "canvas", "flows"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			out = append(out, name)
		}
	}
	return out
}

func includeSet(include []string) map[string]bool {
	out := map[string]bool{}
	for _, v := range include {
		out[strings.ToLower(strings.TrimSpace(v))] = true
	}
	return out
}
