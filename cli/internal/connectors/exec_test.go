package connectors

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInterpolate(t *testing.T) {
	got := Interpolate("issue {{trigger.issue.id}}", map[string]string{"trigger.issue.id": "f-1"})
	require.Equal(t, "issue f-1", got)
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