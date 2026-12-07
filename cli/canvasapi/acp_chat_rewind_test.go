package canvasapi

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// rewindMessages runs take turns on sid one after another with body bodies.
func rewindMessages(t *testing.T, sid string, bodies ...string) {
	t.Helper()
	for _, body := range bodies {
		_, err := StreamChat(sid, body, nil)
		require.NoError(t, err, "turn %q must complete", body)
	}
}

// rewindUserMessageIDs returns the ids of a session's user messages in order.
func rewindUserMessageIDs(t *testing.T, sid string) []string {
	t.Helper()
	msgs, err := ChatHistory(sid, -1)
	require.NoError(t, err)
	ids := make([]string, 0, len(msgs))
	for _, m := range msgs {
		if m.Role == "user" {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

func TestRewindChatCutsHistoryAndReturnsBody(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sid := startCheckpointSession(t, b,
		func(_ context.Context, _ SessionHandle, userMsg string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "reply to " + userMsg}
		})
	rewindMessages(t, sid, "first", "second")

	ctx := context.Background()
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sid, "ps-1"))

	before, err := ChatHistory(sid, -1)
	require.NoError(t, err)
	require.Len(t, before, 4)
	u2 := before[2]
	require.Equal(t, "user", u2.Role)
	require.Equal(t, "second", u2.Body)

	res, err := RewindChat(sid, u2.ID, false)
	require.NoError(t, err)
	assert.Equal(t, "second", res.Body, "the removed user body comes back for the composer")
	assert.Empty(t, res.AttachmentsJSON)
	assert.Empty(t, res.RestoredPaths, "a rewind without restore restores nothing")
	assert.True(t, res.Session.ReplayPending)
	assert.Empty(t, res.Session.ProviderSessionID)

	after, err := ChatHistory(sid, -1)
	require.NoError(t, err)
	require.Len(t, after, 2)
	assert.Equal(t, before[0].ID, after[0].ID, "messages before the rewind target keep their ids")
	assert.Equal(t, "first", after[0].Body)
	assert.Equal(t, "assistant", after[1].Role)
}

func TestRewindChatRestoresFiles(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, userMsg string, out chan<- PatchEvent) {
			if userMsg == "second" {
				if err := writeCheckpointFile(handle.RepoPath, "f.txt", "f\n"); err != nil {
					writeErr = err
					return
				}
			}
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	rewindMessages(t, sid, "first", "second")
	require.NoError(t, writeErr)

	uids := rewindUserMessageIDs(t, sid)
	require.Len(t, uids, 2)

	res, err := RewindChat(sid, uids[1], true)
	require.NoError(t, err)
	assert.Equal(t, []string{"f.txt"}, res.RestoredPaths)

	_, statErr := os.Stat(filepath.Join(repoDir, "f.txt"))
	assert.True(t, os.IsNotExist(statErr), "the rewound turn's file must be gone, got %v", statErr)
}

func TestRewindRestoresLaterTurnFilesToo(t *testing.T) {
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

	// Rewinding to before the first turn must undo the first turn and every later one.
	res, err := RewindChat(sid, uids[0], true)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"a.txt", "b.txt"}, res.RestoredPaths)

	for _, name := range []string{"a.txt", "b.txt"} {
		_, statErr := os.Stat(filepath.Join(repoDir, name))
		assert.True(t, os.IsNotExist(statErr), "%s must be gone after the rewind, got %v", name, statErr)
	}
}

func TestRewindRefusedDuringTurn(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	started := make(chan struct{})
	sid := startCheckpointSession(t, b,
		func(ctx context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "Working..."}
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

	uids := rewindUserMessageIDs(t, sid)
	require.Len(t, uids, 1)

	_, rewindErr := RewindChat(sid, uids[0], true)
	require.ErrorIs(t, rewindErr, ErrTurnInFlight)

	_, forkErr := ForkChat(sid, uids[0])
	require.ErrorIs(t, forkErr, ErrTurnInFlight)

	_, providerErr := SetChatProvider(sid, "claude", "fake-default")
	require.ErrorIs(t, providerErr, ErrTurnInFlight)

	require.NoError(t, InterruptChat(sid))
	wg.Wait()
	require.NoError(t, sendErr)

	msgs, err := ChatHistory(sid, -1)
	require.NoError(t, err)
	require.Len(t, msgs, 2, "a refused rewind must leave the history alone")
	assert.Equal(t, "do work", msgs[0].Body)
}

func TestRewindRejectsAssistantMessage(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sid := startCheckpointSession(t, b,
		func(_ context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	rewindMessages(t, sid, "first")

	msgs, err := ChatHistory(sid, -1)
	require.NoError(t, err)
	require.Len(t, msgs, 2)
	require.Equal(t, "assistant", msgs[1].Role)

	_, rewindErr := RewindChat(sid, msgs[1].ID, false)
	require.Error(t, rewindErr)
	assert.Contains(t, rewindErr.Error(), "rewind target must be a user message")

	after, err := ChatHistory(sid, -1)
	require.NoError(t, err)
	assert.Len(t, after, 2, "a rejected rewind must not cut anything")
}

func TestRewindResetsProviderSessionBeforeRestoreFails(t *testing.T) {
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

	ctx := context.Background()
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sid, "ps-1"))
	uids := rewindUserMessageIDs(t, sid)
	require.Len(t, uids, 1)

	// A broken repo makes the restore fail after the session reset already happened.
	require.NoError(t, os.RemoveAll(repoDir))

	_, rewindErr := RewindChat(sid, uids[0], true)
	require.Error(t, rewindErr)

	sess, err := GetACPSession(sid)
	require.NoError(t, err)
	assert.True(t, sess.ReplayPending, "the reset must happen before the restore")
	assert.Empty(t, sess.ProviderSessionID)

	msgs, err := ChatHistory(sid, -1)
	require.NoError(t, err)
	assert.Len(t, msgs, 2, "a failed restore must not cut the history")
}

func TestForkChatCopiesUpToTurn(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sid := startCheckpointSession(t, b,
		func(_ context.Context, _ SessionHandle, userMsg string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "reply to " + userMsg}
		})
	rewindMessages(t, sid, "first", "second")

	ctx := context.Background()
	src, err := GetACPSession(sid)
	require.NoError(t, err)
	require.NotEmpty(t, src.Title)

	uids := rewindUserMessageIDs(t, sid)
	require.Len(t, uids, 2)

	fork, err := ForkChat(sid, uids[0])
	require.NoError(t, err)
	t.Cleanup(func() {
		if _, cerr := CloseChat(fork.ID); cerr != nil {
			t.Logf("close forked chat: %v", cerr)
		}
	})

	assert.NotEqual(t, src.ID, fork.ID)
	assert.Equal(t, "Fork: "+src.Title, fork.Title)
	assert.True(t, fork.ReplayPending)
	assert.Equal(t, src.Provider, fork.Provider)
	assert.Equal(t, src.Model, fork.Model)
	assert.Equal(t, src.Agent, fork.Agent)
	assert.Equal(t, src.AccessMode, fork.AccessMode)
	assert.Equal(t, src.BoardID, fork.BoardID)

	msgs, err := ChatHistory(fork.ID, -1)
	require.NoError(t, err)
	require.Len(t, msgs, 2, "a fork copies the turn and its reply")
	assert.Equal(t, "user", msgs[0].Role)
	assert.Equal(t, "first", msgs[0].Body)
	assert.Equal(t, "assistant", msgs[1].Role)
	assert.Equal(t, "reply to first", msgs[1].Body)

	stored, err := canvasstore.GetACPSession(ctx, fork.ID)
	require.NoError(t, err)
	assert.True(t, stored.ReplayPending)
}

func TestSetChatProviderResetsSession(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sid := startCheckpointSession(t, b,
		func(_ context.Context, _ SessionHandle, userMsg string, out chan<- PatchEvent) {
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "reply to " + userMsg}
		})
	rewindMessages(t, sid, "first")

	ctx := context.Background()
	require.NoError(t, canvasstore.UpdateACPSessionProviderID(ctx, sid, "ps-1"))
	_, live := defaultChatStore.get(sid)
	require.True(t, live, "the test starts with a live handle")

	sess, err := SetChatProvider(sid, "claude", "claude-test-model")
	require.NoError(t, err)
	assert.Equal(t, "claude", sess.Provider)
	assert.Equal(t, "claude-test-model", sess.Model)
	assert.True(t, sess.ReplayPending)
	assert.Empty(t, sess.ProviderSessionID)

	_, live = defaultChatStore.get(sid)
	assert.False(t, live, "a provider switch drops the live handle")

	msgs, err := ChatHistory(sid, -1)
	require.NoError(t, err)
	assert.Len(t, msgs, 2, "a provider switch keeps the transcript for the replay")
}

func TestRewindRestoreKeepsManualEdits(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	// stray.txt is committed with the base snapshot, so only the manual edit differs.
	require.NoError(t, writeCheckpointFile(repoDir, "stray.txt", "original\n"))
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

	// No agent turn touched these: a hand edit of a tracked file and a new untracked file.
	require.NoError(t, writeCheckpointFile(repoDir, "stray.txt", "manual edit\n"))
	require.NoError(t, writeCheckpointFile(repoDir, "manual.txt", "manual\n"))

	uids := rewindUserMessageIDs(t, sid)
	require.Len(t, uids, 2)

	res, err := RewindChat(sid, uids[0], true)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"a.txt", "b.txt"}, res.RestoredPaths,
		"only the turns' own paths are restored")

	for _, name := range []string{"a.txt", "b.txt"} {
		_, statErr := os.Stat(filepath.Join(repoDir, name))
		assert.True(t, os.IsNotExist(statErr), "%s must be gone after the rewind, got %v", name, statErr)
	}
	kept, readErr := os.ReadFile(filepath.Join(repoDir, "stray.txt"))
	require.NoError(t, readErr)
	assert.Equal(t, "manual edit\n", string(kept), "the user's own edit must survive the rewind")
	_, manualErr := os.Stat(filepath.Join(repoDir, "manual.txt"))
	assert.NoError(t, manualErr, "an untracked file no turn touched must survive the rewind")
}

// TestRewindKeepsHandEditBeforeLaterAgentEdit: a hand edit made between two turns is restored when a later turn
// overwrote it, because each path goes back to the snapshot of the earliest turn that touched it.
func TestRewindKeepsHandEditBeforeLaterAgentEdit(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	require.NoError(t, writeCheckpointFile(repoDir, "config.yaml", "base\n"))
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, userMsg string, out chan<- PatchEvent) {
			name, body := "a.txt", "agent one\n"
			if userMsg == "second" {
				name, body = "config.yaml", "agent two\n"
			}
			if err := writeCheckpointFile(handle.RepoPath, name, body); err != nil {
				writeErr = err
				return
			}
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	_, err := StreamChat(sid, "first", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)

	// The user edits a file by hand between the turns; turn2 then overwrites it.
	require.NoError(t, writeCheckpointFile(repoDir, "config.yaml", "hand\n"))

	_, err = StreamChat(sid, "second", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)

	uids := rewindUserMessageIDs(t, sid)
	require.Len(t, uids, 2)

	res, err := RewindChat(sid, uids[0], true)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"a.txt", "config.yaml"}, res.RestoredPaths)

	_, statErr := os.Stat(filepath.Join(repoDir, "a.txt"))
	assert.True(t, os.IsNotExist(statErr), "the first turn's file must be gone, got %v", statErr)
	kept, readErr := os.ReadFile(filepath.Join(repoDir, "config.yaml"))
	require.NoError(t, readErr)
	assert.Equal(t, "hand\n", string(kept), "the hand edit before the later turn must come back")
}

// TestRewindRestoresTurnWhoseAfterSnapshotWasLost: a non-newest turn without an after snapshot still owns its paths,
// bounded by the next turn's before snapshot instead of being skipped.
func TestRewindRestoresTurnWhoseAfterSnapshotWasLost(t *testing.T) {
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
	_, err := StreamChat(sid, "first", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)

	// Simulate a crash that lost the first turn's after snapshot.
	ctx := context.Background()
	uids := rewindUserMessageIDs(t, sid)
	require.Len(t, uids, 1)
	cp, ok, err := canvasstore.GetChatCheckpoint(ctx, sid, uids[0])
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, canvasstore.PutChatCheckpointBefore(ctx, sid, uids[0], cp.RepoPath, cp.BeforeSHA))

	_, err = StreamChat(sid, "second", nil)
	require.NoError(t, err)
	require.NoError(t, writeErr)

	uids = rewindUserMessageIDs(t, sid)
	require.Len(t, uids, 2)

	res, err := RewindChat(sid, uids[0], true)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"a.txt", "b.txt"}, res.RestoredPaths,
		"the turn with the lost after snapshot still owns its file")

	for _, name := range []string{"a.txt", "b.txt"} {
		_, statErr := os.Stat(filepath.Join(repoDir, name))
		assert.True(t, os.IsNotExist(statErr), "%s must be gone after the rewind, got %v", name, statErr)
	}
}

// TestTurnRefusedWhileRewindHoldsSlot: a history change claims the session's turn slot for its whole duration, so no
// turn can start between its checks and the files it writes.
func TestTurnRefusedWhileRewindHoldsSlot(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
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

	var turnErr error
	calls := 0
	historySlotHook = func(hookSID string) {
		calls++
		assert.True(t, GetActiveChatTurn(hookSID).Active, "the history change must hold the session's turn slot")
		_, turnErr = StreamChat(hookSID, "concurrent", nil)
	}
	t.Cleanup(func() { historySlotHook = nil })

	uid := firstUserMessageID(t, sid)
	_, err = UndoTurnFiles(sid, uid, nil)
	require.NoError(t, err)
	require.ErrorIs(t, turnErr, ErrTurnInFlight, "a turn must not start during an undo")
	assert.False(t, GetActiveChatTurn(sid).Active, "the slot is released when the undo ends")

	turnErr = nil
	_, err = RewindChat(sid, uid, false)
	require.NoError(t, err)
	require.ErrorIs(t, turnErr, ErrTurnInFlight, "a turn must not start during a rewind")
	assert.False(t, GetActiveChatTurn(sid).Active, "the slot is released when the rewind ends")
	assert.GreaterOrEqual(t, calls, 2, "both history changes must run their slot hook")
}

// TestRewindReportsPartialRestore: a rewind whose restore partially failed reports the paths it did put back, so a
// window refreshes instead of showing content the rewind already replaced.
func TestRewindReportsPartialRestore(t *testing.T) {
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

	require.NoError(t, os.Remove(filepath.Join(repoDir, "b.txt")))
	require.NoError(t, writeCheckpointFile(repoDir, "b.txt/keep.txt", "keep\n"))

	uids := rewindUserMessageIDs(t, sid)
	require.Len(t, uids, 1)

	res, rewindErr := RewindChat(sid, uids[0], true)
	require.Error(t, rewindErr, "the unrestorable path must be reported")
	assert.Equal(t, []string{"a.txt"}, res.RestoredPaths, "the restored paths are still reported")

	_, statErr := os.Stat(filepath.Join(repoDir, "a.txt"))
	assert.True(t, os.IsNotExist(statErr), "the restoreable path must be gone, got %v", statErr)
	msgs, err := ChatHistory(sid, -1)
	require.NoError(t, err)
	assert.Len(t, msgs, 2, "a failed restore must not cut the history")
}

// TestRewindRestoreRefusedWhileSiblingTurnActive: a rewind with file restore
// fails while another session's turn writes to the same repo, leaves history
// intact, and still allows a metadata-only rewind.
func TestRewindRestoreRefusedWhileSiblingTurnActive(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()
	initCheckpointRepo(t, repoDir)

	var writeErr error
	sid := startCheckpointSession(t, b,
		func(_ context.Context, handle SessionHandle, userMsg string, out chan<- PatchEvent) {
			if userMsg == "second" {
				writeErr = writeCheckpointFile(handle.RepoPath, "f.txt", "f\n")
			}
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})
	rewindMessages(t, sid, "first", "second")
	require.NoError(t, writeErr)
	uids := rewindUserMessageIDs(t, sid)
	require.Len(t, uids, 2)

	sess2, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	started := make(chan struct{})
	defaultChatStore.set(sess2.ID, chatEntry{
		provider: &scriptedChatProvider{
			onSend: func(ctx context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
				out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "Working..."}
				close(started)
				<-ctx.Done()
				out <- PatchEvent{Kind: canvasacp.EventKindActivity, Title: "Cancelled", Status: "cancelled"}
			},
		},
		handle: SessionHandle{
			ID: "h-rewind-sibling", Provider: canvasacp.ProviderOpenCode, BoardID: b.ID, Model: "fake-default",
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

	_, rewindErr := RewindChat(sid, uids[1], true)
	require.Error(t, rewindErr, "a sibling in-flight turn on the same repo must block the file restore")
	assert.Contains(t, rewindErr.Error(), "active turn")

	msgs, err := ChatHistory(sid, -1)
	require.NoError(t, err)
	assert.Len(t, msgs, 4, "a refused restore must not cut the history")
	kept, readErr := os.ReadFile(filepath.Join(repoDir, "f.txt"))
	require.NoError(t, readErr, "a refused restore must leave the file in place")
	assert.Equal(t, "f\n", string(kept))

	res, err := RewindChat(sid, uids[1], false)
	require.NoError(t, err, "a metadata-only rewind is not a file restore")
	assert.Empty(t, res.RestoredPaths)

	require.NoError(t, InterruptChat(sess2.ID))
	wg.Wait()
	require.NoError(t, sendErr)
}
