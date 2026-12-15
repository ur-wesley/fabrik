//go:build !windows

package connectors

import "os/exec"

func applyPlatformShellCommand(_ *exec.Cmd, _ string) {}
