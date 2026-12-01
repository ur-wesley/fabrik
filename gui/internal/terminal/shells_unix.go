//go:build !windows

package terminal

import (
	"os"
	"path/filepath"
	"strings"
)

func detectPlatformShells() []ShellProfile {
	var out []ShellProfile
	seenCmd := make(map[string]bool)
	add := func(id, label, icon string, candidates ...string) {
		cmd, ok := findExecutable(candidates...)
		if !ok || seenCmd[cmd] {
			return
		}
		seenCmd[cmd] = true
		out = append(out, ShellProfile{
			ID:        id,
			Label:     label,
			Command:   cmd,
			Args:      []string{"-l"},
			Icon:      icon,
			Available: true,
		})
	}
	if envShell := strings.TrimSpace(os.Getenv("SHELL")); envShell != "" {
		base := filepath.Base(envShell)
		add(base, base, "i-mdi-console", envShell)
	}
	add("zsh", "Zsh", "i-mdi-console", "/bin/zsh", "/usr/bin/zsh", "zsh")
	add("bash", "Bash", "i-mdi-bash", "/bin/bash", "/usr/bin/bash", "bash")
	add("fish", "Fish", "i-mdi-console", "/usr/bin/fish", "/opt/homebrew/bin/fish", "fish")
	add("nu", "Nushell", "i-mdi-console", "nu")
	add("pwsh", "PowerShell", "i-mdi-powershell", "pwsh")
	add("sh", "POSIX sh", "i-mdi-console", "/bin/sh", "sh")
	return out
}
