package chatintent

import (
	"strings"
	"unicode"
)

// segment is one sentence-like part of the instruction text. asked records a
// question mark so punctuation survives splitting without deciding alone.
type segment struct {
	text  string
	asked bool
}

// turn is the normalized view of one user message. Quoted, fenced and inline
// code spans are kept apart so their words are never read as a request.
type turn struct {
	raw        string
	text       string
	quoted     []string
	exclusions []string
	fenced     bool
}

func newTurn(raw string) turn {
	text, quoted, fenced := stripQuoted(raw)
	return turn{
		raw:        raw,
		text:       collapseSpace(text),
		quoted:     quoted,
		fenced:     fenced,
		exclusions: scopeExclusions(raw),
	}
}

// stripQuoted blanks quoted, fenced and inline-code spans and returns them.
func stripQuoted(s string) (string, []string, bool) {
	var (
		out    strings.Builder
		quoted []string
		fenced bool
	)
	for i := 0; i < len(s); {
		if strings.HasPrefix(s[i:], "```") {
			if end := strings.Index(s[i+3:], "```"); end >= 0 {
				quoted = append(quoted, s[i+3:i+3+end])
				out.WriteString(blankSpan(s[i : i+3+end+3]))
				fenced = true
				i += 3 + end + 3
				continue
			}
			out.WriteString("```")
			i += 3
			continue
		}
		if s[i] == '`' || s[i] == '"' {
			if end := strings.IndexByte(s[i+1:], s[i]); end >= 0 {
				quoted = append(quoted, s[i+1:i+1+end])
				out.WriteString(blankSpan(s[i : i+1+end+1]))
				i += 1 + end + 1
				continue
			}
			out.WriteByte(s[i])
			i++
			continue
		}
		if s[i] == '\'' {
			if end, ok := closingApostrophe(s, i); ok {
				quoted = append(quoted, s[i+1:i+1+end])
				out.WriteString(blankSpan(s[i : i+1+end+1]))
				i += 1 + end + 1
				continue
			}
			out.WriteByte(s[i])
			i++
			continue
		}
		if open, close := typographicQuote(s[i:]); open != "" {
			start := i + len(open)
			if end := strings.Index(s[start:], close); end >= 0 {
				quoted = append(quoted, s[start:start+end])
				stop := start + end + len(close)
				out.WriteString(blankSpan(s[i:stop]))
				i = stop
				continue
			}
			out.WriteByte(s[i])
			i++
			continue
		}
		out.WriteByte(s[i])
		i++
	}
	return out.String(), quoted, fenced
}

// closingApostrophe finds a closing single quote that wraps a real quotation,
// so apostrophes in "don't" stay part of the word.
func closingApostrophe(s string, i int) (int, bool) {
	if i > 0 && isWordByte(s[i-1]) {
		return 0, false
	}
	end := strings.IndexByte(s[i+1:], '\'')
	if end <= 0 {
		return 0, false
	}
	after := i + 1 + end + 1
	if after < len(s) && isWordByte(s[after]) {
		return 0, false
	}
	return end, true
}

func typographicQuote(s string) (open, close string) {
	switch {
	case strings.HasPrefix(s, "“"):
		return "“", "”"
	case strings.HasPrefix(s, "„"):
		return "„", "“"
	case strings.HasPrefix(s, "«"):
		return "«", "»"
	}
	return "", ""
}

func blankSpan(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' {
			return '\n'
		}
		return ' '
	}, s)
}

func isWordByte(b byte) bool {
	return b >= '0' && b <= '9' ||
		b >= 'a' && b <= 'z' ||
		b >= 'A' && b <= 'Z' ||
		b >= 0x80
}

func collapseSpace(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.Join(strings.Fields(line), " ")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// segments splits the instruction text on sentence punctuation and newlines.
func (t turn) segments() []segment {
	var out []segment
	start := 0
	for i := 0; i < len(t.text); i++ {
		switch t.text[i] {
		case '.', '!', ';', '\n', '?':
			text := strings.TrimSpace(t.text[start:i])
			if text != "" {
				out = append(out, segment{text: text, asked: t.text[i] == '?'})
			}
			start = i + 1
		}
	}
	if text := strings.TrimSpace(t.text[start:]); text != "" {
		out = append(out, segment{text: text})
	}
	return out
}

// words lowercases text into alphanumeric tokens. Apostrophes stay inside a
// word so negation like "don't" survives.
func words(s string) []string {
	var (
		out []string
		cur []rune
	)
	flush := func() {
		if len(cur) > 0 {
			out = append(out, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	for _, r := range s {
		switch {
		case r == '’':
			cur = append(cur, '\'')
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '_', r == '\'':
			cur = append(cur, r)
		default:
			flush()
		}
	}
	flush()
	return out
}
