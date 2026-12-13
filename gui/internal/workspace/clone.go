package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/proc"
)

// CloneTimeout bounds one git clone.
const CloneTimeout = 10 * time.Minute

// allowLocalCloneForTest lets tests clone plain absolute paths (local bare repositories).
// It is never set outside tests.
//
//nolint:gochecknoglobals // test-only hook.
var allowLocalCloneForTest bool

// AllowLocalCloneForTest sets the test-only hook that accepts plain absolute clone sources.
func AllowLocalCloneForTest(allow bool) {
	allowLocalCloneForTest = allow
}

// scpLikeURL matches git's scp-like syntax: user@host:path.
var scpLikeURL = regexp.MustCompile(`^[A-Za-z0-9._-]+@[A-Za-z0-9.-]+:[^\s]+$`)

// CloneRepo clones url into parentDir/name and returns the absolute path of the new clone.
// A nil ctx falls back to context.Background(). Callers that serve remote clients must confine
// parentDir themselves, for example through remoteserver.PathGuard.
func CloneRepo(ctx context.Context, url, parentDir, name string) (string, error) {
	if err := ValidateCloneURL(url); err != nil {
		return "", err
	}
	if err := ValidateCloneName(name); err != nil {
		return "", err
	}
	if parentDir == "" {
		return "", errors.New("clone: parent folder is required")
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
	runCtx, cancel := context.WithTimeout(ctx, CloneTimeout)
	defer cancel()

	// Clone into a hidden temp sibling and rename on success, so a failure removes only the temp folder.
	tmp, err := os.MkdirTemp(parentDir, "."+name+".clone-")
	if err != nil {
		return "", fmt.Errorf("clone: create temp folder: %w", err)
	}
	cmd := exec.CommandContext(runCtx, "git", "clone", "--", url, tmp)
	proc.HideWindow(cmd)
	cmd.Env = CloneEnv(os.Environ())
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.RemoveAll(tmp)
		return "", CloneError(err, out, url)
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

// CloneEnv returns the environment for git clone. Settings already in base win, so an operator's
// own SSH key or credential helper is kept. Prompts are disabled so a clone fails instead of hanging.
func CloneEnv(base []string) []string {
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

// CloneError wraps a failed git clone. Access failures get a hint naming the host to fix.
func CloneError(err error, out []byte, url string) error {
	msg := tailText(out, 500)
	if accessFailure.Match(out) {
		return fmt.Errorf("clone failed: %w: %s; the server needs git access to this host. Run `ssh %s` or configure credentials once on the server", err, msg, CloneHost(url))
	}
	return fmt.Errorf("clone failed: %w: %s", err, msg)
}

// CloneHost returns the host part of a clone URL, without user info or port. A bracketed IPv6 literal is returned
// without its brackets, so `ssh://git@[::1]:2222/org/r.git` yields `::1`.
func CloneHost(url string) string {
	host := url
	if i := strings.Index(host, "://"); i >= 0 {
		host = host[i+3:]
	}
	// The authority ends at the path, query or fragment.
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if i := strings.LastIndexByte(host, '@'); i >= 0 {
		host = host[i+1:]
	}
	// A bracketed IPv6 literal keeps its colons: the port separator is the colon after the closing bracket, so
	// cutting at the first colon would return a truncated address.
	if strings.HasPrefix(host, "[") {
		end := strings.IndexByte(host, ']')
		if end <= 0 {
			return ""
		}
		return host[1:end]
	}
	if i := strings.IndexByte(host, ':'); i >= 0 {
		host = host[:i]
	}
	return host
}

// ValidateCloneURL accepts only https://, ssh://, and scp-like user@host:path sources.
// Option-like values, whitespace, and control characters are refused.
func ValidateCloneURL(url string) error {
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
		host := CloneHost(url)
		if host == "" || strings.HasPrefix(host, "-") {
			return errors.New("clone: url has no valid host")
		}
		return nil
	case strings.Contains(lower, "::"), strings.HasPrefix(lower, "file:"):
		return errors.New("clone: url scheme is not allowed")
	}
	if scpLikeURL.MatchString(url) {
		host := CloneHost(url)
		if host != "" && !strings.HasPrefix(host, "-") {
			return nil
		}
	}
	return errors.New("clone: url must be https://, ssh://, or user@host:path")
}

// ValidateCloneName requires a single plain folder name for the new clone.
func ValidateCloneName(name string) error {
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
