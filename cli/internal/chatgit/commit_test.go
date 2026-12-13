package chatgit

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// assertFile asserts one blob's trimmed content inside a commit.
func assertFile(t *testing.T, files map[string]string, name, want string) {
	t.Helper()
	body, ok := files[name]
	require.True(t, ok, "commit has no %q; has %v", name, sortedKeys(files))
	assert.Equal(t, strings.TrimSpace(want), body)
}

// assertNoFile asserts a path is absent from a commit.
func assertNoFile(t *testing.T, files map[string]string, name string) {
	t.Helper()
	_, ok := files[name]
	assert.False(t, ok, "commit unexpectedly contains %q", name)
}

// sortedKeys lists map keys for failure messages.
func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}

// TestCommitTwoGroupsFromUnstagedChanges covers the primary flow: two
// independent changes with their tests become two verifiable commits.
func TestCommitTwoGroupsFromUnstagedChanges(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{
		"main.go": "package main\n\nfunc main() {}\n",
		"util.go": "package main\n\nfunc util() {}\n",
	})
	repo.write("main.go", "package main\n\nfunc main() { println(1) }\n")
	repo.write("main_test.go", "package main\n\nfunc TestMain(t *testing.T) {}\n")
	repo.write("util.go", "package main\n\nfunc util() int { return 1 }\n")
	repo.write("util_test.go", "package main\n\nfunc TestUtil(t *testing.T) {}\n")
	snapshot := repo.mustInspect()

	mainID := hunkIDFor(t, snapshot, "main.go")
	utilID := hunkIDFor(t, snapshot, "util.go")
	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "feat: print from main", IDs: []string{mainID, "untracked:main_test.go"}},
		{Subject: "refactor: return an int from util", IDs: []string{utilID, "untracked:util_test.go"}},
	}, nil)
	require.NoError(t, err)
	require.Len(t, result.Commits, 2)
	assert.Equal(t, "feat: print from main", result.Commits[0].Subject)
	assert.Equal(t, "refactor: return an int from util", result.Commits[1].Subject)
	assert.Equal(t, repo.head(), result.Commits[1].SHA)
	assert.Empty(t, result.Remaining)
	assert.Empty(t, repo.status(), "the working tree must be clean afterwards")

	first := repo.treeFiles(result.Commits[0].SHA)
	assertFile(t, first, "main.go", "package main\n\nfunc main() { println(1) }\n")
	assertFile(t, first, "main_test.go", "package main\n\nfunc TestMain(t *testing.T) {}\n")
	assertFile(t, first, "util.go", "package main\n\nfunc util() {}\n")
	assertNoFile(t, first, "util_test.go")

	second := repo.treeFiles(result.Commits[1].SHA)
	assertFile(t, second, "util.go", "package main\n\nfunc util() int { return 1 }\n")
	assertFile(t, second, "util_test.go", "package main\n\nfunc TestUtil(t *testing.T) {}\n")
}

// TestCommitSplitsStagedAndUnstagedHunksOfOneFile covers a file with staged
// and unstaged hunks: two commits, then a clean tree.
func TestCommitSplitsStagedAndUnstagedHunksOfOneFile(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"a.txt": tenLines})
	repo.write("a.txt", strings.Replace(tenLines, "two", "TWO", 1))
	repo.git("add", "a.txt")
	repo.write("a.txt", strings.Replace(strings.Replace(repo.read("a.txt"), "five", "FIVE", 1), "ten", "TEN", 1))
	snapshot := repo.mustInspect()

	hunks := findChanges(snapshot, func(change Change) bool {
		return strings.HasPrefix(change.ID, "unstaged:a.txt:h")
	})
	require.Len(t, hunks, 2)
	ids := []string{hunks[0].ID, hunks[1].ID}

	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "feat: rename two", IDs: []string{"staged:a.txt"}},
		{Subject: "feat: rename five and ten", IDs: ids},
	}, nil)
	require.NoError(t, err)
	require.Len(t, result.Commits, 2)
	assert.Empty(t, result.Remaining)
	assert.Empty(t, repo.status())

	first := repo.treeFiles(result.Commits[0].SHA)
	assertFile(t, first, "a.txt", strings.Replace(tenLines, "two", "TWO", 1))
	second := repo.treeFiles(result.Commits[1].SHA)
	want := tenLinesWith("two", "TWO", "five", "FIVE", "ten", "TEN")
	assertFile(t, second, "a.txt", want)
	assert.Equal(t, want, repo.read("a.txt"))
}

// TestCommitHunkSubsetKeepsTheRest covers committing one hunk of three and
// finishing the remainder from a fresh inspection.
func TestCommitHunkSubsetKeepsTheRest(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"a.txt": tenLines})
	edited := tenLinesWith("two", "TWO", "six", "SIX", "ten", "TEN")
	repo.write("a.txt", edited)
	snapshot := repo.mustInspect()

	hunks := findChanges(snapshot, func(change Change) bool {
		return strings.HasPrefix(change.ID, "unstaged:a.txt:h")
	})
	require.Len(t, hunks, 3)
	var first Change
	for _, hunk := range hunks {
		if strings.Contains(hunk.Hunk.Preview, "-two") {
			first = hunk
		}
	}
	require.NotEmpty(t, first.ID, "the first hunk must be found")

	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "feat: rename two", IDs: []string{first.ID}},
	}, nil)
	require.NoError(t, err)
	require.Len(t, result.Commits, 1)
	require.Len(t, result.Remaining, 2)
	assert.NotContains(t, result.Remaining, first.ID)
	assert.Empty(t, repo.stagedPaths(), "the index must hold exactly the commit")

	committed := repo.treeFiles(result.Commits[0].SHA)
	assertFile(t, committed, "a.txt", strings.Replace(tenLines, "two", "TWO", 1))
	assert.Equal(t, edited, repo.read("a.txt"), "the remaining hunks stay in the working tree")
	assert.Contains(t, repo.status(), "a.txt")

	// Finish the rest after a fresh inspection.
	rest := repo.mustInspect()
	second, err := Commit(context.Background(), repo.dir, rest.ID, []Group{
		{Subject: "feat: rename six and ten", IDs: result.Remaining},
	}, nil)
	require.NoError(t, err)
	require.Len(t, second.Commits, 1)
	assert.Empty(t, second.Remaining)
	assert.Empty(t, repo.status())
	final := repo.treeFiles(second.Commits[0].SHA)
	assertFile(t, final, "a.txt", edited)
}

// TestCommitWholePathChanges covers an untracked file, a deletion and a
// staged rename in one group.
func TestCommitWholePathChanges(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{
		"keep.txt": "keep\n",
		"gone.txt": "gone\n",
		"old.txt":  "old\n",
	})
	repo.write("added.txt", "added\n")
	repo.remove("gone.txt")
	repo.git("mv", "old.txt", "new.txt")
	snapshot := repo.mustInspect()

	ids := []string{"untracked:added.txt", "unstaged:gone.txt", "staged:new.txt"}
	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "chore: add, remove and rename", IDs: ids},
	}, nil)
	require.NoError(t, err)
	require.Len(t, result.Commits, 1)
	assert.Empty(t, result.Remaining)
	assert.Empty(t, repo.status())

	files := repo.treeFiles(result.Commits[0].SHA)
	assertFile(t, files, "added.txt", "added\n")
	assert.Equal(t, "old\n", repo.read("new.txt"))
	assertNoFile(t, files, "gone.txt")
	assertNoFile(t, files, "old.txt")
	assertFile(t, files, "new.txt", "old\n")
	assertFile(t, files, "keep.txt", "keep\n")
}

// TestCommitKeepsUnassignedStagedChanges covers staging boundaries outside the
// proposed groups.
func TestCommitKeepsUnassignedStagedChanges(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"a.txt": "a\n", "b.txt": "b\n"})
	repo.write("a.txt", "a two\n")
	repo.write("b.txt", "b two\n")
	repo.git("add", "a.txt", "b.txt")
	snapshot := repo.mustInspect()

	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "feat: change a", IDs: []string{"staged:a.txt"}},
	}, nil)
	require.NoError(t, err)
	require.Len(t, result.Commits, 1)
	assert.Equal(t, []string{"staged:b.txt"}, result.Remaining)
	assert.Equal(t, []string{"b.txt"}, repo.stagedPaths(), "b.txt stays staged")

	files := repo.treeFiles(result.Commits[0].SHA)
	assertFile(t, files, "a.txt", "a two\n")
	assertFile(t, files, "b.txt", "b\n")
}

// TestCommitRejectsInvalidGroups covers every proposal the host must refuse.
func TestCommitRejectsInvalidGroups(t *testing.T) {
	cases := []struct {
		build  func(snapshot Snapshot) []Group
		name   string
		reason string
	}{
		{
			name: "unknown id",
			build: func(Snapshot) []Group {
				return []Group{{Subject: "feat: nope", IDs: []string{"unstaged:invented.txt"}}}
			},
			reason: "is not part of this snapshot",
		},
		{
			name: "duplicate assignment",
			build: func(Snapshot) []Group {
				return []Group{
					{Subject: "feat: first", IDs: []string{"staged:a.txt"}},
					{Subject: "feat: second", IDs: []string{"staged:a.txt"}},
				}
			},
			reason: "assigned to groups",
		},
		{
			name: "empty subject",
			build: func(Snapshot) []Group {
				return []Group{{Subject: "  ", IDs: []string{"staged:a.txt"}}}
			},
			reason: "no commit subject",
		},
		{
			name: "multiline subject",
			build: func(Snapshot) []Group {
				return []Group{{Subject: "feat: one\ntwo", IDs: []string{"staged:a.txt"}}}
			},
			reason: "control character",
		},
		{
			name: "flag subject",
			build: func(Snapshot) []Group {
				return []Group{{Subject: "-m evil", IDs: []string{"staged:a.txt"}}}
			},
			reason: "must not start",
		},
		{
			name: "no ids",
			build: func(Snapshot) []Group {
				return []Group{{Subject: "feat: nothing"}}
			},
			reason: "lists no changes",
		},
		{
			name: "unstaged before staged",
			build: func(snapshot Snapshot) []Group {
				return []Group{
					{Subject: "feat: hunk first", IDs: []string{hunkIDOf(t, snapshot)}},
					{Subject: "feat: staged later", IDs: []string{"staged:a.txt"}},
				}
			},
			reason: "commit the staged edits first",
		},
		{
			name: "staged change omitted",
			build: func(snapshot Snapshot) []Group {
				return []Group{{Subject: "feat: hunk only", IDs: []string{hunkIDOf(t, snapshot)}}}
			},
			reason: "has staged edits",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			repo := newTestRepo(t)
			repo.commitBase(map[string]string{"a.txt": tenLines, "b.txt": "bee\n"})
			repo.write("a.txt", strings.Replace(tenLines, "two", "TWO", 1))
			repo.git("add", "a.txt")
			repo.write("a.txt", strings.Replace(repo.read("a.txt"), "five", "FIVE", 1))
			repo.write("b.txt", "bee two\n")
			snapshot := repo.mustInspect()
			head := repo.head()

			result, err := Commit(context.Background(), repo.dir, snapshot.ID, testCase.build(snapshot), nil)
			typed := requireTypedKind(t, err, KindInvalidGroups)
			require.NotNil(t, result.Remaining, "Result.Remaining must never be nil")
			assert.Contains(t, typed.Message, testCase.reason)
			assert.Empty(t, result.Commits)
			assert.Equal(t, head, repo.head())
			assert.Contains(t, repo.status(), "a.txt", "nothing may be staged or lost")
		})
	}
}

// hunkIDOf returns the first unstaged hunk ID of a.txt.
func hunkIDOf(t *testing.T, snapshot Snapshot) string {
	t.Helper()
	return hunkIDFor(t, snapshot, "a.txt")
}

// hunkIDFor returns the first unstaged hunk ID of path.
func hunkIDFor(t *testing.T, snapshot Snapshot, path string) string {
	t.Helper()
	prefix := "unstaged:" + path + ":h"
	for _, change := range snapshot.Changes {
		if strings.HasPrefix(change.ID, prefix) {
			return change.ID
		}
	}
	t.Fatalf("no unstaged hunk for %s in %v", path, changeIDs(snapshot))
	return ""
}

// TestCommitOverlappingEditsStopClearly covers a file whose unstaged edit
// rewrites its staged lines.
func TestCommitOverlappingEditsStopClearly(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"a.txt": tenLines})
	repo.write("a.txt", strings.Replace(tenLines, "two", "TWO", 1))
	repo.git("add", "a.txt")
	repo.write("a.txt", strings.Replace(repo.read("a.txt"), "TWO", "TWO!", 1))
	snapshot := repo.mustInspect()

	unstaged := repo.changeByID(snapshot, "unstaged:a.txt")
	assert.True(t, unstaged.Unsplittable)
	assert.Contains(t, unstaged.Note, "staged edits")

	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "feat: whole file", IDs: []string{"unstaged:a.txt"}},
	}, nil)
	requireCommitError(t, result, err, KindInvalidGroups)
	assert.Empty(t, result.Commits)

	// The staged edit alone is still committable.
	committed, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "feat: rename two", IDs: []string{"staged:a.txt"}},
	}, nil)
	require.NoError(t, err)
	require.Len(t, committed.Commits, 1)
	require.Len(t, committed.Remaining, 1)
	assert.Equal(t, "one\nTWO!\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\n", repo.read("a.txt"))
}

// TestCommitRefusesStaleSnapshot covers an edit between inspection and commit.
func TestCommitRefusesStaleSnapshot(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"a.txt": "a\n"})
	repo.write("a.txt", "a two\n")
	snapshot := repo.mustInspect()
	repo.write("a.txt", "a three\n")
	head := repo.head()

	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "feat: change a", IDs: []string{hunkIDOf(t, snapshot)}},
	}, nil)
	requireCommitError(t, result, err, KindStaleSnapshot)
	assert.Empty(t, result.Commits)
	assert.Equal(t, head, repo.head())
	assert.Equal(t, "a three\n", repo.read("a.txt"))
}

// TestCommitRefusesReplay covers a repeated send with an already used snapshot.
func TestCommitRefusesReplay(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"a.txt": "a\n"})
	repo.write("a.txt", "a two\n")
	snapshot := repo.mustInspect()
	groups := []Group{{Subject: "feat: a", IDs: []string{hunkIDFor(t, snapshot, "a.txt")}}}

	first, err := Commit(context.Background(), repo.dir, snapshot.ID, groups, nil)
	require.NoError(t, err)
	require.Len(t, first.Commits, 1)
	head := repo.head()

	second, err := Commit(context.Background(), repo.dir, snapshot.ID, groups, nil)
	requireCommitError(t, second, err, KindStaleSnapshot)
	assert.Empty(t, second.Commits)
	assert.Equal(t, head, repo.head(), "a replay must not create another commit")
	assert.Equal(t, 2, commitCount(t, repo))
}

// commitCount counts the commits on HEAD.
func commitCount(t *testing.T, repo *testRepo) int {
	t.Helper()
	count, err := strconv.Atoi(strings.TrimSpace(repo.git("rev-list", "--count", "HEAD")))
	require.NoError(t, err)
	return count
}

// TestCommitBeforeEachAbort covers the caller's live-turn check.
func TestCommitBeforeEachAbort(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"a.txt": "a\n"})
	repo.write("a.txt", "a two\n")
	snapshot := repo.mustInspect()
	denied := errors.New("the turn is no longer live")
	hunkID := hunkIDFor(t, snapshot, "a.txt")

	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "feat: a", IDs: []string{hunkID}},
	}, func() error { return denied })
	requireKind(t, err, KindAborted)
	assert.ErrorIs(t, err, denied)
	assert.Empty(t, result.Commits)
	assert.Equal(t, []string{hunkID}, result.Remaining)
	assert.Equal(t, "a two\n", repo.read("a.txt"))
}

// TestCommitHookFailureKeepsCompletedWork covers a failing hook on the second
// group and a clean retry afterwards.
func TestCommitHookFailureKeepsCompletedWork(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"a.txt": tenLines, "b.txt": "bee\n"})
	repo.write("a.txt", strings.Replace(tenLines, "two", "TWO", 1))
	repo.write("b.txt", "bee two\n")
	snapshot := repo.mustInspect()
	aHunk := hunkIDFor(t, snapshot, "a.txt")
	bHunk := hunkIDFor(t, snapshot, "b.txt")

	calls := 0
	beforeEach := func() error {
		calls++
		if calls == 2 {
			repo.writeHook("pre-commit", "#!/bin/sh\necho denied >&2\nexit 1\n")
		}
		return nil
	}
	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "feat: rename two", IDs: []string{aHunk}},
		{Subject: "feat: change b", IDs: []string{bHunk}},
	}, beforeEach)
	requireCommitError(t, result, err, KindCommit)
	require.Len(t, result.Commits, 1)
	assert.Equal(t, result.Commits[0].SHA, repo.head())
	assert.Equal(t, "bee two\n", repo.read("b.txt"), "the failed group's content is intact")
	assert.Empty(t, repo.stagedPaths(), "the failed group must not stay staged")
	assert.Equal(t, []string{bHunk}, result.Remaining)

	repo.removeHook("pre-commit")
	retrySnapshot := repo.mustInspect()
	retry, retryErr := Commit(context.Background(), repo.dir, retrySnapshot.ID, []Group{
		{Subject: "feat: change b", IDs: []string{bHunk}},
	}, nil)
	require.NoError(t, retryErr)
	require.Len(t, retry.Commits, 1)
	assert.NotEqual(t, result.Commits[0].SHA, retry.Commits[0].SHA)
	assert.Empty(t, retry.Remaining)
	assert.Empty(t, repo.status())
}

// TestCommitCanceledContext covers a canceled caller.
func TestCommitCanceledContext(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"a.txt": "a\n"})
	repo.write("a.txt", "a two\n")
	snapshot := repo.mustInspect()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result, err := Commit(ctx, repo.dir, snapshot.ID, []Group{
		{Subject: "feat: a", IDs: []string{hunkIDFor(t, snapshot, "a.txt")}},
	}, nil)
	requireKind(t, err, KindCanceled)
	assert.Empty(t, result.Commits)
	assert.Equal(t, "a two\n", repo.read("a.txt"))
}
