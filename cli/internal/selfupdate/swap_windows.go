//go:build windows

package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"unsafe"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
)

var (
	//nolint:gochecknoglobals // lazy DLL handles, process-wide
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	//nolint:gochecknoglobals // lazy proc handle, process-wide
	procMoveFileEx = kernel32.NewProc("MoveFileExW")
)

// MOVEFILE_DELAY_UNTIL_REBOOT schedules the move for the next boot,
// when the running image is no longer locked.
const movefileDelayUntilReboot = 0x4

// Injectable seams for tests (defaults are the real implementations).
var (
	//nolint:gochecknoglobals // test seam for rename
	renameFile = os.Rename
	// scheduleRebootFn is the last-resort reboot-scheduled replace.
	//
	//nolint:gochecknoglobals // test seam for reboot schedule
	scheduleRebootFn = moveFileExDelayUntilReboot
	// launchHelperFn launches the detached replace helper.
	//
	//nolint:gochecknoglobals // test seam for helper launch
	launchHelperFn = launchHelperDetached
	// updaterPID is the PID the helper waits on before replacing.
	//
	//nolint:gochecknoglobals // test seam for PID
	updaterPID = os.Getpid
)

// swap installs bin over exe on Windows.
//
// A running .exe is locked: it can neither be renamed nor overwritten
// in place (os.Rename / copy-onto fail with access denied). So:
//  1. Stage the new binary as exe.new and back up the running exe to
//     exe.old by copy (reading a running image is allowed).
//  2. Fast path: rename exe.new onto exe. Works when exe is not locked
//     (tests, copies that are not executing).
//  3. Locked path: write a detached helper (exe.update.cmd, no admin
//     needed when the install dir is user-writable — which staging
//     already proves) that waits for the updater PID to exit, retries
//     the move in a loop, and deletes itself. Returns a non-empty note
//     with nil error so the caller reports success (exit 0).
//  4. Last resort: if the helper cannot be written or launched, fall
//     back to MoveFileEx DELAY_UNTIL_REBOOT (requires admin for the
//     HKLM Session Manager key) and report that a reboot is required.
func swap(exe, bin string) (string, error) {
	old := exe + ".old"
	// stale rollback from a previous run
	if rmErr := os.Remove(old); rmErr != nil && !os.IsNotExist(rmErr) {
		return "", rmErr
	}

	staged := exe + ".new"
	// stale stage from a previous run
	if rmErr := os.Remove(staged); rmErr != nil && !os.IsNotExist(rmErr) {
		return "", rmErr
	}
	if err := fileutil.CopyFile(bin, staged, fileutil.ExePerm); err != nil {
		return "", fmt.Errorf("stage new binary: %w", err)
	}
	// Best-effort backup by copy; reads of the running image are allowed.
	if err := fileutil.CopyFile(exe, old, fileutil.ExePerm); err != nil {
		if rmErr := os.Remove(staged); rmErr != nil && !os.IsNotExist(rmErr) {
			return "", rmErr
		}
		return "", fmt.Errorf("backup current binary: %w", err)
	}
	if err := renameFile(staged, exe); err == nil {
		return "", nil
	}
	// Locked path: detached helper, no admin required.
	helper := exe + ".update.cmd"
	//nolint:gosec // G306: helper batch script, user-writable dir already proven
	if err := os.WriteFile(helper, []byte(helperScript(staged, exe)), fileutil.ConfigPerm); err != nil {
		return fallbackReboot(staged, exe, old, fmt.Errorf("write update helper: %w", err))
	}
	if err := launchHelperFn(helper, updaterPID(), staged, exe); err != nil {
		return fallbackReboot(staged, exe, old, err)
	}
	return fmt.Sprintf("update staged, will apply on exit (backup at %s)", old), nil
}

// fallbackReboot is the last resort when the helper path fails: schedule
// the replace for the next boot (needs admin) and report accordingly.
func fallbackReboot(staged, exe, old string, cause error) (string, error) {
	if err := scheduleRebootFn(staged, exe); err != nil {
		return "", fmt.Errorf("replace locked binary: %w: %w", cause, err)
	}
	return "", fmt.Errorf("update staged at %s — reboot to complete the replace of %s (backup at %s)", staged, exe, old)
}

// helperScript returns the batch helper that replaces the locked exe.
// The updater PID is passed as %1 at launch (see launchHelperDetached);
// staged/exe are embedded quoted. The helper waits for the updater PID
// to exit (covers lingering `fabrik mcp` children held by IDEs via the
// ~30s move retry loop), moves staged over exe, and deletes itself.
func helperScript(staged, exe string) string {
	return "@echo off\r\n" +
		"rem fabrik self-update helper: waits for updater PID (%1), then moves staged over exe\r\n" +
		"set \"UPD_PID=%~1\"\r\n" +
		fmt.Sprintf("set \"UPD_SRC=%s\"\r\n", staged) +
		fmt.Sprintf("set \"UPD_DST=%s\"\r\n", exe) +
		":waitpid\r\n" +
		"if \"%UPD_PID%\"==\"\" goto replace\r\n" +
		"tasklist /FI \"PID eq %UPD_PID%\" 2>NUL | find \"%UPD_PID%\" >NUL\r\n" +
		"if not errorlevel 1 (\r\n" +
		"  ping -n 2 127.0.0.1 >NUL\r\n" +
		"  goto waitpid\r\n" +
		")\r\n" +
		":replace\r\n" +
		"set /a UPD_TRIES=0\r\n" +
		":retry\r\n" +
		"move /Y \"%UPD_SRC%\" \"%UPD_DST%\" >NUL\r\n" +
		"if exist \"%UPD_SRC%\" (\r\n" +
		"  set /a UPD_TRIES+=1\r\n" +
		"  if %UPD_TRIES% GEQ 60 (\r\n" +
		"    exit /b 1\r\n" +
		"  )\r\n" +
		"  ping -n 2 127.0.0.1 >NUL\r\n" +
		"  goto retry\r\n" +
		")\r\n" +
		"del \"%~f0\"\r\n"
}

// launchHelperDetached runs the helper without a console window flash and
// without waiting: cmd /C start "" /B keeps it detached after the updater
// exits, HideWindow avoids popping a console.
func launchHelperDetached(helper string, pid int, staged, exe string) error {
	//nolint:gosec // G204: launches our own update helper
	cmd := exec.CommandContext(
		context.Background(),
		"cmd.exe",
		"/C",
		"start",
		"",
		"/B",
		helper,
		strconv.Itoa(pid),
		staged,
		exe,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.Stdin = nil
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		//nolint:errcheck,gosec // best-effort wait reaps the short-lived `cmd /C start` launcher process.
		cmd.Wait()
	}()
	return nil
}

func moveFileExDelayUntilReboot(src, dst string) error {
	src16, err := syscall.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	dst16, err := syscall.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	r1, _, e1 := procMoveFileEx.Call(
		//nolint:gosec // G103: Win32 API requires unsafe pointers
		uintptr(unsafe.Pointer(src16)),
		//nolint:gosec // G103: Win32 API requires unsafe pointers
		uintptr(unsafe.Pointer(dst16)),
		uintptr(movefileDelayUntilReboot),
	)
	if r1 == 0 {
		if e1 != nil && !errors.Is(e1, syscall.Errno(0)) {
			return e1
		}
		return fmt.Errorf("MoveFileEx failed")
	}
	return nil
}
