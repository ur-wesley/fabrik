//go:build windows

package t3engine

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/ur-wesley/fabrik/gui/internal/proc"
	"golang.org/x/sys/windows"
)

// processTree owns a Windows Job Object configured with
// JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE so t3's whole child process tree
// (including Electron children launched by t3.cmd) is terminated when the
// supervisor stops it or Fabrik exits.
type processTree struct {
	mu  sync.Mutex
	job windows.Handle
}

// newPlatformCommand builds a hidden command for binary. Windows .cmd/.bat
// launchers are executed through cmd.exe with an explicit command line so
// quoting for paths containing spaces survives cmd.exe parsing.
func newPlatformCommand(binary string, args []string) (*exec.Cmd, *processTree) {
	ext := strings.ToLower(filepath.Ext(binary))
	var cmd *exec.Cmd
	if ext == ".cmd" || ext == ".bat" {
		cmd = exec.Command("cmd.exe")
		cmd.Args = append([]string{"cmd.exe", "/D", "/S", "/C", binary}, args...)
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: windowsCmdLine(binary, args)}
	} else {
		cmd = exec.Command(binary, args...)
	}
	proc.HideWindow(cmd)
	return cmd, &processTree{}
}

func windowsCmdLine(binary string, args []string) string {
	var b strings.Builder
	b.WriteString(`cmd.exe /D /S /C "`)
	b.WriteString(quoteCmdArg(binary))
	for _, arg := range args {
		b.WriteByte(' ')
		b.WriteString(quoteCmdArg(arg))
	}
	b.WriteByte('"')
	return b.String()
}

func quoteCmdArg(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " \t\"&|<>^()%!") {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// attach creates the job object and assigns the just-started process to it.
func (p *processTree) attach(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return errors.New("attach t3 process to job: process not started")
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("create t3 job object: %w", err)
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		_ = windows.CloseHandle(job)
		return fmt.Errorf("configure t3 job object: %w", err)
	}
	processHandle, err := windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION,
		false,
		uint32(cmd.Process.Pid),
	)
	if err != nil {
		_ = windows.CloseHandle(job)
		return fmt.Errorf("open t3 process for job object: %w", err)
	}
	assignErr := windows.AssignProcessToJobObject(job, processHandle)
	_ = windows.CloseHandle(processHandle)
	if assignErr != nil {
		_ = windows.CloseHandle(job)
		return fmt.Errorf("assign t3 process to job object: %w", assignErr)
	}
	p.mu.Lock()
	p.job = job
	p.mu.Unlock()
	return nil
}

func (p *processTree) kill() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.job == 0 {
		return nil
	}
	if err := windows.TerminateJobObject(p.job, 1); err != nil && !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return fmt.Errorf("terminate t3 job object: %w", err)
	}
	return nil
}

func (p *processTree) close() {
	p.mu.Lock()
	job := p.job
	p.job = 0
	p.mu.Unlock()
	if job != 0 {
		_ = windows.CloseHandle(job)
	}
}
