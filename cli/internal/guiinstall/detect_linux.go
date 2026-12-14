//go:build linux

package guiinstall

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func platformCandidates() []string {
	var out []string
	if p, err := exec.LookPath("fabrik-gui"); err == nil && strings.TrimSpace(p) != "" {
		out = append(out, p)
	}
	out = append(out, "/usr/local/bin/fabrik-gui", "/usr/bin/fabrik-gui")
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		out = append(out, filepath.Join(home, ".local", "bin", "fabrik-gui"))
		out = append(out, desktopExec(filepath.Join(home, ".local", "share", "applications", "fabrik-gui.desktop")))
	}
	out = append(out, desktopExec("/usr/share/applications/fabrik-gui.desktop"))
	return dedupeStrings(out)
}

func desktopExec(path string) string {
	//nolint:gosec // G304: fixed desktop entry paths owned by the user/system.
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return ""
	}
	defer func() {
		_ = f.Close() //nolint:errcheck // read-only desktop file.
	}()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "Exec=") {
			continue
		}
		return parseDesktopExec(strings.TrimSpace(strings.TrimPrefix(line, "Exec=")))
	}
	return ""
}

func parseDesktopExec(execLine string) string {
	execLine = strings.TrimSpace(execLine)
	if execLine == "" {
		return ""
	}
	if execLine[0] == '"' {
		rest := execLine[1:]
		if i := strings.IndexByte(rest, '"'); i >= 0 {
			return strings.TrimSpace(rest[:i])
		}
		return strings.TrimSpace(rest)
	}
	fields := strings.Fields(execLine)
	for _, f := range fields {
		if strings.Contains(f, "=") {
			continue // env assignment prefix
		}
		if strings.HasPrefix(f, "%") {
			continue // field code
		}
		return strings.Trim(f, `"'`)
	}
	return ""
}
