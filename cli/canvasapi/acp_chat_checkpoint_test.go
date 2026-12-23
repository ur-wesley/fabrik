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
	cp, ok, err := canvasstore.GetChatCheckpoint(context.Background(), sid, uid)
	require.NoError(t, err)
	require.True(t, ok)
	wantRepo, evalErr := filepath.EvalSymlinks(repoDir)
	require.NoError(t, evalErr)
	gotRepo, evalErr := filepath.EvalSymlinks(cp.RepoPath)
	require.NoError(t, evalErr)
	assert.Equal(t, wantRepo, gotRepo)
	assert.NotEmpty(t, cp.BeforeSHA)
	assert.NotEmpty(t, cp.AfterSHA)
	assert.NotEqual(t, cp.BeforeSHA, cp.AfterSHA)

	files, err := checkpoint.Changes(context.Background(), cp.RepoPath, cp.BeforeSHA, cp.AfterSHA)
	require.NoError(t, err)
	assert.Equal(t, []checkpoint.ChangedFile{
		{Path: "new.txt", Status: "A", Adds: 1, Dels: 0},
	}, files)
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
	cp, ok, err := canvasstore.GetChatCheckpoint(context.Background(), sid, uid)
	require.NoError(t, err)
	require.True(t, ok)
	assert.NotEmpty(t, cp.AfterSHA, "a cancelled turn still records its after snapshot")
	files, err := checkpoint.Changes(context.Background(), cp.RepoPath, cp.BeforeSHA, cp.AfterSHA)
	require.NoError(t, err)
	assert.Equal(t, []string{"blocked.txt"}, checkpointFilePaths(files))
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
