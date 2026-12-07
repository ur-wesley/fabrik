package canvasapi

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/checkpoint"
)

// runCheckpointGit runs git inside a test repository. Commands only ever touch
// the throw-away repository under t.TempDir().
func runCheckpointGit(t *testing.T, repo string, args ...string) string {
	t.Helper()
	// #nosec G204 -- fixed "git" binary; args are test-local.
	cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", repo}, args...)...)
	out, err := cmd.CombinedOutput()
	require.NoErrorf(t, err, "git %v: %s", args, out)
	return string(out)
}

// initCheckpointRepo turns repoDir into a git repository whose first commit
// holds every file already in it, so a turn's changes are exactly what the
// provider writes.
func initCheckpointRepo(t *testing.T, repoDir string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	runCheckpointGit(t, repoDir, "-c", "init.defaultBranch=main", "init", "-q")
	runCheckpointGit(t, repoDir, "config", "user.name", "Test User")
	runCheckpointGit(t, repoDir, "config", "user.email", "test@localhost")
	runCheckpointGit(t, repoDir, "config", "commit.gpgsign", "false")
	runCheckpointGit(t, repoDir, "config", "core.autocrlf", "false")
	runCheckpointGit(t, repoDir, "add", "-A", "--", ".")
	runCheckpointGit(t, repoDir, "commit", "-q", "-m", "init")
}

// startCheckpointSession starts a chat session on b whose provider is the
// scripted one supplied by onSend.
func startCheckpointSession(
	t *testing.T, b Board,
	onSend func(ctx context.Context, handle SessionHandle, userMsg string, out chan<- PatchEvent),
) string {
	t.Helper()
	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	prov := &scriptedChatProvider{onSend: onSend}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{
			ID:       "h-ckpt",
			Provider: canvasacp.ProviderOpenCode,
			BoardID:  b.ID,
			Model:    "fake-default",
		},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	return sess.ID
}

// writeCheckpointFile writes a repo-relative file the way a provider would.
func writeCheckpointFile(repo, name, content string) error {
	full := filepath.Join(repo, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, []byte(content), 0o600)
}

// firstUserMessageID returns the id of the session's first persisted user message.
func firstUserMessageID(t *testing.T, sessionID string) string {
	t.Helper()
	msgs, err := ChatHistory(sessionID, -1)
	require.NoError(t, err)
	for _, m := range msgs {
		if m.Role == "user" {
			return m.ID
		}
	}
	t.Fatalf("session %s has no user message", sessionID)
	return ""
}

// checkpointFilePaths is the path list of a turn's changed files.
func checkpointFilePaths(files []checkpoint.ChangedFile) []string {
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}

func TestTurnRecordsBeforeAndAfterCheckpoint(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			writeErr = writeCheckpointFile(handle.RepoPath, "new.txt", "x\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})

	_, err := StreamChat(sid, "add a file", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)

	uid := firstUserMessageID(t, sid)
	changes, err := GetTurnChanges(sid, uid)
	require.NoError(t, err)
	require.True(t, changes.Available)
	assert.Equal(t, []checkpoint.ChangedFile{
		{Path: "new.txt", Status: "A", Adds: 1, Dels: 0},
	}, changes.Files)
	assert.Contains(t, changes.Diff, "+x")
	assert.False(t, changes.Truncated)

	cp, ok, err := canvasstore.GetChatCheckpoint(context.Background(), sid, uid)
	require.NoError(t, err)
	require.True(t, ok)
	wantRepo, evalErr := filepath.EvalSymlinks(repoDir)
	require.NoError(t, evalErr)
	gotRepo, evalErr := filepath.EvalSymlinks(cp.RepoPath)
	require.NoError(t, evalErr)
	assert.Equal(t, wantRepo, gotRepo)
	gotRoot, evalErr := filepath.EvalSymlinks(changes.RepoRoot)
	require.NoError(t, evalErr)
	assert.Equal(t, wantRepo, gotRoot, "the changes card carries the repository root for git apply")
	assert.NotEmpty(t, cp.BeforeSHA)
	assert.NotEmpty(t, cp.AfterSHA)
	assert.NotEqual(t, cp.BeforeSHA, cp.AfterSHA)
}

func TestUndoTurnRestoresAllFiles(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			writeErr = writeCheckpointFile(handle.RepoPath, "new.txt", "x\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	_, err := StreamChat(sid, "add a file", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)

	uid := firstUserMessageID(t, sid)
	restored, err := UndoTurnFiles(sid, uid, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"new.txt"}, restored)

	_, statErr := os.Stat(filepath.Join(repoDir, "new.txt"))
	assert.True(t, os.IsNotExist(statErr), "the added file must be gone, got %v", statErr)
}

func TestUndoTurnSingleFile(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			if err := writeCheckpointFile(handle.RepoPath, "a.txt", "a\n"); err != nil {
				writeErr = err
				return
			}
			writeErr = writeCheckpointFile(handle.RepoPath, "b.txt", "b\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	_, err := StreamChat(sid, "add two files", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)

	uid := firstUserMessageID(t, sid)
	changes, err := GetTurnChanges(sid, uid)
	require.NoError(t, err)
	assert.Equal(t, []string{"a.txt", "b.txt"}, checkpointFilePaths(changes.Files))

	restored, err := UndoTurnFiles(sid, uid, []string{"a.txt"})
	require.NoError(t, err)
	assert.Equal(t, []string{"a.txt"}, restored)

	_, statErr := os.Stat(filepath.Join(repoDir, "a.txt"))
	assert.True(t, os.IsNotExist(statErr), "the undone file must be gone, got %v", statErr)
	kept, readErr := os.ReadFile(filepath.Join(repoDir, "b.txt"))
	require.NoError(t, readErr)
	assert.Equal(t, "b\n", string(kept), "the other file must stay")
}

func TestTurnWithoutGitStoresNoCheckpoint(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			writeErr = writeCheckpointFile(handle.RepoPath, "new.txt", "x\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	_, err := StreamChat(sid, "add a file", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)

	uid := firstUserMessageID(t, sid)
	changes, err := GetTurnChanges(sid, uid)
	require.NoError(t, err)
	assert.False(t, changes.Available)
	assert.Empty(t, changes.Files)

	cp, ok, err := canvasstore.GetChatCheckpoint(context.Background(), sid, uid)
	require.NoError(t, err)
	assert.False(t, ok, "a non-git repo records no checkpoint row")
	assert.Empty(t, cp.BeforeSHA)

	_, statErr := os.Stat(filepath.Join(repoDir, "new.txt"))
	assert.NoError(t, statErr, "the turn still writes its file without a checkpoint")
}

func TestCancelledTurnStillRecordsAfter(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	written := make(chan struct{})
	var writeErr error
	sid := startCheckpointSession(t, b,
		func(ctx context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "Working..."}
			writeErr = writeCheckpointFile(handle.RepoPath, "blocked.txt", "y\n")
			close(written)
			<-ctx.Done()
			out <- PatchEvent{Kind: canvasacp.EventKindActivity, Title: "Cancelled", Status: "cancelled"}
		})

	var (
		wg      sync.WaitGroup
		sendErr error
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, sendErr = StreamChat(sid, "start a long turn", nil)
	}()

	select {
	case <-written:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the provider to write its file")
	}
	require.NoError(t, writeErr)
	require.NoError(t, InterruptChat(sid))
	wg.Wait()
	require.NoError(t, sendErr)

	uid := firstUserMessageID(t, sid)
	changes, err := GetTurnChanges(sid, uid)
	require.NoError(t, err)
	assert.True(t, changes.Available, "a cancelled turn still records its after snapshot")
	assert.Equal(t, []string{"blocked.txt"}, checkpointFilePaths(changes.Files))
}

func TestUndoRefusedDuringTurn(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	started := make(chan struct{})
	var writeErr error
	sid := startCheckpointSession(t, b,
		func(ctx context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "Working..."}
			writeErr = writeCheckpointFile(handle.RepoPath, "started.txt", "s\n")
			close(started)
			<-ctx.Done()
			out <- PatchEvent{Kind: canvasacp.EventKindActivity, Title: "Cancelled", Status: "cancelled"}
		})

	var (
		wg      sync.WaitGroup
		sendErr error
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, sendErr = StreamChat(sid, "do work", nil)
	}()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the provider to start")
	}

	require.NoError(t, writeErr, "the running turn must have written its file before the undo is attempted")

	uid := firstUserMessageID(t, sid)
	changes, changesErr := GetTurnChanges(sid, uid)
	require.NoError(t, changesErr)
	assert.False(t, changes.Available, "a running turn reports no changes yet")

	_, undoErr := UndoTurnFiles(sid, uid, nil)
	require.ErrorIs(t, undoErr, ErrTurnInFlight)

	kept, readErr := os.ReadFile(filepath.Join(repoDir, "started.txt"))
	require.NoError(t, readErr, "a refused undo must leave the running turn's file in place")
	assert.Equal(t, "s\n", string(kept), "a refused undo must not rewrite the file")

	require.NoError(t, InterruptChat(sid))
	wg.Wait()
	require.NoError(t, sendErr)

	_, statErr := os.Stat(filepath.Join(repoDir, "started.txt"))
	assert.NoError(t, statErr, "the turn's file survives the refused undo, got %v", statErr)
}

func TestCloseChatDropsCheckpointRefs(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			writeErr = writeCheckpointFile(handle.RepoPath, "new.txt", "x\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	_, err := StreamChat(sid, "add a file", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)

	refPrefix := checkpointSessionRefPrefix(sid)
	require.NotEmpty(t, runCheckpointGit(t, repoDir, "for-each-ref", "--format=%(refname)", refPrefix))

	_, err = CloseChat(sid)
	require.NoError(t, err)
	assert.Empty(t, runCheckpointGit(t, repoDir, "for-each-ref", "--format=%(refname)", refPrefix),
		"closing a chat must drop its checkpoint refs")
}

func TestGetTurnChangesFallsBackToWorkingTreeWithoutAfterSnapshot(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			writeErr = writeCheckpointFile(handle.RepoPath, "new.txt", "x\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	_, err := StreamChat(sid, "add a file", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)

	uid := firstUserMessageID(t, sid)
	ctx := context.Background()
	cp, ok, err := canvasstore.GetChatCheckpoint(ctx, sid, uid)
	require.NoError(t, err)
	require.True(t, ok)
	// Simulate a crash that lost the after snapshot: re-recording the before anchor clears it.
	require.NoError(t, canvasstore.PutChatCheckpointBefore(ctx, sid, uid, cp.RepoPath, cp.BeforeSHA))

	changes, err := GetTurnChanges(sid, uid)
	require.NoError(t, err)
	require.True(t, changes.Available)
	assert.Equal(t, []string{"new.txt"}, checkpointFilePaths(changes.Files))

	tmpRef := checkpointRef(sid, uid, "tmp")
	assert.Empty(t, runCheckpointGit(t, repoDir, "for-each-ref", "--format=%(refname)", tmpRef),
		"the throw-away snapshot ref must be dropped")
}

func TestBeginCheckpointSkipsOnSnapshotTimeout(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	previous := checkpointSnapshotTimeout
	checkpointSnapshotTimeout = time.Nanosecond
	t.Cleanup(func() { checkpointSnapshotTimeout = previous })

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			writeErr = writeCheckpointFile(handle.RepoPath, "new.txt", "x\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	_, err := StreamChat(sid, "add a file", nil)
	require.NoError(t, err, "a timed-out snapshot must never fail the turn")
	require.NoError(t, writeErr)

	uid := firstUserMessageID(t, sid)
	cp, ok, err := canvasstore.GetChatCheckpoint(context.Background(), sid, uid)
	require.NoError(t, err)
	assert.False(t, ok, "a timed-out begin snapshot records no checkpoint row")
	assert.Empty(t, cp.BeforeSHA)

	_, statErr := os.Stat(filepath.Join(repoDir, "new.txt"))
	assert.NoError(t, statErr, "the turn still runs and writes its file")
}

func TestGetTurnChangesShrinksAfterUndoFile(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			if err := writeCheckpointFile(handle.RepoPath, "a.txt", "a\n"); err != nil {
				writeErr = err
				return
			}
			writeErr = writeCheckpointFile(handle.RepoPath, "b.txt", "b\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	_, err := StreamChat(sid, "add two files", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)

	uid := firstUserMessageID(t, sid)
	restored, err := UndoTurnFiles(sid, uid, []string{"a.txt"})
	require.NoError(t, err)
	require.Equal(t, []string{"a.txt"}, restored)

	changes, err := GetTurnChanges(sid, uid)
	require.NoError(t, err)
	require.True(t, changes.Available)
	assert.Equal(t, []checkpoint.ChangedFile{
		{Path: "b.txt", Status: "A", Adds: 1, Dels: 0},
	}, changes.Files, "an undone file must disappear from the turn's changes")
	assert.NotContains(t, changes.Diff, "a.txt", "the diff must not mention an undone file")
	assert.Contains(t, changes.Diff, "b.txt")
}

func TestGetTurnChangesEmptyAfterUndoTurn(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			if err := writeCheckpointFile(handle.RepoPath, "a.txt", "a\n"); err != nil {
				writeErr = err
				return
			}
			writeErr = writeCheckpointFile(handle.RepoPath, "b.txt", "b\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	_, err := StreamChat(sid, "add two files", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)

	uid := firstUserMessageID(t, sid)
	restored, err := UndoTurnFiles(sid, uid, nil)
	require.NoError(t, err)
	require.Equal(t, []string{"a.txt", "b.txt"}, restored)

	changes, err := GetTurnChanges(sid, uid)
	require.NoError(t, err)
	assert.True(t, changes.Available, "the checkpoint still exists after a full undo")
	assert.Empty(t, changes.Files, "a fully undone turn reports no remaining changes")
	assert.Empty(t, changes.Diff)
}

func TestUndoTurnKeepsManualEditsOutsideTurn(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	// stray.txt is committed with the base snapshot, so only the manual edit differs.
	require.NoError(t, writeCheckpointFile(repoDir, "stray.txt", "original\n"))
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			writeErr = writeCheckpointFile(handle.RepoPath, "a.txt", "agent\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	_, err := StreamChat(sid, "add a file", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)

	// The user edits a tracked file by hand; no agent turn touched it.
	require.NoError(t, writeCheckpointFile(repoDir, "stray.txt", "manual edit\n"))

	uid := firstUserMessageID(t, sid)
	restored, err := UndoTurnFiles(sid, uid, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"a.txt"}, restored, "the undo restores only the turn's own paths")

	_, statErr := os.Stat(filepath.Join(repoDir, "a.txt"))
	assert.True(t, os.IsNotExist(statErr), "the turn's file must be gone, got %v", statErr)
	kept, readErr := os.ReadFile(filepath.Join(repoDir, "stray.txt"))
	require.NoError(t, readErr)
	assert.Equal(t, "manual edit\n", string(kept), "the user's own edit must survive the undo")
}

func TestUndoTurnRejectsPathOutsideTurn(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	// b.txt is committed with the base snapshot and no turn ever touches it.
	require.NoError(t, writeCheckpointFile(repoDir, "b.txt", "keep\n"))
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			writeErr = writeCheckpointFile(handle.RepoPath, "a.txt", "agent\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	_, err := StreamChat(sid, "add a file", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)

	uid := firstUserMessageID(t, sid)
	_, undoErr := UndoTurnFiles(sid, uid, []string{"b.txt"})
	require.Error(t, undoErr, "a path the turn never changed must be refused")
	assert.Contains(t, undoErr.Error(), `path "b.txt" was not changed by this turn`)

	kept, readErr := os.ReadFile(filepath.Join(repoDir, "b.txt"))
	require.NoError(t, readErr)
	assert.Equal(t, "keep\n", string(kept), "the refused path must be untouched")
	written, agentErr := os.ReadFile(filepath.Join(repoDir, "a.txt"))
	require.NoError(t, agentErr, "a refused undo must restore nothing at all")
	assert.Equal(t, "agent\n", string(written))
}

// TestUndoRefusedWhileSiblingTurnActive: an undo fails when another session's
// in-flight turn targets the same repository, and succeeds once it ends.
func TestUndoRefusedWhileSiblingTurnActive(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			writeErr = writeCheckpointFile(handle.RepoPath, "new.txt", "x\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	_, err := StreamChat(sid, "add a file", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)
	uid := firstUserMessageID(t, sid)

	sess2, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	started := make(chan struct{})
	prov2 := &scriptedChatProvider{
		onSend: func(ctx context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "Working..."}
			close(started)
			<-ctx.Done()
			out <- PatchEvent{Kind: canvasacp.EventKindActivity, Title: "Cancelled", Status: "cancelled"}
		},
	}
	defaultChatStore.set(sess2.ID, chatEntry{
		provider: prov2,
		handle: SessionHandle{
			ID: "h-sibling", Provider: canvasacp.ProviderOpenCode, BoardID: b.ID, Model: "fake-default",
		},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess2.ID) })

	var (
		wg      sync.WaitGroup
		sendErr error
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, sendErr = StreamChat(sess2.ID, "sibling work", nil)
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the sibling turn to start")
	}

	_, undoErr := UndoTurnFiles(sid, uid, nil)
	require.Error(t, undoErr, "a sibling in-flight turn on the same repo must block the restore")
	assert.Contains(t, undoErr.Error(), "active turn")
	assert.Contains(t, undoErr.Error(), sess2.ID)

	kept, readErr := os.ReadFile(filepath.Join(repoDir, "new.txt"))
	require.NoError(t, readErr, "a refused undo must leave the file in place")
	assert.Equal(t, "x\n", string(kept))

	require.NoError(t, InterruptChat(sess2.ID))
	wg.Wait()
	require.NoError(t, sendErr)

	restored, err := UndoTurnFiles(sid, uid, nil)
	require.NoError(t, err, "the restore succeeds once the sibling turn ends")
	assert.Equal(t, []string{"new.txt"}, restored)
}

// TestUndoRefusedWhileQueueJobRunning: a running scheduler job on the same
// working tree blocks the restore; a finished one does not.
func TestUndoRefusedWhileQueueJobRunning(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			writeErr = writeCheckpointFile(handle.RepoPath, "new.txt", "x\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	_, err := StreamChat(sid, "add a file", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)
	uid := firstUserMessageID(t, sid)

	ctx := context.Background()
	job, err := canvasstore.CreateQueueJob(ctx, b.ID, canvasstore.QueueJobInput{
		Kind: "build", Status: "running", Agent: "build", Title: "nightly", RepoPath: repoDir,
	})
	require.NoError(t, err)

	_, undoErr := UndoTurnFiles(sid, uid, nil)
	require.Error(t, undoErr, "a running job on the same tree must block the restore")
	assert.Contains(t, undoErr.Error(), "running queue job")
	assert.Contains(t, undoErr.Error(), job.ID)

	_, err = canvasstore.UpdateQueueJob(ctx, job.ID, canvasstore.QueueJobUpdate{Status: "done"})
	require.NoError(t, err)
	restored, err := UndoTurnFiles(sid, uid, nil)
	require.NoError(t, err, "a finished job no longer blocks the restore")
	assert.Equal(t, []string{"new.txt"}, restored)
}

// TestUndoRefusedWhileDelegatedTaskRunning: a running delegated child on the
// same working tree blocks the restore; a finished one does not.
func TestUndoRefusedWhileDelegatedTaskRunning(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			writeErr = writeCheckpointFile(handle.RepoPath, "new.txt", "x\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	_, err := StreamChat(sid, "add a file", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)
	uid := firstUserMessageID(t, sid)

	ctx := context.Background()
	child, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	task, err := canvasstore.CreateDelegatedTask(ctx, canvasstore.DelegatedTaskInput{
		ParentSessionID: sid, ChildSessionID: child.ID, BoardID: b.ID,
		Agent: "build", Provider: "opencode", Model: "fake-default",
		WorktreePath: repoDir,
	})
	require.NoError(t, err)

	_, undoErr := UndoTurnFiles(sid, uid, nil)
	require.Error(t, undoErr, "a running delegated child on the same tree must block the restore")
	assert.Contains(t, undoErr.Error(), "running delegated task")
	assert.Contains(t, undoErr.Error(), task.ID)

	_, err = canvasstore.UpdateDelegatedTask(ctx, task.ID, "done", "ok", "", 0)
	require.NoError(t, err)
	restored, err := UndoTurnFiles(sid, uid, nil)
	require.NoError(t, err, "a finished child no longer blocks the restore")
	assert.Equal(t, []string{"new.txt"}, restored)
}

// TestUndoTurnReportsPartialRestore: when one path cannot be restored, the undo still reports and returns the paths it
// did restore, so the window can refresh its file views.
func TestUndoTurnReportsPartialRestore(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, _ string, out chan<- PatchEvent) {
			if err := writeCheckpointFile(handle.RepoPath, "a.txt", "a\n"); err != nil {
				writeErr = err
				return
			}
			writeErr = writeCheckpointFile(handle.RepoPath, "b.txt", "b\n")
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	_, err := StreamChat(sid, "add two files", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)

	// b.txt turned into a directory after the turn: it can never be deleted as a file.
	require.NoError(t, os.Remove(filepath.Join(repoDir, "b.txt")))
	require.NoError(t, writeCheckpointFile(repoDir, "b.txt/keep.txt", "keep\n"))

	uid := firstUserMessageID(t, sid)
	restored, undoErr := UndoTurnFiles(sid, uid, nil)
	require.Error(t, undoErr, "the unrestorable path must be reported")
	assert.Equal(t, []string{"a.txt"}, restored, "the restored path is still returned")

	_, statErr := os.Stat(filepath.Join(repoDir, "a.txt"))
	assert.True(t, os.IsNotExist(statErr), "the restoreable path must be gone, got %v", statErr)
	kept, readErr := os.ReadFile(filepath.Join(repoDir, "b.txt", "keep.txt"))
	require.NoError(t, readErr)
	assert.Equal(t, "keep\n", string(kept), "the directory is left alone")
}
