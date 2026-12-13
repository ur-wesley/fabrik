package chatgit

import (
	"context"
	"strings"
)

// Commit commits groups in order in the checkout under dir.
//
// snapshotID must be the ID of a fresh Inspect of the same checkout; a
// mismatch, an edit or a replay is refused before anything is written. Each
// group is prepared in a throw-away index and committed with the normal `git
// commit`, so hooks run and nothing outside the group leaks into the commit.
// beforeEach, when set, is called before each group's writes and may refuse
// with an error (permission, live turn, access checks); its error stops the
// operation with KindAborted.
//
// Commit returns the commits that were created even when a later group fails,
// together with the IDs still uncommitted. Each later group is checked against
// the base's branch, HEAD and root, replaced by the previous verified commit: a
// moved HEAD, a branch switch or an edited remaining change stops the operation
// before the next write. The commit Git creates is confirmed against the
// expected parent and the prepared tree; a mismatch stops the remaining groups
// and keeps the history Git reported. A clean checkout with no groups returns
// no commits and no error.
func Commit(ctx context.Context, dir, snapshotID string, groups []Group, beforeEach func() error) (Result, error) {
	result := Result{Commits: make([]CommitInfo, 0, len(groups)), Remaining: []string{}}
	base, err := inspect(ctx, dir)
	if err != nil {
		return finish(ctx, dir, result, err)
	}
	if snapshotID == "" || base.snapshot.ID != snapshotID {
		return finish(ctx, dir, result, failure(KindStaleSnapshot,
			"the checkout changed since it was inspected (snapshot %s is now %s); inspect it again before committing",
			shortDigest(snapshotID), shortDigest(base.snapshot.ID)))
	}
	if base.snapshot.Conflicts {
		return finish(ctx, dir, result, failure(KindConflict,
			"the checkout has unresolved merge conflicts; resolve them before committing"))
	}
	if err := validateGroups(base, groups); err != nil {
		return finish(ctx, dir, result, err)
	}
	if len(groups) == 0 {
		result.Remaining = base.ids
		return result, nil
	}
	want := expectedOf(base.snapshot)
	committed := make(map[string]bool, len(base.ids))
	for index, group := range groups {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return finish(ctx, dir, result, canceledError(ctxErr))
		}
		if beforeEach != nil {
			if checkErr := beforeEach(); checkErr != nil {
				return finish(ctx, dir, result,
					failureOf(KindAborted, checkErr, "the commit was not started: %v", checkErr))
			}
		}
		fresh, inspectErr := inspect(ctx, dir)
		if inspectErr != nil {
			return finish(ctx, dir, result, inspectErr)
		}
		if index == 0 {
			if fresh.snapshot.ID != snapshotID {
				return finish(ctx, dir, result, failure(KindStaleSnapshot,
					"the checkout changed since it was inspected; inspect it again before committing"))
			}
		} else {
			if expectErr := checkExpected(want, fresh); expectErr != nil {
				return finish(ctx, dir, result, expectErr)
			}
			if remainErr := checkRemaining(base, committed, group, fresh); remainErr != nil {
				return finish(ctx, dir, result, remainErr)
			}
		}
		details, detailErr := approvedDetails(base, fresh, group)
		if detailErr != nil {
			return finish(ctx, dir, result, detailErr)
		}
		info, commitErr := commitGroup(ctx, fresh.snapshot, details, strings.TrimSpace(group.Subject))
		if info.SHA != "" {
			result.Commits = append(result.Commits, info)
		}
		if commitErr != nil {
			return finish(ctx, dir, result, commitErr)
		}
		for _, id := range group.IDs {
			committed[id] = true
		}
		if info.SHA != "" {
			want.head = info.SHA
		}
	}
	return finish(ctx, dir, result, nil)
}

// expectation is the history and checkout every later group must build on: the
// base's HEAD, replaced by the previous verified commit, plus the branch,
// detached state and repository root that the commit belongs to.
type expectation struct {
	branch   string
	head     string
	root     string
	detached bool
}

// expectedOf records the inspected base as the first expectation.
func expectedOf(snapshot Snapshot) expectation {
	return expectation{
		root:     snapshot.Root,
		head:     snapshot.Head,
		branch:   snapshot.Branch,
		detached: snapshot.Detached,
	}
}

// checkExpected refuses a later group when HEAD moved, another branch was
// checked out (even at the same commit) or the root changed since the previous
// group was verified, so no commit lands on the wrong history.
func checkExpected(want expectation, fresh *inspection) error {
	if fresh.snapshot.Root != want.root {
		return failure(KindStaleSnapshot,
			"the checkout is now %s instead of %s; inspect it again before committing",
			fresh.snapshot.Root, want.root)
	}
	if fresh.snapshot.Head != want.head {
		return failure(KindStaleSnapshot,
			"HEAD moved from %s to %s since the previous group; inspect the checkout again before committing",
			shortDigest(want.head), shortDigest(fresh.snapshot.Head))
	}
	if fresh.snapshot.Branch != want.branch || fresh.snapshot.Detached != want.detached {
		return failure(KindStaleSnapshot,
			"the checkout switched branch since the previous group; inspect it again before committing")
	}
	return nil
}

// checkRemaining refuses a later group when a change that still waits for its
// own group was edited or removed in between: the approved grouping no longer
// describes the checkout.
func checkRemaining(base *inspection, committed map[string]bool, group Group, fresh *inspection) error {
	current := make(map[string]bool, len(group.IDs))
	for _, id := range group.IDs {
		current[id] = true
	}
	for _, id := range base.ids {
		if committed[id] || current[id] {
			continue
		}
		approved := base.details[id]
		observed := fresh.details[id]
		if observed == nil || observed.body != approved.body {
			return failure(KindStaleSnapshot,
				"change %q changed since it was inspected; inspect the checkout again before committing", id)
		}
	}
	return nil
}

// finish fills Result.Remaining from a fresh inspection and returns err.
func finish(ctx context.Context, dir string, result Result, err error) (Result, error) {
	fresh, inspectErr := inspect(context.WithoutCancel(ctx), dir)
	switch {
	case inspectErr == nil:
		result.Remaining = fresh.ids
	case err != nil:
		result.Remaining = []string{}
	default:
		return result, inspectErr
	}
	if result.Remaining == nil {
		result.Remaining = []string{}
	}
	return result, err
}

// shortDigest quotes a snapshot ID in a message.
func shortDigest(id string) string {
	if id == "" {
		return "(none)"
	}
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

// approvedDetails resolves a group against the current inspection and checks
// that every change still carries the content the caller approved.
func approvedDetails(base, fresh *inspection, group Group) ([]*changeDetail, error) {
	details := make([]*changeDetail, 0, len(group.IDs))
	for _, id := range group.IDs {
		current, ok := fresh.details[id]
		if !ok {
			return nil, failure(KindStaleSnapshot,
				"change %q is no longer present; inspect the checkout again before committing", id)
		}
		approved := base.details[id]
		if approved == nil {
			return nil, failure(KindInvalidGroups, "change %q is not part of this snapshot", id)
		}
		if approved.body != current.body ||
			approved.change.Source != current.change.Source ||
			approved.change.Kind != current.change.Kind ||
			approved.change.Path != current.change.Path {
			return nil, failure(KindStaleSnapshot,
				"change %q changed content since it was inspected; inspect the checkout again before committing", id)
		}
		details = append(details, current)
	}
	return details, nil
}

// validateGroups checks the proposal against the observed changes before any
// write: known IDs, no duplicates, usable subjects, splittable changes and an
// order that keeps staged edits ahead of the unstaged edits of the same path.
func validateGroups(base *inspection, groups []Group) error {
	assigned := make(map[string]int, len(base.ids))
	stagedGroup := make(map[string]int, 8)
	for index, group := range groups {
		subject := strings.TrimSpace(group.Subject)
		if err := validateSubject(index, subject); err != nil {
			return err
		}
		if len(group.IDs) == 0 {
			return failure(KindInvalidGroups, "group %d (%q) lists no changes", index+1, subject)
		}
		for _, id := range group.IDs {
			if previous, duplicate := assigned[id]; duplicate {
				return failure(KindInvalidGroups,
					"change %q is assigned to groups %d and %d; each change belongs to one commit",
					id, previous+1, index+1)
			}
			detail, known := base.details[id]
			if !known {
				return failure(KindInvalidGroups, "change %q is not part of this snapshot", id)
			}
			if detail.change.Unsplittable {
				return failure(KindInvalidGroups, "change %q cannot be committed on its own: %s", id, detail.change.Note)
			}
			assigned[id] = index
			if detail.change.Source == SourceStaged {
				stagedGroup[detail.change.Path] = index
			}
		}
	}
	for _, id := range base.ids {
		groupIndex, isAssigned := assigned[id]
		if !isAssigned {
			continue
		}
		detail := base.details[id]
		if detail.change.Source != SourceUnstaged {
			continue
		}
		path := detail.change.Path
		if stagedIndex, hasStaged := stagedGroup[path]; hasStaged {
			if stagedIndex > groupIndex {
				return failure(KindInvalidGroups,
					"the unstaged edits of %q are in group %d but its staged edits are in group %d; commit the staged edits first",
					path, groupIndex+1, stagedIndex+1)
			}
			continue
		}
		if base.staged[path] {
			return failure(KindInvalidGroups,
				"%q has staged edits that no group commits; include %s or commit it first",
				path, stagedID(path))
		}
	}
	return nil
}

// validateSubject checks a group subject before it reaches git.
func validateSubject(index int, subject string) error {
	if subject == "" {
		return failure(KindInvalidGroups, "group %d has no commit subject", index+1)
	}
	for _, char := range subject {
		if char < 0x20 || char == 0x7f {
			return failure(KindInvalidGroups, "group %d's subject contains a control character", index+1)
		}
	}
	if strings.HasPrefix(subject, "-") {
		return failure(KindInvalidGroups, "group %d's subject must not start with '-'", index+1)
	}
	if runes := []rune(subject); len(runes) > maxSubjectRunes {
		return failure(KindInvalidGroups, "group %d's subject is longer than %d characters", index+1, maxSubjectRunes)
	}
	return nil
}
