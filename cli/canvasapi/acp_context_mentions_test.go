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

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func TestMentionNoMentionsPassthrough(t *testing.T) {
	out := ExpandChatMentions(context.Background(), "hello world", MentionExpandOptions{})
	assert.Equal(t, "hello world", out)
}

func TestMentionIssueExpansion(t *testing.T) {
	repo := t.TempDir()
	ctx := context.Background()
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	created, err := st.Create(ctx, issuestore.CreateInput{Title: "Fix login", Body: "repro steps"})
	require.NoError(t, err)
	require.NoError(t, st.Close())

	out := ExpandChatMentions(ctx, "see @issue:"+created.ID+" please", MentionExpandOptions{RepoPath: repo})
	assert.Contains(t, out, "Fix login")
	assert.Contains(t, out, created.ID)
	assert.NotContains(t, out, "@issue:"+created.ID+" please", "mention should be replaced")
}

func TestMentionIssueFallback(t *testing.T) {
	ctx := context.Background()
	// No repo: safe fallback keeps the token with a note.
	out := ExpandChatMentions(ctx, "see @issue:f-123", MentionExpandOptions{})
	assert.Contains(t, out, "@issue:f-123")
	assert.Contains(t, out, "unavailable")

	// Unknown id in a real repo: not-found fallback.
	repo := t.TempDir()
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	out = ExpandChatMentions(ctx, "see @issue:f-missing", MentionExpandOptions{RepoPath: repo})
	assert.Contains(t, out, "not found")
}

func TestMentionMemoryFallback(t *testing.T) {
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	out := ExpandChatMentions(context.Background(), "recall @memory:o-missing", MentionExpandOptions{})
	assert.Contains(t, out, "@memory:o-missing")
	assert.Contains(t, out, "not found")
}

func TestMentionSymbolExpansion(t *testing.T) {
	repo := t.TempDir()
	src := "package main\n\nfunc HandleHostQueue() {}\n\ntype HostConfig struct{}\n"
	require.NoError(t, os.WriteFile(filepath.Join(repo, "main.go"), []byte(src), 0o644))
	out := ExpandChatMentions(context.Background(), "check @symbol:HandleHost", MentionExpandOptions{RepoPath: repo})
	assert.Contains(t, out, "main.go")
	assert.Contains(t, out, "HandleHostQueue")

	out = ExpandChatMentions(context.Background(), "check @symbol:NoSuchThingZZZ", MentionExpandOptions{RepoPath: repo})
	assert.Contains(t, out, "no declarations found")
}

func TestMentionDiffCleanAndDirty(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	repo := t.TempDir()
	gitForTest(t, repo, "init", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\n"), 0o644))
	gitForTest(t, repo, "add", "-A")
	gitForTest(t, repo, "commit", "-m", "init")

	out := ExpandChatMentions(context.Background(), "review @diff", MentionExpandOptions{RepoPath: repo})
	assert.Contains(t, out, "working tree clean")

	require.NoError(t, os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\ntwo\n"), 0o644))
	out = ExpandChatMentions(context.Background(), "review @diff", MentionExpandOptions{RepoPath: repo})
	assert.Contains(t, out, "a.txt")
	assert.True(t, strings.Contains(out, "@diff") == false || strings.Contains(out, "[diff]"))
}

func TestMentionExpansionBounded(t *testing.T) {
	repo := t.TempDir()
	var sb strings.Builder
	for i := 0; i < 40; i++ {
		sb.WriteString("func SymbolTarget" + strings.Repeat("X", i) + "() {}\n")
	}
	require.NoError(t, os.WriteFile(filepath.Join(repo, "big.go"), []byte(sb.String()), 0o644))
	out := ExpandChatMentions(context.Background(), "many @symbol:SymbolTarget here", MentionExpandOptions{RepoPath: repo})
	assert.LessOrEqual(t, len([]rune(out)), maxMentionTotalRunes+16)
}
