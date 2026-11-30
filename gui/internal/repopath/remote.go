package repopath

import (
	"net/url"
	"os"
	"strings"
)

// SanitizeRemoteURL strips user info (user names, passwords, tokens) from a git
// remote URL so it can be shown in the UI. Non-URL forms such as scp-style
// "git@host:owner/repo.git" are returned trimmed and unchanged.
func SanitizeRemoteURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if u, err := url.Parse(trimmed); err == nil && u.User != nil {
		u.User = nil
		return u.String()
	}
	return trimmed
}

// GitEnv returns the process environment plus variables that keep git from
// waiting on interactive credential or terminal prompts.
func GitEnv() []string {
	return append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
}
