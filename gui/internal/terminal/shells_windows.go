//go:build windows

package terminal

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/ur-wesley/fabrik/gui/internal/proc"
)

func detectPlatformShells() []ShellProfile {
	var out []ShellProfile
	if cmd, ok := findExecutable("pwsh.exe", "pwsh"); ok {
		out = append(out, ShellProfile{
			ID:        "pwsh",
			Label:     "PowerShell 7",
			Command:   cmd,
			Args:      []string{"-NoLogo"},
			Icon:      "i-mdi-powershell",
			Available: true,
		})
	}
	if cmd, ok := findExecutable("powershell.exe", "powershell"); ok {
		out = append(out, ShellProfile{
			ID:        "powershell",
			Label:     "Windows PowerShell",
			Command:   cmd,
			Args:      []string{"-NoLogo"},
			Icon:      "i-mdi-powershell",
			Available: true,
		})
	}
	gitCandidates := []string{
		"C:\\Program Files\\Git\\bin\\bash.exe",
		"C:\\Program Files (x86)\\Git\\bin\\bash.exe",
	}
	if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
		gitCandidates = append(gitCandidates, filepath.Join(localApp, "Programs", "Git", "bin", "bash.exe"))
	}
	if prog64 := os.Getenv("ProgramW6432"); prog64 != "" {
		gitCandidates = append(gitCandidates, filepath.Join(prog64, "Git", "bin", "bash.exe"))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		gitCandidates = append(gitCandidates, filepath.Join(home, "scoop", "apps", "git", "current", "bin", "bash.exe"))
	}
	gitCandidates = append(gitCandidates, "bash.exe")
	if cmd, ok := findExecutable(gitCandidates...); ok {
		out = append(out, ShellProfile{
			ID:        "git-bash",
			Label:     "Git Bash",
			Command:   cmd,
			Args:      []string{"--login", "-i"},
			Icon:      "i-mdi-bash",
			Available: true,
		})
	}
	if cmd, ok := findExecutable("cmd.exe", "cmd"); ok {
		out = append(out, ShellProfile{
			ID:        "cmd",
			Label:     "Command Prompt",
			Command:   cmd,
			Args:      nil,
			Icon:      "i-mdi-console",
			Available: true,
		})
	}
	if cmd, ok := findExecutable("nu.exe", "nu"); ok {
		out = append(out, ShellProfile{
			ID:        "nu",
			Label:     "Nushell",
			Command:   cmd,
			Args:      nil,
			Icon:      "i-mdi-console",
			Available: true,
		})
	}
	if cmd, ok := findExecutable("C:\\msys64\\usr\\bin\\bash.exe"); ok {
		out = append(out, ShellProfile{
			ID:        "msys2",
			Label:     "MSYS2 Bash",
			Command:   cmd,
			Args:      []string{"--login", "-i"},
			Icon:      "i-mdi-bash",
			Available: true,
		})
	}
	if cmd, ok := findExecutable("wsl.exe"); ok {
		out = append(out, ShellProfile{
			ID:        "wsl",
			Label:     "WSL (Default)",
			Command:   cmd,
			Args:      nil,
			Icon:      "i-mdi-linux",
			Available: true,
		})
		for _, distro := range detectWSLDistros(cmd) {
			out = append(out, ShellProfile{
				ID:        "wsl:" + strings.ToLower(distro),
				Label:     "WSL · " + distro,
				Command:   cmd,
				Args:      []string{"-d", distro},
				Icon:      "i-mdi-linux",
				Available: true,
			})
		}
	}
	return out
}

func detectWSLDistros(wslPath string) []string {
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, wslPath, "-l", "-q")
	proc.HideWindow(cmd)
	raw, err := cmd.Output()
	if err != nil || len(raw) == 0 {
		return nil
	}
	return decodeWSLListOutput(raw)
}

func decodeWSLListOutput(raw []byte) []string {
	var text string
	if bytes.Contains(raw, []byte{0}) {
		if len(raw)%2 == 1 {
			raw = raw[:len(raw)-1]
		}
		u16 := make([]uint16, 0, len(raw)/2)
		for i := 0; i+1 < len(raw); i += 2 {
			u16 = append(u16, uint16(raw[i])|uint16(raw[i+1])<<8)
		}
		text = string(utf16.Decode(u16))
	} else {
		text = string(raw)
	}
	text = strings.TrimPrefix(text, "\ufeff")
	var distros []string
	seen := make(map[string]bool)
	for _, line := range strings.Split(text, "\n") {
		name := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if name == "" || strings.HasPrefix(strings.ToLower(name), "docker-desktop") {
			continue
		}
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		distros = append(distros, name)
	}
	return distros
}
