package rtk

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

// MergeEnv overlays extra (KEY=VAL) onto base without duplicating keys
// (case-insensitively on Windows so Path vs PATH does not collide).
func MergeEnv(base, extra []string) []string {
	return iexec.MergeEnv(base, extra)
}

// PrependPathEnv returns an updated env slice with dir prepended to PATH
// (case-insensitively matching existing Path/PATH) and RTK_BIN set when rtkBin is non-empty.
func PrependPathEnv(base []string, rtkBin string) []string {
	rtkBin = strings.TrimSpace(rtkBin)
	if rtkBin == "" {
		return append([]string(nil), base...)
	}
	dir := filepath.Clean(filepath.Dir(rtkBin))
	pathKey := "PATH"
	curPath := ""
	for _, entry := range base {
		k, v, ok := strings.Cut(entry, "=")
		if ok && strings.EqualFold(k, "PATH") {
			pathKey = k
			curPath = v
			break
		}
	}
	nextPath := prependDirToPath(curPath, dir)
	return iexec.MergeEnv(base, []string{
		pathKey + "=" + nextPath,
		"RTK_BIN=" + filepath.Clean(rtkBin),
	})
}

func prependDirToPath(curPath, dir string) string {
	if dir == "" {
		return curPath
	}
	sep := string(os.PathListSeparator)
	parts := strings.Split(curPath, sep)
	for _, p := range parts {
		if strings.TrimSpace(p) == "" {
			continue
		}
		clean := filepath.Clean(p)
		if runtime.GOOS == "windows" {
			if strings.EqualFold(clean, dir) {
				return curPath
			}
		} else if clean == dir {
			return curPath
		}
	}
	if strings.TrimSpace(curPath) == "" {
		return dir
	}
	return dir + sep + curPath
}
