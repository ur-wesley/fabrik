package gitdiff

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

func synthesizeUntrackedPatch(relPath string, data []byte) (patch string, adds int, binary bool) {
	slashPath := filepath.ToSlash(strings.TrimPrefix(relPath, "./"))
	var b strings.Builder
	b.WriteString("diff --git a/" + slashPath + " b/" + slashPath + "\n")
	b.WriteString("new file mode 100644\n")
	if bytes.IndexByte(data, 0) >= 0 {
		b.WriteString("Binary files /dev/null and b/" + slashPath + " differ\n")
		return b.String(), 0, true
	}
	b.WriteString("--- /dev/null\n")
	b.WriteString("+++ b/" + slashPath + "\n")
	content := string(data)
	if content == "" {
		return b.String(), 0, false
	}
	trimmed := strings.TrimSuffix(content, "\n")
	lines := strings.Split(trimmed, "\n")
	if len(lines) == 1 {
		b.WriteString("@@ -0,0 +1 @@\n")
	} else {
		fmt.Fprintf(&b, "@@ -0,0 +1,%d @@\n", len(lines))
	}
	for _, line := range lines {
		b.WriteByte('+')
		b.WriteString(strings.TrimSuffix(line, "\r"))
		b.WriteByte('\n')
	}
	if !strings.HasSuffix(content, "\n") {
		b.WriteString("\\ No newline at end of file\n")
	}
	return b.String(), len(lines), false
}

// parseGitNumstat maps path -> {additions, deletions} and reports which paths
// git rendered as binary ("-\t-\t<path>"), so binary detection is O(1) per file
// instead of scanning the whole diff text.
func parseGitNumstat(raw string) (map[string][2]int, map[string]bool) {
	out := map[string][2]int{}
	binary := map[string]bool{}
	for _, line := range strings.Split(raw, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) < 3 {
			continue
		}
		path := strings.TrimSpace(parts[2])
		if strings.Contains(path, " => ") {
			idx := strings.LastIndex(path, " => ")
			path = strings.TrimSpace(strings.TrimSuffix(path[idx+4:], "}"))
		}
		if strings.TrimSpace(parts[0]) == "-" && strings.TrimSpace(parts[1]) == "-" {
			binary[path] = true
			out[path] = [2]int{0, 0}
			continue
		}
		adds, addsErr := strconv.Atoi(parts[0])
		if addsErr != nil {
			adds = 0
		}
		dels, delsErr := strconv.Atoi(parts[1])
		if delsErr != nil {
			dels = 0
		}
		out[path] = [2]int{adds, dels}
	}
	return out, binary
}

// markBinaryFiles flags numstat-reported binary paths on the parsed file list.
func markBinaryFiles(files []FileStat, binary map[string]bool) {
	if len(binary) == 0 {
		return
	}
	for i := range files {
		if binary[files[i].Path] {
			files[i].Binary = true
		}
	}
}

func parseGitNameStatus(raw string, numstat map[string][2]int, staged bool) []FileStat {
	var files []FileStat
	for _, line := range strings.Split(raw, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			continue
		}
		code := strings.TrimSpace(parts[0])
		status := "M"
		oldPath := ""
		path := strings.TrimSpace(parts[1])
		switch {
		case strings.HasPrefix(code, "A"):
			status = "A"
		case strings.HasPrefix(code, "D"):
			status = "D"
		case strings.HasPrefix(code, "R") && len(parts) >= 3:
			status = "R"
			oldPath = strings.TrimSpace(parts[1])
			path = strings.TrimSpace(parts[2])
		case strings.HasPrefix(code, "C") && len(parts) >= 3:
			status = "A"
			oldPath = strings.TrimSpace(parts[1])
			path = strings.TrimSpace(parts[2])
		}
		counts := numstat[path]
		files = append(files, FileStat{
			Path:      path,
			OldPath:   oldPath,
			Status:    status,
			Staged:    staged,
			Additions: counts[0],
			Deletions: counts[1],
		})
	}
	return files
}
