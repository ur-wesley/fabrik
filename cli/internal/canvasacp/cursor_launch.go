package canvasacp

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	execpkg "github.com/ur-wesley/fabrik/cli/internal/exec"
)

var cursorVersionDirRe = regexp.MustCompile(`^\d{4}\.\d{1,2}\.\d{1,2}(-\d{2}-\d{2}-\d{2})?-[a-f0-9]+$`)

// cursorStreamExec avoids cursor-agent.cmd on Windows, which re-parses %* and can
// drop flags after a quoted -p prompt. Returns node.exe + index.js when found.
func cursorStreamExec(runner execpkg.Runner, bin string) (name string, prefix []string) {
	if runtime.GOOS != "windows" {
		return bin, nil
	}
	if _, ok := runner.(execpkg.OSRunner); !ok {
		return bin, nil
	}
	nodeExe, indexJS, ok := resolveCursorAgentNode(bin)
	if !ok {
		return bin, nil
	}
	return nodeExe, []string{indexJS}
}

func resolveCursorAgentNode(bin string) (nodeExe, indexJS string, ok bool) {
	path := strings.TrimSpace(bin)
	if path == "" {
		return "", "", false
	}
	if !filepath.IsAbs(path) {
		if lp, err := exec.LookPath(path); err == nil {
			path = lp
		}
	}
	scriptDir := filepath.Dir(path)
	return cursorAgentFromInstallDir(scriptDir)
}

func cursorAgentFromInstallDir(scriptDir string) (nodeExe, indexJS string, ok bool) {
	localNode := filepath.Join(scriptDir, "node.exe")
	localIndex := filepath.Join(scriptDir, "index.js")
	if isRegularFile(localNode) && isRegularFile(localIndex) {
		return localNode, localIndex, true
	}
	versionsDir := filepath.Join(scriptDir, "versions")
	entries, err := os.ReadDir(versionsDir)
	if err != nil {
		return "", "", false
	}
	type pick struct {
		name string
		key  int
	}
	var best pick
	for _, e := range entries {
		if !e.IsDir() || !cursorVersionDirRe.MatchString(e.Name()) {
			continue
		}
		key, err := parseCursorVersionKey(e.Name())
		if err != nil {
			continue
		}
		verDir := filepath.Join(versionsDir, e.Name())
		node := filepath.Join(verDir, "node.exe")
		index := filepath.Join(verDir, "index.js")
		if !isRegularFile(node) || !isRegularFile(index) {
			continue
		}
		if key >= best.key {
			best = pick{key: key, name: verDir}
		}
	}
	if best.name == "" {
		return "", "", false
	}
	nodeExe = filepath.Join(best.name, "node.exe")
	indexJS = filepath.Join(best.name, "index.js")
	return nodeExe, indexJS, true
}

func parseCursorVersionKey(name string) (int, error) {
	datePart := strings.SplitN(name, "-", 2)[0]
	parts := strings.Split(datePart, ".")
	if len(parts) != 3 {
		return 0, strconv.ErrSyntax
	}
	year, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, err
	}
	month, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, err
	}
	day, err := strconv.Atoi(parts[2])
	if err != nil {
		return 0, err
	}
	return year*10000 + month*100 + day, nil
}

func isRegularFile(path string) bool {
	st, err := os.Stat(path)
	if err != nil {
		return false
	}
	return st.Mode().IsRegular()
}
