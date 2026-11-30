//go:build windows

package launcher

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

const windowsNewProcessGroup = 0x00000200

// BuildWindowsExplorerDirCmdLine formats the explorer.exe command line for opening a directory.
func BuildWindowsExplorerDirCmdLine(dir string) string {
	return fmt.Sprintf(`explorer.exe "%s"`, filepath.Clean(dir))
}

// BuildWindowsExplorerSelectCmdLine formats the explorer.exe command line for selecting a file.
func BuildWindowsExplorerSelectCmdLine(absPath string) string {
	return fmt.Sprintf(`explorer.exe /select,"%s"`, filepath.Clean(absPath))
}

func openDirInWindowsExplorer(dir string) error {
	path, ok := LookupOnPath("explorer.exe")
	if !ok {
		path = "explorer.exe"
	}
	cmd := exec.Command(path) //nolint:noctx,gosec // fixed explorer binary, dir via CmdLine
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windowsNewProcessGroup,
		CmdLine:       BuildWindowsExplorerDirCmdLine(dir),
	}
	return cmd.Start()
}

func revealFileInWindowsExplorer(absPath string) error {
	path, ok := LookupOnPath("explorer.exe")
	if !ok {
		path = "explorer.exe"
	}
	cmd := exec.Command(path) //nolint:noctx,gosec // fixed explorer binary, path via CmdLine
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windowsNewProcessGroup,
		CmdLine:       BuildWindowsExplorerSelectCmdLine(absPath),
	}
	return cmd.Start()
}

// openSystemDefaultWindows invokes Win32 ShellExecuteW directly so cmd.exe
// metacharacters (&, |, >, ^, %) in file paths or URLs can never be interpreted.
func openSystemDefaultWindows(target string) error {
	verbPtr, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	filePtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verbPtr, filePtr, nil, nil, windows.SW_SHOWNORMAL)
}
