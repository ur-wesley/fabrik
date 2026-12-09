// Package checkpoint snapshots a git working tree into private refs so agent
// turns can be reviewed and reverted without touching the user's index, HEAD,
// branch or stash.
package checkpoint

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

// ErrNotGit is returned when a checkpoint operation needs a git repository
// with at least one commit.
var ErrNotGit = errors.New("fabrik: checkpoint requires a git repository with a HEAD commit")

// refPrefix is the namespace Fabrik owns for checkpoint commits.
const refPrefix = "refs/fabrik/checkpoints/"

// literal disables pathspec globbing so names containing `[`, `*` or `?` are
// matched exactly instead of expanding.
const literal = "--literal-pathspecs"

// ChangedFile is one path-level difference between two snapshots.
type ChangedFile struct {
	Path   string `json:"path"`
	Status string `json:"status"` // "A" | "M" | "D"
	Adds   int    `json:"adds"`
	Dels   int    `json:"dels"`
}

// Available reports whether repo is a git working tree with a HEAD commit.
func Available(ctx context.Context, repo string) bool {
	_, err := repoRoot(ctx, repo)
	return err == nil
}

// Snapshot captures tracked and untracked (gitignore respected) files into a
// commit pointed to by ref and returns the commit sha. The user's index, HEAD,
// branch and stash are never modified.
func Snapshot(ctx context.Context, repo, ref string) (string, error) {
	root, err := repoRoot(ctx, repo)
	if err != nil {
		return "", err
	}
	ref, err = validateRev("ref", ref)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(ref, "refs/") {
		return "", fmt.Errorf("fabrik: checkpoint ref %q must start with refs/", ref)
	}

	tree, err := snapshotTree(ctx, root)
	if err != nil {
		return "", err
	}

	out, err := gitOut(ctx, root, identityEnv(),
		"commit-tree", tree, "-p", "HEAD", "-m", commitMessage(ref))
	if err != nil {
		return "", err
	}
	commit := strings.TrimSpace(out)
	if commit == "" {
		return "", errors.New("fabrik: checkpoint commit-tree returned no commit")
	}
	if _, err := gitOut(ctx, root, nil, "update-ref", ref, commit); err != nil {
		return "", err
	}
	return commit, nil
}

// Changes lists the paths that differ between two snapshots, sorted by path.
func Changes(ctx context.Context, repo, fromSHA, toSHA string) ([]ChangedFile, error) {
	root, err := repoRoot(ctx, repo)
	if err != nil {
		return nil, err
	}
	from, err := validateRev("snapshot", fromSHA)
	if err != nil {
		return nil, err
	}
	to, err := validateRev("snapshot", toSHA)
	if err != nil {
		return nil, err
	}

	common := []string{"diff", "--no-ext-diff", "--no-color", "--no-renames", "-z"}
	nameStatus, err := gitOut(ctx, root, nil,
		append(common, "--name-status", from, to)...)
	if err != nil {
		return nil, err
	}
	numstat, err := gitOut(ctx, root, nil,
		append(common, "--numstat", from, to)...)
	if err != nil {
		return nil, err
	}

	counts := parseNumstat(numstat)
	files := parseNameStatus(nameStatus, counts)
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}

// Diff returns a unified, uncoloured, binary-safe diff between two snapshots,
// limited to paths when any are given. The output keeps its trailing newline.
func Diff(ctx context.Context, repo, fromSHA, toSHA string, paths []string) (string, error) {
	root, err := repoRoot(ctx, repo)
	if err != nil {
		return "", err
	}
	from, err := validateRev("snapshot", fromSHA)
	if err != nil {
		return "", err
	}
	to, err := validateRev("snapshot", toSHA)
	if err != nil {
		return "", err
	}

	// The user's own git config must never change the patch the UI renders, so the
	// prefixes are pinned and paths stay literal instead of octal-escaped.
	args := []string{
		"-c", "core.quotePath=false",
		literal, "diff", "--no-ext-diff", "--no-color", "--binary", "--no-renames",
		"--src-prefix=a/", "--dst-prefix=b/", from, to,
	}
	if len(paths) > 0 {
		args = append(args, "--")
		for _, raw := range paths {
			rel, err := safeRelPath(raw)
			if err != nil {
				return "", err
			}
			args = append(args, rel)
		}
	}
	return gitData(ctx, root, nil, args...)
}

// RestorePaths writes each path back to its content in sha; a path absent in
// sha is deleted from disk. When paths is nil every path in Changes(sha, now)
// is restored. Returns the paths it actually restored, together with a joined
// error for the paths it had to skip, so a partial restore still reports what
// changed on disk.
func RestorePaths(ctx context.Context, repo, sha string, paths []string) ([]string, error) {
	root, err := repoRoot(ctx, repo)
	if err != nil {
		return nil, err
	}
	sha, err = validateRev("snapshot", sha)
	if err != nil {
		return nil, err
	}

	targets := paths
	if targets == nil {
		current, serr := snapshotTree(ctx, root)
		if serr != nil {
			return nil, serr
		}
		changed, cerr := Changes(ctx, root, sha, current)
		if cerr != nil {
			return nil, cerr
		}
		targets = make([]string, 0, len(changed))
		for _, file := range changed {
			targets = append(targets, file.Path)
		}
	}

	idx, cleanup, err := tempIndex()
	if err != nil {
		return nil, err
	}
	defer cleanup()
	env := []string{"GIT_INDEX_FILE=" + idx}
	if _, err := gitOut(ctx, root, env, "read-tree", sha); err != nil {
		return nil, err
	}

	restored := make([]string, 0, len(targets))
	var skipped []error
	for _, raw := range targets {
		rel, err := safeRelPath(raw)
		if err != nil {
			skipped = append(skipped, err)
			continue
		}
		mode, err := indexMode(ctx, root, env, rel)
		if err != nil {
			// A git failure is not a per-path judgement: stop and report what was restored.
			return restored, err
		}
		switch mode {
		case gitlinkMode:
			// An embedded repository is opaque: never delete or rewrite it.
			skipped = append(skipped, fmt.Errorf("fabrik: checkpoint %s is an embedded repository, not restoring it", rel))
		case "":
			// Absent from the snapshot, so the file was added after it: delete it.
			if rerr := removeRestoredPath(root, rel); rerr != nil {
				skipped = append(skipped, rerr)
				continue
			}
			restored = append(restored, rel)
		default:
			if _, cerr := gitOut(ctx, root, env, literal, "checkout-index", "-f", "--", rel); cerr != nil {
				skipped = append(skipped, cerr)
				continue
			}
			restored = append(restored, rel)
		}
	}
	if len(skipped) > 0 {
		return restored, errors.Join(skipped...)
	}
	return restored, nil
}

// removeRestoredPath deletes one added path from disk, refusing to recurse into a directory: an undo must never wipe a
// tree it did not create. Empty ancestor directories strictly inside root are pruned best-effort.
func removeRestoredPath(root, rel string) error {
	full := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Lstat(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("fabrik: checkpoint remove %s: %w", rel, err)
	}
	if info.IsDir() {
		return fmt.Errorf("fabrik: checkpoint %s is a directory, not removing it", rel)
	}
	if rerr := os.Remove(full); rerr != nil && !os.IsNotExist(rerr) {
		return fmt.Errorf("fabrik: checkpoint remove %s: %w", rel, rerr)
	}
	pruneEmptyParents(root, filepath.Dir(full))
	return nil
}

// pruneEmptyParents removes empty ancestor directories of dir strictly inside
// root, stopping at root, at the first non-empty dir, or on any error.
func pruneEmptyParents(root, dir string) {
	cleanRoot := filepath.Clean(root)
	for {
		cleanDir := filepath.Clean(dir)
		if cleanDir == cleanRoot {
			return
		}
		rel, err := filepath.Rel(cleanRoot, cleanDir)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return
		}
		if rerr := os.Remove(cleanDir); rerr != nil {
			return
		}
		dir = filepath.Dir(cleanDir)
	}
}

// DropRefs deletes every ref under refPrefix. The prefix must be inside refs/
// so a stray argument can never delete branches or tags.
func DropRefs(ctx context.Context, repo, refPrefix string) error {
	prefix, err := validateRev("ref prefix", refPrefix)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(prefix, "refs/") {
		return fmt.Errorf("fabrik: checkpoint ref prefix %q must start with refs/", refPrefix)
	}
	root, err := repoRoot(ctx, repo)
	if err != nil {
		return err
	}

	out, err := gitOut(ctx, root, nil, "for-each-ref", "--format=%(refname)", prefix)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(out, "\n") {
		ref := strings.TrimSpace(line)
		if ref == "" {
			continue
		}
		if _, err := gitOut(ctx, root, nil, "update-ref", "-d", ref); err != nil {
			return err
		}
	}
	return nil
}

// Root resolves repo to the top level of its git work tree, so callers can run their own git commands against the
// whole repository. It reports ErrNotGit when repo is not a git work tree with a HEAD commit.
func Root(ctx context.Context, repo string) (string, error) {
	return repoRoot(ctx, repo)
}

// repoRoot resolves repo to the top level of its work tree so snapshots and
// restores always cover the whole repository, even when a subdirectory is
// passed in. It reports ErrNotGit unless the result has a HEAD commit.
func repoRoot(ctx context.Context, repo string) (string, error) {
	if strings.TrimSpace(repo) == "" {
		return "", ErrNotGit
	}
	if _, err := exec.LookPath("git"); err != nil {
		return "", ErrNotGit
	}
	top, err := gitOut(ctx, repo, nil, "rev-parse", "--show-toplevel")
	if err != nil || strings.TrimSpace(top) == "" {
		return "", ErrNotGit
	}
	if _, err := gitOut(ctx, repo, nil, "rev-parse", "--verify", "HEAD"); err != nil {
		return "", ErrNotGit
	}
	return filepath.Clean(strings.TrimSpace(top)), nil
}

// snapshotTree stages the whole working tree (untracked included, ignored
// excluded) into a temporary index and returns the resulting tree sha. root
// must already be a normalised repository top level.
func snapshotTree(ctx context.Context, root string) (string, error) {
	idx, cleanup, err := tempIndex()
	if err != nil {
		return "", err
	}
	defer cleanup()
	env := []string{"GIT_INDEX_FILE=" + idx}

	seeded, err := seedIndex(ctx, root, idx)
	if err != nil {
		return "", err
	}
	if !seeded {
		if _, rerr := gitOut(ctx, root, env, "read-tree", "HEAD"); rerr != nil {
			return "", rerr
		}
	}
	if _, aerr := gitOut(ctx, root, env, snapshotAddArgs(ctx, root)...); aerr != nil {
		return "", aerr
	}
	tree, err := gitOut(ctx, root, env, "write-tree")
	if err != nil {
		return "", err
	}
	tree = strings.TrimSpace(tree)
	if tree == "" {
		return "", errors.New("fabrik: checkpoint write-tree returned no tree")
	}
	return tree, nil
}

// seedIndex copies the user's index file into dst so the following `add -A`
// can reuse its stat cache instead of re-hashing every tracked file. The real
// index is only read, never written. Reports false when no index file exists
// yet, so the caller falls back to `read-tree HEAD`.
func seedIndex(ctx context.Context, root, dst string) (bool, error) {
	out, err := gitOut(ctx, root, nil, "rev-parse", "--git-path", "index")
	if err != nil {
		return false, err
	}
	src := strings.TrimSpace(out)
	if src == "" {
		return false, nil
	}
	if !filepath.IsAbs(src) {
		src = filepath.Join(root, filepath.FromSlash(src))
	}
	info, err := os.Stat(src)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("fabrik: checkpoint seed index: %w", err)
	}
	if err := copyFile(src, dst); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("fabrik: checkpoint seed index: %w", err)
	}
	// Keep the real index's timestamp: git only re-reads entries whose stat is
	// new enough to be racy against the index file itself, so a fresh copy
	// timestamp would let it trust stale cache entries and miss same-size edits
	// made in the same second.
	if err := os.Chtimes(dst, info.ModTime(), info.ModTime()); err != nil {
		return false, fmt.Errorf("fabrik: checkpoint seed index: %w", err)
	}
	return true, nil
}

// copyFile copies src to dst, replacing dst.
func copyFile(src, dst string) error {
	//nolint:gosec // G304: src is the validated git index path inside the repository.
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := in.Close(); cerr != nil {
			return
		}
	}()

	//nolint:gosec // G304: dst is a temp index path created by this package.
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		if cerr := out.Close(); cerr != nil {
			return errors.Join(err, cerr)
		}
		return err
	}
	return out.Close()
}

// gitlinkMode is the index mode of a gitlink: a directory that is its own repository.
const gitlinkMode = "160000"

// snapshotAddArgs builds the `add` arguments of a snapshot. A working tree may hold an embedded git repository, which
// git refuses to descend into when it has no commit checked out (it would silently become a gitlink otherwise), so
// those directories are excluded and stay opaque.
func snapshotAddArgs(ctx context.Context, root string) []string {
	args := []string{"add", "-A", "--", "."}
	shallowCtx, cancel := context.WithTimeout(ctx, embeddedRepoProbeTimeout)
	defer cancel()
	embedded, err := embeddedRepos(shallowCtx, root)
	if err != nil {
		// Detection is best-effort: without it a tree holding an embedded repo fails its snapshot, as it did before.
		return args
	}
	for _, dir := range embedded {
		args = append(args, ":(literal,exclude)"+dir)
	}
	return args
}

// embeddedRepoProbeTimeout bounds the untracked scan that finds embedded repositories.
const embeddedRepoProbeTimeout = 30 * time.Second

// embeddedRepos lists the working-tree directories git treats as a nested repository. `ls-files -o` collapses such a
// directory into a single `dir/` entry, which is exactly the set `add` would refuse or turn into a gitlink.
func embeddedRepos(ctx context.Context, root string) ([]string, error) {
	out, err := gitData(ctx, root, nil, "ls-files", "-o", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, entry := range strings.Split(out, "\x00") {
		if !strings.HasSuffix(entry, "/") {
			continue
		}
		dirs = append(dirs, strings.TrimSuffix(entry, "/"))
	}
	return dirs, nil
}

// indexMode reports the index mode of rel in the given index, or "" when the path is absent. Only
// `ls-files --error-unmatch` exit code 1 means "untracked"; any other failure is returned as an error, so a cancelled
// or broken invocation can never be read as "delete this file".
func indexMode(ctx context.Context, repo string, env []string, rel string) (string, error) {
	out, err := gitCmdEnv(ctx, repo, env, literal, "ls-files", "-s", "-z", "--error-unmatch", "--", rel).Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return "", nil
		}
		return "", fmt.Errorf("fabrik: checkpoint ls-files %s: %w", rel, err)
	}
	// "<mode> <sha> <stage>\t<path>\0"
	record := strings.SplitN(string(out), "\x00", 2)[0]
	fields := strings.SplitN(record, " ", 2)
	if len(fields) == 0 || fields[0] == "" {
		return "", nil
	}
	return fields[0], nil
}

// tempIndex reserves a throw-away GIT_INDEX_FILE path.
func tempIndex() (string, func(), error) {
	file, err := os.CreateTemp("", "fabrik-ckpt-*.idx")
	if err != nil {
		return "", nil, fmt.Errorf("fabrik: checkpoint temp index: %w", err)
	}
	name := file.Name()
	if cerr := file.Close(); cerr != nil {
		if rerr := os.Remove(name); rerr != nil {
			cerr = errors.Join(cerr, rerr)
		}
		return "", nil, fmt.Errorf("fabrik: checkpoint temp index: %w", cerr)
	}
	// Remove it so git writes a brand new index instead of parsing an empty file.
	if rerr := os.Remove(name); rerr != nil {
		return "", nil, fmt.Errorf("fabrik: checkpoint temp index: %w", rerr)
	}
	return name, func() {
		if rerr := os.Remove(name); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
			return
		}
	}, nil
}

// identityEnv keeps checkpoint commits working without any user git config.
func identityEnv() []string {
	return []string{
		"GIT_AUTHOR_NAME=fabrik",
		"GIT_AUTHOR_EMAIL=fabrik@localhost",
		"GIT_COMMITTER_NAME=fabrik",
		"GIT_COMMITTER_EMAIL=fabrik@localhost",
	}
}

// commitMessage derives `fabrik checkpoint <sessionID> <userMessageID> <before|after>`
// from the ref name.
func commitMessage(ref string) string {
	trimmed := strings.Trim(strings.TrimPrefix(ref, refPrefix), "/")
	segments := []string{"fabrik", "checkpoint"}
	for _, part := range strings.Split(trimmed, "/") {
		if part != "" {
			segments = append(segments, part)
		}
	}
	return strings.Join(segments, " ")
}

// safeRelPath normalises a repo-relative path and rejects anything that could
// escape the repository or reach into its git directory.
func safeRelPath(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", errors.New("fabrik: checkpoint path is empty")
	}
	clean := filepath.Clean(filepath.FromSlash(raw))
	if clean == "." || filepath.IsAbs(clean) || clean == ".." ||
		strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("fabrik: checkpoint path %q must stay inside the repository", raw)
	}
	rel := filepath.ToSlash(clean)
	for _, segment := range strings.Split(rel, "/") {
		if strings.TrimRight(segment, ". ") == "" {
			return "", fmt.Errorf("fabrik: checkpoint path %q is not a valid path", raw)
		}
		// Win32 drops trailing dots and spaces, so `.git.` and `.git ` both reach
		// the git directory; `GIT~1` is its 8.3 short name.
		trimmed := strings.TrimRight(segment, ". ")
		if strings.EqualFold(trimmed, ".git") || strings.EqualFold(trimmed, "git~1") {
			return "", fmt.Errorf("fabrik: checkpoint path %q must not touch the git directory", raw)
		}
	}
	return rel, nil
}

// validateRev rejects revisions and refs that git could read as an option or
// that contain whitespace.
func validateRev(kind, value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("fabrik: checkpoint %s is empty", kind)
	}
	if strings.HasPrefix(trimmed, "-") {
		return "", fmt.Errorf("fabrik: checkpoint %s %q must not start with '-'", kind, value)
	}
	if strings.ContainsFunc(trimmed, unicode.IsSpace) {
		return "", fmt.Errorf("fabrik: checkpoint %s %q must not contain whitespace", kind, value)
	}
	return trimmed, nil
}

// statusCode collapses git name-status codes to "A" | "M" | "D".
func statusCode(code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return "M"
	}
	switch code[0] {
	case 'A', 'C':
		return "A"
	case 'D':
		return "D"
	default:
		return "M"
	}
}

// parseNameStatus maps NUL-separated `diff --name-status -z` output to files.
// Records are `<status>\0<path>\0`; a rename or copy is
// `<status>\0<old>\0<new>\0` and is reported under its new path (the caller
// diffs with --no-renames, so that shape is only parsed defensively).
func parseNameStatus(raw string, counts map[string][2]int) []ChangedFile {
	fields := strings.Split(raw, "\x00")
	files := make([]ChangedFile, 0, len(fields)/2)
	for i := 0; i < len(fields); i++ {
		code := fields[i]
		if code == "" {
			continue
		}
		pathIndex := i + 1
		if code[0] == 'R' || code[0] == 'C' {
			pathIndex = i + 2
		}
		if pathIndex >= len(fields) {
			break
		}
		path := fields[pathIndex]
		i = pathIndex
		if path == "" {
			continue
		}
		count := counts[path]
		files = append(files, ChangedFile{
			Path:   path,
			Status: statusCode(code),
			Adds:   count[0],
			Dels:   count[1],
		})
	}
	return files
}

// parseNumstat maps NUL-separated `diff --numstat -z` output to {adds, dels}
// per path; binary entries report zero. A rename or copy is
// `<adds>\t<dels>\t\0<old>\0<new>\0` and counts towards both paths.
func parseNumstat(raw string) map[string][2]int {
	out := make(map[string][2]int)
	fields := strings.Split(raw, "\x00")
	for i := 0; i < len(fields); i++ {
		field := fields[i]
		if field == "" {
			continue
		}
		parts := strings.SplitN(field, "\t", 3)
		if len(parts) < 3 {
			continue
		}
		adds, err := strconv.Atoi(parts[0])
		if err != nil {
			adds = 0
		}
		dels, err := strconv.Atoi(parts[1])
		if err != nil {
			dels = 0
		}
		if path := parts[2]; path != "" {
			out[path] = [2]int{adds, dels}
			continue
		}
		if i+2 >= len(fields) {
			break
		}
		for _, moved := range fields[i+1 : i+3] {
			if moved != "" {
				out[moved] = [2]int{adds, dels}
			}
		}
		i += 2
	}
	return out
}

// gitOut runs git and returns its trimmed stdout; stderr is folded into the
// error so failures stay diagnosable.
func gitOut(ctx context.Context, repo string, env []string, args ...string) (string, error) {
	out, err := gitData(ctx, repo, env, args...)
	return strings.TrimSpace(out), err
}

// gitData runs git and returns stdout exactly as produced, keeping trailing
// newlines in patch output.
func gitData(ctx context.Context, repo string, env []string, args ...string) (string, error) {
	cmd := gitCmdEnv(ctx, repo, env, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			return "", fmt.Errorf("fabrik: git %s: %w", strings.Join(args, " "), err)
		}
		return "", fmt.Errorf("fabrik: git %s: %w: %s", strings.Join(args, " "), err, msg)
	}
	return stdout.String(), nil
}

// gitCmd builds a `git -C <repo> ...` command with a hidden window.
// The binary is fixed and args are internally constructed from validated
// repo paths and refs, never raw user input.
func gitCmd(ctx context.Context, repo string, args ...string) *exec.Cmd {
	return gitCmdEnv(ctx, repo, nil, args...)
}

// gitCmdEnv is gitCmd with extra environment variables appended.
func gitCmdEnv(ctx context.Context, repo string, env []string, args ...string) *exec.Cmd {
	// #nosec G204 -- fixed "git" binary; args come from validated internal paths.
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", repo}, args...)...)
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	iexec.HideWindow(cmd)
	return cmd
}
