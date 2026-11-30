package terminal

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func findExecutable(candidates ...string) (string, bool) {
	for _, c := range candidates {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if filepath.IsAbs(c) {
			if info, err := os.Stat(c); err == nil && !info.IsDir() {
				return c, true
			}
			continue
		}
		if resolved, err := exec.LookPath(c); err == nil {
			return resolved, true
		}
	}
	return "", false
}

// DetectShells returns shell profiles available on the current OS.
func DetectShells() []ShellProfile {
	var profiles []ShellProfile
	if runtime.GOOS == "windows" {
		profiles = detectWindowsShells()
	} else {
		profiles = detectUnixShells()
	}
	hasDefault := false
	for i := range profiles {
		if profiles[i].Available && !hasDefault {
			profiles[i].Default = true
			hasDefault = true
		}
	}
	return profiles
}

func resolveShellProfile(shellID string) (ShellProfile, error) {
	shells := DetectShells()
	if len(shells) == 0 {
		return ShellProfile{}, errors.New("no interactive shell found on host")
	}
	wanted := strings.TrimSpace(strings.ToLower(shellID))
	if wanted != "" {
		for _, sh := range shells {
			if strings.ToLower(sh.ID) == wanted {
				return sh, nil
			}
		}
	}
	for _, sh := range shells {
		if sh.Default {
			return sh, nil
		}
	}
	return shells[0], nil
}

func mergeTerminalEnv(repoDir string) []string {
	env := os.Environ()
	filtered := make([]string, 0, len(env)+4)
	for _, kv := range env {
		upper := strings.ToUpper(kv)
		if strings.HasPrefix(upper, "TERM=") ||
			strings.HasPrefix(upper, "COLORTERM=") ||
			strings.HasPrefix(upper, "TERM_PROGRAM=") {
			continue
		}
		filtered = append(filtered, kv)
	}
	filtered = append(filtered,
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"TERM_PROGRAM=FabrikTerminal",
	)
	if repoDir != "" {
		filtered = append(filtered, "FABRIK_PROJECT="+repoDir)
	}
	return filtered
}
