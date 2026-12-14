package tmpl

import "strings"

// ParseFrontmatter splits a markdown body into its YAML frontmatter name and
// description plus the remaining body.
//
// Line endings are normalized to LF before scanning. A body without a leading
// `---` line, or without a closing `---` line, returns empty name/desc and the
// untouched body. Keys match case-insensitively; single-line values lose
// surrounding quotes. Block scalars (`>`, `>-`, `>+`, `|`, `|-`, `|+`) are
// folded or literal-joined, so the indicator itself is never returned as a
// value, and continuation lines (including ones containing `:`, such as
// `USE WHEN: /cmd`) stay part of that value instead of becoming new keys.
//
// fallbackName is accepted for caller symmetry; callers apply their own
// default when name comes back empty.
func ParseFrontmatter(body, fallbackName string) (name, desc, rest string) {
	norm := strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return "", "", body
	}
	lines := strings.Split(norm, "\n")
	closeAt := closingDelimiter(lines)
	if closeAt < 0 {
		return "", "", body
	}
	for i := 1; i < closeAt; i++ {
		key, val, ok := strings.Cut(lines[i], ":")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "name":
			name, i = frontmatterValue(lines, val, i, closeAt)
		case "description":
			desc, i = frontmatterValue(lines, val, i, closeAt)
		}
	}
	if closeAt+1 < len(lines) {
		rest = strings.Join(lines[closeAt+1:], "\n")
	}
	return name, desc, rest
}

// closingDelimiter returns the index of the frontmatter closing `---` line, or
// -1 when the block is unterminated.
func closingDelimiter(lines []string) int {
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return i
		}
	}
	return -1
}

// frontmatterValue resolves the value starting at lines[i] and reports the
// index of its last consumed line. Block scalars swallow indented follow-up
// lines (blank lines inside the block included).
func frontmatterValue(lines []string, val string, i, closeAt int) (string, int) {
	scalar := strings.TrimSpace(strings.Trim(val, `"'`))
	folded, block := blockScalarStyle(scalar)
	if !block {
		return sanitizeScalar(scalar), i
	}
	var collected []string
	j := i + 1
	for ; j < closeAt; j++ {
		line := lines[j]
		if strings.TrimSpace(line) == "" {
			collected = append(collected, "")
			continue
		}
		if !indented(line) {
			break
		}
		collected = append(collected, line)
	}
	return sanitizeScalar(joinBlockScalar(collected, folded)), j - 1
}

// sanitizeScalar drops a value that is nothing but a YAML block indicator, so a
// bare ">" or "|" never surfaces as a name or description.
func sanitizeScalar(s string) string {
	if _, block := blockScalarStyle(s); block {
		return ""
	}
	return s
}

// blockScalarStyle reports whether val is a YAML block scalar indicator and
// whether it folds lines onto one space-separated line.
func blockScalarStyle(val string) (folded, ok bool) {
	switch val {
	case ">", ">-", ">+":
		return true, true
	case "|", "|-", "|+":
		return false, true
	}
	return false, false
}

// indented reports whether line starts with a space or tab.
func indented(line string) bool {
	return strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
}

// joinBlockScalar strips the block's common indentation and joins the content.
// Folded blocks collapse onto single spaces; literal blocks keep newlines.
func joinBlockScalar(lines []string, folded bool) string {
	indent := commonIndent(lines)
	var parts []string
	for _, line := range lines {
		if len(line) >= indent {
			line = line[indent:]
		}
		parts = append(parts, strings.TrimSpace(line))
	}
	for len(parts) > 0 && parts[0] == "" {
		parts = parts[1:]
	}
	for len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	if !folded {
		return strings.TrimSpace(strings.Join(parts, "\n"))
	}
	kept := parts[:0]
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, " ")
}

// commonIndent returns the smallest leading-whitespace width across non-blank
// lines.
func commonIndent(lines []string) int {
	min := -1
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		width := len(line) - len(strings.TrimLeft(line, " \t"))
		if min < 0 || width < min {
			min = width
		}
	}
	if min < 0 {
		return 0
	}
	return min
}
