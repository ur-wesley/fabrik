package flowtrigger

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInstallAndUninstallGitHooksPreservesCustomHook(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "init")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))

	hooksDir, err := ResolveHooksDir(ctx, dir)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(hooksDir, 0o755))

	preCommit := filepath.Join(hooksDir, "pre-commit")
	require.NoError(t, os.WriteFile(preCommit, []byte("#!/bin/sh\necho custom-hook\n"), 0o755))

	st, err := InstallHooks(ctx, dir, []string{"pre-commit", "pre-push"})
	require.NoError(t, err)
	require.True(t, st.AllSynced)

	b, err := os.ReadFile(preCommit)
	require.NoError(t, err)
	require.Contains(t, string(b), "echo custom-hook")
	require.Contains(t, string(b), hookMarkerBegin)

	// Idempotent re-install must not duplicate marker block.
	_, err = InstallHooks(ctx, dir, []string{"pre-commit"})
	require.NoError(t, err)

	_, err = UninstallHooks(ctx, dir)
	require.NoError(t, err)

	afterPreCommit, err := os.ReadFile(preCommit)
	require.NoError(t, err)
	require.Contains(t, string(afterPreCommit), "echo custom-hook")
	require.NotContains(t, string(afterPreCommit), hookMarkerBegin)

	// pre-push had no custom script so uninstall removes it completely.
	_, err = os.Stat(filepath.Join(hooksDir, "pre-push"))
	require.True(t, os.IsNotExist(err))
}
