//go:build windows

package selfupdate

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func stubSwapSeams(t *testing.T, rename error, launch error, reboot error) (launched *bool, rebooted *bool) {
	t.Helper()
	oldRename, oldLaunch, oldReboot := renameFile, launchHelperFn, scheduleRebootFn
	launched = new(bool)
	rebooted = new(bool)
	renameFile = func(_, _ string) error { return rename }
	launchHelperFn = func(_ string, _ int, _, _ string) error {
		*launched = true
		return launch
	}
	scheduleRebootFn = func(_, _ string) error {
		*rebooted = true
		return reboot
	}
	t.Cleanup(func() {
		renameFile, launchHelperFn, scheduleRebootFn = oldRename, oldLaunch, oldReboot
	})
	return launched, rebooted
}

func TestHelperScriptContent(t *testing.T) {
	staged := `C:\tmp\fabrik.exe.new`
	exe := `C:\tmp\fabrik.exe`
	s := helperScript(staged, exe)
	// Waits on the updater PID passed as arg %1.
	assert.Contains(t, s, "tasklist")
	assert.Contains(t, s, "%~1")
	// Moves staged over exe in a retry loop (~30s+ cover for lingering children).
	assert.Contains(t, s, "move /Y")
	assert.Contains(t, s, staged)
	assert.Contains(t, s, exe)
	assert.Contains(t, s, "goto retry")
	// Self-deletes on success.
	assert.Contains(t, s, `del "%~f0"`)
}

func TestSwapFastPathUnchanged(t *testing.T) {
	exe := fakeExe(t, "old-binary")
	bin := fakeExe(t, "new-binary")
	note, err := swap(exe, bin)
	require.NoError(t, err)
	assert.Equal(t, "", note, "fast path returns no note")
	got, err := os.ReadFile(exe)
	require.NoError(t, err)
	assert.Equal(t, "new-binary", string(got))
	rollback, err := os.ReadFile(exe + ".old")
	require.NoError(t, err)
	assert.Equal(t, "old-binary", string(rollback))
}

func TestSwapLockedPathUsesHelper(t *testing.T) {
	exe := fakeExe(t, "old-binary")
	bin := fakeExe(t, "new-binary")
	launched, rebooted := stubSwapSeams(t, errors.New("access denied"), nil, nil)

	note, err := swap(exe, bin)
	require.NoError(t, err, "locked path must return success-note, not error")
	assert.Contains(t, note, "will apply on exit")
	assert.Contains(t, note, exe+".old")

	assert.True(t, *launched, "detached helper must be launched")
	assert.False(t, *rebooted, "reboot fallback must NOT be attempted when helper launches")

	helper := exe + ".update.cmd"
	raw, err := os.ReadFile(helper)
	require.NoError(t, err, "helper script must be written next to exe")
	assert.Contains(t, string(raw), "move /Y")
	assert.Contains(t, string(raw), `del "%~f0"`)

	// Backup of the running image is kept; staged binary waits for the helper.
	rollback, err := os.ReadFile(exe + ".old")
	require.NoError(t, err)
	assert.Equal(t, "old-binary", string(rollback))
	staged, err := os.ReadFile(exe + ".new")
	require.NoError(t, err)
	assert.Equal(t, "new-binary", string(staged))
}

func TestSwapHelperLaunchFailureFallsBackToReboot(t *testing.T) {
	exe := fakeExe(t, "old-binary")
	bin := fakeExe(t, "new-binary")
	launched, rebooted := stubSwapSeams(t, errors.New("locked"), errors.New("no launcher"), nil)

	_, err := swap(exe, bin)
	require.Error(t, err)
	assert.True(t, *launched)
	assert.True(t, *rebooted, "MoveFileEx reboot must be attempted last, after helper launch fails")
	assert.Contains(t, err.Error(), "reboot")
}

func TestSwapHelperAndRebootBothFail(t *testing.T) {
	exe := fakeExe(t, "old-binary")
	bin := fakeExe(t, "new-binary")
	_, rebooted := stubSwapSeams(t, errors.New("locked"), errors.New("no launcher"), errors.New("Zugriff verweigert"))

	_, err := swap(exe, bin)
	require.Error(t, err)
	assert.True(t, *rebooted)
	assert.Contains(t, err.Error(), "replace locked binary")
}

func TestUpdateDeferredHelperPathExitsZero(t *testing.T) {
	srv, _ := stubRelease(t, "v1.1.0", "fabrik-linux-amd64", false, false)
	exe := fakeExe(t, "old-binary")
	launched, _ := stubSwapSeams(t, errors.New("locked: image in use"), nil, nil)

	var out bytes.Buffer
	require.NoError(t, Update(context.Background(), Config{Yes: true}, Deps{
		Out:         &out,
		APIBase:     srv.URL,
		Client:      srv.Client(),
		ExecPath:    exe,
		PlatformKey: func() (string, error) { return "linux_amd64", nil },
		Current:     "1.0.0",
	}))
	assert.True(t, *launched)
	assert.Contains(t, out.String(), "will apply on exit")
	assert.Contains(t, out.String(), "Update to v1.1.0 pending")
	assert.NotContains(t, out.String(), "Updated to v1.1.0")
}

func TestSwapHelperFileNextToExe(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "fabrik.exe")
	require.NoError(t, os.WriteFile(exe, []byte("old"), 0o755))
	bin := filepath.Join(dir, "dl.bin")
	require.NoError(t, os.WriteFile(bin, []byte("new"), 0o755))
	stubSwapSeams(t, errors.New("locked"), nil, nil)

	note, err := swap(exe, bin)
	require.NoError(t, err)
	assert.Contains(t, note, "backup at")
	assert.FileExists(t, exe+".update.cmd")
}
