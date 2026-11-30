//go:build windows

package exec

import (
	"context"
	osexec "os/exec"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHideWindowSetsCreateNoWindow(t *testing.T) {
	HideWindow(nil)

	cmd := osexec.CommandContext(context.Background(), "cmd.exe", "/C", "echo", "ok")
	HideWindow(cmd)
	require.NotNil(t, cmd.SysProcAttr)
	assert.True(t, cmd.SysProcAttr.HideWindow)
	assert.NotZero(t, cmd.SysProcAttr.CreationFlags&createNoWindow)
}

func TestHideWindowPreservesExistingFlags(t *testing.T) {
	cmd := osexec.CommandContext(context.Background(), "cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000200}
	HideWindow(cmd)
	assert.True(t, cmd.SysProcAttr.HideWindow)
	assert.Equal(t, uint32(0x00000200|createNoWindow), cmd.SysProcAttr.CreationFlags)
}

func TestHideWindowSkipsCreateNoWindowWhenIncompatibleFlagSet(t *testing.T) {
	for _, flag := range []uint32{createNewConsole, detachedProcess} {
		cmd := osexec.CommandContext(context.Background(), "cmd.exe")
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flag}
		HideWindow(cmd)
		assert.True(t, cmd.SysProcAttr.HideWindow)
		assert.Zero(t, cmd.SysProcAttr.CreationFlags&createNoWindow)
	}
}
