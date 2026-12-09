package canvasapi

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/checkpoint"
)

func slice1Git(t *testing.T, repo string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", repo}, args...)...)
	out, err := cmd.CombinedOutput()
	require.NoErrorf(t, err, "git %v: %s", args, out)
}

func slice1RefExists(t *testing.T, repo, ref string) bool {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", "-C", repo, "rev-parse", "--verify", ref)
	return cmd.Run() == nil
}

func deleteCheckpointRowForTest(ctx context.Context, sid, uid string) error {
	db, err := canvasstore.DB(ctx)
	if err != nil {
		return err
	}
	defer canvasstore.CloseDB(db)
	_, err = db.ExecContext(ctx, `DELETE FROM canvas_chat_checkpoints WHERE session_id = ? AND user_message_id = ?`, sid, uid)
	return err
}

func blankSessionModelForTest(ctx context.Context, sid string) error {
	db, err := canvasstore.DB(ctx)
	if err != nil {
		return err
	}
	defer canvasstore.CloseDB(db)
	_, err = db.ExecContext(ctx, `UPDATE canvas_acp_sessions SET model = '' WHERE id = ?`, sid)
	return err
}

// TestRewindRestoresLaterCheckpointsWhenTargetHasNone: when the rewind target
// has no checkpoint row but a later turn does, the later files still restore.
func TestRewindRestoresLaterCheckpointsWhenTargetHasNone(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, userMsg string, out chan<- PatchEvent) {
			if userMsg == "second" {
				writeErr = writeCheckpointFile(handle.RepoPath, "later.txt", "later\n")
			}
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	rewindMessages(t, sid, "first", "second")
	require.NoError(t, writeErr)

	uids := rewindUserMessageIDs(t, sid)
	require.Len(t, uids, 2)

	// Drop the target turn's checkpoint row so only the later turn is anchored.
	ctx := context.Background()
	dbPath, err := canvasstore.DBPath()
	require.NoError(t, err)
	_ = dbPath
	require.NoError(t, deleteCheckpointRowForTest(ctx, sid, uids[0]))

	res, err := RewindChat(sid, uids[0], true)
	require.NoError(t, err)
	assert.Contains(t, res.RestoredPaths, "later.txt")
	_, statErr := os.Stat(filepath.Join(repoDir, "later.txt"))
	assert.True(t, os.IsNotExist(statErr))
	assert.GreaterOrEqual(t, res.DroppedTurns, 2)
}

// TestPreviewRewindAggregatesFilesAndTurns: preview counts turns and lists net files.
func TestPreviewRewindAggregatesFilesAndTurns(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, userMsg string, out chan<- PatchEvent) {
			name := "a.txt"
			if userMsg == "second" {
				name = "b.txt"
			}
			if err := writeCheckpointFile(handle.RepoPath, name, userMsg+"\n"); err != nil {
				writeErr = err
				return
			}
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	rewindMessages(t, sid, "first", "second")
	require.NoError(t, writeErr)
	uids := rewindUserMessageIDs(t, sid)
	require.Len(t, uids, 2)

	prev, err := PreviewRewind(sid, uids[0])
	require.NoError(t, err)
	assert.True(t, prev.HasCheckpoint)
	assert.Equal(t, 2, prev.DroppedTurns)
	assert.NotEmpty(t, prev.Files)
	assert.NotNil(t, prev.Files)
	paths := checkpointFilePaths(prev.Files)
	assert.Contains(t, paths, "a.txt")
	assert.Contains(t, paths, "b.txt")
	assert.NotEmpty(t, prev.RepoRoot)
	_ = repoDir
}

// TestRestoreRewindFilesOnlyKeepsHistory: files restore, history stays.
func TestRestoreRewindFilesOnlyKeepsHistory(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			writeErr = writeCheckpointFile(handle.RepoPath, "f.txt", "agent\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	rewindMessages(t, sid, "first")
	require.NoError(t, writeErr)
	uid := firstUserMessageID(t, sid)

	restored, err := RestoreRewindFilesOnly(sid, uid)
	require.NoError(t, err)
	require.NotNil(t, restored)
	assert.Contains(t, restored, "f.txt")
	_, statErr := os.Stat(filepath.Join(repoDir, "f.txt"))
	assert.True(t, os.IsNotExist(statErr))

	msgs, err := ChatHistory(sid, -1)
	require.NoError(t, err)
	assert.Len(t, msgs, 2, "files-only restore must keep history")
}

// TestRewindPrunesEmptyCreatedDirectories: rewind deletes nested added dirs.
func TestRewindPrunesEmptyCreatedDirectories(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			writeErr = writeCheckpointFile(handle.RepoPath, "newdir/sub/deep.txt", "x\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	rewindMessages(t, sid, "first")
	require.NoError(t, writeErr)
	uid := firstUserMessageID(t, sid)

	_, err := RewindChat(sid, uid, true)
	require.NoError(t, err)
	_, statErr := os.Stat(filepath.Join(repoDir, "newdir"))
	assert.True(t, os.IsNotExist(statErr), "empty created directories must be pruned, got %v", statErr)
}

// TestRewindResetProviderSessionAllowsEmptyModel: sessions with empty model rewind fine.
func TestRewindResetProviderSessionAllowsEmptyModel(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()
	sid := startCheckpointSession(t, b,
		func(_ context.Context, _ SessionHandle, userMsg string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "reply"}
		})
	rewindMessages(t, sid, "first")
	uid := firstUserMessageID(t, sid)

	// Blank the model directly; reset must not require it.
	ctx := context.Background()
	require.NoError(t, blankSessionModelForTest(ctx, sid))

	res, err := RewindChat(sid, uid, false)
	require.NoError(t, err)
	assert.Equal(t, 1, res.DroppedTurns)
	assert.Equal(t, "first", res.Body)
}

// TestSlice1RewindDropsCheckpointRefs: cut turns' git refs go away.
func TestSlice1RewindDropsCheckpointRefs(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			writeErr = writeCheckpointFile(handle.RepoPath, "f.txt", "f\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	rewindMessages(t, sid, "first")
	require.NoError(t, writeErr)
	uid := firstUserMessageID(t, sid)

	ctx := context.Background()
	cp, ok, err := canvasstore.GetChatCheckpoint(ctx, sid, uid)
	require.NoError(t, err)
	require.True(t, ok)
	root, err := checkpoint.Root(ctx, cp.RepoPath)
	require.NoError(t, err)
	require.True(t, slice1RefExists(t, root, checkpointRef(sid, uid, "before")))

	res, err := RewindChat(sid, uid, true)
	require.NoError(t, err)
	assert.Equal(t, 1, res.DroppedTurns)
	assert.False(t, slice1RefExists(t, root, checkpointRef(sid, uid, "before")))
	assert.False(t, slice1RefExists(t, root, checkpointRef(sid, uid, "after")))
}
