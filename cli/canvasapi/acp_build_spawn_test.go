package canvasapi

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func setupBuildSpawnBoard(t *testing.T, repo string) (string, canvasstore.Thought, canvasstore.Thought) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	ResetForTest()
	t.Cleanup(ResetForTest)
	ctx := context.Background()
	project, err := canvasstore.CreateProject(ctx, "Build", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, project.ID, "Board")
	require.NoError(t, err)
	task, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "Implement login", Body: "Accept: user can log in",
		FileRefsJSON: `["cli/main.go"]`,
	})
	require.NoError(t, err)
	constraint, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindConstraint, Title: "Stdlib only", Body: "No new deps",
	})
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, constraint.ID, task.ID, canvasstore.EdgeKindContext, false, 1)
	require.NoError(t, err)
	_, err = canvasstore.CreateOutcome(ctx, board.ID, canvasstore.OutcomeInput{
		ThoughtID: task.ID, TargetThoughtID: task.ID, Summary: "Prior art", Status: "rolled_up",
	})
	require.NoError(t, err)
	sub, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "Subtask hash", Body: "Accept: hashing works",
	})
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, task.ID, sub.ID, canvasstore.EdgeKindLeadsTo, false, 0)
	require.NoError(t, err)
	return board.ID, task, sub
}

func TestSpawnBuildChatDefaultsAndBrief(t *testing.T) {
	boardID, task, _ := setupBuildSpawnBoard(t, "")
	res, err := SpawnBuildChat(context.Background(), SpawnBuildChatInput{
		BoardID: boardID, ScopeThoughtIDs: []string{task.ID}, AutoStart: true,
	})
	require.NoError(t, err)
	assert.Equal(t, "build", res.Session.ThreadKind)
	assert.Equal(t, "running", res.Session.BuildStatus)
	assert.Equal(t, canvasstore.CanvasAgentBuild, res.Session.Agent)
	assert.Contains(t, res.Session.Title, "Implement login")
	assert.Contains(t, res.InitialPrompt, "Build Brief")
	assert.Contains(t, res.InitialPrompt, "Implement login")
	assert.Contains(t, res.InitialPrompt, "Subtask hash")
	assert.Contains(t, res.InitialPrompt, "Stdlib only")
	assert.Contains(t, res.InitialPrompt, "cli/main.go")
	assert.Contains(t, res.InitialPrompt, "Prior art")
	assert.False(t, res.WorktreeCreated)
}

func TestSpawnBuildChatVerifyBrief(t *testing.T) {
	boardID, task, _ := setupBuildSpawnBoard(t, "")
	res, err := SpawnBuildChat(context.Background(), SpawnBuildChatInput{
		BoardID: boardID, ScopeThoughtIDs: []string{task.ID}, ThreadKind: "verify",
	})
	require.NoError(t, err)
	assert.Equal(t, "verify", res.Session.ThreadKind)
	assert.Equal(t, "", res.Session.BuildStatus)
	assert.Equal(t, canvasstore.CanvasAgentGeneral, res.Session.Agent)
	assert.True(t, strings.HasPrefix(res.Session.Title, "Verify:"))
	assert.Contains(t, res.InitialPrompt, "Verify Brief")
}

func TestSpawnBuildChatValidation(t *testing.T) {
	_, err := SpawnBuildChat(context.Background(), SpawnBuildChatInput{})
	require.Error(t, err)
	_, err = SpawnBuildChat(context.Background(),
		SpawnBuildChatInput{BoardID: "cb-missing", ScopeThoughtIDs: []string{"x"}})
	require.Error(t, err)
	boardID, task, _ := setupBuildSpawnBoard(t, "")
	_, err = SpawnBuildChat(context.Background(),
		SpawnBuildChatInput{BoardID: boardID, ScopeThoughtIDs: []string{task.ID}, ThreadKind: "nope"})
	require.Error(t, err)
	_, err = SpawnBuildChat(context.Background(),
		SpawnBuildChatInput{BoardID: boardID, ScopeThoughtIDs: []string{task.ID}, Isolation: "nope"})
	require.Error(t, err)
}

func TestSpawnBuildChatWorktreeExplicit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	repo := t.TempDir()
	gitForTest(t, repo, "init", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "README.md"), []byte("hi\n"), 0o644))
	gitForTest(t, repo, "add", "-A")
	gitForTest(t, repo, "commit", "-m", "init")
	boardID, task, _ := setupBuildSpawnBoard(t, repo)
	// Re-link: setupBuildSpawnBoard created a project with repo; boardID already bound.
	res, err := SpawnBuildChat(context.Background(), SpawnBuildChatInput{
		BoardID: boardID, ScopeThoughtIDs: []string{task.ID}, Isolation: "worktree",
	})
	require.NoError(t, err)
	assert.True(t, res.WorktreeCreated)
	assert.NotEmpty(t, res.Session.WorktreePath)
	assert.Contains(t, res.Session.WorktreeBranch, "fabrik/build-")
}

func TestSpawnBuildChatWorktreeNoRepoFails(t *testing.T) {
	boardID, task, _ := setupBuildSpawnBoard(t, "")
	_, err := SpawnBuildChat(context.Background(), SpawnBuildChatInput{
		BoardID: boardID, ScopeThoughtIDs: []string{task.ID}, Isolation: "worktree",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Link a repository")
}

func TestSpawnBuildChatAutoStaysLocalWithoutSiblingTurn(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	repo := t.TempDir()
	gitForTest(t, repo, "init", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "README.md"), []byte("hi\n"), 0o644))
	gitForTest(t, repo, "add", "-A")
	gitForTest(t, repo, "commit", "-m", "init")
	boardID, task, _ := setupBuildSpawnBoard(t, repo)
	res, err := SpawnBuildChat(context.Background(), SpawnBuildChatInput{
		BoardID: boardID, ScopeThoughtIDs: []string{task.ID}, Isolation: "auto",
	})
	require.NoError(t, err)
	assert.False(t, res.WorktreeCreated)
	assert.Empty(t, res.Session.WorktreePath)
}

func TestListSessionDiffStatsDedupesDirs(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)
	ctx := context.Background()
	repo := t.TempDir()
	gitForTest(t, repo, "init", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\n"), 0o644))
	gitForTest(t, repo, "add", "-A")
	gitForTest(t, repo, "commit", "-m", "init")
	project, err := canvasstore.CreateProject(ctx, "Diff", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, project.ID, "B")
	require.NoError(t, err)
	s1, err := canvasstore.CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	s2, err := canvasstore.CreateACPSession(ctx, board.ID, "opencode", "m", `{}`)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(repo, "dirty.txt"), []byte("x\n"), 0o644))
	stats, err := ListSessionDiffStats(ctx, board.ID)
	require.NoError(t, err)
	require.Len(t, stats, 2)
	byID := map[string]SessionDiffStat{}
	for _, st := range stats {
		byID[st.SessionID] = st
	}
	assert.True(t, byID[s1.ID].Dirty)
	assert.True(t, byID[s2.ID].Dirty)
	assert.Equal(t, byID[s1.ID].FilesChanged, byID[s2.ID].FilesChanged)
}

func TestListSessionDiffStatsHomeBoardSafe(t *testing.T) {
	boardID, _, _ := setupBuildSpawnBoard(t, "")
	ctx := context.Background()
	sess, err := canvasstore.CreateACPSession(ctx, boardID, "opencode", "m", `{}`)
	require.NoError(t, err)
	stats, err := ListSessionDiffStats(ctx, boardID)
	require.NoError(t, err)
	require.Len(t, stats, 1)
	assert.Equal(t, sess.ID, stats[0].SessionID)
}

// TestSpawnBuildChatInheritsPlanChatSettings: a build spawned from a plan chat
// keeps the plan's ticket links, tool overrides and access level unless the
// spawn explicitly overrides a mode.
func TestSpawnBuildChatInheritsPlanChatSettings(t *testing.T) {
	boardID, task, _ := setupBuildSpawnBoard(t, "")
	ctx := context.Background()
	parent, err := canvasstore.CreateACPSessionWithOptions(ctx, boardID, "opencode", "fake-default", "[]",
		canvasstore.CreateACPSessionOptions{
			Agent:           canvasstore.CanvasAgentGeneral,
			ThinkingLevel:   "high",
			AccessMode:      canvasstore.AccessModeReadOnly,
			ToolsConfigJSON: `{"linked_issues":["f-parent"],"skills":{"custom-ws":true},"mcp":{"fabrik":false}}`,
		})
	require.NoError(t, err)

	res, err := SpawnBuildChat(ctx, SpawnBuildChatInput{
		BoardID: boardID, ParentSessionID: parent.ID, ScopeThoughtIDs: []string{task.ID},
	})
	require.NoError(t, err)
	assert.Equal(t, parent.ToolsConfigJSON, res.Session.ToolsConfigJSON)
	assert.Equal(t, canvasstore.AccessModeReadOnly, res.Session.AccessMode)
	assert.Equal(t, "high", res.Session.ThinkingLevel)
	assert.Equal(t, parent.ID, res.Session.ParentSessionID)
	assert.Equal(t, "build", res.Session.ThreadKind)

	// Explicit spawn inputs win over the inherited modes.
	override, err := SpawnBuildChat(ctx, SpawnBuildChatInput{
		BoardID: boardID, ParentSessionID: parent.ID, ScopeThoughtIDs: []string{task.ID},
		AccessMode: "auto", ThinkingLevel: "low",
	})
	require.NoError(t, err)
	assert.Equal(t, canvasstore.AccessModeAuto, override.Session.AccessMode)
	assert.Equal(t, "low", override.Session.ThinkingLevel)
	assert.Equal(t, parent.ToolsConfigJSON, override.Session.ToolsConfigJSON)
}

// TestSpawnBuildChatRejectsForeignOrMissingParent: a named parent that is gone or
// belongs to another project fails the spawn instead of silently dropping its
// links and access, and it leaves no orphan thread behind.
func TestSpawnBuildChatRejectsForeignOrMissingParent(t *testing.T) {
	boardID, task, _ := setupBuildSpawnBoard(t, "")
	ctx := context.Background()
	otherProject, err := canvasstore.CreateProject(ctx, "Other", "")
	require.NoError(t, err)
	otherBoard, err := canvasstore.CreateBoard(ctx, otherProject.ID, "Other board")
	require.NoError(t, err)
	foreign, err := canvasstore.CreateACPSession(ctx, otherBoard.ID, "opencode", "m", "[]")
	require.NoError(t, err)

	before, err := canvasstore.ListACPSessions(ctx, boardID)
	require.NoError(t, err)
	_, err = SpawnBuildChat(ctx, SpawnBuildChatInput{
		BoardID: boardID, ParentSessionID: foreign.ID, ScopeThoughtIDs: []string{task.ID},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "another project")
	_, err = SpawnBuildChat(ctx, SpawnBuildChatInput{
		BoardID: boardID, ParentSessionID: "cas-missing", ScopeThoughtIDs: []string{task.ID},
	})
	require.Error(t, err)
	after, err := canvasstore.ListACPSessions(ctx, boardID)
	require.NoError(t, err)
	assert.Len(t, after, len(before), "a rejected parent spawns no thread")
}
