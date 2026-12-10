package canvasacp

import (
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

// execStderrLines is how much stderr tail a failed turn reports.
const execStderrLines = 20

// execSpec is one process launch: argv after substitution, the working
// directory, extra environment lines, and an optional stdin payload.
type execSpec struct {
	Dir   string
	Stdin string
	Env   []string
	Args  []string
}

// execProc is a started child process: its stdout stream, its stderr tail, and
// lifecycle controls.
type execProc interface {
	Stdout() io.Reader
	StderrTail() string
	Kill() error
	Wait() error
}

// execLauncher starts the process for one turn. Tests inject a scripted
// launcher; production uses defaultExecLauncher.
type execLauncher func(ctx context.Context, name string, spec execSpec) (execProc, error)

// watchExecProcess kills proc when ctx ends; the returned stop function ends the
// watch so the goroutine does not outlive the turn.
func watchExecProcess(ctx context.Context, proc execProc) func() {
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			killExecProc(proc)
		case <-done:
		}
	}()
	return func() { close(done) }
}

// killExecProc kills proc, which may already be gone.
func killExecProc(proc execProc) {
	if proc == nil {
		return
	}
	if err := proc.Kill(); err != nil {
		return
	}
}

// execTurnContext adds the configured timeout, or a plain cancel when unset.
func execTurnContext(ctx context.Context, timeoutSec int) (context.Context, context.CancelFunc) {
	if timeoutSec > 0 {
		return context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	}
	return context.WithCancel(ctx)
}

// defaultExecLauncher runs real child processes for the exec driver.
func defaultExecLauncher(ctx context.Context, name string, spec execSpec) (execProc, error) {
	//nolint:gosec // G204: argv comes from the instance command template; no shell involved.
	cmd := exec.CommandContext(ctx, name, spec.Args...)
	//nolint:contextcheck // ConfigureProcessTree takes no ctx: cmd.Cancel needs an uncancelled tree-kill context.
	iexec.ConfigureProcessTree(cmd)
	if dir := strings.TrimSpace(spec.Dir); dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = iexec.MergeEnv(os.Environ(), spec.Env)
	if spec.Stdin != "" {
		cmd.Stdin = strings.NewReader(spec.Stdin)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	tail := &execStderr{}
	cmd.Stderr = tail
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &osExecProc{cmd: cmd, stdout: stdout, stderr: tail}, nil
}

// osExecProc is the production execProc over an *exec.Cmd.
type osExecProc struct {
	cmd     *exec.Cmd
	stdout  io.ReadCloser
	stderr  *execStderr
	killOne sync.Once
}

// Stdout returns the child's stdout pipe.
func (p *osExecProc) Stdout() io.Reader { return p.stdout }

// StderrTail returns the collected stderr tail.
func (p *osExecProc) StderrTail() string { return p.stderr.tail() }

// Kill terminates the child tree, tolerating an already-exited process.
func (p *osExecProc) Kill() error {
	var err error
	p.killOne.Do(func() {
		if p.cmd.Process == nil {
			return
		}
		if p.cmd.Cancel != nil {
			if cerr := p.cmd.Cancel(); cerr == nil {
				return
			}
		}
		if kerr := p.cmd.Process.Kill(); kerr != nil {
			err = kerr
		}
	})
	return err
}

// Wait reaps the child and reports its exit state.
func (p *osExecProc) Wait() error { return p.cmd.Wait() }

// execStderr keeps the last execStderrLines lines of a child's stderr.
type execStderr struct {
	lines []string
	mu    sync.Mutex
}

// Write records stderr lines, keeping only the tail.
func (s *execStderr) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lines = append(s.lines, strings.Split(strings.TrimRight(string(p), "\r\n"), "\n")...)
	if len(s.lines) > execStderrLines {
		s.lines = s.lines[len(s.lines)-execStderrLines:]
	}
	return len(p), nil
}

// tail renders the kept stderr lines.
func (s *execStderr) tail() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.TrimSpace(strings.Join(s.lines, "\n"))
}
