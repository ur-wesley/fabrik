// Package dshpatch edits DeepSeek Harness profile patches
// (cordis.patch.yml) while preserving every entry Fabrik does not own.
//
// DSH applies each profile patch as one patch layer over the bundle entry
// lists. Fabrik therefore writes its runtime wiring as marker-delimited
// managed blocks. The markers are YAML comments, so they never affect patch
// parsing; re-running `fabrik init` replaces only the text between them.
package dshpatch

import (
	"os"
	"path/filepath"
	"strings"
)

// Managed block keys.
const (
	// MCPKey mounts the Fabrik MCP server.
	MCPKey = "fabrik-mcp"
	// PresetsKey declares the Fabrik agent-preset roster.
	PresetsKey = "fabrik-presets"
)

// Home resolves the DSH home: $DSH_HOME, else ~/.dsh.
func Home() (string, error) {
	if v := strings.TrimSpace(os.Getenv("DSH_HOME")); v != "" {
		return v, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".dsh"), nil
}

// Profiles lists installed DSH profiles: subdirectories of
// <dshHome>/profiles containing the package.json harness manifest.
func Profiles(dshHome string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(dshHome, "profiles"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "node_modules" {
			continue
		}
		dir := filepath.Join(dshHome, "profiles", e.Name())
		if _, err := os.Stat(filepath.Join(dir, "package.json")); err != nil {
			continue
		}
		out = append(out, dir)
	}
	return out, nil
}

// ManagedBlock wraps body in the marker pair that identifies one Fabrik block.
func ManagedBlock(key, body string) string {
	return startMarker(key) + "\n# Managed by `fabrik init --apps deepseek`. Do not edit between the markers.\n" +
		strings.TrimRight(body, "\n") + "\n" + endMarker(key)
}

// Upsert replaces the managed block for key, or appends it when absent. An
// empty root array literal is replaced, because "[]" followed by a patch row
// is invalid YAML.
func Upsert(content, key, body string) string {
	crlf := strings.Contains(content, "\r\n")
	lf := strings.ReplaceAll(content, "\r\n", "\n")
	block := strings.ReplaceAll(ManagedBlock(key, body), "\r\n", "\n")

	lines := strings.Split(lf, "\n")
	start, end := findBlock(lines, key)
	if start >= 0 {
		if end < start {
			end = len(lines) - 1
		}
		out := make([]string, 0, len(lines)-(end-start+1)+strings.Count(block, "\n")+1)
		out = append(out, lines[:start]...)
		out = append(out, strings.Split(block, "\n")...)
		out = append(out, lines[end+1:]...)
		return finish(out, crlf)
	}

	if idx := lastContentLine(lines); idx >= 0 {
		if line := strings.TrimSpace(lines[idx]); line == "[]" || strings.HasPrefix(line, "[] #") {
			lines[idx] = block
			return finish(strings.Split(strings.Join(lines, "\n"), "\n"), crlf)
		}
	}
	if strings.TrimSpace(strings.TrimRight(lf, "\n")) == "" {
		return finish(strings.Split(block, "\n"), crlf)
	}

	trimmed := strings.TrimRight(lf, "\n")
	out := append(strings.Split(trimmed, "\n"), "", block)
	return finish(strings.Split(strings.Join(out, "\n"), "\n"), crlf)
}

// Remove deletes the managed block for key while preserving comments and
// unrelated entries.
func Remove(content, key string) string {
	crlf := strings.Contains(content, "\r\n")
	lf := strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(lf, "\n")
	start, end := findBlock(lines, key)
	if start < 0 {
		return content
	}
	if end < start {
		end = len(lines) - 1
	}
	out := append(append([]string{}, lines[:start]...), lines[end+1:]...)
	if strings.TrimSpace(strings.Join(out, "\n")) == "" {
		return ""
	}
	return finish(out, crlf)
}

func startMarker(key string) string { return "# >>> " + key }

func endMarker(key string) string { return "# <<< " + key }

func findBlock(lines []string, key string) (start, end int) {
	start, end = -1, -1
	for i, l := range lines {
		switch strings.TrimSpace(l) {
		case startMarker(key):
			start = i
		case endMarker(key):
			if start >= 0 {
				return start, i
			}
		}
	}
	return start, end
}

func lastContentLine(lines []string) int {
	for i := len(lines) - 1; i >= 0; i-- {
		t := strings.TrimSpace(lines[i])
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		return i
	}
	return -1
}

func finish(lines []string, crlf bool) string {
	text := strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
	if crlf {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	return text
}
