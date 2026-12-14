package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// chat_render_html limits. The size cap matches T3's 512,000-character page
// payload; the height cap keeps a page from claiming an unbounded row.
const (
	chatRenderHTMLMaxChars      = 512000
	chatRenderHTMLMaxBytes      = chatRenderHTMLMaxChars * 4
	chatRenderHTMLMinHeight     = 80
	chatRenderHTMLMaxHeight     = 2000
	chatRenderHTMLDefaultHeight = 220
)

// chatRenderHTMLNote tells the agent the page is already on screen, so it never
// repeats the visual as text.
const chatRenderHTMLNote = "Shown inline above your reply. Do not restate, describe or link it."

// chatRenderHTMLThemeVars is the exact :root variable set the frame provides.
// Agents that write these names get consistent light/dark styling for free.
const chatRenderHTMLThemeVars = "--background --foreground --muted --muted-foreground --card " +
	"--card-foreground --popover --popover-foreground --secondary --secondary-foreground " +
	"--border --input --ring --primary --primary-foreground --accent --accent-foreground " +
	"--accent-surface --accent-surface-foreground --destructive --destructive-foreground " +
	"--destructive-surface --warning --warning-foreground --warning-surface --success " +
	"--success-foreground --info --info-foreground --code-background --code-foreground " +
	"--chart-1 --chart-2 --chart-3 --chart-4 --chart-5 --chart-6 --radius --font-sans --font-mono"

const chatRenderHTMLDescription = "Show a finished HTML page — chart, diagram, dashboard, table, " +
	"mockup — inline in this chat above your reply. Call it yourself whenever an answer compares " +
	"numbers, shows a trend, or the user asks for any visual; never describe a visual in text " +
	"instead, never write it to a file to show it, never start a server. Pass html, or the absolute " +
	"path of an html file in the repository, plus a short title. " +
	"Self-contained: inline <style> and <script>; scripts only from cdn.jsdelivr.net, " +
	"cdnjs.cloudflare.com or unpkg.com; no fetch/XHR. " +
	"The frame is the reply width (~728px desktop, ~360px phone) on the chat background: leave html, " +
	"body and the outer element without background, border, card, banner title or side padding; " +
	"Fabrik adds an 8px gutter the page can override. " +
	"Use theme variables on :root, never fixed colors: " + chatRenderHTMLThemeVars + ". " +
	"Fluid widths; wrap wide tables in overflow-x:auto. A box that needs its own background gets " +
	"16px padding and var(--radius). Give charts fixed pixel heights. " +
	"Let the content set the height; vh or 100% height on html or body is rejected. " +
	"Pass height ≈ expected content height (80–2000)."

// chatRenderRootHeightRe rejects pages that size themselves to the viewport: the
// frame measures the content, so a vh/100% root would feed its own growth back
// into the ResizeObserver. Only a selector list made of html/body counts, and
// only a whole height or min-height declaration (min-height:100vh plus the
// frame gutter grows the frame on every measure).
//
//nolint:gochecknoglobals // read-only pattern, intentionally package-level.
var chatRenderRootHeightRe = regexp.MustCompile(
	`(?i)(?:^|[\s>};])(?:html|body)(?:\s*,\s*(?:html|body))*\s*\{(?:[^}]*[;\s])?(?:min-)?height\s*:\s*(?:100vh|100%)`)

type chatRenderHTMLIn struct {
	Title  string  `json:"title"`
	HTML   *string `json:"html,omitempty"`
	Path   *string `json:"path,omitempty"`
	Height *int    `json:"height,omitempty"`
}

type chatRenderHTMLRef struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Height int    `json:"height"`
}

type chatRenderHTMLOut struct {
	Render  chatRenderHTMLRef `json:"fabrik_html_render"`
	Message string            `json:"message"`
}

// registerHTMLRenderTools exposes the display tool on a normal MCP server. It is
// a direct tool in every mode, never reachable only through fabrik_call.
func registerHTMLRenderTools(s *mcp.Server, enabled map[string]bool, cfg SessionConfig) {
	if toolEnabled(enabled, "chat_render_html") {
		addChatRenderHTMLTool(s, cfg)
	}
}

func addChatRenderHTMLTool(s *mcp.Server, cfg SessionConfig) {
	addTool(s, cfg, "chat_render_html", chatRenderHTMLDescription, handleChatRenderHTML)
}

// handleChatRenderHTML stores one page and returns the reference the GUI finds
// in the tool step. Validation order is part of the contract: the agent gets one
// machine-readable code per rejected request.
func handleChatRenderHTML(ctx context.Context,
	_ *mcp.CallToolRequest, in chatRenderHTMLIn) (*mcp.CallToolResult, chatRenderHTMLOut, error) {
	cfg := sessionConfigOrEnv(ctx)
	page, failed := chatRenderHTMLPage(cfg, in)
	if failed != nil {
		return nil, chatRenderHTMLOut{}, failed
	}
	if chars := utf8.RuneCountInString(page); chars > chatRenderHTMLMaxChars {
		return nil, chatRenderHTMLOut{}, chatRenderHTMLError("html_too_large", fmt.Sprintf(
			"html is %d characters; the limit is %d", chars, chatRenderHTMLMaxChars))
	}
	if chatRenderRootHeightRe.MatchString(page) {
		return nil, chatRenderHTMLOut{}, chatRenderHTMLError("root_height_rejected",
			"html or body must not set height:100vh or 100%; let the content set the height")
	}
	title := strings.TrimSpace(in.Title)
	if title == "" || utf8.RuneCountInString(title) > 200 {
		return nil, chatRenderHTMLOut{}, chatRenderHTMLError("invalid_request",
			"title must be 1-200 characters")
	}
	height := chatRenderHTMLHeight(in.Height)
	if strings.TrimSpace(cfg.SessionID) == "" {
		return nil, chatRenderHTMLOut{}, chatRenderHTMLError("no_session",
			"Only available in Fabrik GUI chat")
	}
	saved, err := canvasstore.InsertChatHTMLRender(ctx, canvasstore.ChatHTMLRender{
		SessionID: cfg.SessionID,
		TurnID:    cfg.TurnID,
		Title:     title,
		HTML:      page,
		Height:    height,
	})
	if err != nil {
		return nil, chatRenderHTMLOut{}, chatRenderHTMLError("store_failed", err.Error())
	}
	return nil, chatRenderHTMLOut{
		Render:  chatRenderHTMLRef{ID: saved.ID, Title: saved.Title, Height: saved.Height},
		Message: chatRenderHTMLNote,
	}, nil
}

// chatRenderHTMLPage resolves the page body from html or from an absolute path
// inside the repository, the working directory or the temp directory. The path
// is checked before it is read, so a denied path never touches the filesystem.
func chatRenderHTMLPage(cfg SessionConfig, in chatRenderHTMLIn) (string, error) {
	inline := in.HTML
	if inline != nil && strings.TrimSpace(*inline) == "" {
		inline = nil
	}
	rawPath := strings.TrimSpace(strVal(in.Path))
	switch {
	case inline != nil && rawPath == "":
		return *inline, nil
	case inline == nil && rawPath == "":
		return "", chatRenderHTMLError("invalid_request",
			"pass html or the absolute path of an html file")
	case inline != nil && rawPath != "":
		return "", chatRenderHTMLError("invalid_request", "pass exactly one of html or path, not both")
	}
	if !filepath.IsAbs(rawPath) {
		return "", chatRenderHTMLError("path_denied", "path must be absolute")
	}
	resolved, err := filepath.EvalSymlinks(filepath.Clean(rawPath))
	if err != nil {
		if !chatRenderPathLexicallyAllowed(cfg, rawPath) {
			return "", chatRenderHTMLError("path_denied", fmt.Sprintf(
				"%s is outside the repository, the working directory and the temp directory", rawPath))
		}
		return "", chatRenderHTMLError("invalid_request", err.Error())
	}
	if !chatRenderPathAllowed(cfg, resolved) {
		return "", chatRenderHTMLError("path_denied", fmt.Sprintf(
			"%s is outside the repository, the working directory and the temp directory", rawPath))
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", chatRenderHTMLError("invalid_request", err.Error())
	}
	if !info.Mode().IsRegular() {
		return "", chatRenderHTMLError("path_denied", "path must be a regular html file")
	}
	switch strings.ToLower(filepath.Ext(resolved)) {
	case ".html", ".htm", ".svg":
	default:
		return "", chatRenderHTMLError("path_denied", "path must be an .html, .htm or .svg file")
	}
	f, err := os.Open(resolved)
	if err != nil {
		return "", chatRenderHTMLError("invalid_request", err.Error())
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, chatRenderHTMLMaxBytes+1))
	if err != nil {
		return "", chatRenderHTMLError("invalid_request", err.Error())
	}
	if len(data) > chatRenderHTMLMaxBytes {
		return "", chatRenderHTMLError("html_too_large", fmt.Sprintf(
			"html file is larger than %d bytes", chatRenderHTMLMaxBytes))
	}
	return string(data), nil
}

// chatRenderPathAllowed reports whether path lives under the session repository,
// the session working directory or the OS temp directory. Symlinks on both the
// target and each allowed base are resolved first so a link inside the repo
// cannot point at a file outside it.
func chatRenderPathAllowed(cfg SessionConfig, path string) bool {
	clean := filepath.Clean(path)
	resolved, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return false
	}
	for _, base := range []string{cfg.RepoPath, cfg.Cwd, os.TempDir()} {
		base = strings.TrimSpace(base)
		if base == "" {
			continue
		}
		abs, err := filepath.Abs(base)
		if err != nil {
			continue
		}
		resolvedBase, err := filepath.EvalSymlinks(filepath.Clean(abs))
		if err != nil {
			continue
		}
		if pathWithin(resolvedBase, resolved) {
			return true
		}
	}
	return false
}

// chatRenderPathLexicallyAllowed is the pre-symlink check used when the target
// cannot be resolved (for example a missing path): a path outside every allowed
// base is denied before it is touched.
func chatRenderPathLexicallyAllowed(cfg SessionConfig, path string) bool {
	clean := filepath.Clean(path)
	for _, base := range []string{cfg.RepoPath, cfg.Cwd, os.TempDir()} {
		base = strings.TrimSpace(base)
		if base == "" {
			continue
		}
		abs, err := filepath.Abs(base)
		if err != nil {
			continue
		}
		if pathWithin(filepath.Clean(abs), clean) {
			return true
		}
	}
	return false
}

func chatRenderHTMLHeight(p *int) int {
	height := chatRenderHTMLDefaultHeight
	if p != nil {
		height = *p
	}
	if height < chatRenderHTMLMinHeight {
		return chatRenderHTMLMinHeight
	}
	if height > chatRenderHTMLMaxHeight {
		return chatRenderHTMLMaxHeight
	}
	return height
}

// chatRenderHTMLError returns the failure the SDK turns into an error result,
// carrying the code the agent and the GUI both key on.
func chatRenderHTMLError(code, msg string) error {
	return errors.New(code + ": " + msg)
}
