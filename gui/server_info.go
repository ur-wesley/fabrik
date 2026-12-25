package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
	"github.com/ur-wesley/fabrik/gui/internal/workspace"
)

// allowLocalCloneForTest lets tests clone plain absolute paths (local bare repositories).
// It is never set outside tests.
//
//nolint:gochecknoglobals // test-only hook.
var allowLocalCloneForTest bool

// cloneTestHook forwards the local-clone test hook into the shared clone implementation.
func cloneTestHook() {
	workspace.AllowLocalCloneForTest(allowLocalCloneForTest)
}

// ServerInfo describes the machine and configuration of a remote server.
type ServerInfo struct {
	Hostname       string   `json:"hostname"`
	OS             string   `json:"os"`
	Arch           string   `json:"arch"`
	AppVersion     string   `json:"app_version"`
	Roots          []string `json:"roots"`
	Terminal       bool     `json:"terminal"`
	PortForward    bool     `json:"port_forward"`
	Sandbox        bool     `json:"sandbox"`
	SandboxProfile string   `json:"sandbox_profile,omitempty"`
	Tools          []string `json:"tools,omitempty"`
}

// serverInfoTools are the dev/test tools a remote sandbox is expected to provide, in probe order.
//
//nolint:gochecknoglobals // fixed probe order.
var serverInfoTools = []string{"git", "gh", "go", "node", "bun", "python3", "uv", "playwright", "playwright-mcp", "chromium", "Xvfb", "t3", "docker"}

// ServerInfoService is served only by the remote server, never by the local Wails app.
type ServerInfoService struct {
	roots       []string
	terminal    bool
	portForward bool
	appVersion  string
	// listenPort returns the server's own TCP port, or 0 before the listener exists.
	listenPort func() int
	// listPorts is the port scanner. It is a field so tests can observe the exclude port.
	listPorts func(excludePort int) ([]remoteserver.ListeningPort, error)
}

// newServerInfoService builds the service. listenPort may be nil when no server port is known yet.
func newServerInfoService(
	roots []string,
	terminal, portForward bool,
	appVersion string,
	listenPort func() int,
) *ServerInfoService {
	return &ServerInfoService{
		roots:       append([]string(nil), roots...),
		terminal:    terminal,
		portForward: portForward,
		appVersion:  appVersion,
		listenPort:  listenPort,
		listPorts:   remoteserver.ListListeningPorts,
	}
}

// Info reports the host, build, and the folders this server accepts paths under.
func (s *ServerInfoService) Info() ServerInfo {
	host, _ := os.Hostname()
	return ServerInfo{
		Hostname:       host,
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		AppVersion:     s.appVersion,
		Roots:          append([]string{}, s.roots...),
		Terminal:       s.terminal,
		PortForward:    s.portForward,
		Sandbox:        inSandbox(),
		SandboxProfile: os.Getenv("FABRIK_SANDBOX_PROFILE"),
		Tools:          detectTools(serverInfoTools),
	}
}

// ListListeningPorts lists the host's listening TCP ports, excluding the server's own port so a
// forwarded port is never the server itself.
func (s *ServerInfoService) ListListeningPorts() ([]remoteserver.ListeningPort, error) {
	exclude := 0
	if s.listenPort != nil {
		exclude = s.listenPort()
	}
	list := s.listPorts
	if list == nil {
		list = remoteserver.ListListeningPorts
	}
	return list(exclude)
}

// inSandbox reports whether the process runs inside a sandbox container.
func inSandbox() bool {
	if os.Getenv("FABRIK_SANDBOX") == "1" {
		return true
	}
	for _, marker := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(marker); err == nil {
			return true
		}
	}
	return false
}

// detectTools returns the names from names found on PATH, in the given order.
func detectTools(names []string) []string {
	found := make([]string, 0, len(names))
	for _, name := range names {
		if hasTool(name) {
			found = append(found, name)
		}
	}
	return found
}

// hasTool reports whether name resolves to an installed tool. Chromium is
// special: the sandbox container does not ship a `chromium` executable on
// PATH. Playwright installs Chromium under PLAYWRIGHT_BROWSERS_PATH instead,
// so a missing PATH lookup falls back to detectPlaywrightChromium. Similarly,
// `t3` may be installed in user/system tool directories outside PATH, so a
// missing PATH lookup falls back to t3engine.DiscoverBinary.
func hasTool(name string) bool {
	if _, err := exec.LookPath(name); err == nil {
		return true
	}
	switch name {
	case "t3":
		return t3engine.DiscoverBinary("") != ""
	case "chromium":
		for _, alt := range []string{"chromium-browser", "google-chrome"} {
			if _, err := exec.LookPath(alt); err == nil {
				return true
			}
		}
		return detectPlaywrightChromium() != ""
	default:
		return false
	}
}

// detectPlaywrightChromium returns the Chromium executable installed by
// Playwright under PLAYWRIGHT_BROWSERS_PATH, or "" when none is found.
// It covers the layouts Playwright uses, for example:
//
//	chromium-<rev>/chrome-linux/chrome
//	chromium-<rev>/chrome-linux64/chrome
//	chromium_headless_shell-<rev>/chrome-linux*/headless_shell
func detectPlaywrightChromium() string {
	base := os.Getenv("PLAYWRIGHT_BROWSERS_PATH")
	if base == "" {
		return ""
	}
	if info, err := os.Stat(base); err != nil || !info.IsDir() {
		return ""
	}
	patterns := []string{
		filepath.Join(base, "chromium-*", "chrome-linux", "chrome"),
		filepath.Join(base, "chromium-*", "chrome-linux*", "chrome"),
		filepath.Join(base, "chromium-*", "chrome-win", "chrome.exe"),
		filepath.Join(base, "chromium-*", "chrome-linux*", "headless_shell"),
		filepath.Join(base, "chromium_headless_shell-*", "chrome-linux*", "headless_shell"),
		filepath.Join(base, "chromium_headless_shell-*", "*", "headless_shell"),
	}
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		for _, m := range matches {
			if info, err := os.Stat(m); err == nil && !info.IsDir() {
				return m
			}
		}
	}
	// Fallback: walk one chromium* top-level dir deep for the known binaries,
	// so future Playwright layouts keep working.
	entries, err := os.ReadDir(base)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "chromium") {
			continue
		}
		top := filepath.Join(base, e.Name())
		found := ""
		_ = filepath.WalkDir(top, func(path string, d os.DirEntry, err error) error {
			if err != nil || found != "" {
				return nil
			}
			if d.IsDir() {
				return nil
			}
			switch d.Name() {
			case "chrome", "chrome.exe", "headless_shell", "headless_shell.exe":
				found = path
			}
			return nil
		})
		if found != "" {
			return found
		}
	}
	return ""
}

// suggestDefaultLimit and suggestMaxLimit bound SuggestDirectories results.
const (
	suggestDefaultLimit = 20
	suggestMaxLimit     = 100
)

// errSuggestNotAbsolute is returned for a suggestion input that is not an absolute path.
var errSuggestNotAbsolute = errors.New("enter an absolute path inside a shared folder")

// ServerDirEntry is one folder offered by SuggestDirectories.
type ServerDirEntry struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	IsGitRepo bool   `json:"is_git_repo"`
	HasFabrik bool   `json:"has_fabrik,omitempty"`
}

// ServerDirSuggestions is the answer to SuggestDirectories. Base is the folder whose children
// were listed; it is empty when the roots themselves were listed.
type ServerDirSuggestions struct {
	Base    string           `json:"base"`
	Entries []ServerDirEntry `json:"entries"`
}

// SuggestDirectories lists folders for a partially typed absolute path, confined to the shared
// folders. An empty input lists the roots. A trailing separator, or a path that is itself a
// folder inside a root, lists its children. Otherwise the last element is a case-insensitive
// name prefix for the children of its parent. Anything outside the roots gives an empty result.
func (s *ServerInfoService) SuggestDirectories(input string, limit int) (ServerDirSuggestions, error) {
	if limit <= 0 {
		limit = suggestDefaultLimit
	}
	if limit > suggestMaxLimit {
		limit = suggestMaxLimit
	}
	guard, err := remoteserver.NewPathGuard(s.roots)
	if err != nil {
		return ServerDirSuggestions{}, err
	}
	input = strings.TrimSpace(input)
	res := ServerDirSuggestions{Entries: []ServerDirEntry{}}
	if input == "" {
		for _, root := range guard.Roots {
			res.Entries = append(res.Entries, serverDirEntry(root, filepath.Base(root)))
		}
		return capSuggestions(res, limit), nil
	}
	if !filepath.IsAbs(input) {
		return ServerDirSuggestions{}, errSuggestNotAbsolute
	}
	if suggestHasDotDot(input) {
		return ServerDirSuggestions{}, errors.New("suggest: '..' is not allowed in a path")
	}

	clean := filepath.Clean(input)
	base, prefix := clean, ""
	endsWithSep := strings.HasSuffix(input, "/") || strings.HasSuffix(input, string(filepath.Separator))
	if !endsWithSep && !isExistingDir(clean) {
		base, prefix = filepath.Dir(clean), filepath.Base(clean)
	}
	res.Base = base
	if guard.CheckAbsPath(base) != nil {
		// A partly typed shared folder (for example /work for /workspace) has its parent outside the roots,
		// so match the shared folders by prefix instead of answering nothing.
		for _, root := range suggestRootMatches(guard.Roots, clean, prefix) {
			res.Entries = append(res.Entries, serverDirEntry(root, filepath.Base(root)))
		}
		return capSuggestions(res, limit), nil
	}
	children, err := os.ReadDir(base)
	if err != nil {
		return res, nil
	}
	lowerPrefix := strings.ToLower(prefix)
	for _, c := range children {
		name := c.Name()
		if !isDirEntry(base, c) || !strings.HasPrefix(strings.ToLower(name), lowerPrefix) {
			continue
		}
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(prefix, ".") {
			continue
		}
		child := filepath.Join(base, name)
		if guard.CheckAbsPath(child) != nil {
			continue
		}
		res.Entries = append(res.Entries, serverDirEntry(child, name))
	}
	sort.SliceStable(res.Entries, func(i, j int) bool {
		return strings.ToLower(res.Entries[i].Name) < strings.ToLower(res.Entries[j].Name)
	})
	return capSuggestions(res, limit), nil
}

// isExistingDir reports whether p is a directory, following symlinks.
func isExistingDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// suggestRootMatches returns the shared folders below the typed path's parent folder whose next part starts with
// prefix, ignoring case like the suggestions inside a shared folder. The parent is resolved first (symlinks,
// Windows 8.3 short names) because the roots are resolved too.
func suggestRootMatches(roots []string, clean, prefix string) []string {
	if prefix == "" {
		return nil
	}
	const sep = string(filepath.Separator)
	parent := filepath.Dir(clean)
	if resolved, err := filepath.EvalSymlinks(parent); err == nil {
		parent = resolved
	}
	parentKey := strings.TrimSuffix(repopath.NormalizeKey(parent), sep) + sep
	lowerPrefix := strings.ToLower(prefix)
	var out []string
	for _, root := range roots {
		rest, below := strings.CutPrefix(repopath.NormalizeKey(root), parentKey)
		if below && strings.HasPrefix(strings.ToLower(rest), lowerPrefix) {
			out = append(out, root)
		}
	}
	return out
}

// isDirEntry reports whether directory entry e under base is a directory, following symlinks.
func isDirEntry(base string, e os.DirEntry) bool {
	if e.IsDir() {
		return true
	}
	return e.Type()&os.ModeSymlink != 0 && isExistingDir(filepath.Join(base, e.Name()))
}

// serverDirEntry describes one folder, marking it when it holds a .git entry or .fabrik store.
func serverDirEntry(path, name string) ServerDirEntry {
	_, gitErr := os.Stat(filepath.Join(path, ".git"))
	_, fabrikErr := os.Stat(filepath.Join(path, ".fabrik"))
	return ServerDirEntry{Path: path, Name: name, IsGitRepo: gitErr == nil, HasFabrik: fabrikErr == nil}
}

func capSuggestions(res ServerDirSuggestions, limit int) ServerDirSuggestions {
	if len(res.Entries) > limit {
		res.Entries = res.Entries[:limit]
	}
	return res
}

// suggestHasDotDot reports whether any element of p is "..", on either separator.
func suggestHasDotDot(p string) bool {
	for _, el := range strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' }) {
		if el == ".." {
			return true
		}
	}
	return false
}

// ServerDirBrowseResult is one folder listing of the remote directory browser. Roots carries every
// shared folder; CurrentDir is empty when the shared folders themselves are listed.
type ServerDirBrowseResult struct {
	CurrentDir string           `json:"current_dir"`
	ParentDir  string           `json:"parent_dir"`
	Roots      []string         `json:"roots"`
	Entries    []ServerDirEntry `json:"entries"`
}

// serverBrowseMaxEntries bounds one remote directory listing.
const serverBrowseMaxEntries = 500

// errBrowseNotAbsolute is returned for a browse request that is not an absolute path.
var errBrowseNotAbsolute = errors.New("browse: enter an absolute path inside a shared folder")

// BrowseDirectories lists the folders inside one shared folder. An empty dir, or the folder above a
// shared folder, shows the shared folders themselves, or the single root's children when only one
// folder is shared. Every listed folder is confined to the roots.
func (s *ServerInfoService) BrowseDirectories(dir string, showHidden bool) (ServerDirBrowseResult, error) {
	guard, err := remoteserver.NewPathGuard(s.roots)
	if err != nil {
		return ServerDirBrowseResult{}, err
	}
	res := ServerDirBrowseResult{Roots: append([]string{}, guard.Roots...), Entries: []ServerDirEntry{}}
	dir = strings.TrimSpace(dir)
	if suggestHasDotDot(dir) {
		return ServerDirBrowseResult{}, errors.New("browse: '..' is not allowed in a path")
	}
	if dir == "" || browseAboveRoots(dir, guard) {
		if len(guard.Roots) == 1 {
			res.CurrentDir = guard.Roots[0]
			res.Entries = listServerBrowseDirs(guard, guard.Roots[0], showHidden)
			return res, nil
		}
		for _, root := range guard.Roots {
			res.Entries = append(res.Entries, serverDirEntry(root, filepath.Base(root)))
		}
		return res, nil
	}
	if !filepath.IsAbs(dir) {
		return ServerDirBrowseResult{}, errBrowseNotAbsolute
	}
	clean := filepath.Clean(dir)
	if err := guard.CheckAbsPath(clean); err != nil {
		return ServerDirBrowseResult{}, err
	}
	if info, statErr := os.Stat(clean); statErr != nil || !info.IsDir() {
		return ServerDirBrowseResult{}, fmt.Errorf("browse: not a directory: %s", clean)
	}
	if resolved, rerr := filepath.EvalSymlinks(clean); rerr == nil {
		clean = filepath.Clean(resolved)
	}
	res.CurrentDir = clean
	if parent := filepath.Dir(clean); parent != clean {
		// The folder above a shared folder is outside the roots, but with several roots it is the folder
		// above the roots, which browseAboveRoots shows as the shared-folder picker. Reporting it keeps a
		// multi-root browser navigable instead of trapping the user inside each root.
		if guard.CheckAbsPath(parent) == nil || (len(guard.Roots) > 1 && browseAboveRoots(parent, guard)) {
			res.ParentDir = parent
		}
	}
	res.Entries = listServerBrowseDirs(guard, clean, showHidden)
	return res, nil
}

// browseAboveRoots reports whether dir is the parent folder of one of the shared roots. Symlinks in dir are
// resolved first, because the roots are resolved: the parent of a root reached through a link must match.
func browseAboveRoots(dir string, guard *remoteserver.PathGuard) bool {
	if !filepath.IsAbs(dir) {
		return false
	}
	clean := filepath.Clean(dir)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		clean = resolved
	}
	key := repopath.NormalizeKey(clean)
	for _, root := range guard.Roots {
		if repopath.NormalizeKey(filepath.Dir(root)) == key {
			return true
		}
	}
	return false
}

// listServerBrowseDirs lists the immediate subdirectories of dir that stay inside the roots.
func listServerBrowseDirs(guard *remoteserver.PathGuard, dir string, showHidden bool) []ServerDirEntry {
	children, err := os.ReadDir(dir)
	if err != nil {
		return []ServerDirEntry{}
	}
	entries := make([]ServerDirEntry, 0, len(children))
	for _, child := range children {
		name := child.Name()
		if name == "" || (!showHidden && strings.HasPrefix(name, ".")) {
			continue
		}
		if !isDirEntry(dir, child) {
			continue
		}
		full := filepath.Join(dir, name)
		if guard.CheckAbsPath(full) != nil {
			continue
		}
		entries = append(entries, serverDirEntry(full, name))
		if len(entries) >= serverBrowseMaxEntries {
			break
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		li, lj := strings.ToLower(entries[i].Name), strings.ToLower(entries[j].Name)
		if li != lj {
			return li < lj
		}
		return entries[i].Name < entries[j].Name
	})
	return entries
}

// CloneRepo clones url into parentDir/name and returns the absolute path of the new clone.
// parentDir must sit inside a server root. url must be https://, ssh://, or user@host:path.
func (s *ServerInfoService) CloneRepo(ctx context.Context, url, parentDir, name string) (string, error) {
	cloneTestHook()
	if err := validateCloneURL(url); err != nil {
		return "", err
	}
	if err := workspace.ValidateCloneName(name); err != nil {
		return "", err
	}
	guard, err := remoteserver.NewPathGuard(s.roots)
	if err != nil {
		return "", err
	}
	if parentDir == "" {
		return "", errors.New("clone: parent folder is required")
	}
	if err := guard.CheckAbsPath(parentDir); err != nil {
		return "", fmt.Errorf("clone: parent folder: %w", err)
	}
	return workspace.CloneRepo(ctx, url, parentDir, name)
}

// CreateProject creates a new local project folder under parentDir inside a server root and
// registers its canvas project/board. It never switches the client's active workspace tab.
func (s *ServerInfoService) CreateProject(
	ctx context.Context, name, parentDir, title string, gitInit, fabrikInit bool,
) (CreateWorkspaceProjectResult, error) {
	if err := canvasapi.ValidateProjectName(name); err != nil {
		return CreateWorkspaceProjectResult{}, err
	}
	guard, err := remoteserver.NewPathGuard(s.roots)
	if err != nil {
		return CreateWorkspaceProjectResult{}, err
	}
	if parentDir == "" {
		return CreateWorkspaceProjectResult{}, errors.New("create project: parent folder is required")
	}
	if err := guard.CheckAbsPath(parentDir); err != nil {
		return CreateWorkspaceProjectResult{}, fmt.Errorf("create project: parent folder: %w", err)
	}
	switchFalse := false
	return canvasapi.CreateWorkspaceProject(ctx, canvasapi.CreateWorkspaceProjectInput{
		Name:       name,
		ParentDir:  parentDir,
		Title:      title,
		GitInit:    &gitInit,
		FabrikInit: &fabrikInit,
		SwitchTo:   &switchFalse,
	})
}

// The clone helpers below are thin wrappers over internal/workspace, so the shared implementation is
// the single source of truth while these names stay stable for the server tests.

// validateCloneURL accepts only https://, ssh://, and scp-like user@host:path sources.
func validateCloneURL(url string) error {
	return workspace.ValidateCloneURL(url)
}

// cloneEnv returns the git environment that keeps a clone from waiting on a prompt.
func cloneEnv(base []string) []string {
	return workspace.CloneEnv(base)
}

// cloneError wraps a failed git clone and adds a hint when the server lacks host access.
func cloneError(err error, out []byte, url string) error {
	return workspace.CloneError(err, out, url)
}

// cloneHost returns the host part of a clone URL, without user info or port.
func cloneHost(url string) string {
	return workspace.CloneHost(url)
}
