package connectors

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInterpolate(t *testing.T) {
	got := Interpolate("issue {{trigger.issue.id}} on ${{ trigger.branch }}", map[string]string{
		"trigger.issue.id": "f-1",
		"trigger.branch":   "main",
	})
	require.Equal(t, "issue f-1 on main", got)
}

func TestRunShellBuiltinExitCode(t *testing.T) {
	ctx := context.Background()
	res, err := RunShell(ctx, ShellRequest{Command: "exit 2"})
	require.NoError(t, err)
	require.Equal(t, 2, res.ExitCode)
	require.NotContains(t, res.Stderr, "executable file not found")
}

func TestHasShellMetaRoutesBuiltinsAndOperators(t *testing.T) {
	needsShell := []string{
		"exit 2", "cd sub", "export X=1", "unset X", "eval echo hi", "exec ls",
		"source env.sh", ". ./env.sh", "echo hi > out.txt", "cat < in.txt",
		"sleep 1 &", "echo `date`", "echo $(pwd)", "echo a\necho b",
	}
	for _, tc := range needsShell {
		require.True(t, hasShellMeta(tc), "expected shell routing for %q", tc)
	}
	direct := []string{"echo hi", "rtk git status", "go test ./...", "git status", "rtk.exe git status"}
	for _, tc := range direct {
		require.False(t, hasShellMeta(tc), "expected direct exec for %q", tc)
	}
}

func TestRunShellStreamingOnChunk(t *testing.T) {
	ctx := context.Background()
	cmd := "echo stream-one && echo stream-two 1>&2"
	if os.Getenv("OS") == "Windows_NT" {
		cmd = "echo stream-one && echo stream-two 1>&2"
	}
	var chunks []string
	res, err := RunShell(ctx, ShellRequest{
		Command: cmd,
		OnChunk: func(stream, chunk string) {
			chunks = append(chunks, stream+":"+chunk)
		},
	})
	require.NoError(t, err)
	require.Equal(t, 0, res.ExitCode)
	require.Contains(t, res.Stdout, "stream-one")
	require.Contains(t, res.Stderr, "stream-two")
	require.NotEmpty(t, chunks)
}

func TestRunShellEcho(t *testing.T) {
	ctx := context.Background()
	cmd := "echo hello"
	if os.Getenv("OS") == "Windows_NT" {
		cmd = "cmd /c echo hello"
	}
	res, err := RunShell(ctx, ShellRequest{Command: cmd})
	require.NoError(t, err)
	require.Equal(t, 0, res.ExitCode)
	require.Contains(t, res.Stdout, "hello")
}

func TestRunShellChainedSubdirCommand(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	require.NoError(t, os.MkdirAll(sub, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(sub, "ok.txt"), []byte("chain-ok"), 0o644))

	cmd := "cd sub && cat ok.txt"
	if os.Getenv("OS") == "Windows_NT" {
		cmd = "cd sub && type ok.txt"
	}
	res, err := RunShell(ctx, ShellRequest{Dir: root, Command: cmd})
	require.NoError(t, err)
	require.Equal(t, 0, res.ExitCode)
	require.Contains(t, res.Stdout, "chain-ok")
}

func TestRunShellWithRTKRewriteAndDisabledFallback(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	var fakeRTK string
	if os.Getenv("OS") == "Windows_NT" {
		fakeRTK = filepath.Join(dir, "rtk.cmd")
		script := `@echo off
if "%~1"=="rewrite" (
  if "%~2"=="git status" (
    echo rtk git status
    exit /b 3
  )
  exit /b 1
)
echo rewritten:%*:%RTK_BIN%
`
		require.NoError(t, os.WriteFile(fakeRTK, []byte(script), 0o755))
	} else {
		fakeRTK = filepath.Join(dir, "rtk")
		script := `#!/bin/sh
if [ "$1" = "rewrite" ]; then
  if [ "$2" = "git status" ]; then
    echo "rtk git status"
    exit 3
  fi
  exit 1
fi
echo "rewritten:$*:$RTK_BIN"
`
		require.NoError(t, os.WriteFile(fakeRTK, []byte(script), 0o755))
	}

	res, err := RunShell(ctx, ShellRequest{
		Command: "git status",
		RTK: &ShellRTKOptions{
			Enabled:     true,
			AutoRewrite: true,
			Bin:         fakeRTK,
		},
	})
	require.NoError(t, err)
	require.Equal(t, 0, res.ExitCode)
	require.Contains(t, res.Stdout, "rewritten:git status:")
	require.Contains(t, res.Stdout, fakeRTK)

	// Disabled RTK must not rewrite.
	echoCmd := "echo raw-ok"
	if os.Getenv("OS") == "Windows_NT" {
		echoCmd = "cmd /c echo raw-ok"
	}
	res2, err := RunShell(ctx, ShellRequest{
		Command: echoCmd,
		RTK:     &ShellRTKOptions{Enabled: false, AutoRewrite: true, Bin: fakeRTK},
	})
	require.NoError(t, err)
	require.Contains(t, res2.Stdout, "raw-ok")
}
