package chatbuild

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
)

// maxCommandOutput bounds how much of each stream is captured (tail kept).
const maxCommandOutput = 256 << 10

// runner is the process-execution surface Run needs; tests substitute a fake.
type runner interface {
	LookPath(name string) (string, error)
	RunIn(ctx context.Context, dir, name string, args ...string) (string, error)
}

// osRunner executes real processes with bounded output capture.
type osRunner struct{}

// LookPath reports whether name resolves on PATH.
func (osRunner) LookPath(name string) (string, error) { return exec.LookPath(name) }

// RunIn executes the fixed argv in dir. Stdin is closed so a prompting child
// fails fast instead of hanging, and cancellation kills the process tree.
func (osRunner) RunIn(ctx context.Context, dir, name string, args ...string) (string, error) {
	//nolint:gosec // G204: name and args come from the fixed allowlist, never from user text.
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	stdout := &tailWriter{max: maxCommandOutput}
	stderr := &tailWriter{max: maxCommandOutput}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	//nolint:contextcheck // cancellation cleanup starts its own short-lived context.
	prepareCommand(cmd)
	runErr := cmd.Run()
	if runErr != nil {
		return stdout.String(), &commandError{name: name, stderr: stderr.String(), err: runErr}
	}
	return stdout.String(), nil
}

// tailWriter keeps the last max bytes written to it and discards the rest, so
// a noisy build cannot grow memory without bound.
type tailWriter struct {
	buf bytes.Buffer
	max int
}

// Write appends p, dropping the oldest bytes beyond max, and always reports a
// full write so the child never sees a short write.
func (w *tailWriter) Write(p []byte) (int, error) {
	keep := p
	if len(keep) > w.max {
		keep = keep[len(keep)-w.max:]
	}
	if overflow := w.buf.Len() + len(keep) - w.max; overflow > 0 {
		w.buf.Next(overflow)
	}
	if _, err := w.buf.Write(keep); err != nil {
		return len(p), err
	}
	return len(p), nil
}

// String returns the retained tail.
func (w *tailWriter) String() string { return w.buf.String() }

// commandError carries the tail of a failed command's stderr.
type commandError struct {
	err    error
	name   string
	stderr string
}

// Error implements error.
func (e *commandError) Error() string {
	msg := strings.TrimSpace(e.stderr)
	if msg == "" {
		msg = e.err.Error()
	}
	return e.name + ": " + msg
}

// Unwrap exposes the exit error.
func (e *commandError) Unwrap() error { return e.err }
