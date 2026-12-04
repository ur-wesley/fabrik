package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// cloneTimeout bounds one git clone issued by a remote client.
const cloneTimeout = 10 * time.Minute

// allowLocalCloneForTest lets tests clone plain absolute paths (local bare repositories).
// It is never set outside tests.
//
//nolint:gochecknoglobals // test-only hook.
var allowLocalCloneForTest bool

// scpLikeURL matches git's scp-like syntax: user@host:path.
var scpLikeURL = regexp.MustCompile(`^[A-Za-z0-9._-]+@[A-Za-z0-9.-]+:[^\s]+$`)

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
var serverInfoTools = []string{"git", "gh", "go", "node", "bun", "python3", "uv", "playwright", "docker"}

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
		if _, err := exec.LookPath(name); err == nil {
			found = append(found, name)
		}
	}
	return found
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
		return res, nil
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

// isDirEntry reports whether directory entry e under base is a directory, following symlinks.
func isDirEntry(base string, e os.DirEntry) bool {
	if e.IsDir() {
		return true
	}
	return e.Type()&os.ModeSymlink != 0 && isExistingDir(filepath.Join(base, e.Name()))
}

// serverDirEntry describes one folder, marking it when it holds a .git entry.
func serverDirEntry(path, name string) ServerDirEntry {
	_, err := os.Stat(filepath.Join(path, ".git"))
	return ServerDirEntry{Path: path, Name: name, IsGitRepo: err == nil}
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

// CloneRepo clones url into parentDir/name and returns the absolute path of the new clone.
// parentDir must sit inside a server root. url must be https://, ssh://, or user@host:path.
func (s *ServerInfoService) CloneRepo(ctx context.Context, url, parentDir, name string) (string, error) {
	if err := validateCloneURL(url); err != nil {
		return "", err
	}
	if err := validateCloneName(name); err != nil {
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
	info, err := os.Stat(parentDir)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("clone: parent folder is not a directory: %s", parentDir)
	}

	dest := filepath.Join(parentDir, name)
	if _, err := os.Lstat(dest); err == nil {
		return "", fmt.Errorf("clone: destination already exists: %s", dest)
	}

	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, cloneTimeout)
	defer cancel()

	// Clone into a hidden temp sibling and rename on success, so a failure removes only the temp folder.
	tmp, err := os.MkdirTemp(parentDir, "."+name+".clone-")
	if err != nil {
		return "", fmt.Errorf("clone: create temp folder: %w", err)
	}
	cmd := exec.CommandContext(runCtx, "git", "clone", "--", url, tmp)
	cmd.Env = cloneEnv(os.Environ())
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.RemoveAll(tmp)
		return "", cloneError(err, out, url)
	}
	if _, err := os.Lstat(dest); err == nil {
		_ = os.RemoveAll(tmp)
		return "", fmt.Errorf("clone: destination already exists: %s", dest)
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.RemoveAll(tmp)
		return "", fmt.Errorf("clone: move into place: %w", err)
	}
	return dest, nil
}

// cloneEnv returns the environment for git clone. Settings already in base win, so an operator's
// own SSH key or credential helper is kept. Prompts are disabled so a clone fails instead of hanging.
func cloneEnv(base []string) []string {
	defaults := []string{
		"GIT_SSH_COMMAND=ssh -o BatchMode=yes -o ConnectTimeout=20",
		"GCM_INTERACTIVE=Never",
		"GIT_ASKPASS=",
	}
	env := append([]string(nil), base...)
	env = append(env, "GIT_TERMINAL_PROMPT=0")
	for _, kv := range defaults {
		key, _, _ := strings.Cut(kv, "=")
		if !envHasKey(base, key) {
			env = append(env, kv)
		}
	}
	return env
}

func envHasKey(env []string, key string) bool {
	for _, kv := range env {
		if k, _, ok := strings.Cut(kv, "="); ok && strings.EqualFold(k, key) {
			return true
		}
	}
	return false
}

// accessFailure matches git output for a host-key, credential, or repository-access failure.
var accessFailure = regexp.MustCompile(`(?i)host key verification failed|permission denied|authentication failed|could not read username|could not read password|terminal prompts disabled|repository not found`)

// cloneError wraps a failed git clone. Access failures get a hint naming the host to fix on the server.
func cloneError(err error, out []byte, url string) error {
	msg := tailText(out, 500)
	if accessFailure.Match(out) {
		return fmt.Errorf("clone failed: %w: %s; the server needs git access to this host. Run `ssh %s` or configure credentials once on the server", err, msg, cloneHost(url))
	}
	return fmt.Errorf("clone failed: %w: %s", err, msg)
}

// cloneHost returns the host part of a clone URL, without user info or port.
func cloneHost(url string) string {
	host := url
	if i := strings.Index(url, "://"); i >= 0 {
		host = url[i+3:]
		if j := strings.IndexByte(host, '/'); j >= 0 {
			host = host[:j]
		}
	} else if i := strings.IndexByte(host, ':'); i >= 0 {
		host = host[:i]
	}
	if i := strings.LastIndexByte(host, '@'); i >= 0 {
		host = host[i+1:]
	}
	if i := strings.IndexByte(host, ':'); i >= 0 {
		host = host[:i]
	}
	return host
}

// validateCloneURL accepts only https://, ssh://, and scp-like user@host:path sources.
// Option-like values, whitespace, and control characters are refused.
func validateCloneURL(url string) error {
	if url == "" {
		return errors.New("clone: url is required")
	}
	if hasSpaceOrControl(url) {
		return errors.New("clone: url contains whitespace or control characters")
	}
	if strings.HasPrefix(url, "-") {
		return errors.New("clone: url must not start with '-'")
	}
	if allowLocalCloneForTest && filepath.IsAbs(url) {
		return nil
	}
	lower := strings.ToLower(url)
	switch {
	case strings.HasPrefix(lower, "https://"), strings.HasPrefix(lower, "ssh://"):
		host := cloneHost(url)
		if host == "" || strings.HasPrefix(host, "-") {
			return errors.New("clone: url has no valid host")
		}
		return nil
	case strings.Contains(lower, "::"), strings.HasPrefix(lower, "file:"):
		return errors.New("clone: url scheme is not allowed")
	}
	if scpLikeURL.MatchString(url) {
		host := cloneHost(url)
		if host != "" && !strings.HasPrefix(host, "-") {
			return nil
		}
	}
	return errors.New("clone: url must be https://, ssh://, or user@host:path")
}

// validateCloneName requires a single plain folder name for the new clone.
func validateCloneName(name string) error {
	switch {
	case name == "", name == ".", name == "..":
		return errors.New("clone: name is required")
	case strings.HasPrefix(name, "-"):
		return errors.New("clone: name must not start with '-'")
	case strings.ContainsAny(name, `/\`):
		return errors.New("clone: name must not contain path separators")
	case hasSpaceOrControl(name):
		return errors.New("clone: name contains whitespace or control characters")
	case !filepath.IsLocal(name):
		return errors.New("clone: name must be a local folder name")
	}
	return nil
}

func hasSpaceOrControl(s string) bool {
	for _, r := range s {
		if r <= ' ' || r == 0x7f {
			return true
		}
	}
	return false
}

func tailText(b []byte, max int) string {
	s := strings.TrimSpace(string(b))
	if len(s) > max {
		s = s[len(s)-max:]
	}
	return s
}
