package wiki

import (
	"strings"
	"testing"
)

func TestRenderMarkdownHTMLSourcesParagraph(t *testing.T) {
	got := RenderMarkdownHTML("Sources: `cli/a.go:1-5`, `cli/b.go:2-9`\n", "")
	if !strings.Contains(got, `<p class="sources">`) {
		t.Fatalf("want sources class, got %q", got)
	}
	if !strings.Contains(got, "<code>cli/a.go:1-5</code>") {
		t.Fatalf("inline code lost: %q", got)
	}
}

func TestRenderMarkdownHTMLTableScrollWrap(t *testing.T) {
	got := RenderMarkdownHTML("| A | B |\n|---|---|\n| 1 | 2 |\n", "")
	if !strings.HasPrefix(got, `<div class="table-wrap"><table>`) || !strings.Contains(got, "</table></div>") {
		t.Fatalf("table not wrapped: %q", got)
	}
}

func TestRenderMarkdownHTMLPlainParagraphUnchanged(t *testing.T) {
	got := RenderMarkdownHTML("Hello **world**.\n\nThe Sources: of truth is here.\n", "")
	want := "<p>Hello <strong>world</strong>.</p>\n<p>The Sources: of truth is here.</p>\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestRenderMarkdownHTMLBoldSourcesParagraph(t *testing.T) {
	got := RenderMarkdownHTML("**Sources:** `cli/a.go:1-5`\n", "")
	if !strings.Contains(got, `<p class="sources">`) {
		t.Fatalf("want sources class for bold Sources, got %q", got)
	}
	if plain := RenderMarkdownHTML("**Sources** are listed below.\n", ""); strings.Contains(plain, `class="sources"`) {
		t.Fatalf("a bold word that merely starts with Sources must stay body text: %q", plain)
	}
}

func TestRenderMarkdownHTMLBlocksUnsafeHrefSchemes(t *testing.T) {
	for _, link := range []string{
		"[xss](javascript:alert(1))",
		"[xss](JAVASCRIPT:alert(1))",
		"[xss](data:text/html,<script>alert(1)</script>)",
		"[xss](vbscript:msgbox(1))",
	} {
		got := RenderMarkdownHTML(link, "")
		if strings.Contains(strings.ToLower(got), "javascript:") ||
			strings.Contains(strings.ToLower(got), "data:") ||
			strings.Contains(strings.ToLower(got), "vbscript:") {
			t.Fatalf("unsafe scheme leaked into HTML for %s: %q", link, got)
		}
		if !strings.Contains(got, `href="#"`) {
			t.Fatalf("expected unsafe link to sanitize to #, got %q", got)
		}
	}

	safe := RenderMarkdownHTML("[site](https://example.com) and [doc](cli/wiki.md#sec)", "../")
	if !strings.Contains(safe, `href="https://example.com"`) || !strings.Contains(safe, `href="cli/wiki.html#sec"`) {
		t.Fatalf("expected safe links preserved, got %q", safe)
	}
}
