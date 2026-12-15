package store

import (
	"context"
	"errors"
	"fmt"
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

func TestAcquireFileLockSerializesAndNeverDeletesLiveLock(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "nested", "x.lock")
	ctx := context.Background()

	release, err := AcquireFileLock(ctx, lockPath)
	require.NoError(t, err)
	liveBody, readErr := os.ReadFile(lockPath)
	require.NoError(t, readErr)
	assert.Contains(t, string(liveBody), "pid=")
	require.NoError(t, os.Chtimes(lockPath, time.Unix(1, 0), time.Unix(1, 0)))

	waitCtx, cancel := context.WithTimeout(ctx, 80*time.Millisecond)
	defer cancel()
	_, err = AcquireFileLock(waitCtx, lockPath)
	require.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)

	// The live lock file must not be deleted or overwritten by a waiter, even
	// with an ancient mtime.
	bodyAfterWait, readErr := os.ReadFile(lockPath)
	require.NoError(t, readErr)
	assert.Equal(t, string(liveBody), string(bodyAfterWait))

	release()
	// The lock path stays on disk; releasing unlocks the OS lock, allowing a
	// fresh acquisition to overwrite the metadata.
	release2, err := AcquireFileLock(ctx, lockPath)
	require.NoError(t, err)
	newBody, readErr := os.ReadFile(lockPath)
	require.NoError(t, readErr)
	assert.NotEqual(t, string(liveBody), string(newBody))
	release2()
}

func TestProbeFileLockLeavesMetadataUntouchedAndReleases(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "probe.lock")
	ctx := context.Background()

	release, err := AcquireFileLock(ctx, lockPath)
	require.NoError(t, err)
	release()
	before, err := os.ReadFile(lockPath)
	require.NoError(t, err)

	probeRelease, ok, err := ProbeFileLock(lockPath)
	require.NoError(t, err)
	require.True(t, ok, "unlocked probe must acquire")
	require.NotNil(t, probeRelease)
	during, err := os.ReadFile(lockPath)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(during), "probe must not rewrite lock metadata")

	probeRelease()
	again, ok, err := ProbeFileLock(lockPath)
	require.NoError(t, err)
	require.True(t, ok, "released probe must be reacquirable")
	again()
}

func TestProbeFileLockReturnsBusyWithoutWaitingOrMutating(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "probe-held.lock")
	ctx := context.Background()

	release, err := AcquireFileLock(ctx, lockPath)
	require.NoError(t, err)
	defer release()
	before, err := os.ReadFile(lockPath)
	require.NoError(t, err)

	start := time.Now()
	probeRelease, ok, err := ProbeFileLock(lockPath)
	elapsed := time.Since(start)
	require.NoError(t, err)
	assert.False(t, ok, "probe must report busy while AcquireFileLock is held")
	assert.Nil(t, probeRelease)
	assert.Less(t, elapsed, 100*time.Millisecond, "probe must not block on a held lock")
	after, err := os.ReadFile(lockPath)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after), "busy probe must not mutate lock metadata")
}

func TestAcquireFileLockReclaimsDeadPIDLockFile(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "dead.lock")
	require.NoError(t, os.WriteFile(lockPath,
		[]byte("pid=999999\ncreated=1\ntoken=dead\n"), 0o600))

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	release, err := AcquireFileLock(ctx, lockPath)
	require.NoError(t, err, "a dead process's unlocked lock file must be reclaimable")
	body, readErr := os.ReadFile(lockPath)
	require.NoError(t, readErr)
	assert.Contains(t, string(body), fmt.Sprintf("pid=%d", os.Getpid()))
	release()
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
