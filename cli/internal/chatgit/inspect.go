package chatgit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// maxChanges bounds how many changes one snapshot may carry.
	maxChanges = 2000
	// maxPatchBytes bounds the diff text one inspection reads.
	maxPatchBytes = 16 << 20
	// maxPreviewLines, maxPreviewBytes and maxPreviewLineBytes bound a preview.
	maxPreviewLines     = 12
	maxPreviewBytes     = 1200
	maxPreviewLineBytes = 160
	// maxSubjectRunes bounds a commit subject.
	maxSubjectRunes = 120
)

// changeDetail keeps the parsed data Commit needs next to the public view.
type changeDetail struct {
	hunk   *patchHunk
	body   string
	all    []patchHunk
	change Change
	index  int
}

// inspection is one observation, including the data behind the public view.
type inspection struct {
	details  map[string]*changeDetail
	staged   map[string]bool
	ids      []string
	extras   []string
	snapshot Snapshot
}

// add records a change and keeps the ID order stable.
func (ins *inspection) add(detail *changeDetail) {
	if _, exists := ins.details[detail.change.ID]; exists {
		return
	}
	ins.details[detail.change.ID] = detail
	ins.ids = append(ins.ids, detail.change.ID)
	ins.snapshot.Changes = append(ins.snapshot.Changes, detail.change)
}

// Inspect observes the checkout under dir without writing anything.
//
// dir must be an existing directory inside a Git worktree. Inspect reports the
// repository top level, branch, HEAD and every staged, unstaged, untracked or
// unmerged change with a stable ID. Snapshot.ID binds the repository path,
// HEAD, the index and the working-tree content. An error is a typed *Error
// (see FailureKind).
func Inspect(ctx context.Context, dir string) (Snapshot, error) {
	ins, err := inspect(ctx, dir)
	if err != nil {
		return Snapshot{}, err
	}
	return ins.snapshot, nil
}

// inspect observes the checkout and keeps the parsed data for Commit.
func inspect(ctx context.Context, dir string) (*inspection, error) {
	if err := ctx.Err(); err != nil {
		return nil, canceledError(err)
	}
	abs, err := existingDir(dir)
	if err != nil {
		return nil, err
	}
	root, err := repositoryRoot(ctx, abs)
	if err != nil {
		return nil, err
	}
	status, err := runGit(ctx, root, nil, nil,
		"status", "--porcelain=v2", "--branch", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	info, err := parseStatus(status)
	if err != nil {
		return nil, err
	}
	stagedPatch, err := diffText(ctx, root, true)
	if err != nil {
		return nil, err
	}
	unstagedPatch, err := diffText(ctx, root, false)
	if err != nil {
		return nil, err
	}
	ins := &inspection{
		snapshot: Snapshot{
			Root:     root,
			Branch:   info.branch,
			Head:     info.head,
			Detached: info.detached,
			Unborn:   info.unborn,
			Upstream: info.upstream,
			Ahead:    info.ahead,
			Behind:   info.behind,
			Changes:  make([]Change, 0, 8),
		},
		details: make(map[string]*changeDetail, 8),
		staged:  make(map[string]bool, 4),
	}
	if info.conflicts > 0 {
		// An unmerged index has no single content to diff: report the paths and
		// let Commit refuse until the merge is resolved.
		ins.snapshot.Conflicts = true
		for _, path := range info.conflictPaths {
			ins.addConflict(path)
		}
	} else {
		if err := ins.buildStaged(stagedPatch); err != nil {
			return nil, err
		}
		if err := ins.buildUnstaged(ctx, root, unstagedPatch); err != nil {
			return nil, err
		}
	}
	if err := ins.buildUntracked(ctx, root, info.untracked); err != nil {
		return nil, err
	}
	if len(ins.ids) > maxChanges {
		return nil, failure(KindInspect,
			"the checkout has %d changes, more than the %d this operation handles; commit them in smaller steps",
			len(ins.ids), maxChanges)
	}
	ins.snapshot.Clean = len(ins.ids) == 0
	ins.snapshot.ID = digest(
		"chatgit-v1",
		root,
		info.head,
		string(status),
		string(stagedPatch),
		string(unstagedPatch),
		strings.Join(ins.extras, "\x00"),
	)
	return ins, nil
}

// existingDir resolves dir and requires an existing directory. A vanished
// worktree stops the operation instead of falling back to another checkout.
func existingDir(dir string) (string, error) {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return "", failure(KindMissingWorktree, "no worktree directory was given")
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", failureOf(KindMissingWorktree, err, "%s cannot be resolved: %v", trimmed, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", failureOf(KindMissingWorktree, err, "%s is not available: %v", abs, err)
	}
	if !info.IsDir() {
		return "", failure(KindMissingWorktree, "%s is not a directory", abs)
	}
	return abs, nil
}

// repositoryRoot resolves the top level of the worktree containing dir.
func repositoryRoot(ctx context.Context, dir string) (string, error) {
	out, err := runGitRaw(ctx, dir, nil, nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", failureOf(KindNotRepository, err, "git could not be started in %s: %v", dir, err)
	}
	if out.code != 0 {
		return "", failure(KindNotRepository, "%s is not inside a git working tree: %s", dir, stderrTail(out.stderr))
	}
	root := strings.TrimSpace(string(out.stdout))
	if root == "" {
		return "", failure(KindNotRepository, "%s has no git worktree top level", dir)
	}
	return filepath.Clean(root), nil
}

// diffText reads one side of the working-tree state as a zero-context patch.
func diffText(ctx context.Context, root string, staged bool) ([]byte, error) {
	args := []string{"diff"}
	if staged {
		args = append(args, "--cached")
	}
	args = append(args, "--patch", "--unified=0", "--no-color", "--no-ext-diff",
		"--no-textconv", "--find-renames", "--src-prefix=a/", "--dst-prefix=b/")
	out, err := runGit(ctx, root, nil, nil, args...)
	if err != nil {
		return nil, err
	}
	if len(out) > maxPatchBytes {
		return nil, failure(KindInspect,
			"the diff is larger than %d bytes; commit these changes in smaller steps", maxPatchBytes)
	}
	return out, nil
}

// statusInfo is the part of `git status --porcelain=v2` this package needs.
type statusInfo struct {
	head          string
	branch        string
	upstream      string
	ahead         int
	behind        int
	untracked     []string
	conflictPaths []string
	conflicts     int
	detached      bool
	unborn        bool
}

// parseStatus parses NUL-separated porcelain v2 output.
func parseStatus(data []byte) (statusInfo, error) {
	var info statusInfo
	records := strings.Split(string(data), "\x00")
	for i := 0; i < len(records); i++ {
		record := records[i]
		switch {
		case record == "":
		case strings.HasPrefix(record, "# branch.oid "):
			value := strings.TrimPrefix(record, "# branch.oid ")
			if value == "(initial)" {
				info.unborn = true
				continue
			}
			info.head = value
		case strings.HasPrefix(record, "# branch.head "):
			value := strings.TrimPrefix(record, "# branch.head ")
			if value == "(detached)" {
				info.detached = true
				continue
			}
			info.branch = value
		case strings.HasPrefix(record, "# branch.upstream "):
			info.upstream = strings.TrimPrefix(record, "# branch.upstream ")
		case strings.HasPrefix(record, "# branch.ab "):
			var ahead, behind int
			_, scanErr := fmt.Sscanf(strings.TrimPrefix(record, "# branch.ab "), "+%d -%d", &ahead, &behind)
			if scanErr != nil {
				return info, failureOf(KindInspect, scanErr, "git status reported an unreadable branch tracking record")
			}
			info.ahead = ahead
			info.behind = behind
		case strings.HasPrefix(record, "2 "):
			// A rename record carries its original path in the next field.
			i++
		case strings.HasPrefix(record, "u "):
			path, ok := statusPath(record, 10)
			if !ok {
				return info, failure(KindInspect, "git status reported an unreadable conflict record")
			}
			info.conflicts++
			info.conflictPaths = append(info.conflictPaths, path)
		case strings.HasPrefix(record, "? "):
			info.untracked = append(info.untracked, record[2:])
		}
	}
	return info, nil
}

// statusPath returns the path of a porcelain v2 record whose fixed fields
// precede it, so spaces in a path stay intact.
func statusPath(record string, fields int) (string, bool) {
	parts := strings.SplitN(record, " ", fields+1)
	if len(parts) != fields+1 {
		return "", false
	}
	return parts[fields], true
}

// stagedID, unstagedID, untrackedID and conflictID name whole-path changes.
func stagedID(path string) string    { return "staged:" + path }
func unstagedID(path string) string  { return "unstaged:" + path }
func untrackedID(path string) string { return "untracked:" + path }
func conflictID(path string) string  { return "conflict:" + path }

// hunkID names one unstaged hunk by its content, with an occurrence counter for
// identical hunks in the same file.
func hunkID(path, body string, occurrence int) string {
	id := fmt.Sprintf("unstaged:%s:h%s", path, body[:12])
	if occurrence > 1 {
		id += fmt.Sprintf("-%d", occurrence)
	}
	return id
}
