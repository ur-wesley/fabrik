package canvasapi

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// TestOpenIssueChatConcurrentOpenReusesOneThread: parallel "Discuss in chat"
// clicks for one ticket converge on a single cas- thread, and that thread is a
// real chat (title, issue kind, no claim) rather than a scheduler-style id.
func TestOpenIssueChatConcurrentOpenReusesOneThread(t *testing.T) {
	repo, _ := setupToolsTestBoard(t)
	ctx := t.Context()
	ResetForTest()
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	ticket, err := st.Create(ctx, issuestore.CreateInput{Title: "Concurrent issue", Acceptance: "one thread"})
	require.NoError(t, err)
	require.NoError(t, st.Close())

	const openers = 6
	var wg sync.WaitGroup
	ids := make([]string, openers)
	errs := make([]error, openers)
	for i := range openers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sess, _, oerr := OpenIssueChat(ctx, repo, ticket.ID)
			ids[i], errs[i] = sess.ID, oerr
		}(i)
	}
	wg.Wait()

	for i := range openers {
		require.NoError(t, errs[i])
		require.Equal(t, ids[0], ids[i], "every concurrent open resolves the same thread")
	}
	sess, err := canvasstore.GetACPSession(ctx, ids[0])
	require.NoError(t, err)
	require.Equal(t, ticket.Title, sess.Title)
	require.Equal(t, "issue", sess.ThreadKind)
	require.Equal(t, "[]", sess.ScopeJSON)
	require.NotEqual(t, canvasstore.CanvasAgentBuild, sess.Agent, "opening a discussion is not a build")

	sessions, err := canvasstore.ListACPSessions(ctx, sess.BoardID)
	require.NoError(t, err)
	require.Len(t, sessions, 1, "only the winner thread exists")
}

// TestOpenIssueChatResolvesWorktreeToLinkedRepository: the same ticket opened
// from a git worktree maps to the main repository's store and thread, so a
// worktree checkout never creates a second conversation.
func TestOpenIssueChatResolvesWorktreeToLinkedRepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	repo, _ := setupToolsTestBoard(t)
	ctx := t.Context()
	gitForTest(t, repo, "init", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "README.md"), []byte("hi\n"), 0o644))
	gitForTest(t, repo, "add", "README.md")
	gitForTest(t, repo, "commit", "-m", "init")
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	ticket, err := st.Create(ctx, issuestore.CreateInput{Title: "Worktree issue", Acceptance: "shared thread"})
	require.NoError(t, err)
	require.NoError(t, st.Close())
	worktree := filepath.Join(t.TempDir(), "wt")
	gitForTest(t, repo, "worktree", "add", "-b", "feature", worktree)

	fromWorktree, created, err := OpenIssueChat(ctx, worktree, ticket.ID)
	require.NoError(t, err)
	require.True(t, created)
	fromRepo, createdAgain, err := OpenIssueChat(ctx, repo, ticket.ID)
	require.NoError(t, err)
	require.False(t, createdAgain)
	require.Equal(t, fromWorktree.ID, fromRepo.ID)
}

func TestIssueChatStableAcrossProjectsAndRepos(t *testing.T) {
	repo, b := setupToolsTestBoard(t)
	ctx := t.Context()
	open := func(root string) (ACPSession, string) {
		t.Helper()
		st, err := issuestore.Open(ctx, root)
		require.NoError(t, err)
		ticket, err := st.Create(ctx, issuestore.CreateInput{Title: "Same ticket ID", RequestKey: "same-key"})
		require.NoError(t, err)
		require.NoError(t, st.Close())
		sess, created, err := OpenIssueChat(ctx, root, ticket.ID)
		require.NoError(t, err)
		require.True(t, created)
		return sess, ticket.ID
	}
	first, id := open(repo)
	other, otherID := open(t.TempDir())
	require.Equal(t, id, otherID)
	require.NotEqual(t, first.ID, other.ID)

	// Most recently opened project is not necessarily the original conversation.
	p, err := canvasstore.CreateProject(ctx, "Second view", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, p.ID, "Another board")
	require.NoError(t, err)
	_, err = canvasstore.CreateACPSessionWithOptions(ctx, board.ID, first.Provider, first.Model, "[]", canvasstore.CreateACPSessionOptions{ToolsConfigJSON: first.ToolsConfigJSON})
	require.NoError(t, err)
	got, found, err := issueChatFor(ctx, []string{p.ID, b.ProjectID}, id)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, first.ID, got.ID)
}
