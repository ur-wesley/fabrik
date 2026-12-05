// Package exec abstracts process execution for testability.
package exec

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Runner runs external commands.
type Runner interface {
	// LookPath reports whether name resolves on PATH.
	LookPath(name string) (string, error)
	// Run executes name with args in the current directory, returning stdout.
	Run(ctx context.Context, name string, args ...string) (string, error)
	// RunIn executes name with args in dir, returning stdout.
	RunIn(ctx context.Context, dir, name string, args ...string) (string, error)
	// RunInteractive executes name with args in dir attached to the real
	// stdio (for TUIs that need a TTY instead of /dev/null stdin).
	RunInteractive(ctx context.Context, dir, name string, args ...string) (string, error)
}

// Streamer optionally streams stdout chunks while a command runs.
type Streamer interface {
	Runner
	RunStream(
		ctx context.Context,
		dir, name string,
		onChunk func(string) error,
		args ...string,
	) (string, error)
}

// EnvStreamer streams stdout with explicit env vars appended to the process environment.
type EnvStreamer interface {
	Streamer
	RunStreamEnv(
		ctx context.Context,
		dir string,
		env []string,
		name string,
		onChunk func(string) error,
		args ...string,
	) (string, error)
}

// OSRunner is the production Runner.
type OSRunner struct{}

// LookPath delegates to exec.LookPath.
func (OSRunner) LookPath(name string) (string, error) { return exec.LookPath(name) }

// Run executes the command and returns stdout (error includes stderr tail).
// Stdin is /dev/null so a prompting child fails fast instead of hanging;
// callers that need interactivity must handle it themselves.
func (OSRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	return OSRunner{}.RunIn(ctx, "", name, args...)
}

// RunIn executes the command in dir.
//
// Stdin is /dev/null so a prompting child fails fast instead of hanging;
// callers that need interactivity must use RunInteractive.
func (OSRunner) RunIn(ctx context.Context, dir, name string, args ...string) (string, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
	}
	//nolint:gosec // G204: runner executes configured tools
	cmd := exec.CommandContext(ctx, name, args...)
	//nolint:contextcheck // cmd.Cancel runs after parent ctx cancellation; cleanup requires an uncancelled timeout.
	ConfigureProcessTree(cmd)
	if dir != "" {
		cmd.Dir = dir
	}
	null, err := os.Open(os.DevNull)
	if err != nil {
		return "", err
	}
	defer func() {
		if cerr := null.Close(); cerr != nil {
			return
		}
	}()
	cmd.Stdin = null
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return strings.TrimSpace(out.String()), &Error{Name: name, Msg: msg, Err: err}
	}
	return strings.TrimSpace(out.String()), nil
}

const (
	maxStreamLineBytes = 8 * 1024 * 1024
	maxStreamAccBytes  = 4 << 20
	maxStreamErrBytes  = 256 << 10
)

type tailBuffer struct {
	buf bytes.Buffer
	mu  sync.Mutex
	max int
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.max > 0 && len(p) >= b.max {
		b.buf.Reset()
		b.buf.Write(p[len(p)-b.max:])
		return len(p), nil
	}
	if _, err := b.buf.Write(p); err != nil {
		return 0, err
	}
	if b.max > 0 && b.buf.Len() > b.max {
		excess := b.buf.Len() - b.max
		tail := append([]byte(nil), b.buf.Bytes()[excess:]...)
		b.buf.Reset()
		b.buf.Write(tail)
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// RunStream executes the command in dir, invoking onChunk for each stdout
// segment before the process exits. The full trimmed stdout is still returned.
func (OSRunner) RunStream(
	ctx context.Context,
	dir, name string,
	onChunk func(string) error,
	args ...string,
) (string, error) {
	return runStreamCommand(ctx, dir, nil, false, name, onChunk, args...)
}

func runStreamCommand(
	ctx context.Context,
	dir string,
	env []string,
	useEnv bool,
	name string,
	onChunk func(string) error,
	args ...string,
) (string, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
	}
	cmd, stdout, errb, stop, err := startStreamCommand(ctx, dir, env, useEnv, name, args...)
	if err != nil {
		return "", err
	}
	defer stop()

	acc := tailBuffer{max: maxStreamAccBytes}
	scan := bufio.NewScanner(stdout)
	scan.Buffer(make([]byte, 0, 64*1024), maxStreamLineBytes)
	for scan.Scan() {
		line := scan.Text()
		if _, werr := acc.Write([]byte(line + "\n")); werr != nil {
			stop()
			killQuietly(cmd)
			waitQuietly(cmd)
			return strings.TrimSpace(acc.String()), werr
		}
		if onChunk != nil {
			if chunkErr := onChunk(line + "\n"); chunkErr != nil {
				stop()
				killQuietly(cmd)
				waitQuietly(cmd)
				return strings.TrimSpace(acc.String()), chunkErr
			}
		}
	}
	scanErr := scan.Err()
	stop()
	return finishStream(ctx, name, cmd, scanErr, errb, acc.String())
}

// startStreamCommand starts name and returns its stdout pipe plus a stop
// function that shuts the cancellation watcher down and closes stdin.
func startStreamCommand(
	ctx context.Context,
	dir string,
	env []string,
	useEnv bool,
	name string,
	args ...string,
) (*exec.Cmd, io.ReadCloser, *tailBuffer, func(), error) {
	//nolint:gosec // G204: runner executes configured tools
	cmd := exec.CommandContext(ctx, name, args...)
	//nolint:contextcheck // cmd.Cancel runs after parent ctx cancellation; cleanup requires an uncancelled timeout.
	ConfigureProcessTree(cmd)
	if dir != "" {
		cmd.Dir = dir
	}
	if useEnv {
		cmd.Env = mergeEnv(env)
	}
	null, err := os.Open(os.DevNull)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	cmd.Stdin = null
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		closeQuietly(null)
		return nil, nil, nil, nil, err
	}
	errb := &tailBuffer{max: maxStreamErrBytes}
	cmd.Stderr = errb
	if err := cmd.Start(); err != nil {
		closeQuietly(stdout)
		closeQuietly(null)
		return nil, nil, nil, nil, err
	}
	scanDone := make(chan struct{})
	var scanDoneOnce sync.Once
	var watcherWG sync.WaitGroup
	stop := func() {
		scanDoneOnce.Do(func() { close(scanDone) })
		watcherWG.Wait()
		closeQuietly(null)
	}
	watcherWG.Add(1)
	go func() {
		defer watcherWG.Done()
		select {
		case <-ctx.Done():
			if cerr := stdout.Close(); cerr != nil {
				return
			}
		case <-scanDone:
		}
	}()
	return cmd, stdout, errb, stop, nil
}

// finishStream waits for the child and maps its exit state to the runner error.
func finishStream(
	ctx context.Context,
	name string,
	cmd *exec.Cmd,
	scanErr error,
	errb *tailBuffer,
	acc string,
) (string, error) {
	out := strings.TrimSpace(acc)
	if scanErr != nil && !errors.Is(scanErr, io.EOF) {
		if ctx.Err() != nil && errors.Is(scanErr, os.ErrClosed) {
			waitQuietly(cmd)
			return out, ctx.Err()
		}
		waitQuietly(cmd)
		return out, scanErr
	}
	waitErr := cmd.Wait()
	if waitErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return out, ctxErr
		}
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = waitErr.Error()
		}
		return out, &Error{Name: name, Msg: msg, Err: waitErr}
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return out, ctxErr
	}
	return out, nil
}

// closeQuietly closes c, ignoring errors for best-effort cleanup.
func closeQuietly(c io.Closer) {
	if c == nil {
		return
	}
	if err := c.Close(); err != nil {
		return
	}
}

func envKeyEqual(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// MergeEnv overlays extra (KEY=VAL) onto base without duplicating keys
// (case-insensitively on Windows so Path vs PATH does not collide).
func MergeEnv(base, extra []string) []string {
	if len(extra) == 0 {
		return append([]string(nil), base...)
	}
	type kv struct {
		key string
		val string
	}
	parsed := make([]kv, 0, len(extra))
	for _, e := range extra {
		if k, v, ok := strings.Cut(e, "="); ok && strings.TrimSpace(k) != "" {
			parsed = append(parsed, kv{key: k, val: v})
		}
	}
	out := make([]string, 0, len(base)+len(parsed))
	for _, e := range base {
		k, _, ok := strings.Cut(e, "=")
		if !ok {
			continue
		}
		overridden := false
		for _, ex := range parsed {
			if envKeyEqual(k, ex.key) {
				overridden = true
				break
			}
		}
		if !overridden {
			out = append(out, e)
		}
	}
	for _, ex := range parsed {
		out = append(out, ex.key+"="+ex.val)
	}
	return out
}

func mergeEnv(extra []string) []string {
	return MergeEnv(os.Environ(), extra)
}

// RunStreamEnv is RunStream with env overlaid on os.Environ().
func (OSRunner) RunStreamEnv(
	ctx context.Context,
	dir string,
	env []string,
	name string,
	onChunk func(string) error,
	args ...string,
) (string, error) {
	return runStreamCommand(ctx, dir, env, true, name, onChunk, args...)
}

// killQuietly best-effort kills a running child tree; errors mean it already exited.
func killQuietly(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	if cmd.Cancel != nil {
		if err := cmd.Cancel(); err == nil {
			return
		}
	}
	if err := cmd.Process.Kill(); err != nil {
		return
	}
}

// waitQuietly best-effort reaps a child after a kill; the original error wins.
func waitQuietly(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if err := cmd.Wait(); err != nil {
		return
	}
}

// RunInteractive executes the command in dir attached to the real stdio,
// for TUIs that need a TTY. Stdout is still captured and returned.
func (OSRunner) RunInteractive(ctx context.Context, dir, name string, args ...string) (string, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
	}
	//nolint:gosec // G204: runner executes configured tools
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Stdin = os.Stdin
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return strings.TrimSpace(out.String()), &Error{Name: name, Msg: err.Error(), Err: err}
	}
	return strings.TrimSpace(out.String()), nil
}

// Error is a command failure with stderr context.
//
//nolint:govet // fieldalignment: tiny error value, layout churn not worth it
type Error struct {
	Name string
	Msg  string
	Err  error
}

func (e *Error) Error() string { return e.Name + ": " + e.Msg }
func (e *Error) Unwrap() error { return e.Err }

// Fake is a scripted Runner for tests.
type Fake struct {
	// Path contains names considered present on PATH.
	Path map[string]bool
	// Outputs maps "name args" to stdout.
	Outputs map[string]string
	// Errors maps "name args" to failure.
	Errors map[string]error
	// Calls records invocations as "name args".
	Calls []string
	// Dirs records the working dir per call (parallel to Calls).
	Dirs []string
	// Passthrough, when true, falls back to the real OS for unscripted commands.
	Passthrough bool
}

func (f *Fake) key(name string, args []string) string {
	k := name
	for _, a := range args {
		k += " " + a
	}
	return k
}

// LookPath reports scripted PATH presence.
func (f *Fake) LookPath(name string) (string, error) {
	if f.Path[name] {
		return "/fake/bin/" + name, nil
	}
	if f.Passthrough {
		return OSRunner{}.LookPath(name)
	}
	return "", &Error{Name: name, Msg: "not on PATH"}
}

// Run records the call and returns the scripted result.
func (f *Fake) Run(ctx context.Context, name string, args ...string) (string, error) {
	return f.RunIn(ctx, "", name, args...)
}

// RunIn records the call with dir prefix and returns the scripted result.
func (f *Fake) RunIn(ctx context.Context, dir, name string, args ...string) (string, error) {
	k := f.key(name, args)
	f.Calls = append(f.Calls, k)
	f.Dirs = append(f.Dirs, dir)
	if err, ok := f.Errors[k]; ok {
		return f.Outputs[k], err
	}
	if out, ok := f.Outputs[k]; ok {
		return out, nil
	}
	if f.Passthrough {
		return OSRunner{}.Run(ctx, name, args...)
	}
	return "", &Error{Name: name, Msg: "unscripted call: " + k}
}

// RunInteractive records the call like RunIn (tests never need a real TTY).
func (f *Fake) RunInteractive(
	ctx context.Context,
	dir, name string,
	args ...string,
) (string, error) {
	return f.RunIn(ctx, dir, name, args...)
}

// RunStream records the call and delivers the scripted stdout via onChunk.
func (f *Fake) RunStream(
	ctx context.Context,
	dir, name string,
	onChunk func(string) error,
	args ...string,
) (string, error) {
	out, err := f.RunIn(ctx, dir, name, args...)
	if err != nil {
		return out, err
	}
	if onChunk != nil && out != "" {
		if err := onChunk(out); err != nil {
			return out, err
		}
	}
	return out, nil
}

// RunStreamEnv records the call and delivers scripted stdout via onChunk.
func (f *Fake) RunStreamEnv(
	ctx context.Context,
	dir string,
	env []string,
	name string,
	onChunk func(string) error,
	args ...string,
) (string, error) {
	_ = env
	return f.RunStream(ctx, dir, name, onChunk, args...)
}

// Called reports whether a call prefix was invoked.
func (f *Fake) Called(prefix string) bool {
	for _, c := range f.Calls {
		if c == prefix || strings.HasPrefix(c, prefix+" ") || strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}
