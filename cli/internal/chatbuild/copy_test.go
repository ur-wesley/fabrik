package chatbuild

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCopyTreePrunesExcludedDirectories(t *testing.T) {
	src := t.TempDir()
	writeRepoFile(t, src, "a.txt", "a")
	writeRepoFile(t, src, "lib/b.dart", "b")
	writeRepoFile(t, src, ".git/config", "[core]")
	writeRepoFile(t, src, "node_modules/pkg/index.js", "x")
	writeRepoFile(t, src, "build/old.js", "old")

	dst := t.TempDir()
	stats, err := copyTree(context.Background(), src, dst, projectCopyLimits())
	require.NoError(t, err)

	assert.FileExists(t, filepath.Join(dst, "a.txt"))
	assert.FileExists(t, filepath.Join(dst, "lib", "b.dart"))
	assert.NoFileExists(t, filepath.Join(dst, ".git"))
	assert.NoFileExists(t, filepath.Join(dst, "node_modules"))
	assert.NoFileExists(t, filepath.Join(dst, "build"))
	assert.Equal(t, 2, stats.files)
	assert.Equal(t, 3, stats.skipped)
}

func TestCopyTreeSkipsSymlinks(t *testing.T) {
	outside := t.TempDir()
	writeRepoFile(t, outside, "secret.txt", "secret")

	src := t.TempDir()
	writeRepoFile(t, src, "real.txt", "real")
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(src, "link.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(src, "linkdir")); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}

	dst := t.TempDir()
	stats, err := copyTree(context.Background(), src, dst, projectCopyLimits())
	require.NoError(t, err)

	assert.FileExists(t, filepath.Join(dst, "real.txt"))
	assert.NoFileExists(t, filepath.Join(dst, "link.txt"))
	assert.NoFileExists(t, filepath.Join(dst, "linkdir", "secret.txt"))
	assert.Equal(t, 1, stats.files)
	assert.Equal(t, 2, stats.skipped)
}

func TestCopyTreeFileLimit(t *testing.T) {
	src := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		writeRepoFile(t, src, name, name)
	}
	dst := t.TempDir()
	lim := copyLimits{maxFiles: 2, maxBytes: maxProjectBytes}

	_, err := copyTree(context.Background(), src, dst, lim)
	require.Error(t, err)
	assert.True(t, errors.Is(err, errCopyLimit), "expected copy limit error, got %v", err)
}

func TestCopyTreeByteLimit(t *testing.T) {
	src := t.TempDir()
	writeRepoFile(t, src, "big.bin", string(make([]byte, 100)))
	dst := t.TempDir()
	lim := copyLimits{maxFiles: 10, maxBytes: 50}

	_, err := copyTree(context.Background(), src, dst, lim)
	require.Error(t, err)
	assert.True(t, errors.Is(err, errCopyLimit), "expected copy limit error, got %v", err)
}

func TestCopyTreeHonorsCanceledContext(t *testing.T) {
	src := t.TempDir()
	writeRepoFile(t, src, "a.txt", "a")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := copyTree(ctx, src, t.TempDir(), projectCopyLimits())
	require.Error(t, err)
	assert.True(t, errors.Is(err, context.Canceled), "expected cancellation, got %v", err)
}

func TestCopyTreePreservesPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits are inert on Windows")
	}
	src := t.TempDir()
	writeRepoFile(t, src, "tool.sh", "#!/bin/sh\n")
	require.NoError(t, os.Chmod(filepath.Join(src, "tool.sh"), 0o750))

	dst := t.TempDir()
	_, err := copyTree(context.Background(), src, dst, projectCopyLimits())
	require.NoError(t, err)

	info, err := os.Stat(filepath.Join(dst, "tool.sh"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o750), info.Mode().Perm())
}

func TestCopyTreePreservesContents(t *testing.T) {
	src := t.TempDir()
	writeRepoFile(t, src, "docs/readme.md", "# title\n")
	dst := t.TempDir()

	_, err := copyTree(context.Background(), src, dst, projectCopyLimits())
	require.NoError(t, err)

	body, err := os.ReadFile(filepath.Join(dst, "docs", "readme.md"))
	require.NoError(t, err)
	assert.Equal(t, "# title\n", string(body))
}
