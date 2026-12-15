//go:build windows

package connectors

import (
	"os/exec"
	"strings"
	"syscall"
)

// applyPlatformShellCommand supplies cmd.exe's command line directly through
// SysProcAttr.CmdLine. Go's default Windows argument escaping uses CRT-style
// backslash-quote escaping, which cmd.exe does not parse the same way; raw
// /D /S /C quoting keeps embedded double quotes intact.
func applyPlatformShellCommand(cmd *exec.Cmd, cmdLine string) {
	exe := cmd.Path
	if exe == "" {
		exe = "cmd.exe"
	}
	if strings.ContainsAny(exe, " \t") && !strings.HasPrefix(exe, `"`) {
		exe = `"` + exe + `"`
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: exe + ` /D /S /C "` + cmdLine + `"`,
	}
	cmd.Args = []string{"cmd", "/D", "/S", "/C", cmdLine}
}
