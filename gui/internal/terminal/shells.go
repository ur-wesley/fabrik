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
			if info, err := os.Stat(c); err == nil && !info.IsDir() { //nolint:gosec // validated shell path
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

func mergeTerminalEnv(repoDir string, extra []string) []string {
	env := os.Environ()
	filtered := make([]string, 0, len(env)+4+len(extra))
	type kv struct {
		key string
		val string
	}
	var extraKVs []kv
	for _, item := range extra {
		if k, v, ok := strings.Cut(item, "="); ok && strings.TrimSpace(k) != "" {
			extraKVs = append(extraKVs, kv{key: k, val: v})
		}
	}
	isOverridden := func(k string) bool {
		if strings.EqualFold(k, "TERM") ||
			strings.EqualFold(k, "COLORTERM") ||
			strings.EqualFold(k, "TERM_PROGRAM") {
			return true
		}
		if repoDir != "" && strings.EqualFold(k, "FABRIK_PROJECT") {
			return true
		}
		for _, ex := range extraKVs {
			if (runtime.GOOS == "windows" && strings.EqualFold(k, ex.key)) || k == ex.key {
				return true
			}
		}
		return false
	}
	for _, entry := range env {
		k, _, ok := strings.Cut(entry, "=")
		if !ok || isOverridden(k) {
			continue
		}
		filtered = append(filtered, entry)
	}
	filtered = append(filtered,
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"TERM_PROGRAM=FabrikTerminal",
	)
	if repoDir != "" {
		filtered = append(filtered, "FABRIK_PROJECT="+repoDir)
	}
	for _, ex := range extraKVs {
		filtered = append(filtered, ex.key+"="+ex.val)
	}
	return filtered
}
