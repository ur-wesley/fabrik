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

// RenderMarkdownHTML converts Wiki Markdown (without frontmatter) into semantic HTML
// with GitBook heading anchors, tables, code copy buttons, and <pre class="mermaid"> blocks.
func RenderMarkdownHTML(md string, relRoot string) string {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var out strings.Builder
	seenAnchors := map[string]int{}

	i := 0
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		if trimmed == "" {
			i++
			continue
		}

		// Fenced code blocks
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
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
			} else {
				langLabel := lang
				if langLabel == "" {
					langLabel = "text"
				}
				out.WriteString(`<div class="code-block"><div class="code-head"><span>` + html.EscapeString(langLabel) + `</span><button type="button" class="copy-btn" data-copy>Copy</button></div><pre><code class="language-` + html.EscapeString(langLabel) + `">` + html.EscapeString(code) + `</code></pre></div>` + "\n")
			}
			continue
		}

		// Horizontal rule
		if trimmed == "---" || trimmed == "***" {
			out.WriteString("<hr />\n")
			i++
			continue
		}

		// Headings
		if m := headingLineRe.FindStringSubmatch(line); len(m) == 3 {
			level := len(m[1])
			title := strings.TrimSpace(strings.TrimRight(m[2], "#"))
			anchor := anchorKeepRe.ReplaceAllString(strings.ToLower(title), "")
			anchor = strings.ReplaceAll(strings.TrimSpace(anchor), " ", "-")
			if anchor == "" {
				anchor = "section"
			}
			seenAnchors[anchor]++
			if seenAnchors[anchor] > 1 {
				anchor = fmt.Sprintf("%s-%d", anchor, seenAnchors[anchor])
			}
			out.WriteString(fmt.Sprintf(`<h%d id="%s"><a class="h-anchor" href="#%s">#</a>%s</h%d>`+"\n",
				level, html.EscapeString(anchor), html.EscapeString(anchor), renderInlineHTML(title, relRoot), level))
			i++
			continue
		}

		// Blockquote
		if strings.HasPrefix(trimmed, ">") {
			var qLines []string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
				qLines = append(qLines, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), ">")))
				i++
			}
			out.WriteString("<blockquote><p>" + renderInlineHTML(strings.Join(qLines, " "), relRoot) + "</p></blockquote>\n")
			continue
		}

		// GFM Table
		if strings.HasPrefix(trimmed, "|") && i+1 < len(lines) && isTableSep(lines[i+1]) {
			headers := splitTableRow(trimmed)
			i += 2
			out.WriteString(`<div class="table-wrap"><table><thead><tr>`)
			for _, h := range headers {
				out.WriteString("<th>" + renderInlineHTML(h, relRoot) + "</th>")
			}
			out.WriteString("</tr></thead><tbody>")
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
				cells := splitTableRow(strings.TrimSpace(lines[i]))
				out.WriteString("<tr>")
				for cIdx := range headers {
					val := ""
					if cIdx < len(cells) {
						val = cells[cIdx]
					}
					out.WriteString("<td>" + renderInlineHTML(val, relRoot) + "</td>")
				}
				out.WriteString("</tr>")
				i++
			}
			out.WriteString("</tbody></table></div>\n")
			continue
		}

		// Unordered list
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
			out.WriteString("<ul>\n")
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if !strings.HasPrefix(t, "- ") && !strings.HasPrefix(t, "* ") {
					break
				}
				out.WriteString("<li>" + renderInlineHTML(strings.TrimSpace(t[2:]), relRoot) + "</li>\n")
				i++
			}
			out.WriteString("</ul>\n")
			continue
		}

		// Ordered list
		if m := orderedItemRe.FindStringSubmatch(trimmed); len(m) == 2 {
			out.WriteString("<ol>\n")
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				om := orderedItemRe.FindStringSubmatch(t)
				if len(om) != 2 {
					break
				}
				out.WriteString("<li>" + renderInlineHTML(strings.TrimSpace(om[1]), relRoot) + "</li>\n")
				i++
			}
			out.WriteString("</ol>\n")
			continue
		}

		// Paragraph
		var pLines []string
		for i < len(lines) {
			t := strings.TrimSpace(lines[i])
			if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") ||
				strings.HasPrefix(t, ">") || strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") ||
				strings.HasPrefix(t, "|") || t == "---" || orderedItemRe.MatchString(t) {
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
		out.WriteString(open + renderInlineHTML(pText, relRoot) + "</p>\n")
	}

	return out.String()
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
	if strings.HasPrefix(h, "http://") || strings.HasPrefix(h, "https://") || strings.HasPrefix(h, "#") {
		return h
	}
	if h == "llms.txt" || h == "./llms.txt" {
		return relRoot + "llms.txt"
	}
	if h == "../llms.txt" {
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
