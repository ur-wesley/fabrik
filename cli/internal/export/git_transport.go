package export

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// RepoSyncStatus is the machine-readable `fabrik sync status` payload.
type RepoSyncStatus struct {
	RepoRoot   string   `json:"repo_root"`
	Remote     string   `json:"remote"`
	Branch     string   `json:"branch"`
	Mode       string   `json:"mode"`
	SyncBranch string   `json:"sync_branch,omitempty"`
	Worktree   string   `json:"worktree,omitempty"`
	Enabled    []string `json:"enabled"`
	HasRemote  bool     `json:"has_remote"`
	Dirty      bool     `json:"dirty"`
}

// RepoSyncResult is the outcome of one repo pull/push/sync.
type RepoSyncResult struct {
	Remote    string           `json:"remote"`
	Branch    string           `json:"branch"`
	Mode      string           `json:"mode"`
	Export    RepoExportResult `json:"export"`
	Import    RepoImportResult `json:"import"`
	Pulled    bool             `json:"pulled"`
	Pushed    bool             `json:"pushed"`
	Committed bool             `json:"committed"`
}

// SyncRepoStatus reports the repo sync configuration without touching git
// history or stores.
func SyncRepoStatus(ctx context.Context, repoRoot string) (RepoSyncStatus, error) {
	root, err := normalizeRepoRoot(repoRoot)
	if err != nil {
		return RepoSyncStatus{}, err
	}
	cfg, err := store.LoadProjectConfig(root)
	if err != nil {
		return RepoSyncStatus{}, err
	}
	status := RepoSyncStatus{
		RepoRoot:   root,
		Mode:       "current_branch",
		SyncBranch: cfg.Sync.Branch,
		Enabled:    enabledStores(cfg),
	}
	if cfg.Sync.Branch != "" {
		status.Mode = "sync_branch"
		if wt, werr := syncWorktreePath(root); werr == nil {
			if _, statErr := os.Stat(wt); statErr == nil {
				status.Worktree = wt
			}
		}
	}
	if branch, berr := gitCurrentBranch(ctx, root); berr == nil {
		status.Branch = branch
	}
	if remote, rerr := defaultSyncRemote(ctx, root); rerr == nil {
		status.Remote = remote
		status.HasRemote = true
	}
	if out, serr := runGit(ctx, root, "status", "--porcelain"); serr == nil {
		status.Dirty = strings.TrimSpace(out) != ""
	}
	return status, nil
}

// SyncRepo pulls, imports, exports, commits, and pushes using the transport
// selected by [sync].branch in .fabrik/config.toml.
func SyncRepo(ctx context.Context, repoRoot string) (RepoSyncResult, error) {
	pulled, err := SyncRepoPull(ctx, repoRoot)
	if err != nil {
		return RepoSyncResult{}, err
	}
	pushed, err := SyncRepoPush(ctx, repoRoot)
	if err != nil {
		return pushed, err
	}
	pushed.Pulled = pulled.Pulled
	pushed.Import = pulled.Import
	return pushed, nil
}

// SyncRepoPull pulls the configured branch and hash-gated imports snapshots.
func SyncRepoPull(ctx context.Context, repoRoot string) (RepoSyncResult, error) {
	root, err := normalizeRepoRoot(repoRoot)
	if err != nil {
		return RepoSyncResult{}, err
	}
	cfg, err := store.LoadProjectConfig(root)
	if err != nil {
		return RepoSyncResult{}, err
	}
	remote, err := defaultSyncRemote(ctx, root)
	if err != nil {
		return RepoSyncResult{}, err
	}
	if cfg.Sync.Branch != "" {
		return pullSyncBranch(ctx, root, cfg, remote)
	}
	return pullCurrentBranch(ctx, root, cfg, remote)
}

// SyncRepoPush exports enabled stores, commits the snapshot paths, and pushes.
func SyncRepoPush(ctx context.Context, repoRoot string) (RepoSyncResult, error) {
	root, err := normalizeRepoRoot(repoRoot)
	if err != nil {
		return RepoSyncResult{}, err
	}
	cfg, err := store.LoadProjectConfig(root)
	if err != nil {
		return RepoSyncResult{}, err
	}
	remote, err := defaultSyncRemote(ctx, root)
	if err != nil {
		return RepoSyncResult{}, err
	}
	if cfg.Sync.Branch != "" {
		return pushSyncBranch(ctx, root, cfg, remote)
	}
	return pushCurrentBranch(ctx, root, cfg, remote)
}

func pullCurrentBranch(
	ctx context.Context, root string, cfg store.ProjectConfig, remote string,
) (RepoSyncResult, error) {
	branch, err := gitCurrentBranch(ctx, root)
	if err != nil {
		return RepoSyncResult{}, err
	}
	res := RepoSyncResult{Remote: remote, Branch: branch, Mode: "current_branch"}
	if branch == "" || branch == "HEAD" {
		return res, fmt.Errorf("fabrik: sync pull: detached HEAD (set [sync].branch for orphan-branch sync)")
	}
	out, perr := runGit(ctx, root,
		"-c", "user.name=fabrik", "-c", "user.email=fabrik@local",
		"pull", "--no-rebase", remote, branch)
	if perr != nil {
		if isMissingRemoteRef(perr) {
			// Remote branch does not exist yet; nothing to merge.
		} else if rerr := resolveRepoPullConflict(ctx, root, cfg, remote, branch, perr); rerr != nil {
			return res, fmt.Errorf("fabrik: sync pull: %w", rerr)
		} else {
			res.Pulled = true
		}
	} else if !isUpToDateOutput(out) {
		res.Pulled = true
	}
	imp, ierr := importRepoForConfig(ctx, root, root, cfg)
	if ierr != nil {
		return res, fmt.Errorf("fabrik: sync pull: %w", ierr)
	}
	res.Import = imp
	return res, nil
}

func pushCurrentBranch(
	ctx context.Context, root string, cfg store.ProjectConfig, remote string,
) (RepoSyncResult, error) {
	branch, err := gitCurrentBranch(ctx, root)
	if err != nil {
		return RepoSyncResult{}, err
	}
	if branch == "" || branch == "HEAD" {
		return RepoSyncResult{}, fmt.Errorf("fabrik: sync push: detached HEAD (set [sync].branch for orphan-branch sync)")
	}
	res := RepoSyncResult{Remote: remote, Branch: branch, Mode: "current_branch"}
	exp, eerr := ExportRepoEnabled(ctx, root)
	if eerr != nil {
		return res, fmt.Errorf("fabrik: sync push: %w", eerr)
	}
	res.Export = exp
	committed, cerr := commitRepoSnapshots(ctx, root, "sync: export fabrik snapshots")
	if cerr != nil {
		return res, fmt.Errorf("fabrik: sync push: %w", cerr)
	}
	res.Committed = committed
	pushed, perr := pushHead(ctx, root, remote, branch)
	for attempt := 0; perr != nil && isNonFastForwardPush(perr) && attempt < 3; attempt++ {
		merged, merr := mergeRemoteRepoForPush(ctx, root, cfg, remote, branch)
		if merr != nil {
			return res, fmt.Errorf("fabrik: sync push: %w", merr)
		}
		res.Committed = res.Committed || merged
		pushed, perr = pushHead(ctx, root, remote, branch)
	}
	if perr != nil {
		return res, fmt.Errorf("fabrik: sync push: %w", perr)
	}
	res.Pushed = pushed || committed
	return res, nil
}

func pullSyncBranch(
	ctx context.Context, root string, cfg store.ProjectConfig, remote string,
) (RepoSyncResult, error) {
	branch := cfg.Sync.Branch
	res := RepoSyncResult{Remote: remote, Branch: branch, Mode: "sync_branch"}
	unlock, lockErr := lockSyncWorktree(ctx, root)
	if lockErr != nil {
		return res, fmt.Errorf("fabrik: sync pull: %w", lockErr)
	}
	defer unlock()
	wt, err := ensureSyncWorktree(ctx, root, remote, branch, true)
	if err != nil {
		return res, fmt.Errorf("fabrik: sync pull: %w", err)
	}
	imp, ierr := importRepo(ctx, wt, root, cfg, false)
	if ierr != nil {
		return res, fmt.Errorf("fabrik: sync pull: %w", ierr)
	}
	res.Pulled = !imp.NoOp
	res.Import = imp
	return res, nil
}

func pushSyncBranch(
	ctx context.Context, root string, cfg store.ProjectConfig, remote string,
) (RepoSyncResult, error) {
	branch := cfg.Sync.Branch
	res := RepoSyncResult{Remote: remote, Branch: branch, Mode: "sync_branch"}
	unlock, lockErr := lockSyncWorktree(ctx, root)
	if lockErr != nil {
		return res, fmt.Errorf("fabrik: sync push: %w", lockErr)
	}
	defer unlock()
	wt, err := ensureSyncWorktree(ctx, root, remote, branch, true)
	if err != nil {
		return res, fmt.Errorf("fabrik: sync push: %w", err)
	}
	var pushed bool
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			// Remote advanced while we were pushing: refresh the managed
			// worktree to the new remote tip before re-importing.
			if _, rerr := ensureSyncWorktree(ctx, root, remote, branch, true); rerr != nil {
				return res, fmt.Errorf("fabrik: sync push: %w", rerr)
			}
		}
		// Merge the remote snapshot now checked out in the ephemeral worktree
		// into the local store before exporting, so a push on top of a newer
		// remote never drops records another machine already pushed.
		if _, ierr := importRepo(ctx, wt, root, cfg, attempt > 0); ierr != nil {
			return res, fmt.Errorf("fabrik: sync push: %w", ierr)
		}
		if err := copyRepoFlows(root, wt); err != nil {
			return res, fmt.Errorf("fabrik: sync push: %w", err)
		}
		exp, eerr := ExportRepoEnabledTo(ctx, root, wt)
		if eerr != nil {
			return res, fmt.Errorf("fabrik: sync push: %w", eerr)
		}
		res.Export = exp
		committed, cerr := commitRepoSnapshots(ctx, wt, "sync: export fabrik snapshots")
		if cerr != nil {
			return res, fmt.Errorf("fabrik: sync push: %w", cerr)
		}
		res.Committed = res.Committed || committed
		var perr error
		pushed, perr = pushHead(ctx, wt, remote, branch)
		if perr == nil {
			res.Pushed = pushed || res.Committed
			return res, nil
		}
		if !isNonFastForwardPush(perr) || attempt == 2 {
			return res, fmt.Errorf("fabrik: sync push: %w", perr)
		}
	}
	return res, fmt.Errorf("fabrik: sync push: remote kept advancing")
}

// importRepoForConfig reloads config from configRoot and imports snapshots
// rooted at srcRoot, honouring the hash gate.
func importRepoForConfig(
	ctx context.Context, srcRoot, configRoot string, cfg store.ProjectConfig,
) (RepoImportResult, error) {
	return importRepo(ctx, srcRoot, configRoot, cfg, false)
}

// --- current-branch helpers ------------------------------------------------

func commitRepoSnapshots(ctx context.Context, repoRoot, message string) (bool, error) {
	paths := existingSnapshotPaths(repoRoot)
	if len(paths) == 0 {
		return false, nil
	}
	return commitPaths(ctx, repoRoot, paths, message)
}

// commitPaths stages and commits only the given repo-relative paths. Other
// staged changes stay out of the commit.
func commitPaths(ctx context.Context, repoRoot string, paths []string, message string) (bool, error) {
	if len(paths) == 0 {
		return false, nil
	}
	addArgs := append([]string{"add", "-A", "--"}, paths...)
	if _, err := runGit(ctx, repoRoot, addArgs...); err != nil {
		return false, err
	}
	//nolint:gosec // G204: git with fixed arguments and repo-relative snapshot paths.
	diffArgs := append([]string{"diff", "--cached", "--quiet", "--"}, paths...)
	_, code, err := runGitCode(ctx, repoRoot, diffArgs...)
	if err != nil {
		return false, err
	}
	if code == 0 {
		return false, nil
	}
	commitArgs := []string{
		"-c", "user.name=fabrik", "-c", "user.email=fabrik@local",
		"commit", "-m", message, "--",
	}
	commitArgs = append(commitArgs, paths...)
	if _, cerr := runGit(ctx, repoRoot, commitArgs...); cerr != nil {
		if isNothingToCommit(cerr) {
			return false, nil
		}
		return false, cerr
	}
	return true, nil
}

func existingSnapshotPaths(repoRoot string) []string {
	candidates := []string{
		filepath.Join(".fabrik", "export"),
		filepath.Join(".fabrik", "config.toml"),
		filepath.Join(".fabrik", "flows"),
	}
	var out []string
	for _, rel := range candidates {
		if _, err := os.Stat(filepath.Join(repoRoot, rel)); err == nil {
			out = append(out, rel)
		}
	}
	return out
}

// --- managed sync-branch worktree ------------------------------------------

func syncWorktreePath(repoRoot string) (string, error) {
	base, err := store.FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "worktrees", repoStorageKey(repoRoot)), nil
}

func ensureSyncWorktree(
	ctx context.Context, repoRoot, remote, branch string, refresh bool,
) (string, error) {
	path, err := syncWorktreePath(repoRoot)
	if err != nil {
		return "", err
	}
	removed := false
	if _, statErr := os.Stat(path); statErr == nil {
		if _, gerr := runGit(ctx, path, "rev-parse", "--git-dir"); gerr != nil {
			if rerr := os.RemoveAll(path); rerr != nil {
				return "", rerr
			}
			removed = true
		}
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return "", statErr
	}
	if removed {
		if _, perr := runGit(ctx, repoRoot, "worktree", "prune"); perr != nil {
			return "", perr
		}
	}
	if mkErr := os.MkdirAll(filepath.Dir(path), 0o750); mkErr != nil {
		return "", mkErr
	}

	haveWorktree := false
	if _, statErr := os.Stat(path); statErr == nil {
		haveWorktree = true
	}

	fetched := fetchRemoteBranch(ctx, repoRoot, remote, branch)
	if haveWorktree {
		if refresh && fetched {
			if _, rerr := runGit(ctx, path, "reset", "--hard", remote+"/"+branch); rerr != nil {
				return "", rerr
			}
		}
		return path, nil
	}

	if rmErr := os.RemoveAll(path); rmErr != nil {
		return "", rmErr
	}
	if fetched {
		if _, werr := runGit(ctx, repoRoot, "worktree", "add", "--detach", path, remote+"/"+branch); werr != nil {
			return "", werr
		}
		return path, nil
	}

	base, err := emptyCommit(ctx, repoRoot)
	if err != nil {
		return "", err
	}
	if _, aerr := runGit(ctx, repoRoot, "worktree", "add", "--detach", path, base); aerr != nil {
		return "", aerr
	}
	return path, nil
}

func emptyCommit(ctx context.Context, repoRoot string) (string, error) {
	tree, err := runGitInput(ctx, repoRoot, "", "mktree")
	if err != nil {
		return "", err
	}
	tree = strings.TrimSpace(tree)
	if tree == "" {
		return "", errors.New("fabrik: git mktree returned an empty tree")
	}
	out, err := runGit(ctx, repoRoot,
		"-c", "user.name=fabrik", "-c", "user.email=fabrik@local",
		"commit-tree", tree, "-m", "fabrik sync: init")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func fetchRemoteBranch(ctx context.Context, repoRoot, remote, branch string) bool {
	if _, err := runGit(ctx, repoRoot, "fetch", remote, branch); err != nil {
		return false
	}
	_, err := runGit(ctx, repoRoot, "rev-parse", "--verify", remote+"/"+branch)
	return err == nil
}

// copyRepoFlows mirrors the active repo's flows into the sync worktree.
// Export snapshots are written directly into the worktree so disabled stores
// never lose their remote files.
func copyRepoFlows(srcRoot, dstRoot string) error {
	rel := filepath.Join(".fabrik", "flows")
	src := filepath.Join(srcRoot, rel)
	if _, err := os.Stat(src); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	dst := filepath.Join(dstRoot, rel)
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return copyTree(src, dst)
}

func copyTree(srcRoot, dstRoot string) error {
	return filepath.WalkDir(srcRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(srcRoot, path)
		if err != nil {
			return err
		}
		dst := filepath.Join(dstRoot, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o750)
		}
		return copyFile(path, dst)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(filepath.Clean(src))
	if err != nil {
		return err
	}
	defer closeQuiet(in)
	cleanDst := filepath.Clean(dst)
	if mkErr := os.MkdirAll(filepath.Dir(cleanDst), 0o750); mkErr != nil {
		return mkErr
	}
	tmp, err := os.CreateTemp(filepath.Dir(cleanDst), "."+filepath.Base(cleanDst)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	removeTmp := true
	defer func() {
		if removeTmp {
			_ = os.Remove(tmpName) //nolint:errcheck // best-effort temp cleanup
		}
	}()
	if _, cerr := io.Copy(tmp, in); cerr != nil {
		_ = tmp.Close() //nolint:errcheck // preserve copy error
		return cerr
	}
	if serr := tmp.Sync(); serr != nil {
		_ = tmp.Close() //nolint:errcheck // preserve sync error
		return serr
	}
	if cerr := tmp.Close(); cerr != nil {
		return cerr
	}
	if rerr := os.Rename(tmpName, cleanDst); rerr != nil {
		return rerr
	}
	removeTmp = false
	return nil
}

// --- git plumbing ----------------------------------------------------------

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	full := append([]string{"-C", dir}, args...)
	//nolint:gosec // G204: binary is the fixed string "git"; args are built in-package.
	cmd := exec.CommandContext(ctx, "git", full...)
	iexec.HideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		diag := strings.TrimSpace(stderr.String())
		if diag == "" {
			diag = strings.TrimSpace(stdout.String())
		}
		if diag == "" {
			return "", err
		}
		return "", fmt.Errorf("%s: %w", diag, err)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func runGitInput(ctx context.Context, dir, input string, args ...string) (string, error) {
	full := append([]string{"-C", dir}, args...)
	//nolint:gosec // G204: binary is the fixed string "git"; args are built in-package.
	cmd := exec.CommandContext(ctx, "git", full...)
	iexec.HideWindow(cmd)
	cmd.Stdin = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		diag := strings.TrimSpace(stderr.String())
		if diag == "" {
			diag = strings.TrimSpace(stdout.String())
		}
		if diag == "" {
			return "", err
		}
		return "", fmt.Errorf("%s: %w", diag, err)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func runGitCode(ctx context.Context, dir string, args ...string) (string, int, error) {
	full := append([]string{"-C", dir}, args...)
	//nolint:gosec // G204: binary is the fixed string "git"; args are built in-package.
	cmd := exec.CommandContext(ctx, "git", full...)
	iexec.HideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return strings.TrimSpace(stdout.String()), 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return strings.TrimSpace(stdout.String()), exitErr.ExitCode(), nil
	}
	diag := strings.TrimSpace(stderr.String())
	if diag != "" {
		return "", -1, fmt.Errorf("%s: %w", diag, err)
	}
	return "", -1, err
}

func gitCurrentBranch(ctx context.Context, dir string) (string, error) {
	out, err := runGit(ctx, dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func defaultSyncRemote(ctx context.Context, dir string) (string, error) {
	out, err := runGit(ctx, dir, "remote", "-v")
	if err != nil {
		return "", err
	}
	var first string
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[2] != "(fetch)" {
			continue
		}
		if fields[0] == "origin" {
			return "origin", nil
		}
		if first == "" {
			first = fields[0]
		}
	}
	if first == "" {
		return "", issuestore.ErrNoGitRemote
	}
	return first, nil
}

func pushHead(ctx context.Context, dir, remote, branch string) (bool, error) {
	out, err := runGit(ctx, dir, "push", remote, "HEAD:refs/heads/"+branch)
	if err != nil {
		if isUpToDateOutput(err.Error()) {
			return false, nil
		}
		return false, err
	}
	return !isUpToDateOutput(out), nil
}

func enabledStores(cfg store.ProjectConfig) []string {
	var out []string
	if cfg.Sync.Issues {
		out = append(out, "issues")
	}
	if cfg.Sync.Memory {
		out = append(out, "memory")
	}
	if cfg.Sync.Canvas {
		out = append(out, "canvas")
	}
	out = append(out, "flows")
	return out
}

// lockSyncWorktree serializes operations on the managed orphan sync worktree
// across processes so concurrent syncs cannot reset --hard over each other's
// in-progress exports/commits.
func lockSyncWorktree(ctx context.Context, repoRoot string) (func(), error) {
	wt, err := syncWorktreePath(repoRoot)
	if err != nil {
		return nil, err
	}
	return store.AcquireFileLock(ctx, wt+".lock")
}

func runGitBytes(ctx context.Context, dir string, args ...string) ([]byte, error) {
	full := append([]string{"-C", dir}, args...)
	//nolint:gosec // G204: binary is the fixed string "git"; args are built in-package.
	cmd := exec.CommandContext(ctx, "git", full...)
	iexec.HideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		diag := strings.TrimSpace(stderr.String())
		if diag == "" {
			diag = strings.TrimSpace(stdout.String())
		}
		if diag == "" {
			return nil, err
		}
		return nil, fmt.Errorf("%s: %w", diag, err)
	}
	return stdout.Bytes(), nil
}

// fetchRemoteRef fetches remote/branch and returns the fetched commit SHA.
func fetchRemoteRef(ctx context.Context, repoRoot, remote, branch string) (string, bool) {
	if _, err := runGit(ctx, repoRoot, "fetch", remote, branch); err != nil {
		return "", false
	}
	out, err := runGit(ctx, repoRoot, "rev-parse", "--verify", "FETCH_HEAD")
	if err != nil {
		return "", false
	}
	sha := strings.TrimSpace(out)
	return sha, sha != ""
}

func listConflictedPaths(ctx context.Context, repoRoot string) ([]string, error) {
	out, err := runGit(ctx, repoRoot, "diff", "--name-only", "--diff-filter=U")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, line := range strings.Split(out, "\n") {
		if p := strings.TrimSpace(line); p != "" {
			paths = append(paths, filepath.ToSlash(p))
		}
	}
	return paths, nil
}

func abortMergeQuiet(ctx context.Context, repoRoot string) {
	_, _ = runGit(ctx, repoRoot, "merge", "--abort") //nolint:errcheck // best-effort cleanup
}

func hasMergeHead(ctx context.Context, repoRoot string) bool {
	_, err := runGit(ctx, repoRoot, "rev-parse", "--verify", "-q", "MERGE_HEAD")
	return err == nil
}

func resolveMergeHead(ctx context.Context, repoRoot string) (string, bool) {
	out, err := runGit(ctx, repoRoot, "rev-parse", "--verify", "MERGE_HEAD")
	if err != nil {
		return "", false
	}
	sha := strings.TrimSpace(out)
	return sha, sha != ""
}

func commitMergeState(ctx context.Context, repoRoot, message string) (bool, error) {
	if hasMergeHead(ctx, repoRoot) {
		if _, err := runGit(ctx, repoRoot,
			"-c", "user.name=fabrik", "-c", "user.email=fabrik@local",
			"commit", "--no-edit"); err != nil {
			if isNothingToCommit(err) {
				return false, nil
			}
			return false, err
		}
		return true, nil
	}
	return commitRepoSnapshots(ctx, repoRoot, message)
}

// extractRefFiles writes every file under specs from git ref into dstRoot,
// preserving relative paths. Used to import a remote snapshot without
// touching the conflicted working tree.
func extractRefFiles(ctx context.Context, repoRoot, ref string, specs []string, dstRoot string) error {
	args := append([]string{"ls-tree", "-r", "--name-only", ref, "--"}, specs...)
	out, err := runGit(ctx, repoRoot, args...)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(out, "\n") {
		rel := strings.TrimSpace(line)
		if rel == "" {
			continue
		}
		slashed := filepath.ToSlash(rel)
		if strings.HasPrefix(slashed, "/") || strings.Contains(slashed, "../") {
			return fmt.Errorf("fabrik: refusing unsafe git path %q", rel)
		}
		body, gerr := runGitBytes(ctx, repoRoot, "show", ref+":"+slashed)
		if gerr != nil {
			return gerr
		}
		dst := filepath.Join(dstRoot, filepath.FromSlash(slashed))
		if mkErr := os.MkdirAll(filepath.Dir(dst), 0o750); mkErr != nil {
			return mkErr
		}
		if werr := os.WriteFile(filepath.Clean(dst), body, 0o600); werr != nil {
			return werr
		}
	}
	return nil
}

func isRepoJSONLSnapshot(path string) bool {
	p := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(path)), "./")
	return strings.HasPrefix(p, ".fabrik/export/") && strings.HasSuffix(strings.ToLower(p), ".jsonl")
}

// resolveRepoPullConflict turns a conflicted `git pull --no-rebase` whose
// conflicts are limited to .fabrik/export/*.jsonl into a semantic LWW merge:
// import the remote snapshots, re-export the merged store, then commit the
// merge. Non-snapshot conflicts abort the merge and return the pull error.
func resolveRepoPullConflict(
	ctx context.Context, root string, cfg store.ProjectConfig, remote, branch string, pullErr error,
) error {
	conflicts, lerr := listConflictedPaths(ctx, root)
	if lerr != nil || len(conflicts) == 0 {
		abortMergeQuiet(ctx, root)
		return pullErr
	}
	for _, p := range conflicts {
		if !isRepoJSONLSnapshot(p) {
			abortMergeQuiet(ctx, root)
			return pullErr
		}
	}
	ref, ok := resolveMergeHead(ctx, root)
	if !ok {
		abortMergeQuiet(ctx, root)
		return pullErr
	}
	if rerr := resolveRepoMergeState(ctx, root, cfg, ref, conflicts); rerr != nil {
		abortMergeQuiet(ctx, root)
		return rerr
	}
	return nil
}

func resolveRepoMergeState(
	ctx context.Context, root string, cfg store.ProjectConfig, ref string, conflicts []string,
) error {
	oursTmp, err := os.MkdirTemp("", "fabrik-sync-ours-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(oursTmp) }() //nolint:errcheck // best-effort temp cleanup
	theirsTmp, err := os.MkdirTemp("", "fabrik-sync-theirs-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(theirsTmp) }() //nolint:errcheck // best-effort temp cleanup
	specs := []string{".fabrik/export", ".fabrik/flows"}
	if extractErr := extractRefFiles(ctx, root, "HEAD", specs, oursTmp); extractErr != nil {
		return extractErr
	}
	if extractErr := extractRefFiles(ctx, root, ref, specs, theirsTmp); extractErr != nil {
		return extractErr
	}
	// Import committed HEAD (OURS) first so snapshot records that were never
	// auto-imported into local SQLite are merged before THEIRS overrides via LWW.
	if _, importErr := importRepo(ctx, oursTmp, root, cfg, true); importErr != nil {
		return importErr
	}
	if _, importErr := importRepo(ctx, theirsTmp, root, cfg, true); importErr != nil {
		return importErr
	}
	exp, err := ExportRepoEnabled(ctx, root)
	if err != nil {
		return err
	}
	wrote := map[string]bool{}
	for _, p := range exp.Wrote {
		wrote[filepath.ToSlash(filepath.Clean(p))] = true
	}
	for p := range wrote {
		if _, addErr := runGit(ctx, root, "add", "--", p); addErr != nil {
			return addErr
		}
	}
	for _, p := range conflicts {
		if wrote[p] {
			continue
		}
		src := filepath.Join(theirsTmp, filepath.FromSlash(p))
		dst := filepath.Join(root, filepath.FromSlash(p))
		if _, statErr := os.Stat(src); statErr == nil {
			if copyErr := copyFile(src, dst); copyErr != nil {
				return copyErr
			}
		} else {
			if rmErr := os.Remove(filepath.Clean(dst)); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
				return rmErr
			}
		}
		if _, addErr := runGit(ctx, root, "add", "-A", "--", p); addErr != nil {
			return addErr
		}
	}
	if _, commitErr := commitMergeState(ctx, root, "sync: merge fabrik snapshots"); commitErr != nil {
		return commitErr
	}
	remaining, err := listConflictedPaths(ctx, root)
	if err != nil {
		return err
	}
	if len(remaining) > 0 {
		return fmt.Errorf("fabrik: unresolved conflicts remain: %s", strings.Join(remaining, ", "))
	}
	return nil
}

// mergeRemoteRepoForPush integrates a remote tip that rejected our push:
// merge history, resolve JSONL conflicts semantically, import remote data and
// re-export a deterministic merged snapshot.
func mergeRemoteRepoForPush(
	ctx context.Context, root string, cfg store.ProjectConfig, remote, branch string,
) (bool, error) {
	ref, ok := fetchRemoteRef(ctx, root, remote, branch)
	if !ok {
		return false, fmt.Errorf("fabrik: fetch remote %s/%s failed", remote, branch)
	}
	_, mergeErr := runGit(ctx, root,
		"-c", "user.name=fabrik", "-c", "user.email=fabrik@local",
		"merge", "--no-edit", ref)
	if mergeErr != nil {
		conflicts, lerr := listConflictedPaths(ctx, root)
		if lerr != nil || len(conflicts) == 0 {
			abortMergeQuiet(ctx, root)
			return false, mergeErr
		}
		for _, p := range conflicts {
			if !isRepoJSONLSnapshot(p) {
				abortMergeQuiet(ctx, root)
				return false, mergeErr
			}
		}
		if err := resolveRepoMergeState(ctx, root, cfg, ref, conflicts); err != nil {
			abortMergeQuiet(ctx, root)
			return false, err
		}
		return true, nil
	}
	if _, err := importRepoForConfig(ctx, root, root, cfg); err != nil {
		return false, err
	}
	if _, err := ExportRepoEnabled(ctx, root); err != nil {
		return false, err
	}
	committed, err := commitRepoSnapshots(ctx, root, "sync: merge fabrik snapshots")
	return committed, err
}

func isNonFastForwardPush(err error) bool {
	if err == nil {
		return false
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "non-fast-forward") ||
		strings.Contains(lower, "fetch first") ||
		strings.Contains(lower, "rejected") ||
		strings.Contains(lower, "remote contains work")
}

func isUpToDateOutput(msg string) bool {
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "up to date") ||
		strings.Contains(lower, "up-to-date") ||
		strings.Contains(lower, "everything up-to-date")
}

func isMissingRemoteRef(err error) bool {
	if err == nil {
		return false
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "couldn't find remote ref") ||
		strings.Contains(lower, "could not find remote ref") ||
		strings.Contains(lower, "no such ref")
}

func isNothingToCommit(err error) bool {
	if err == nil {
		return false
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "nothing to commit") ||
		strings.Contains(lower, "no changes added to commit") ||
		strings.Contains(lower, "nothing added to commit")
}
