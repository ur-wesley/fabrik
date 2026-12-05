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
	if err := exportGlobalData(ctx, cfg, &res); err != nil {
		return res, err
	}
	paths := existingGlobalPaths(cfg.Dir)
	committed, cerr := commitPaths(ctx, cfg.Dir, paths, "sync: export global fabrik data")
	if cerr != nil {
		return res, cerr
	}
	res.Committed = committed
	pushed, perr := pushHead(ctx, cfg.Dir, "origin", cfg.Branch)
	if perr != nil {
		return res, perr
	}
	res.Pushed = pushed || committed
	return res, nil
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
	if strings.TrimSpace(cfg.Remote) != "" {
		if err := os.MkdirAll(filepath.Dir(dir), 0o750); err != nil {
			return err
		}
		if _, cerr := runGit(ctx, filepath.Dir(dir), "clone", cfg.Remote, dir); cerr == nil {
			return nil
		}
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	if _, ierr := runGit(ctx, dir, "init"); ierr != nil {
		return ierr
	}
	if strings.TrimSpace(cfg.Remote) != "" {
		if _, aerr := runGit(ctx, dir, "remote", "add", "origin", cfg.Remote); aerr != nil {
			return aerr
		}
	}
	return nil
}

func globalPull(ctx context.Context, cfg store.GlobalSyncConfig) (bool, error) {
	if _, err := os.Stat(filepath.Join(cfg.Dir, ".git")); err != nil {
		return false, fmt.Errorf("fabrik: global sync repo missing at %s", cfg.Dir)
	}
	out, err := runGit(ctx, cfg.Dir, "pull", "--no-rebase", "origin", cfg.Branch)
	if err != nil {
		if isMissingRemoteRef(err) {
			return false, nil
		}
		return false, err
	}
	return !isUpToDateOutput(out), nil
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
