package wiki

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

var (
	inlineCodeRe   = regexp.MustCompile("`([^`]+)`")
	inlineLinkRe   = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	inlineBoldRe   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	inlineItalicRe = regexp.MustCompile(`\*([^*]+)\*`)
	orderedItemRe  = regexp.MustCompile(`^\d+\.\s+(.+)$`)
)

// markdownRenderer holds the state for one RenderMarkdownHTML pass.
type markdownRenderer struct {
	seenAnchors map[string]int
	relRoot     string
	out         strings.Builder
	lines       []string
}

// RenderMarkdownHTML converts Wiki Markdown (without frontmatter) into semantic HTML
// with GitBook heading anchors, tables, code copy buttons, and <pre class="mermaid"> blocks.
func RenderMarkdownHTML(md string, relRoot string) string {
	r := &markdownRenderer{
		lines:       strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n"),
		relRoot:     relRoot,
		seenAnchors: map[string]int{},
	}
	i := 0
	for i < len(r.lines) {
		i = r.renderBlock(i)
	}
	return r.out.String()
}

// renderBlock renders the block starting at lines[i] and returns the index of
// the first line after the block.
func (r *markdownRenderer) renderBlock(i int) int {
	line := r.lines[i]
	trimmed := strings.TrimSpace(line)

	if trimmed == "" {
		return i + 1
	}
	if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
		return renderFencedBlock(r.lines, i, trimmed, &r.out)
	}
	if trimmed == "---" || trimmed == "***" {
		r.out.WriteString("<hr />\n")
		return i + 1
	}
	if next, ok := r.renderHeading(line, i); ok {
		return next
	}
	if strings.HasPrefix(trimmed, ">") {
		return r.renderBlockquote(i)
	}
	if strings.HasPrefix(trimmed, "|") && i+1 < len(r.lines) && isTableSep(r.lines[i+1]) {
		return r.renderTable(i, trimmed)
	}
	if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
		return r.renderBulletList(i)
	}
	if orderedItemRe.FindStringSubmatch(trimmed) != nil {
		return r.renderOrderedList(i)
	}
	return r.renderParagraph(i)
}

// renderHeading renders a heading line, reporting ok false when line is not a heading.
func (r *markdownRenderer) renderHeading(line string, i int) (next int, ok bool) {
	m := headingLineRe.FindStringSubmatch(line)
	if len(m) != 3 {
		return i, false
	}
	level := len(m[1])
	title := strings.TrimSpace(strings.TrimRight(m[2], "#"))
	anchor := anchorKeepRe.ReplaceAllString(strings.ToLower(title), "")
	anchor = strings.ReplaceAll(strings.TrimSpace(anchor), " ", "-")
	if anchor == "" {
		anchor = "section"
	}
	r.seenAnchors[anchor]++
	if r.seenAnchors[anchor] > 1 {
		anchor = fmt.Sprintf("%s-%d", anchor, r.seenAnchors[anchor])
	}
	fmt.Fprintf(&r.out, `<h%d id="%s"><a class="h-anchor" href="#%s">#</a>%s</h%d>`+"\n",
		level, html.EscapeString(anchor), html.EscapeString(anchor), renderInlineHTML(title, r.relRoot), level)
	return i + 1, true
}

// renderBlockquote renders the quote block starting at lines[i].
func (r *markdownRenderer) renderBlockquote(i int) int {
	var qLines []string
	for i < len(r.lines) && strings.HasPrefix(strings.TrimSpace(r.lines[i]), ">") {
		qLines = append(qLines, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(r.lines[i]), ">")))
		i++
	}
	r.out.WriteString("<blockquote><p>" + renderInlineHTML(strings.Join(qLines, " "), r.relRoot) + "</p></blockquote>\n")
	return i
}

// renderTable renders the GFM table whose header is trimmed at lines[i].
func (r *markdownRenderer) renderTable(i int, trimmed string) int {
	headers := splitTableRow(trimmed)
	i += 2
	r.out.WriteString(`<div class="table-wrap"><table><thead><tr>`)
	for _, h := range headers {
		r.out.WriteString("<th>" + renderInlineHTML(h, r.relRoot) + "</th>")
	}
	r.out.WriteString("</tr></thead><tbody>")
	for i < len(r.lines) && strings.HasPrefix(strings.TrimSpace(r.lines[i]), "|") {
		cells := splitTableRow(strings.TrimSpace(r.lines[i]))
		r.out.WriteString("<tr>")
		for cIdx := range headers {
			val := ""
			if cIdx < len(cells) {
				val = cells[cIdx]
			}
			r.out.WriteString("<td>" + renderInlineHTML(val, r.relRoot) + "</td>")
		}
		r.out.WriteString("</tr>")
		i++
	}
	r.out.WriteString("</tbody></table></div>\n")
	return i
}

// renderBulletList renders the unordered list starting at lines[i].
func (r *markdownRenderer) renderBulletList(i int) int {
	r.out.WriteString("<ul>\n")
	for i < len(r.lines) {
		t := strings.TrimSpace(r.lines[i])
		if !strings.HasPrefix(t, "- ") && !strings.HasPrefix(t, "* ") {
			break
		}
		r.out.WriteString("<li>" + renderInlineHTML(strings.TrimSpace(t[2:]), r.relRoot) + "</li>\n")
		i++
	}
	r.out.WriteString("</ul>\n")
	return i
}

// renderOrderedList renders the ordered list starting at lines[i].
func (r *markdownRenderer) renderOrderedList(i int) int {
	r.out.WriteString("<ol>\n")
	for i < len(r.lines) {
		t := strings.TrimSpace(r.lines[i])
		om := orderedItemRe.FindStringSubmatch(t)
		if len(om) != 2 {
			break
		}
		r.out.WriteString("<li>" + renderInlineHTML(strings.TrimSpace(om[1]), r.relRoot) + "</li>\n")
		i++
	}
	r.out.WriteString("</ol>\n")
	return i
}

// renderParagraph renders the paragraph starting at lines[i].
func (r *markdownRenderer) renderParagraph(i int) int {
	var pLines []string
	for i < len(r.lines) {
		t := strings.TrimSpace(r.lines[i])
		if isParagraphBreak(t) {
			break
		}
		pLines = append(pLines, t)
		i++
	}
	pText := strings.Join(pLines, " ")
	open := "<p>"
	if strings.HasPrefix(pText, "Sources:") || strings.HasPrefix(pText, "**Sources:**") {
		open = `<p class="sources">`
	}
	r.out.WriteString(open + renderInlineHTML(pText, r.relRoot) + "</p>\n")
	return i
}

// isParagraphBreak reports whether a trimmed line ends the current paragraph.
func isParagraphBreak(t string) bool {
	return t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") ||
		strings.HasPrefix(t, ">") || strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") ||
		strings.HasPrefix(t, "|") || t == "---" || orderedItemRe.MatchString(t)
}

// renderFencedBlock renders the fenced code block starting at lines[i]
// (trimmed is the trimmed opening fence line) and returns the index of the
// first line after the block.
func renderFencedBlock(lines []string, i int, trimmed string, out *strings.Builder) int {
	fence := trimmed[:3]
	lang := strings.TrimSpace(trimmed[3:])
	var codeLines []string
	i++
	for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), fence) {
		codeLines = append(codeLines, lines[i])
		i++
	}
	if i < len(lines) {
		i++
	}
	code := strings.Join(codeLines, "\n")
	if strings.EqualFold(lang, "mermaid") {
		out.WriteString(`<div class="mermaid-wrap"><pre class="mermaid">` + html.EscapeString(code) + `</pre></div>` + "\n")
		return i
	}
	langLabel := lang
	if langLabel == "" {
		langLabel = "text"
	}
	out.WriteString(`<div class="code-block"><div class="code-head"><span>` +
		html.EscapeString(langLabel) +
		`</span><button type="button" class="copy-btn" data-copy>Copy</button></div>` +
		`<pre><code class="language-` + html.EscapeString(langLabel) + `">` +
		html.EscapeString(code) + `</code></pre></div>` + "\n")
	return i
}

func isTableSep(line string) bool {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "|") {
		return false
	}
	cleaned := strings.NewReplacer("|", "", "-", "", ":", "", " ", "").Replace(t)
	return cleaned == ""
}

func splitTableRow(line string) []string {
	t := strings.TrimSpace(line)
	t = strings.TrimPrefix(t, "|")
	t = strings.TrimSuffix(t, "|")
	// Protect escaped pipes \|
	t = strings.ReplaceAll(t, `\|`, "\x00")
	parts := strings.Split(t, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(strings.ReplaceAll(parts[i], "\x00", "|"))
	}
	return parts
}

func renderInlineHTML(raw string, relRoot string) string {
	// Stash inline code spans so bold/italic/links inside backticks aren't rewritten.
	var codes []string
	protected := inlineCodeRe.ReplaceAllStringFunc(raw, func(match string) string {
		inner := match[1 : len(match)-1]
		idx := len(codes)
		codes = append(codes, "<code>"+html.EscapeString(inner)+"</code>")
		return fmt.Sprintf("\x01CODE%d\x01", idx)
	})

	// Stash links
	var links []string
	protected = inlineLinkRe.ReplaceAllStringFunc(protected, func(match string) string {
		m := inlineLinkRe.FindStringSubmatch(match)
		if len(m) != 3 {
			return match
		}
		label := html.EscapeString(m[1])
		href := rewriteWikiHref(m[2], relRoot)
		idx := len(links)
		links = append(links, fmt.Sprintf(`<a href="%s">%s</a>`, html.EscapeString(href), label))
		return fmt.Sprintf("\x02LINK%d\x02", idx)
	})

	escaped := html.EscapeString(protected)
	escaped = inlineBoldRe.ReplaceAllString(escaped, "<strong>$1</strong>")
	escaped = inlineItalicRe.ReplaceAllString(escaped, "<em>$1</em>")

	for i, l := range links {
		escaped = strings.ReplaceAll(escaped, fmt.Sprintf("\x02LINK%d\x02", i), l)
	}
	for i, c := range codes {
		escaped = strings.ReplaceAll(escaped, fmt.Sprintf("\x01CODE%d\x01", i), c)
	}
	return escaped
}

func rewriteWikiHref(href string, relRoot string) string {
	h := strings.TrimSpace(href)
	if h == "" {
		return "#"
	}
	lower := strings.ToLower(h)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(h, "#") {
		return h
	}
	// Reject any other explicit URI scheme (e.g. javascript:, data:, vbscript:).
	if colon := strings.IndexByte(h, ':'); colon >= 0 {
		prefix := h[:colon]
		if !strings.ContainsAny(prefix, "/?#") {
			return "#"
		}
	}
	if h == "llms.txt" || h == "./llms.txt" || h == "../llms.txt" {
		return relRoot + "llms.txt"
	}
	if strings.HasSuffix(h, ".md") {
		return strings.TrimSuffix(h, ".md") + ".html"
	}
	if idx := strings.Index(h, ".md#"); idx >= 0 {
		return h[:idx] + ".html" + h[idx+3:]
	}
	return h
}
