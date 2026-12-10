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

// cursorAuthEnv bridges Grok Build auth tokens into the env cursor-agent
// actually reads: cursor-agent checks GROK_BUILD_API_KEY for API keys but
// only CURSOR_AUTH_TOKEN for bearer auth tokens.
func cursorAuthEnv(env []string) []string {
	envKeyMatches := func(a, b string) bool {
		if runtime.GOOS == "windows" {
			return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
		}
		return strings.TrimSpace(a) == strings.TrimSpace(b)
	}
	lookupIn := func(entries []string, key string) (string, bool) {
		for _, entry := range entries {
			if k, v, ok := strings.Cut(entry, "="); ok && envKeyMatches(k, key) {
				if strings.TrimSpace(v) != "" {
					return v, true
				}
				return "", true
			}
		}
		return "", false
	}
	hasNonEmpty := func(entries []string, key string) bool {
		if v, ok := lookupIn(entries, key); ok && strings.TrimSpace(v) != "" {
			return true
		}
		return false
	}
	if hasNonEmpty(env, "CURSOR_AUTH_TOKEN") || hasNonEmpty(os.Environ(), "CURSOR_AUTH_TOKEN") {
		return env
	}
	grokVal := ""
	if v, ok := lookupIn(env, "GROK_BUILD_AUTH_TOKEN"); ok && strings.TrimSpace(v) != "" {
		grokVal = v
	} else if v, ok := lookupIn(os.Environ(), "GROK_BUILD_AUTH_TOKEN"); ok && strings.TrimSpace(v) != "" {
		grokVal = v
	}
	if strings.TrimSpace(grokVal) == "" {
		return env
	}
	return append(env, "CURSOR_AUTH_TOKEN="+grokVal)
}

// cursorModelListArgs extracts ONLY global auth/endpoint flags from extraArgs
// and places them BEFORE subArgs (where Commander's root Et.opts() reads them).
func cursorModelListArgs(extraArgs []string, subArgs ...string) []string {
	valueFlags := map[string]bool{
		"--api-key":    true,
		"--auth-token": true,
		"--endpoint":   true,
		"-e":           true,
		"--header":     true,
		"-H":           true,
	}
	boolFlags := map[string]bool{
		"--insecure": true,
		"-k":         true,
	}
	var kept []string
	for i := 0; i < len(extraArgs); {
		arg := extraArgs[i]
		if base, _, ok := strings.Cut(arg, "="); ok && strings.HasPrefix(arg, "-") {
			if valueFlags[base] {
				kept = append(kept, arg)
			}
			i++
			continue
		}
		if valueFlags[arg] {
			if i+1 < len(extraArgs) {
				kept = append(kept, arg, extraArgs[i+1])
				i += 2
			} else {
				kept = append(kept, arg)
				i++
			}
			continue
		}
		if boolFlags[arg] {
			kept = append(kept, arg)
			i++
			continue
		}
		if strings.HasPrefix(arg, "-") {
			// Unknown/chat-only flag (e.g. --model, --sandbox, --mode):
			// skip its value too so it cannot shift into the models position.
			if i+1 < len(extraArgs) && !strings.HasPrefix(extraArgs[i+1], "-") {
				i += 2
			} else {
				i++
			}
			continue
		}
		// Bare positional in ExtraArgs: ignore so it cannot break `models`.
		i++
	}
	return append(kept, subArgs...)
}

// cursorStreamEnv supplies the Node compile-cache and invocation env vars that
// cursor-agent.ps1 sets when running node.exe + index.js directly on Windows.
func cursorStreamEnv(execName string, env []string) []string {
	env = cursorAuthEnv(env)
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
