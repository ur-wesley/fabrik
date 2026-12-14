package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// htmlRenderTestClient builds a chat-mode server bound to a fresh canvas DB and
// a live board session.
func htmlRenderTestClient(t *testing.T, repo string) (*mcp.ClientSession, string) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
	ctx := context.Background()
	project, err := canvasstore.CreateProject(ctx, "demo", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, project.ID, "Demo")
	require.NoError(t, err)
	sess, err := canvasstore.CreateACPSession(ctx, board.ID, "claude", "test", "[]")
	require.NoError(t, err)
	cs := connectTestClient(t, NewServerWithConfig(SessionConfig{
		RawTools: "chat", Cwd: repo, SessionID: sess.ID, BoardID: board.ID, TurnID: "turn-1",
	}))
	return cs, sess.ID
}

// renderErr calls chat_render_html and returns the error text, failing when the
// tool unexpectedly succeeded.
func renderErr(t *testing.T, cs *mcp.ClientSession, args map[string]any) string {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "chat_render_html", Arguments: args})
	require.NoError(t, err)
	require.True(t, res.IsError, toolResultJSON(t, res))
	return toolResultJSON(t, res)
}

func TestChatRenderHTMLStoresAndReturnsRef(t *testing.T) {
	repo := t.TempDir()
	cs, sid := htmlRenderTestClient(t, repo)
	out := callSessionTool(t, cs, "chat_render_html", map[string]any{
		"html": "<p>42</p>", "title": "Issue counts",
	})
	var parsed struct {
		Ref struct {
			ID     string `json:"id"`
			Title  string `json:"title"`
			Height int    `json:"height"`
		} `json:"fabrik_html_render"`
		Message string `json:"message"`
	}
	require.NoError(t, json.Unmarshal([]byte(out), &parsed), out)
	assert.True(t, strings.HasPrefix(parsed.Ref.ID, "hr_"), out)
	assert.Equal(t, "Issue counts", parsed.Ref.Title)
	assert.Equal(t, 220, parsed.Ref.Height)
	assert.Contains(t, parsed.Message, "inline above your reply")

	stored, err := canvasstore.GetChatHTMLRender(context.Background(), sid, parsed.Ref.ID)
	require.NoError(t, err)
	assert.Equal(t, "<p>42</p>", stored.HTML)
	assert.Equal(t, 220, stored.Height)
	assert.Equal(t, "turn-1", stored.TurnID)
}

func TestChatRenderHTMLReadsPathAndClampsHeight(t *testing.T) {
	repo := t.TempDir()
	page := filepath.Join(repo, "page.html")
	require.NoError(t, os.WriteFile(page, []byte("<h1>trend</h1>"), 0o644))
	cs, sid := htmlRenderTestClient(t, repo)
	out := callSessionTool(t, cs, "chat_render_html", map[string]any{
		"path": page, "title": "Trend", "height": 5000,
	})
	var parsed struct {
		Ref struct {
			ID     string `json:"id"`
			Height int    `json:"height"`
		} `json:"fabrik_html_render"`
	}
	require.NoError(t, json.Unmarshal([]byte(out), &parsed), out)
	stored, err := canvasstore.GetChatHTMLRender(context.Background(), sid, parsed.Ref.ID)
	require.NoError(t, err)
	assert.Equal(t, "<h1>trend</h1>", stored.HTML)
	assert.Equal(t, 2000, parsed.Ref.Height)
	assert.Equal(t, 2000, stored.Height)
}

func TestChatRenderHTMLRejectsBoth(t *testing.T) {
	cs, _ := htmlRenderTestClient(t, t.TempDir())
	out := renderErr(t, cs, map[string]any{
		"html": "<p>x</p>", "path": filepath.Join(t.TempDir(), "p.html"), "title": "Both",
	})
	assert.Contains(t, out, "invalid_request")
}

func TestChatRenderHTMLTooLarge(t *testing.T) {
	cs, _ := htmlRenderTestClient(t, t.TempDir())
	out := renderErr(t, cs, map[string]any{
		"html": strings.Repeat("x", 512001), "title": "Huge",
	})
	assert.Contains(t, out, "html_too_large")
}

func TestChatRenderHTMLRejectsVhHeightOnRoot(t *testing.T) {
	cs, _ := htmlRenderTestClient(t, t.TempDir())
	out := renderErr(t, cs, map[string]any{
		"html": "<style>body{height:100vh}</style>", "title": "Loop",
	})
	assert.Contains(t, out, "root_height_rejected")

	out = renderErr(t, cs, map[string]any{
		"html": "<style>html { height : 100%; }</style>", "title": "Loop",
	})
	assert.Contains(t, out, "root_height_rejected")
}

func TestChatRenderRootHeightPattern(t *testing.T) {
	rejected := []string{
		"<style>body{height:100vh}</style>",
		"<style>html,body{margin:0;height:100%}</style>",
		"<style>\nhtml {\n  min-height: 100vh;\n}\n</style>",
		"<style>p{color:red}body{height:100%}</style>",
	}
	for _, page := range rejected {
		assert.True(t, chatRenderRootHeightRe.MatchString(page), page)
	}
	allowed := []string{
		"<body><style>.chart{height:100%}</style><div class=\"chart\"></div></body>",
		"<style>tbody{height:100%}</style>",
		"<style>body .wrap{height:100%}</style>",
		"<style>body{margin:0}.panel{height:100vh}</style>",
		"<style>body{line-height:1.5;max-height:100%}</style>",
	}
	for _, page := range allowed {
		assert.False(t, chatRenderRootHeightRe.MatchString(page), page)
	}
}

func TestChatRenderHTMLPathOutsideRepoDenied(t *testing.T) {
	repo := t.TempDir()
	cs, _ := htmlRenderTestClient(t, repo)
	root := filepath.VolumeName(repo) + string(filepath.Separator)
	outside := filepath.Join(root, "fabrik-chat-render-denied", "page.html")
	out := renderErr(t, cs, map[string]any{"path": outside, "title": "Outside"})
	assert.Contains(t, out, "path_denied")
}

func TestChatRenderHTMLRejectsSymlinkEscape(t *testing.T) {
	base, err := filepath.Abs(t.TempDir())
	require.NoError(t, err)
	allowedTemp := filepath.Join(base, "allowed-temp")
	require.NoError(t, os.MkdirAll(allowedTemp, 0o750))
	t.Setenv("TMPDIR", allowedTemp)
	t.Setenv("TMP", allowedTemp)
	t.Setenv("TEMP", allowedTemp)
	repo := filepath.Join(base, "repo")
	require.NoError(t, os.MkdirAll(repo, 0o750))
	outside := filepath.Join(base, "outside.html")
	require.NoError(t, os.WriteFile(outside, []byte("<p>secret</p>"), 0o644))
	link := filepath.Join(repo, "page.html")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	cs, _ := htmlRenderTestClient(t, repo)
	out := renderErr(t, cs, map[string]any{"path": link, "title": "Escape"})
	assert.Contains(t, out, "path_denied")
}

func TestChatRenderHTMLRejectsNonHTMLFile(t *testing.T) {
	repo := t.TempDir()
	page := filepath.Join(repo, "page.txt")
	require.NoError(t, os.WriteFile(page, []byte("<p>not html</p>"), 0o644))
	cs, _ := htmlRenderTestClient(t, repo)
	out := renderErr(t, cs, map[string]any{"path": page, "title": "Text"})
	assert.Contains(t, out, "path_denied")
	assert.Contains(t, out, ".html")
}

func TestChatRenderHTMLRejectsOversizedFile(t *testing.T) {
	repo := t.TempDir()
	page := filepath.Join(repo, "huge.html")
	require.NoError(t, os.WriteFile(page, []byte(strings.Repeat("x", chatRenderHTMLMaxBytes+1)), 0o644))
	cs, _ := htmlRenderTestClient(t, repo)
	out := renderErr(t, cs, map[string]any{"path": page, "title": "Huge file"})
	assert.Contains(t, out, "html_too_large")
}

func TestChatRenderHTMLNoSession(t *testing.T) {
	cs := connectTestClient(t, NewServerWithConfig(SessionConfig{RawTools: "chat", Cwd: t.TempDir()}))
	out := renderErr(t, cs, map[string]any{"html": "<p>x</p>", "title": "No session"})
	assert.Contains(t, out, "no_session")
	assert.Contains(t, out, "Only available in Fabrik GUI chat")
}

func TestChatModeListsRenderHTMLDirectly(t *testing.T) {
	cs := connectTestClient(t, NewServerWithConfig(SessionConfig{RawTools: "chat", Cwd: t.TempDir()}))
	assert.Equal(t, []string{"chat_render_html", "fabrik_call", "fabrik_search"}, listToolNames(t, cs))
}

func TestDefaultToolsIncludeRenderHTML(t *testing.T) {
	assert.True(t, slices.Contains(defaultTools, "chat_render_html"))
	assert.True(t, knownTools["chat_render_html"])
	assert.Contains(t, ParseToolsSpec("chat_render_html"), "chat_render_html")
}

// TestRenderToolRegisteredForEveryToolSpec pins the MCP half of the
// all-provider matrix: every tool spec a Canvas runtime hands to the Fabrik MCP
// server registers the display tool. "chat" is what an interactive chat turn and
// every restricted turn get, "all" what headless queue jobs and delegated
// children get, "" what a standalone `fabrik mcp` gets. The shared daemon builds
// each request's server from the session config these specs come from
// (internal/mcpdaemon/server), so a provider never depends on the daemon's
// process environment to reach chat_render_html.
func TestRenderToolRegisteredForEveryToolSpec(t *testing.T) {
	for _, spec := range []string{"", "chat", "all"} {
		t.Run("spec_"+spec, func(t *testing.T) {
			t.Setenv("FABRIK_MCP_TOOLS", spec)
			cs := connectTestClient(t, NewServerWithConfig(SessionConfig{RawTools: spec, Cwd: t.TempDir()}))
			assert.Contains(t, listToolNames(t, cs), "chat_render_html",
				"tool spec %q must offer the display tool", spec)
		})
	}
}

func TestChatReadToolIncludesRenderHTML(t *testing.T) {
	assert.True(t, chatReadTool("chat_render_html"), "display tools stay readable on a read-only turn")
}
