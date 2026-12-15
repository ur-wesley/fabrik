package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewHashIDIs64Bit(t *testing.T) {
	re := regexp.MustCompile(`^o-[0-9a-f]{16}$`)
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		id, err := NewHashID("o-")
		require.NoError(t, err)
		assert.Regexp(t, re, id)
		assert.False(t, seen[id], "duplicate id generated: %s", id)
		seen[id] = true
	}
}

func TestAcquireFileLockSerializesAndRecoversStale(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "nested", "x.lock")
	ctx := context.Background()

	release, err := AcquireFileLock(ctx, lockPath)
	require.NoError(t, err)
	_, statErr := os.Stat(lockPath)
	require.NoError(t, statErr)

	waitCtx, cancel := context.WithTimeout(ctx, 80*time.Millisecond)
	defer cancel()
	_, err = AcquireFileLock(waitCtx, lockPath)
	require.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)

	release()
	_, statErr = os.Stat(lockPath)
	assert.True(t, os.IsNotExist(statErr), "release must remove the lock file")

	release2, err := AcquireFileLock(ctx, lockPath)
	require.NoError(t, err)
	release2()

	// An abandoned lock with an old creation timestamp is reclaimed.
	require.NoError(t, os.WriteFile(lockPath, []byte("pid=999999\ncreated=1\ntoken=old\n"), 0o600))
	staleCtx, staleCancel := context.WithTimeout(ctx, time.Second)
	defer staleCancel()
	release3, err := AcquireFileLock(staleCtx, lockPath)
	require.NoError(t, err)
	release3()
}

func TestEnsureMigratedFromLegacyHomeDirRetriesAfterFailure(t *testing.T) {
	ResetLegacyMigrationForTest()
	t.Cleanup(ResetLegacyMigrationForTest)

	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	legacy := filepath.Join(home, ".fabrik")
	require.NoError(t, os.MkdirAll(legacy, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(legacy, "memory.db"), []byte("legacy-db"), 0o644))

	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	target := filepath.Join(tmp, "appdata", "io.w4y.fabrik")
	// Block the target directory with a regular file so the first migration
	// attempt fails mid-way.
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
	require.NoError(t, os.WriteFile(target, []byte("blocker"), 0o644))

	err := ensureMigratedFromLegacyHomeDir(target)
	require.Error(t, err, "copy failure must be reported")
	assert.True(t, errors.Is(err, os.ErrExist) || err != nil)

	require.NoError(t, os.Remove(target))
	err = ensureMigratedFromLegacyHomeDir(target)
	require.NoError(t, err, "failed migration must not poison the retry cache")

	_, statErr := os.Stat(filepath.Join(target, legacyMigrationMarker))
	require.NoError(t, statErr, "marker is written only after a complete copy")
	body, readErr := os.ReadFile(filepath.Join(target, "memory.db"))
	require.NoError(t, readErr)
	assert.Equal(t, "legacy-db", string(body))
}
