package repopath

import (
	"strconv"
	"strings"
)

// SplitFileRef extracts path, 1-based line, and 1-based column from refs like "a/b.go:42:10" or "@README.md:5".
func SplitFileRef(fileRef string) (path string, line, col int) {
	raw := strings.TrimSpace(fileRef)
	raw = strings.TrimPrefix(raw, "@")
	parts := strings.Split(raw, ":")
	if len(parts) >= 2 && isDigits(parts[len(parts)-1]) {
		if p, l, c, ok := splitLineCol(parts); ok {
			return p, l, c
		}
		if v, err := strconv.Atoi(parts[len(parts)-1]); err == nil {
			line = v
		}
		path = strings.Join(parts[:len(parts)-1], ":")
		return path, line, col
	}
	return raw, 0, 0
}

// splitLineCol parses a trailing ":line:col" suffix; ok is false unless
// both trailing parts are present and numeric.
func splitLineCol(parts []string) (path string, line, col int, ok bool) {
	if len(parts) < 3 || !isDigits(parts[len(parts)-2]) {
		return "", 0, 0, false
	}
	path = strings.Join(parts[:len(parts)-2], ":")
	if v, err := strconv.Atoi(parts[len(parts)-2]); err == nil {
		line = v
	}
	if v, err := strconv.Atoi(parts[len(parts)-1]); err == nil {
		col = v
	}
	return path, line, col, true
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}
