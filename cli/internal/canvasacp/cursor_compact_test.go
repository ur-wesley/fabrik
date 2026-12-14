package canvasacp

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

func newCursorCompactFixture(
	t *testing.T, prompt, streamOut string,
) (*CursorAdapter, SessionHandle, *exec.Fake) {
	t.Helper()
	canvasTestHome(t)
	ctx := context.Background()
	repo := t.TempDir()
	h := SessionHandle{
		ID:                "cur-1",
		Provider:          ProviderCursor,
		BoardID:           "board-1",
		Model:             "auto",
		Agent:             "build",
		AccessMode:        "full",
		RepoPath:          repo,
		ProviderSessionID: "cursor-chat-99",
	}
	dir, _, err := MaterializeRuntime(ctx, ProviderCursor, h.BoardID, h.RepoPath)
	require.NoError(t, err)
	wrapped := cursorRunArgsWithOptions(h, AdapterOptions{}, prompt, dir, repo)
	wantArgs := replaceCursorPromptArg(wrapped, prompt)
	r := &exec.Fake{
		Path:    map[string]bool{"cursor-agent": true},
		Outputs: map[string]string{fakeCmdKey("cursor-agent", wantArgs): streamOut},
	}
	a := NewCursorAdapter(r)
	a.sessions[h.ID] = h
	return a, h, r
}

func TestCursorCompactRequiresProviderSession(t *testing.T) {
	a := NewCursorAdapter(&exec.Fake{})
	h := SessionHandle{ID: "cur-1", Provider: ProviderCursor, BoardID: "b", Model: "auto"}
	a.sessions[h.ID] = h
	err := a.Compact(context.Background(), h)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no provider session")
}

func TestCursorCompactSendsRawCompressCommand(t *testing.T) {
	a, h, r := newCursorCompactFixture(t, "/compress", `{"result":"compressed"}`)
	require.NoError(t, a.Compact(context.Background(), h))
	require.Len(t, r.Calls, 1)
	assert.Contains(t, r.Calls[0], " -p /compress ")
	assert.Contains(t, r.Calls[0], "--resume cursor-chat-99")
	assert.NotContains(t, r.Calls[0], "Active primary agent mode")
}

func TestCursorCompactWithInstructions(t *testing.T) {
	a, h, r := newCursorCompactFixture(t, "/compress keep the auth design", `{"result":"ok"}`)
	require.NoError(t, a.CompactWithInstructions(context.Background(), h, " keep the auth design "))
	require.Len(t, r.Calls, 1)
	assert.Contains(t, r.Calls[0], " -p /compress keep the auth design ")
}

func TestCursorCompactResolvesStoredProviderSession(t *testing.T) {
	a, h, _ := newCursorCompactFixture(t, "/compress", `{"result":"ok"}`)
	h.ProviderSessionID = ""
	require.NoError(t, a.Compact(context.Background(), h))
}

func TestCursorCompactErrorDrainsStreamAndReleasesTurn(t *testing.T) {
	streamOut := `{"type":"error","error":{"message":"boom"}}` + "\n" +
		`{"type":"assistant","message":{"content":[{"type":"text","text":"late"}]}}` + "\n"
	a, h, _ := newCursorCompactFixture(t, "/compress", streamOut)
	err := a.Compact(context.Background(), h)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "boom")
	require.Eventually(t, func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.active[h.ID] == nil
	}, 2*time.Second, 5*time.Millisecond,
		"compact must cancel and drain the stream so the sender releases the turn")
}

func TestCursorCompactReturnsRunnerError(t *testing.T) {
	canvasTestHome(t)
	ctx := context.Background()
	repo := t.TempDir()
	h := SessionHandle{
		ID: "cur-1", Provider: ProviderCursor, BoardID: "board-1", Model: "auto",
		Agent: "build", AccessMode: "full", RepoPath: repo, ProviderSessionID: "cursor-chat-99",
	}
	dir, _, err := MaterializeRuntime(ctx, ProviderCursor, h.BoardID, h.RepoPath)
	require.NoError(t, err)
	wantArgs := replaceCursorPromptArg(
		cursorRunArgsWithOptions(h, AdapterOptions{}, "/compress", dir, repo), "/compress")
	key := fakeCmdKey("cursor-agent", wantArgs)
	r := &exec.Fake{
		Path:    map[string]bool{"cursor-agent": true},
		Errors:  map[string]error{key: assert.AnError},
		Outputs: map[string]string{key: ""},
	}
	a := NewCursorAdapter(r)
	a.sessions[h.ID] = h
	err = a.Compact(ctx, h)
	require.Error(t, err)
	assert.False(t, strings.TrimSpace(err.Error()) == "")
}
