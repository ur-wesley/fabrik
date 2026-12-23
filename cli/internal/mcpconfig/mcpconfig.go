package mcpconfig

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/apps"
	"github.com/ur-wesley/fabrik/cli/internal/dshpatch"
	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
)

// Lookups are package-level so tests can stub them.
//
//nolint:gochecknoglobals // test seams for command resolution
var (
	//nolint:gochecknoglobals // test seam for PATH lookup
	lookPath = exec.LookPath
	//nolint:gochecknoglobals // test seam for executable
	executable = os.Executable
	//nolint:gochecknoglobals // test seam for symlinks
	evalSymlinks = filepath.EvalSymlinks
	//nolint:gochecknoglobals // test seam for home dir
	userHomeDir = os.UserHomeDir
	//nolint:gochecknoglobals // test seam for env
	getenv = os.Getenv
	//nolint:gochecknoglobals // test seam for stat
	stat = os.Stat
)

// Command returns the command agent hosts should launch for the Fabrik MCP
// server (see commandPath). Exported for host plugins that patch configs
// outside this package.
func Command() string { return commandPath() }

// commandPath returns the command agent hosts should launch for the Fabrik
// MCP server. The GUI installs the CLI to ~/.fabrik/bin, which is often not on
// PATH, so an absolute path is written when bare "fabrik" cannot be resolved.
//
// Order: PATH lookup, FABRIK_BIN, the running fabrik binary (not a go-run
// temp build), ~/.fabrik/bin, then bare "fabrik".
func commandPath() string {
	if _, err := lookPath("fabrik"); err == nil {
		return "fabrik"
	}
	if bin := getenv("FABRIK_BIN"); bin != "" && isFile(bin) {
		return absOr(bin)
	}
	if exe, err := executable(); err == nil {
		if resolved, err := evalSymlinks(exe); err == nil {
			exe = resolved
		}
		if isFabrikBinaryName(filepath.Base(exe)) && !strings.Contains(exe, "go-build") {
			return absOr(exe)
		}
	}
	if home, err := userHomeDir(); err == nil {
		bin := filepath.Join(home, ".fabrik", "bin", fabrikBinaryName())
		if isFile(bin) {
			return absOr(bin)
		}
	}
	return "fabrik"
}

func fabrikBinaryName() string {
	if runtime.GOOS == "windows" {
		return "fabrik.exe"
	}
	return "fabrik"
}

func isFabrikBinaryName(name string) bool {
	return strings.EqualFold(name, "fabrik") || strings.EqualFold(name, "fabrik.exe")
}

func isFile(path string) bool {
	info, err := stat(path)
	return err == nil && !info.IsDir()
}

func absOr(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

// yamlScalar returns s as a YAML scalar. Plain-safe values stay bare; anything
// else (such as a Windows path with a colon and backslashes) is single-quoted,
// where backslashes are literal and only ' needs doubling.
func yamlScalar(s string) string {
	plain := s != ""
	for _, r := range s {
		if !isPlainRune(r) {
			plain = false
			break
		}
	}
	if plain {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func isPlainRune(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	default:
		return strings.ContainsRune("._-/", r)
	}
}

// Register writes the Fabrik MCP server into the selected host configs as a
// local stdio server: the transport that needs no daemon and no credentials.
func Register(selected []string, repoRoot string) error {
	return RegisterWithMode(selected, repoRoot, ModeStdio, nil)
}

// RegisterWithMode writes the Fabrik MCP server into the selected host configs
// using mode. ModeHTTP also needs daemon to be a running shared daemon; hosts
// that cannot speak remote MCP still get `--connect`, which reaches the same
// daemon and falls back to an in-process server when it cannot.
func RegisterWithMode(selected []string, repoRoot string, mode RegisterMode, daemon *mcpdaemon.DaemonInfo) error {
	spec := registerSpec{mode: mode, daemon: daemon}
	for _, app := range selected {
		switch app {
		case apps.Cursor:
			if err := registerCursor(repoRoot, spec); err != nil {
				return err
			}
		case apps.OpenCode:
			if err := registerOpenCode(repoRoot, spec); err != nil {
				return err
			}
		case apps.Pi:
			if err := registerPi(repoRoot, spec); err != nil {
				return err
			}
		case apps.Antigravity:
			if err := registerAntigravity(repoRoot, spec); err != nil {
				return err
			}
		case apps.Gemini:
			if err := registerGemini(repoRoot, spec); err != nil {
				return err
			}
		case apps.DeepSeek:
			if err := registerDeepSeek(repoRoot, spec); err != nil {
				return err
			}
		case apps.T3Code:
			if err := registerT3Code(repoRoot, spec); err != nil {
				return err
			}
		}
	}
	return nil
}

func registerCursor(repoRoot string, spec registerSpec) error {
	home, err := userHomeDir()
	if err != nil {
		return err
	}
	// The user-scoped file may carry the daemon credential, so write it with
	// owner-only permissions. The repo-local file is committable and must stay
	// credential-free.
	homeEntry := spec.cursorEntry(repoRoot)
	homePerm := fileutil.ConfigPerm
	if entryHasCredentials(homeEntry) {
		homePerm = fileutil.SecretPerm
	}
	if err := patchMCPJSONPerm(filepath.Join(home, ".cursor", "mcp.json"), homeEntry, homePerm); err != nil {
		return err
	}
	if repoRoot != "" {
		return patchMCPJSON(filepath.Join(repoRoot, ".cursor", "mcp.json"), spec.repoCursorEntry())
	}
	return nil
}

// entryHasCredentials reports whether a host config entry carries an
// Authorization credential that requires owner-only file permissions.
func entryHasCredentials(entry map[string]any) bool {
	headers, ok := entry["headers"].(map[string]any)
	if !ok {
		return false
	}
	for k, v := range headers {
		if strings.EqualFold(k, "Authorization") {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return true
			}
		}
	}
	return false
}

// patchMCPJSON writes one server entry into a host's mcpServers map.
func patchMCPJSON(path string, entry map[string]any) error {
	return patchMCPJSONPerm(path, entry, fileutil.ConfigPerm)
}

func patchMCPJSONPerm(path string, entry map[string]any, perm os.FileMode) error {
	root, err := readJSONObject(path)
	if err != nil {
		if os.IsNotExist(err) {
			root = map[string]any{}
		} else {
			return err
		}
	}
	servers, ok := root["mcpServers"].(map[string]any)
	if !ok || servers == nil {
		servers = map[string]any{}
	}
	removeLegacyMCP(servers)
	removeServerKey(servers, "fabrik")
	servers["fabrik"] = entry
	root["mcpServers"] = servers
	return writeJSONPerm(path, root, perm)
}

func registerOpenCode(repoRoot string, spec registerSpec) error {
	path := filepath.Join(repoRoot, "opencode.json")
	root, err := readJSONObject(path)
	if err != nil {
		if os.IsNotExist(err) {
			root = map[string]any{}
		} else {
			return err
		}
	}
	mcp, ok := root["mcp"].(map[string]any)
	if !ok || mcp == nil {
		mcp = map[string]any{}
	}
	removeLegacyMCP(mcp)
	removeServerKey(mcp, "fabrik")
	mcp["fabrik"] = spec.openCodeEntry(repoRoot)
	root["mcp"] = mcp
	return writeJSON(path, root)
}

func registerT3Code(repoRoot string, spec registerSpec) error {
	if strings.TrimSpace(repoRoot) == "" {
		return nil
	}
	return patchMCPJSON(filepath.Join(repoRoot, ".mcp.json"), spec.t3CodeEntry())
}

func registerPi(repoRoot string, spec registerSpec) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return patchMCPJSON(PiMCPConfigPath(home), spec.stdioEntry())
}

// PiMCPConfigPath is where Pi reads global MCP servers (same as registerPi).
func PiMCPConfigPath(home string) string {
	return filepath.Join(home, ".pi", "agent", "mcp.json")
}

func registerAntigravity(repoRoot string, spec registerSpec) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return patchMCPJSON(filepath.Join(home, ".gemini", "antigravity", "mcp.json"), spec.stdioEntry())
}

func registerGemini(repoRoot string, spec registerSpec) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return patchMCPJSON(filepath.Join(home, ".gemini", "settings.json"), spec.stdioEntry())
}

// deepSeekMCPBlock is the managed Cordis patch that mounts dsh-mcp-client
// with the Fabrik stdio server. DeepSeek Harness has no project-level MCP
// file: servers live in each profile's ~/.dsh/profiles/<profile>/cordis.patch.yml.
// The row must sit inside an "- insert:" list; a bare "- id: mcp-fabrik"
// entry only targets an existing row and is skipped with a warning.
func deepSeekMCPBlock(repoRoot string) string {
	return deepSeekMCPBlockWithSpec(repoRoot, stdioSpec())
}

// deepSeekMCPBlockWithSpec renders the managed Cordis row for spec's transport.
func deepSeekMCPBlockWithSpec(repoRoot string, spec registerSpec) string {
	row := `    - id: mcp-fabrik
      name: '@deepseek-ai/dsh-mcp-client'
      config:
        serverName: fabrik
        transport: stdio
        command: ` + yamlScalar(commandPath()) + `
        args: ` + spec.yamlArgs()
	if repoRoot != "" {
		row += "\n        cwd: '" + strings.ReplaceAll(repoRoot, "'", "''") + "'"
	}
	return "- insert:\n" + row
}

// registerDeepSeek patches every installed DSH profile. A missing profiles
// directory means DeepSeek Harness is not installed; that is not an error.
func registerDeepSeek(repoRoot string, spec registerSpec) error {
	home, err := dshpatch.Home()
	if err != nil {
		return err
	}
	profiles, err := dshpatch.Profiles(home)
	if err != nil {
		return err
	}
	for _, dir := range profiles {
		if err := patchDeepSeekProfileWithSpec(filepath.Join(dir, "cordis.patch.yml"), repoRoot, spec); err != nil {
			return err
		}
	}
	return nil
}

// patchDeepSeekProfile writes the managed Fabrik MCP block, preserving the
// profile patch's comments and user entries. Re-running init replaces the
// managed block, so another repo updates cwd instead of duplicating the row.
// Legacy bare override rows are removed because the Loader skips them.
func patchDeepSeekProfile(path, repoRoot string) error {
	return patchDeepSeekProfileWithSpec(path, repoRoot, stdioSpec())
}

func patchDeepSeekProfileWithSpec(path, repoRoot string, spec registerSpec) error {
	cleanPath := filepath.Clean(path)
	//nolint:gosec // G304: profile patch path from our own DSH resolution
	data, err := os.ReadFile(cleanPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	content := stripLegacyMCPOverride(string(data))
	updated := dshpatch.Upsert(content, dshpatch.MCPKey, deepSeekMCPBlockWithSpec(repoRoot, spec))
	if updated == string(data) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(cleanPath), fileutil.DirPerm); err != nil {
		return err
	}
	//nolint:gosec // G703: profile patch path from our own DSH resolution
	return os.WriteFile(cleanPath, []byte(updated), fileutil.ConfigPerm)
}

// stripLegacyMCPOverride removes pre-managed Fabrik MCP override rows from a
// Cordis patch document. Those bare top-level rows never mounted the server.
// A dangling empty "- insert:" immediately before the legacy row is removed
// with it. Rows inside Fabrik's managed block are indented and are kept.
func stripLegacyMCPOverride(content string) string {
	crlf := strings.Contains(content, "\r\n")
	lf := strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(lf, "\n")
	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != "- id: mcp-fabrik" {
			continue
		}
		if indentWidth(lines[i]) >= 4 {
			continue
		}
		end := i + 1
		for end < len(lines) && indentWidth(lines[end]) > 0 {
			end++
		}
		start := i
		if start > 0 && strings.TrimSpace(lines[start-1]) == "- insert:" {
			start--
		}
		lines = append(append([]string{}, lines[:start]...), lines[end:]...)
		i = start - 1
	}
	out := strings.TrimRight(strings.Join(lines, "\n"), "\n")
	if out == "" {
		return out
	}
	if crlf {
		out = strings.ReplaceAll(out, "\n", "\r\n")
	}
	return out + "\n"
}

func indentWidth(line string) int {
	n := 0
	for n < len(line) && (line[n] == ' ' || line[n] == '\t') {
		n++
	}
	return n
}

// removeLegacyMCP strips pre-Fabrik MCP servers so registration stays
// Fabrik-only. Covers engram plus the older beads/bd names; matching is
// case-insensitive. The migrater importBeads/importEngram one-time path
// (cli/internal/migrater) still reads legacy data on demand — this only
// stops new projects from wiring legacy servers.
func removeLegacyMCP(servers map[string]any) {
	for k := range servers {
		lower := strings.ToLower(k)
		if lower == "engram" || lower == "beads" || lower == "bd" {
			delete(servers, k)
		}
	}
}

// removeServerKey deletes any case-variant of name so replacing "fabrik" never
// leaves a stale duplicate such as "Fabrik".
func removeServerKey(servers map[string]any, name string) {
	for k := range servers {
		if strings.EqualFold(strings.TrimSpace(k), name) {
			delete(servers, k)
		}
	}
}

func readJSONObject(path string) (map[string]any, error) {
	cleanPath := filepath.Clean(path)
	//nolint:gosec // G304: config path from our own store/home resolution
	data, err := os.ReadFile(cleanPath)
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return map[string]any{}, nil
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if root == nil {
		root = map[string]any{}
	}
	return root, nil
}

func writeJSON(path string, root map[string]any) error {
	return writeJSONPerm(path, root, fileutil.ConfigPerm)
}

func writeJSONPerm(path string, root map[string]any, perm os.FileMode) error {
	cleanPath := filepath.Clean(path)
	dir := filepath.Dir(cleanPath)
	if err := os.MkdirAll(dir, fileutil.DirPerm); err != nil {
		return err
	}
	// Never loosen an existing, stricter mode (notably a 0600 credential file
	// re-registered in stdio mode with a default 0644 request).
	if info, serr := os.Stat(cleanPath); serr == nil && info.Mode().IsRegular() {
		existing := info.Mode().Perm()
		if perm&^existing != 0 {
			perm = existing
		}
	}
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')
	// Write a fresh temp file in the destination directory (CreateTemp uses
	// 0600), set the final mode before bytes are written, fsync, then atomically
	// rename so no partial content or permissive window is visible.
	tmp, err := os.CreateTemp(dir, ".fabrik-mcp-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()        //nolint:errcheck // best-effort cleanup on error path
		_ = os.Remove(tmpPath) //nolint:errcheck // best-effort temp cleanup on error path
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if _, err := tmp.Write(out); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath) //nolint:errcheck // best-effort temp cleanup on close error
		return err
	}
	if err := os.Rename(tmpPath, cleanPath); err != nil {
		_ = os.Remove(tmpPath) //nolint:errcheck // best-effort temp cleanup on rename error
		return err
	}
	return nil
}
