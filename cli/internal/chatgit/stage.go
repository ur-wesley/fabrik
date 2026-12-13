package chatgit

import (
	"bytes"
	"context"
	"fmt"
	"strings"
)

// commitGroup prepares one group's content in a throw-away index, verifies it
// and commits it with the normal git commit.
func commitGroup(ctx context.Context, snapshot Snapshot, details []*changeDetail, subject string) (CommitInfo, error) {
	var info CommitInfo
	indexPath, cleanup, err := newTempIndex()
	if err != nil {
		return info, err
	}
	defer cleanup()
	env := []string{"GIT_INDEX_FILE=" + indexPath}
	root := snapshot.Root
	if err = readBaseTree(ctx, root, env, snapshot.Head); err != nil {
		return info, err
	}
	if err = stageStaged(ctx, root, env, details); err != nil {
		return info, err
	}
	if err = stageWholePaths(ctx, root, env, details); err != nil {
		return info, err
	}
	if err = stageHunks(ctx, root, env, details); err != nil {
		return info, err
	}
	if err = verifyGroup(ctx, root, env, details); err != nil {
		return info, err
	}
	tree, err := ensureChange(ctx, root, env, snapshot.Head, subject)
	if err != nil {
		return info, err
	}
	sha, commitErr := runCommit(ctx, root, env, subject, snapshot.Head, tree)
	if sha == "" {
		return info, commitErr
	}
	// The commit exists. Report it and reconcile the real index for exactly
	// this group's paths, even when the caller canceled while Git was running.
	info.SHA = sha
	reconcile := context.WithoutCancel(ctx)
	info.Subject = actualSubject(reconcile, root, sha, subject)
	if err = syncIndex(reconcile, root, sha, groupPaths(details)); err != nil && commitErr == nil {
		commitErr = err
	}
	return info, commitErr
}

// groupPaths lists the paths whose staging boundaries a group changes.
func groupPaths(details []*changeDetail) []string {
	paths := make([]string, 0, len(details)*2)
	for _, detail := range details {
		paths = append(paths, detail.change.Path)
		if detail.change.OldPath != "" {
			paths = append(paths, detail.change.OldPath)
		}
	}
	return paths
}

// readBaseTree starts the throw-away index from HEAD (or empty when unborn).
func readBaseTree(ctx context.Context, root string, env []string, head string) error {
	args := []string{"read-tree", "--empty"}
	if head != "" {
		args = []string{"read-tree", "HEAD"}
	}
	_, err := runGit(ctx, root, env, nil, args...)
	return err
}

// stageStaged copies the staged content of each staged change into the index.
func stageStaged(ctx context.Context, root string, env []string, details []*changeDetail) error {
	for _, detail := range details {
		if detail.change.Source != SourceStaged {
			continue
		}
		if err := copyIndexEntry(ctx, root, env, detail.change); err != nil {
			return err
		}
	}
	return nil
}

// copyIndexEntry sets one path's index entry to the real index's content.
func copyIndexEntry(ctx context.Context, root string, env []string, change Change) error {
	if change.OldPath != "" {
		if _, rerr := runGit(ctx, root, env, nil, "update-index", "--force-remove", "--", change.OldPath); rerr != nil {
			return rerr
		}
	}
	entries, err := indexEntries(ctx, root, nil, change.Path)
	if err != nil {
		return err
	}
	staged := false
	for _, entry := range entries {
		if entry.Stage != 0 {
			continue
		}
		info := fmt.Sprintf("%s,%s,%s", entry.Mode, entry.OID, change.Path)
		if _, uerr := runGit(ctx, root, env, nil, "update-index", "--add", "--cacheinfo", info); uerr != nil {
			return uerr
		}
		staged = true
	}
	if staged {
		return nil
	}
	_, err = runGit(ctx, root, env, nil, "update-index", "--force-remove", "--", change.Path)
	return err
}

// stageWholePaths stages whole-path changes from the working tree.
func stageWholePaths(ctx context.Context, root string, env []string, details []*changeDetail) error {
	paths := make([]string, 0, len(details))
	for _, detail := range details {
		change := detail.change
		if change.Hunk != nil || change.Source == SourceStaged {
			continue
		}
		paths = append(paths, change.Path)
		if change.OldPath != "" {
			paths = append(paths, change.OldPath)
		}
	}
	for _, chunk := range chunkPaths(paths) {
		args := append([]string{"add", "-A", "--"}, chunk...)
		if _, err := runGit(ctx, root, env, nil, args...); err != nil {
			return err
		}
	}
	return nil
}

// stageHunks applies each path's selected hunks to the index.
func stageHunks(ctx context.Context, root string, env []string, details []*changeDetail) error {
	order, selections := groupHunks(details)
	for _, path := range order {
		selected := selectHunks(selections[path][0].all, hunkIndices(selections[path]))
		patch := buildHunkPatch(path, selected)
		if _, err := runGit(ctx, root, env, patch, "apply", "--cached", "--unidiff-zero", "-"); err != nil {
			return failureOf(KindIndex, err,
				"the selected hunks of %q did not apply cleanly; inspect the checkout again", path)
		}
	}
	return nil
}

// groupHunks collects hunk-level details by path, keeping their order.
func groupHunks(details []*changeDetail) ([]string, map[string][]*changeDetail) {
	order := make([]string, 0, len(details))
	selections := make(map[string][]*changeDetail, len(details))
	for _, detail := range details {
		if detail.change.Hunk == nil {
			continue
		}
		path := detail.change.Path
		if _, seen := selections[path]; !seen {
			order = append(order, path)
		}
		selections[path] = append(selections[path], detail)
	}
	return order, selections
}

// hunkIndices returns the sorted hunk positions of one path's selection.
func hunkIndices(details []*changeDetail) []int {
	indices := make([]int, 0, len(details))
	for _, detail := range details {
		indices = append(indices, detail.index)
	}
	for i := 1; i < len(indices); i++ {
		for j := i; j > 0 && indices[j] < indices[j-1]; j-- {
			indices[j], indices[j-1] = indices[j-1], indices[j]
		}
	}
	return indices
}

// verifyGroup checks the prepared index against the real index and the
// working tree before the commit is attempted.
func verifyGroup(ctx context.Context, root string, env []string, details []*changeDetail) error {
	order, selections := groupHunks(details)
	split := make(map[string]bool, len(order))
	for _, path := range order {
		split[path] = true
	}
	for _, detail := range details {
		change := detail.change
		switch change.Source {
		case SourceStaged:
			if split[change.Path] {
				// The hunk check below verifies the same path starting from the
				// real index content, which already holds this staged change.
				continue
			}
			if err := verifyStaged(ctx, root, env, change); err != nil {
				return err
			}
		case SourceUnstaged, SourceUntracked:
			if change.Hunk == nil {
				if err := verifyWorktree(ctx, root, env, change); err != nil {
					return err
				}
			}
		case SourceConflict:
			// Conflicts are refused before a group is built.
		}
	}
	for _, path := range order {
		if err := verifyHunks(ctx, root, env, path, selections[path]); err != nil {
			return err
		}
	}
	return nil
}

// verifyStaged checks that a staged path kept exactly the real index content.
func verifyStaged(ctx context.Context, root string, env []string, change Change) error {
	wanted, err := indexEntries(ctx, root, nil, change.Path)
	if err != nil {
		return err
	}
	prepared, err := indexEntries(ctx, root, env, change.Path)
	if err != nil {
		return err
	}
	if !sameEntries(stageZero(wanted), stageZero(prepared)) {
		return failure(KindIndex, "the prepared index for %q does not match the staged content", change.Path)
	}
	if change.OldPath != "" {
		removed, rerr := indexEntries(ctx, root, env, change.OldPath)
		if rerr != nil {
			return rerr
		}
		if len(removed) > 0 {
			return failure(KindIndex, "the prepared index still contains the previous path %q", change.OldPath)
		}
	}
	return nil
}

// stageZero keeps only stage-0 entries.
func stageZero(entries []indexEntry) []indexEntry {
	kept := make([]indexEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.Stage == 0 {
			kept = append(kept, entry)
		}
	}
	return kept
}

// sameEntries compares index entries by mode and object ID.
func sameEntries(left, right []indexEntry) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i].Mode != right[i].Mode || left[i].OID != right[i].OID {
			return false
		}
	}
	return true
}

// verifyWorktree checks that a whole-path change matches the working tree.
func verifyWorktree(ctx context.Context, root string, env []string, change Change) error {
	paths := []string{change.Path}
	if change.OldPath != "" {
		paths = append(paths, change.OldPath)
	}
	for _, chunk := range chunkPaths(paths) {
		args := append([]string{"diff-files", "--quiet", "--"}, chunk...)
		out, err := runGitRaw(ctx, root, env, nil, args...)
		if err != nil {
			return failureOf(KindIndex, err, "git diff-files could not be started: %v", err)
		}
		if out.code != 0 {
			return failure(KindIndex, "the prepared index for %q does not match the working tree", change.Path)
		}
	}
	return nil
}

// verifyHunks checks the prepared hunk content against an independent splice
// of the real index blob.
func verifyHunks(ctx context.Context, root string, env []string, path string, details []*changeDetail) error {
	base, err := indexBlob(ctx, root, nil, path)
	if err != nil {
		return err
	}
	selected := selectHunks(details[0].all, hunkIndices(details))
	wanted, err := applyHunks(splitBlob(base), selected)
	if err != nil {
		return err
	}
	prepared, err := indexBlob(ctx, root, env, path)
	if err != nil {
		return err
	}
	if !bytes.Equal(prepared, joinBlob(wanted)) {
		return failure(KindIndex, "the prepared index for %q does not match the selected hunks", path)
	}
	return nil
}

// ensureChange refuses a commit that would leave the tree unchanged and
// returns the tree the group prepared.
func ensureChange(ctx context.Context, root string, env []string, head, subject string) (string, error) {
	prepared, err := gitText(ctx, root, env, "write-tree")
	if err != nil {
		return "", err
	}
	wanted := ""
	if head == "" {
		wanted, err = emptyTreeOID(ctx, root)
		if err != nil {
			return "", err
		}
	} else if wanted, err = gitText(ctx, root, nil, "rev-parse", "HEAD^{tree}"); err != nil {
		return "", err
	}
	if prepared == wanted {
		return "", failure(KindInvalidGroups, "the group %q would not change anything", subject)
	}
	return prepared, nil
}

// emptyTreeOID returns (and materialises) the empty tree object.
func emptyTreeOID(ctx context.Context, root string) (string, error) {
	out, err := runGit(ctx, root, nil, []byte{}, "hash-object", "-t", "tree", "-w", "--stdin")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// runCommit creates the commit from the prepared index and confirms the new
// history matches what the group prepared.
func runCommit(ctx context.Context, root string, env []string, subject, expectedHead, expectedTree string) (string, error) {
	out, err := runGitRaw(ctx, root, env, []byte{}, "commit", "-m", subject)
	if err != nil {
		return "", failureOf(KindCommit, err, "git commit could not be started: %v", err)
	}
	reconcile := context.WithoutCancel(ctx)
	after, headErr := readHead(reconcile, root)
	if headErr != nil {
		return "", headErr
	}
	if after == "" || after == expectedHead {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", canceledError(ctxErr)
		}
		if out.code == 0 {
			return "", failure(KindCommit, "git commit %q did not create a commit", subject)
		}
		return "", failure(KindCommit, "git commit refused %q: %s", subject, stderrTail(joinOutput(out)))
	}
	// A post-commit hook may report failure after the commit exists; the commit
	// is real, so it is reported instead of replayed.
	if verifyErr := verifyCommit(reconcile, root, after, expectedHead, expectedTree, subject); verifyErr != nil {
		return after, verifyErr
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return after, canceledError(ctxErr)
	}
	return after, nil
}

// verifyCommit confirms the commit Git created has the expected parent and the
// exact tree the group prepared. A mismatch is reported, never rolled back.
func verifyCommit(ctx context.Context, root, sha, expectedHead, expectedTree, subject string) error {
	tree, err := gitText(ctx, root, nil, "rev-parse", "--verify", sha+"^{tree}")
	if err != nil {
		return err
	}
	if tree != expectedTree {
		return failure(KindCommit,
			"git commit %q created %s with tree %s instead of the prepared %s; the commit was kept and history was not rewritten",
			subject, shortDigest(sha), shortDigest(tree), shortDigest(expectedTree))
	}
	parent, err := firstParent(ctx, root, sha)
	if err != nil {
		return err
	}
	if parent != expectedHead {
		return failure(KindStaleSnapshot,
			"git commit %q created %s on top of %s instead of %s; HEAD moved during the operation, so the remaining groups were not committed",
			subject, shortDigest(sha), shortDigest(parent), shortDigest(expectedHead))
	}
	return nil
}

// firstParent returns a commit's first parent, or "" for a root commit.
func firstParent(ctx context.Context, root, sha string) (string, error) {
	out, err := runGitRaw(ctx, root, nil, nil, "rev-list", "--parents", "-n", "1", sha)
	if err != nil {
		return "", failureOf(KindCommit, err, "git rev-list could not be started: %v", err)
	}
	if out.code != 0 {
		return "", failure(KindCommit, "commit %s could not be read: %s", shortDigest(sha), stderrTail(out.stderr))
	}
	fields := strings.Fields(string(out.stdout))
	if len(fields) < 2 {
		return "", nil
	}
	return fields[1], nil
}

// readHead returns HEAD, or "" when the branch has no commit yet.
func readHead(ctx context.Context, root string) (string, error) {
	out, err := runGitRaw(ctx, root, nil, nil, "rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil {
		return "", failureOf(KindCommit, err, "git rev-parse could not be started: %v", err)
	}
	if out.code != 0 {
		return "", nil
	}
	return strings.TrimSpace(string(out.stdout)), nil
}

// joinOutput combines a failed command's stdout and stderr for a message.
func joinOutput(result runGitResult) []byte {
	combined := make([]byte, 0, len(result.stderr)+len(result.stdout))
	combined = append(combined, result.stderr...)
	if len(result.stderr) > 0 && len(result.stdout) > 0 {
		combined = append(combined, '\n')
	}
	return append(combined, result.stdout...)
}

// actualSubject reads the subject the repository actually recorded.
func actualSubject(ctx context.Context, root, sha, fallback string) string {
	subject, err := gitText(ctx, root, nil, "log", "-1", "--format=%s", sha)
	if err != nil || subject == "" {
		return fallback
	}
	return subject
}

// syncIndex points the real index at the committed content for exactly the
// paths the group touched. Paths outside the group keep their staging
// boundaries, so a diverged commit cannot reset unrelated staged work.
func syncIndex(ctx context.Context, root, sha string, paths []string) error {
	for _, chunk := range chunkPaths(paths) {
		args := append([]string{"reset", "-q", "--"}, chunk...)
		if _, err := runGit(ctx, root, nil, nil, args...); err != nil {
			return failureOf(KindIndex, err,
				"commit %s exists but the index was not refreshed; run git reset -- %s",
				shortDigest(sha), strings.Join(chunk, " "))
		}
	}
	return nil
}
