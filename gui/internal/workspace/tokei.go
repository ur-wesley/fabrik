package workspace

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	tokeiMaxFileBytes  int64 = 2 << 20
	tokeiMaxTotalBytes int64 = 64 << 20
	tokeiMaxFiles      int   = 20000
)

type tokeiSyntax struct {
	lineComments      []string
	blockComments     [][2]string
	multiLineQuotes   []string
	nestedBlock       bool
	doubleQuoteString bool
	singleQuoteString bool
}

var (
	tokeiCStyle = tokeiSyntax{
		lineComments:      []string{"//"},
		blockComments:     [][2]string{{"/*", "*/"}},
		doubleQuoteString: true,
	}
	tokeiScriptCStyle = tokeiSyntax{
		lineComments:      []string{"//"},
		blockComments:     [][2]string{{"/*", "*/"}},
		multiLineQuotes:   []string{"`"},
		doubleQuoteString: true,
		singleQuoteString: true,
	}
	tokeiGoStyle = tokeiSyntax{
		lineComments:      []string{"//"},
		blockComments:     [][2]string{{"/*", "*/"}},
		multiLineQuotes:   []string{"`"},
		doubleQuoteString: true,
	}
	tokeiNestedCStyle = tokeiSyntax{
		lineComments:      []string{"//"},
		blockComments:     [][2]string{{"/*", "*/"}},
		nestedBlock:       true,
		doubleQuoteString: true,
	}
	tokeiHashStyle = tokeiSyntax{
		lineComments:      []string{"#"},
		doubleQuoteString: true,
		singleQuoteString: true,
	}
	tokeiSFCStyle = tokeiSyntax{
		lineComments:      []string{"//"},
		blockComments:     [][2]string{{"<!--", "-->"}, {"/*", "*/"}},
		multiLineQuotes:   []string{"`"},
		doubleQuoteString: true,
		singleQuoteString: true,
	}
	tokeiMarkupStyle = tokeiSyntax{
		blockComments:     [][2]string{{"<!--", "-->"}},
		doubleQuoteString: true,
		singleQuoteString: true,
	}
	tokeiProseStyle = tokeiSyntax{
		blockComments: [][2]string{{"<!--", "-->"}},
	}
)

var tokeiSyntaxByLang = map[string]tokeiSyntax{
	"Go":         tokeiGoStyle,
	"TypeScript": tokeiScriptCStyle,
	"JavaScript": tokeiScriptCStyle,
	"Rust":       tokeiNestedCStyle,
	"Kotlin":     tokeiNestedCStyle,
	"Swift":      tokeiNestedCStyle,
	"C":          tokeiCStyle,
	"C++":        tokeiCStyle,
	"Java":       tokeiCStyle,
	"C#":         tokeiCStyle,
	"SCSS": {
		lineComments:      []string{"//"},
		blockComments:     [][2]string{{"/*", "*/"}},
		doubleQuoteString: true,
		singleQuoteString: true,
	},
	"CSS": {
		blockComments:     [][2]string{{"/*", "*/"}},
		doubleQuoteString: true,
		singleQuoteString: true,
	},
	"Python": {
		lineComments:      []string{"#"},
		multiLineQuotes:   []string{`"""`, `'''`},
		doubleQuoteString: true,
		singleQuoteString: true,
	},
	"Ruby": {
		lineComments:      []string{"#"},
		blockComments:     [][2]string{{"=begin", "=end"}},
		doubleQuoteString: true,
		singleQuoteString: true,
	},
	"PHP": {
		lineComments:      []string{"//", "#"},
		blockComments:     [][2]string{{"/*", "*/"}},
		doubleQuoteString: true,
		singleQuoteString: true,
	},
	"PowerShell": {
		lineComments:      []string{"#"},
		blockComments:     [][2]string{{"<#", "#>"}},
		doubleQuoteString: true,
		singleQuoteString: true,
	},
	"SQL": {
		lineComments:      []string{"--"},
		blockComments:     [][2]string{{"/*", "*/"}},
		doubleQuoteString: true,
		singleQuoteString: true,
	},
	"Batchfile": {
		lineComments:      []string{"::"},
		doubleQuoteString: true,
	},
	"Shell":      tokeiHashStyle,
	"YAML":       tokeiHashStyle,
	"TOML":       tokeiHashStyle,
	"Dockerfile": tokeiHashStyle,
	"Makefile":   tokeiHashStyle,
	"Svelte":     tokeiSFCStyle,
	"Vue":        tokeiSFCStyle,
	"HTML":       tokeiMarkupStyle,
	"XML":        tokeiMarkupStyle,
	"JSON":       tokeiCStyle,
	"Markdown":   tokeiProseStyle,
	"Text":       {},
}

func loadTokeiIgnore(root string) []string {
	raw, err := os.ReadFile(filepath.Join(root, ".tokeignore"))
	if err != nil {
		return nil
	}
	var patterns []string
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "!") {
			continue
		}
		patterns = append(patterns, strings.TrimPrefix(trimmed, "/"))
	}
	return patterns
}

func matchesTokeiIgnore(patterns []string, relSlash string) bool {
	for _, p := range patterns {
		if matchGitAttrPattern(p, relSlash) {
			return true
		}
	}
	return false
}

func isASCIIWhitespaceOnly(line []byte) bool {
	for _, b := range line {
		if b != ' ' && b != '\t' && b != '\r' {
			return false
		}
	}
	return true
}

func consumeSingleLineString(line []byte, start int, quote byte) int {
	i := start + 1
	for i < len(line) {
		if line[i] == '\\' {
			i += 2
			continue
		}
		if line[i] == quote {
			return i + 1
		}
		i++
	}
	return len(line)
}

func hasStringPrefix(b []byte, prefix string) bool {
	return len(b) >= len(prefix) && string(b[:len(prefix)]) == prefix
}

func consumeMultiQuote(line []byte, i int, quote string, canEscape bool) (int, bool) {
	for i < len(line) {
		if canEscape && line[i] == '\\' {
			i += 2
			continue
		}
		if hasStringPrefix(line[i:], quote) {
			return i + len(quote), true
		}
		i++
	}
	return len(line), false
}

func matchPrefix(line []byte, i int, prefixes []string) string {
	for _, p := range prefixes {
		if hasStringPrefix(line[i:], p) {
			return p
		}
	}
	return ""
}

func matchBlockOpen(line []byte, i int, blocks [][2]string) ([2]string, bool) {
	for _, pair := range blocks {
		if hasStringPrefix(line[i:], pair[0]) {
			return pair, true
		}
	}
	return [2]string{}, false
}

// countTokeiContent classifies physical lines into Lines, Code, Comments, and Blanks
// using Tokei semantics (mixed code+comment lines count as Code; blank lines count as Blanks).
func countTokeiContent(data []byte, language string) (lines, code, comments, blanks int) {
	if len(data) == 0 {
		return 0, 0, 0, 0
	}
	syntax := tokeiSyntaxByLang[language]
	canEscapeMulti := language != "Go"

	var blockStack [][2]string
	inMultiQuote := ""

	pos := 0
	for pos < len(data) {
		nl := bytes.IndexByte(data[pos:], '\n')
		var line []byte
		if nl >= 0 {
			line = data[pos : pos+nl]
			pos += nl + 1
		} else {
			line = data[pos:]
			pos = len(data)
		}
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}

		lines++
		if isASCIIWhitespaceOnly(line) && inMultiQuote == "" {
			blanks++
			continue
		}

		hasCode := false
		hasComment := false
		i := 0
		for i < len(line) {
			if inMultiQuote != "" {
				hasCode = true
				next, closed := consumeMultiQuote(line, i, inMultiQuote, canEscapeMulti)
				i = next
				if closed {
					inMultiQuote = ""
				}
				continue
			}

			if len(blockStack) > 0 {
				hasComment = true
				top := blockStack[len(blockStack)-1]
				if syntax.nestedBlock && hasStringPrefix(line[i:], top[0]) {
					blockStack = append(blockStack, top)
					i += len(top[0])
					continue
				}
				if hasStringPrefix(line[i:], top[1]) {
					blockStack = blockStack[:len(blockStack)-1]
					i += len(top[1])
					continue
				}
				i++
				continue
			}

			if line[i] == ' ' || line[i] == '\t' {
				i++
				continue
			}

			if lc := matchPrefix(line, i, syntax.lineComments); lc != "" {
				hasComment = true
				break
			}

			if pair, ok := matchBlockOpen(line, i, syntax.blockComments); ok {
				hasComment = true
				blockStack = append(blockStack, pair)
				i += len(pair[0])
				continue
			}

			if mq := matchPrefix(line, i, syntax.multiLineQuotes); mq != "" {
				hasCode = true
				inMultiQuote = mq
				i += len(mq)
				continue
			}

			if syntax.doubleQuoteString && line[i] == '"' {
				hasCode = true
				i = consumeSingleLineString(line, i, '"')
				continue
			}
			if syntax.singleQuoteString && line[i] == '\'' {
				hasCode = true
				i = consumeSingleLineString(line, i, '\'')
				continue
			}

			hasCode = true
			i++
		}

		if hasCode {
			code++
		} else if hasComment {
			comments++
		} else {
			blanks++
		}
	}
	return lines, code, comments, blanks
}

func countTokeiBytes(data []byte, language string) (lines, code, comments, blanks int, ok bool) {
	if len(data) == 0 || int64(len(data)) > tokeiMaxFileBytes {
		return 0, 0, 0, 0, false
	}
	sampleLen := len(data)
	if sampleLen > linguistHeaderPeekBytes {
		sampleLen = linguistHeaderPeekBytes
	}
	if bytes.IndexByte(data[:sampleLen], 0) >= 0 {
		return 0, 0, 0, 0, false
	}
	lines, code, comments, blanks = countTokeiContent(data, language)
	return lines, code, comments, blanks, true
}

func countTokeiFile(fullPath, language string, size int64) (lines, code, comments, blanks int, ok bool) {
	if size <= 0 || size > tokeiMaxFileBytes {
		return 0, 0, 0, 0, false
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return 0, 0, 0, 0, false
	}
	return countTokeiBytes(data, language)
}

func buildTokeiStats(acc map[string]*ProjectLocStat) ([]ProjectLocStat, ProjectLocSummary) {
	if len(acc) == 0 {
		return []ProjectLocStat{}, ProjectLocSummary{}
	}
	var total ProjectLocSummary
	out := make([]ProjectLocStat, 0, len(acc))
	for _, entry := range acc {
		total.Files += entry.Files
		total.Lines += entry.Lines
		total.Code += entry.Code
		total.Comments += entry.Comments
		total.Blanks += entry.Blanks
		out = append(out, *entry)
	}

	denom := total.Code
	useLinesFallback := denom <= 0
	if useLinesFallback {
		denom = total.Lines
	}
	for i := range out {
		if denom > 0 {
			num := out[i].Code
			if useLinesFallback {
				num = out[i].Lines
			}
			out[i].Percent = float64(num) * 100.0 / float64(denom)
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Code != out[j].Code {
			return out[i].Code > out[j].Code
		}
		if out[i].Lines != out[j].Lines {
			return out[i].Lines > out[j].Lines
		}
		if out[i].Files != out[j].Files {
			return out[i].Files > out[j].Files
		}
		return out[i].Language < out[j].Language
	})

	return out, total
}
