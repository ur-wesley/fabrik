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
		if len(parts) >= 3 && isDigits(parts[len(parts)-2]) {
			line, _ = strconv.Atoi(parts[len(parts)-2])
			col, _ = strconv.Atoi(parts[len(parts)-1])
			path = strings.Join(parts[:len(parts)-2], ":")
			return path, line, col
		}
		line, _ = strconv.Atoi(parts[len(parts)-1])
		path = strings.Join(parts[:len(parts)-1], ":")
		return path, line, col
	}
	return raw, 0, 0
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
