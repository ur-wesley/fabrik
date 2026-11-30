package wiki

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const maxDocCommentLen = 280

// goPackageDoc returns the package doc comment of the first non-test Go file in absDir that has one.
func goPackageDoc(absDir string) string {
	entries, err := os.ReadDir(absDir)
	if err != nil {
		return ""
	}
	var names []string
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		//nolint:gosec // G304: n is a ReadDir entry name (*.go, no dirs), joined to absDir.
		raw, err := os.ReadFile(filepath.Join(absDir, n))
		if err != nil {
			continue
		}
		lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
		for i, l := range lines {
			if !strings.HasPrefix(l, "package ") {
				continue
			}
			var block []string
			for j := i - 1; j >= 0; j-- {
				t := strings.TrimSpace(lines[j])
				if !strings.HasPrefix(t, "//") {
					break
				}
				block = append([]string{strings.TrimSpace(strings.TrimPrefix(t, "//"))}, block...)
			}
			if doc := firstParagraph(block); doc != "" {
				return doc
			}
			break
		}
	}
	return ""
}

// readmeParagraph returns the first prose paragraph of a README, skipping headings, badges, HTML and code.
func readmeParagraph(raw string) string {
	var para []string
	inCode := false
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") {
			inCode = !inCode
			continue
		}
		if inCode || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "![") ||
			strings.HasPrefix(t, "[![") || strings.HasPrefix(t, "<") {
			continue
		}
		if t == "" {
			if len(para) > 0 {
				break
			}
			continue
		}
		para = append(para, strings.TrimSpace(strings.TrimPrefix(t, ">")))
	}
	return truncateDoc(strings.Join(para, " "))
}

// firstParagraph joins comment lines up to the first blank line.
func firstParagraph(lines []string) string {
	var para []string
	for _, l := range lines {
		if l == "" {
			if len(para) > 0 {
				break
			}
			continue
		}
		para = append(para, l)
	}
	return truncateDoc(strings.Join(para, " "))
}

func truncateDoc(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > maxDocCommentLen {
		return s[:maxDocCommentLen-3] + "..."
	}
	return s
}
