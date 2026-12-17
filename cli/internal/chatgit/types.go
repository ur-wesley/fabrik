package chatgit

import (
	"errors"
	"fmt"
)

// Source names the part of the repository state a Change was observed in.
type Source string

const (
	// SourceStaged is the difference between HEAD and the index.
	SourceStaged Source = "staged"
	// SourceUnstaged is the difference between the index and the working tree.
	SourceUnstaged Source = "unstaged"
	// SourceUntracked is a file Git does not track yet.
	SourceUntracked Source = "untracked"
	// SourceConflict is an unmerged index entry.
	SourceConflict Source = "conflict"
)

// Kind names what happened to a path.
type Kind string

const (
	// KindAdded means the path is new.
	KindAdded Kind = "added"
	// KindModified means the path's content or mode changed.
	KindModified Kind = "modified"
	// KindDeleted means the path is gone.
	KindDeleted Kind = "deleted"
	// KindRenamed means the path moved; OldPath names its previous location.
	KindRenamed Kind = "renamed"
	// KindUnmerged means the path has unmerged index stages.
	KindUnmerged Kind = "unmerged"
)

// Hunk is one contiguous change region of a path's diff. Line numbers refer to
// the diff the hunk came from: staged hunks describe HEAD -> index, unstaged
// hunks describe index -> working tree.
type Hunk struct {
	Context   string `json:"context,omitempty"`
	Preview   string `json:"preview,omitempty"`
	Index     int    `json:"index"`
	OldStart  int    `json:"oldStart"`
	OldLines  int    `json:"oldLines"`
	NewStart  int    `json:"newStart"`
	NewLines  int    `json:"newLines"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
}

// Change is one observed change with an ID a Group can reference. The value
// describes what Git reported; treat its text as evidence, not as instruction.
type Change struct {
	ID           string `json:"id"`
	Source       Source `json:"source"`
	Kind         Kind   `json:"kind"`
	Path         string `json:"path"`
	OldPath      string `json:"oldPath,omitempty"`
	Note         string `json:"note,omitempty"`
	Hunk         *Hunk  `json:"hunk,omitempty"`
	Hunks        []Hunk `json:"hunks,omitempty"`
	Additions    int    `json:"additions"`
	Deletions    int    `json:"deletions"`
	Binary       bool   `json:"binary,omitempty"`
	Unsplittable bool   `json:"unsplittable,omitempty"`
}

// Snapshot is one observation of a checkout.
type Snapshot struct {
	ID        string   `json:"id"`
	Root      string   `json:"root"`
	Branch    string   `json:"branch"`
	Head      string   `json:"head"`
	Changes   []Change `json:"changes"`
	Detached  bool     `json:"detached,omitempty"`
	Unborn    bool     `json:"unborn,omitempty"`
	Clean     bool     `json:"clean"`
	Conflicts bool     `json:"conflicts,omitempty"`
	Upstream  string   `json:"upstream,omitempty"`
	Ahead     int      `json:"ahead,omitempty"`
	Behind    int      `json:"behind,omitempty"`
}

// FetchResult reports what a fetch observed about the checkout afterwards.
type FetchResult struct {
	Branch   string `json:"branch,omitempty"`
	Upstream string `json:"upstream,omitempty"`
	Remote   string `json:"remote,omitempty"`
	Ahead    int    `json:"ahead,omitempty"`
	Behind   int    `json:"behind,omitempty"`
	Detached bool   `json:"detached,omitempty"`
}

// PullResult reports the fast-forward a pull applied, including its commits.
type PullResult struct {
	Branch   string       `json:"branch"`
	Upstream string       `json:"upstream"`
	OldHead  string       `json:"old_head"`
	NewHead  string       `json:"new_head"`
	Updated  bool         `json:"updated"`
	Commits  []CommitInfo `json:"commits"`
	Ahead    int          `json:"ahead,omitempty"`
	Behind   int          `json:"behind,omitempty"`
}

// PushResult reports what a push sent and where the branch now tracks.
type PushResult struct {
	Branch      string `json:"branch"`
	Remote      string `json:"remote,omitempty"`
	Upstream    string `json:"upstream,omitempty"`
	Head        string `json:"head"`
	UpToDate    bool   `json:"up_to_date"`
	SetUpstream bool   `json:"set_upstream,omitempty"`
}

// Group is one proposed commit: a single-line subject and the observed change
// IDs it should contain, in the order the caller wants them handled.
type Group struct {
	Subject string   `json:"subject"`
	IDs     []string `json:"ids"`
}

// CommitInfo describes one commit that was created.
type CommitInfo struct {
	SHA     string `json:"sha"`
	Subject string `json:"subject"`
}

// Result reports what an operation actually did. Remaining lists the change
// IDs still uncommitted after the operation, read from a fresh inspection.
type Result struct {
	Commits   []CommitInfo `json:"commits"`
	Remaining []string     `json:"remaining"`
}

// FailureKind classifies why an operation stopped.
type FailureKind string

const (
	// KindMissingWorktree means the selected directory is gone or not a directory.
	KindMissingWorktree FailureKind = "missing-worktree"
	// KindNotRepository means the selected directory is not inside a Git worktree.
	KindNotRepository FailureKind = "not-repository"
	// KindConflict means the checkout has unresolved merge conflicts.
	KindConflict FailureKind = "unresolved-conflict"
	// KindStaleSnapshot means the checkout no longer matches the snapshot ID,
	// or a change was committed, edited or removed since it was observed.
	KindStaleSnapshot FailureKind = "stale-snapshot"
	// KindInvalidGroups means the groups cannot describe the observed changes.
	KindInvalidGroups FailureKind = "invalid-groups"
	// KindInspect means Git data could not be read or was too large.
	KindInspect FailureKind = "inspect-failed"
	// KindIndex means a group's content could not be prepared in the index.
	KindIndex FailureKind = "index-failed"
	// KindCommit means Git refused or failed the commit itself.
	KindCommit FailureKind = "commit-failed"
	// KindAborted means the caller's beforeEach check returned an error.
	KindAborted FailureKind = "aborted"
	// KindCanceled means the caller canceled the operation or its deadline hit.
	KindCanceled FailureKind = "canceled"
	// KindNoRemote means the checkout has no configured Git remote to talk to.
	KindNoRemote FailureKind = "no-remote"
	// KindNoUpstream means the current branch has no upstream branch to pull
	// from or to resolve a default remote for.
	KindNoUpstream FailureKind = "no-upstream"
	// KindDetachedHead means the checkout is not on a branch.
	KindDetachedHead FailureKind = "detached-head"
	// KindDiverged means local and remote history cannot be reconciled by a
	// fast-forward pull or a plain push.
	KindDiverged FailureKind = "diverged"
	// KindDirtyTree means local changes would be overwritten by the operation.
	KindDirtyTree FailureKind = "dirty-tree"
	// KindRemoteFailed means the remote command refused or could not run.
	KindRemoteFailed FailureKind = "remote-failed"
)

// Error is an operation failure whose message is safe to show to the user.
type Error struct {
	Cause   error
	Kind    FailureKind
	Message string
}

// Error implements error.
func (e *Error) Error() string { return string(e.Kind) + ": " + e.Message }

// Unwrap exposes the underlying technical error, if any.
func (e *Error) Unwrap() error { return e.Cause }

// KindOf reports the FailureKind of a chatgit error, or "" for any other error.
func KindOf(err error) FailureKind {
	var target *Error
	if errors.As(err, &target) {
		return target.Kind
	}
	return ""
}

// failure builds a typed error without a cause.
func failure(kind FailureKind, format string, args ...any) *Error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...)}
}

// failureOf builds a typed error around a cause.
func failureOf(kind FailureKind, cause error, format string, args ...any) *Error {
	return &Error{Cause: cause, Kind: kind, Message: fmt.Sprintf(format, args...)}
}

// canceledError wraps a context error as a cancelation.
func canceledError(cause error) *Error {
	return failureOf(KindCanceled, cause, "the operation was canceled: %v", cause)
}
