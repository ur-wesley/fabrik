//go:build windows

package proc

import (
	"os/exec"
	"syscall"
	"testing"
)

func TestHideWindowSetsCreateNoWindow(t *testing.T) {
	HideWindow(nil)

	cmd := exec.CommandContext(t.Context(), "cmd.exe", "/C", "echo", "ok")
	HideWindow(cmd)
	if cmd.SysProcAttr == nil {
		t.Fatal("expected SysProcAttr to be initialized")
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatal("expected HideWindow to be true")
	}
	if cmd.SysProcAttr.CreationFlags&createNoWindow == 0 {
		t.Fatalf("expected CREATE_NO_WINDOW (%#x) in CreationFlags, got %#x", createNoWindow, cmd.SysProcAttr.CreationFlags)
	}
}

func TestHideWindowPreservesExistingFlagsAndSkipsIncompatible(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup}
	HideWindow(cmd)
	want := uint32(createNewProcessGroup | createNoWindow)
	if cmd.SysProcAttr.CreationFlags != want {
		t.Fatalf("CreationFlags = %#x, want %#x", cmd.SysProcAttr.CreationFlags, want)
	}

	for _, incompatible := range []uint32{createNewConsole, detachedProcess} {
		c2 := exec.CommandContext(t.Context(), "cmd.exe")
		c2.SysProcAttr = &syscall.SysProcAttr{CreationFlags: incompatible}
		HideWindow(c2)
		if c2.SysProcAttr.CreationFlags&createNoWindow != 0 {
			t.Fatalf("unexpected CREATE_NO_WINDOW when incompatible flag %#x is set", incompatible)
		}
	}
}

func TestDetachedAttrIncludesCreateNoWindow(t *testing.T) {
	attr := DetachedAttr()
	if !attr.HideWindow {
		t.Fatal("expected DetachedAttr HideWindow to be true")
	}
	want := uint32(createNewProcessGroup | createNoWindow)
	if attr.CreationFlags != want {
		t.Fatalf("DetachedAttr CreationFlags = %#x, want %#x", attr.CreationFlags, want)
	}
}
