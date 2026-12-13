package chatgit

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCommitStagedRenameWithEdits covers a rename whose file also changed.
func TestCommitStagedRenameWithEdits(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"old.txt": "one\ntwo\n"})
	repo.git("mv", "old.txt", "new.txt")
	repo.write("new.txt", "one\nTWO\n")
	repo.git("add", "new.txt")
	snapshot := repo.mustInspect()

	change := repo.changeByID(snapshot, "staged:new.txt")
	assert.Equal(t, KindRenamed, change.Kind)
	assert.Equal(t, "old.txt", change.OldPath)
	assert.Equal(t, 1, change.Additions)

	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "refactor: rename old.txt to new.txt", IDs: []string{"staged:new.txt"}},
	}, nil)
	require.NoError(t, err)
	require.Len(t, result.Commits, 1)
	assert.Empty(t, result.Remaining)
	assert.Empty(t, repo.status())

	files := repo.treeFiles(result.Commits[0].SHA)
	assertNoFile(t, files, "old.txt")
	assertFile(t, files, "new.txt", "one\nTWO\n")
	assert.Equal(t, "one\nTWO\n", repo.read("new.txt"))
}

// TestCommitStagedAndUnstagedHunkInOneGroup covers combining a staged change
// with one more unstaged hunk of the same path in a single commit.
func TestCommitStagedAndUnstagedHunkInOneGroup(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"a.txt": tenLines})
	repo.write("a.txt", tenLinesWith("two", "TWO"))
	repo.git("add", "a.txt")
	repo.write("a.txt", tenLinesWith("two", "TWO", "five", "FIVE"))
	snapshot := repo.mustInspect()

	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "feat: rename two and five", IDs: []string{
			"staged:a.txt",
			hunkIDFor(t, snapshot, "a.txt"),
		}},
	}, nil)
	require.NoError(t, err)
	require.Len(t, result.Commits, 1)
	assert.Empty(t, result.Remaining)
	assert.Empty(t, repo.status())

	files := repo.treeFiles(result.Commits[0].SHA)
	assertFile(t, files, "a.txt", tenLinesWith("two", "TWO", "five", "FIVE"))
}

// TestCommitHunkWithoutTrailingNewline covers the last line of a file that has
// no newline: the diff marks it and the splice must keep it exact.
func TestCommitHunkWithoutTrailingNewline(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"a.txt": "alpha\nbeta"})
	repo.write("a.txt", "alpha\nBETA")
	snapshot := repo.mustInspect()

	hunks := findChanges(snapshot, func(change Change) bool {
		return strings.HasPrefix(change.ID, "unstaged:a.txt:h")
	})
	require.Len(t, hunks, 1)
	require.NotNil(t, hunks[0].Hunk)
	assert.Contains(t, hunks[0].Hunk.Preview, "BETA")

	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "feat: shout beta", IDs: []string{hunks[0].ID}},
	}, nil)
	require.NoError(t, err)
	require.Len(t, result.Commits, 1)
	assert.Empty(t, repo.status())

	committed := repo.gitRaw("cat-file", "blob", result.Commits[0].SHA+":a.txt")
	assert.Equal(t, "alpha\nBETA", committed)
	assert.Equal(t, "alpha\nBETA", repo.read("a.txt"))
}

// TestCommitBinaryChange covers an unstaged binary file, which has no hunks.
func TestCommitBinaryChange(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"data.bin": "bin\x00one"})
	repo.write("data.bin", "bin\x00two")
	snapshot := repo.mustInspect()

	change := repo.changeByID(snapshot, "unstaged:data.bin")
	assert.True(t, change.Binary)
	assert.Nil(t, change.Hunk)
	assert.False(t, change.Unsplittable)

	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "chore: refresh data.bin", IDs: []string{"unstaged:data.bin"}},
	}, nil)
	require.NoError(t, err)
	require.Len(t, result.Commits, 1)
	assert.Empty(t, result.Remaining)
	assert.Empty(t, repo.status())
	assert.Equal(t, "bin\x00two", repo.gitRaw("cat-file", "blob", result.Commits[0].SHA+":data.bin"))
}

// TestCommitWorktreeMove covers a move made outside Git: the index only knows
// a tracked deletion and a new untracked file, so both IDs go into one group.
func TestCommitWorktreeMove(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"old.txt": "one\ntwo\n"})
	repo.rename("old.txt", "new.txt")
	snapshot := repo.mustInspect()

	deleted := repo.changeByID(snapshot, "unstaged:old.txt")
	assert.Equal(t, KindDeleted, deleted.Kind)
	added := repo.changeByID(snapshot, "untracked:new.txt")
	assert.Equal(t, KindAdded, added.Kind)

	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "refactor: move old.txt to new.txt", IDs: []string{"unstaged:old.txt", "untracked:new.txt"}},
	}, nil)
	require.NoError(t, err)
	require.Len(t, result.Commits, 1)
	assert.Empty(t, result.Remaining)
	assert.Empty(t, repo.status())
	assert.Equal(t, "one\ntwo\n", repo.read("new.txt"))

	files := repo.treeFiles(result.Commits[0].SHA)
	assertNoFile(t, files, "old.txt")
	assertFile(t, files, "new.txt", "one\ntwo\n")
}

// TestCommitStagedBinaryChange covers a binary file added to the index.
func TestCommitStagedBinaryChange(t *testing.T) {
	repo := newTestRepo(t)
	repo.commitBase(map[string]string{"keep.txt": "keep\n"})
	repo.write("image.bin", "\x00\x01\x02")
	repo.git("add", "image.bin")
	snapshot := repo.mustInspect()

	change := repo.changeByID(snapshot, "staged:image.bin")
	assert.True(t, change.Binary)
	assert.Equal(t, KindAdded, change.Kind)

	result, err := Commit(context.Background(), repo.dir, snapshot.ID, []Group{
		{Subject: "chore: add image.bin", IDs: []string{"staged:image.bin"}},
	}, nil)
	require.NoError(t, err)
	require.Len(t, result.Commits, 1)
	assert.Empty(t, repo.status())
	assert.Equal(t, "\x00\x01\x02", repo.gitRaw("cat-file", "blob", result.Commits[0].SHA+":image.bin"))
}
