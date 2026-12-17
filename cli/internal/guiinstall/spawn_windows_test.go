//go:build windows

package guiinstall

import (
	"os/exec"
	"testing"
)

func TestConfigureDetachedProcessHideWindowFollowsBackground(t *testing.T) {
	for _, background := range []bool{true, false} {
		cmd := exec.CommandContext(t.Context(), "cmd")
		configureDetachedProcess(cmd, background)
		attr := cmd.SysProcAttr
		if attr == nil {
			t.Fatalf("background=%v: SysProcAttr = nil, want *syscall.SysProcAttr", background)
		}
		if attr.HideWindow != background {
			t.Fatalf("background=%v: HideWindow = %v, want %v", background, attr.HideWindow, background)
		}
		if attr.CreationFlags&createNoWindow == 0 {
			t.Fatalf("background=%v: CreationFlags = %#x, want createNoWindow", background, attr.CreationFlags)
		}
	}
}
