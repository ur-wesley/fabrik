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
		key  int64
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

func parseCursorVersionKey(name string) (int64, error) {
	dashParts := strings.Split(name, "-")
	parts := strings.Split(dashParts[0], ".")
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
	var timeKey int64
	if len(dashParts) >= 5 {
		hh, hErr := strconv.Atoi(dashParts[1])
		mm, mErr := strconv.Atoi(dashParts[2])
		ss, sErr := strconv.Atoi(dashParts[3])
		if hErr == nil && mErr == nil && sErr == nil {
			timeKey = int64(hh)*10000 + int64(mm)*100 + int64(ss)
		}
	}
	dateKey := int64(year)*10000 + int64(month)*100 + int64(day)
	return dateKey*1_000_000 + timeKey, nil
}

// cursorStreamEnv supplies the Node compile-cache and invocation env vars that
// cursor-agent.ps1 sets when running node.exe + index.js directly on Windows.
func cursorStreamEnv(execName string, env []string) []string {
	if runtime.GOOS != "windows" || !strings.EqualFold(filepath.Base(execName), "node.exe") {
		return env
	}
	hasEnvKey := func(key string) bool {
		if strings.TrimSpace(os.Getenv(key)) != "" {
			return true
		}
		for _, entry := range env {
			if k, v, ok := strings.Cut(entry, "="); ok &&
				strings.EqualFold(strings.TrimSpace(k), key) && strings.TrimSpace(v) != "" {
				return true
			}
		}
		return false
	}
	out := env
	if !hasEnvKey("NODE_COMPILE_CACHE") {
		if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
			out = append(out, "NODE_COMPILE_CACHE="+filepath.Join(localAppData, "cursor-compile-cache"))
		}
	}
	if !hasEnvKey("CURSOR_INVOKED_AS") {
		out = append(out, "CURSOR_INVOKED_AS=cursor-agent.cmd")
	}
	return out
}

func isRegularFile(path string) bool {
	st, err := os.Stat(path)
	if err != nil {
		return false
	}
	return st.Mode().IsRegular()
}
