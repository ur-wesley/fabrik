package clirunner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/proc"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

const (
	// DefaultTimeout bounds ordinary CLI read/write commands.
	DefaultTimeout = 30 * time.Second
	// LongTimeout bounds heavier commands such as full code-graph builds.
	LongTimeout = 5 * time.Minute
)

// Runner resolves the fabrik CLI binary and executes subcommands cleanly with timeouts and hidden console windows.
type Runner struct {
	cache    map[string]string
	cacheEnv string
	mu       sync.RWMutex
}

// New constructs a Runner with an empty binary resolution cache.
func New() *Runner {
	return &Runner{
		cache: make(map[string]string),
	}
}

// InvalidateCache clears cached resolved binary paths so subsequent calls re-probe.
func (r *Runner) InvalidateCache() {
	r.mu.Lock()
	r.cache = make(map[string]string)
	r.cacheEnv = ""
	r.mu.Unlock()
}

// ResolveBin returns the cached or freshly probed fabrik binary path for repo.
func (r *Runner) ResolveBin(repo string) string {
	key := repopath.NormalizeKey(repo)
	envBin := os.Getenv("FABRIK_BIN")

	r.mu.RLock()
	if r.cacheEnv == envBin {
		if cached, ok := r.cache[key]; ok {
			if _, err := os.Stat(cached); err == nil {
				r.mu.RUnlock()
				return cached
			}
		}
	}
	r.mu.RUnlock()

	resolved := probeFabrikBin(repo)

	r.mu.Lock()
	if r.cacheEnv != envBin {
		r.cache = make(map[string]string)
		r.cacheEnv = envBin
	}
	if _, err := os.Stat(resolved); err == nil {
		r.cache[key] = resolved
	}
	r.mu.Unlock()

	return resolved
}

// ValidationError constructs a ServiceError carrying the resolved binary and attempted paths.
func (r *Runner) ValidationError(repo, op string, args []string, msg string) *ServiceError {
	return NewError(op, r.ResolveBin(repo), args, msg)
}

// Run executes fabrik with DefaultTimeout.
func (r *Runner) Run(repo string, args ...string) ([]byte, error) {
	return r.RunTimeout(repo, DefaultTimeout, args...)
}

// RunTimeout executes fabrik bounded by timeout.
func (r *Runner) RunTimeout(repo string, timeout time.Duration, args ...string) ([]byte, error) {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	bin := r.ResolveBin(repo)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, args...) //nolint:gosec // resolved CLI binary, trusted subcommands
	proc.HideWindow(cmd)
	if repo != "" {
		cmd.Dir = repo
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, r.buildRunError(repo, bin, timeout, args, stderr.String(), err, ctx.Err())
	}
	return stdout.Bytes(), nil
}

// RunCheck executes a check subcommand where exit code 2 signals a non-fatal status (e.g. stale store).
func (r *Runner) RunCheck(repo string, args ...string) ([]byte, bool, error) {
	bin := r.ResolveBin(repo)
	ctx, cancel := context.WithTimeout(context.Background(), DefaultTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, args...) //nolint:gosec // resolved CLI binary, trusted subcommands
	proc.HideWindow(cmd)
	if repo != "" {
		cmd.Dir = repo
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err == nil {
		return stdout.Bytes(), false, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 2 {
		out := stdout.Bytes()
		if len(bytes.TrimSpace(out)) == 0 {
			out = bytes.TrimSpace(stderr.Bytes())
		}
		if len(bytes.TrimSpace(out)) == 0 {
			return nil, true, NewError(opLabel(args), bin, args, "graph is stale (exit 2, empty payload)")
		}
		return out, true, nil
	}
	return nil, false, r.buildRunError(repo, bin, DefaultTimeout, args, stderr.String(), err, ctx.Err())
}

func (r *Runner) buildRunError(
	repo, bin string,
	timeout time.Duration,
	args []string,
	rawStderr string,
	err, ctxErr error,
) *ServiceError {
	errText := strings.TrimSpace(rawStderr)
	if errors.Is(ctxErr, context.DeadlineExceeded) {
		errText = fmt.Sprintf("command timed out after %s", timeout)
	} else if errText == "" {
		errText = err.Error()
	}
	runErr := NewError(opLabel(args), bin, args, errText)
	if shouldIncludeAttemptedPaths(err, ctxErr) {
		runErr.Attempted = AttemptedPaths(repo)
	}
	return runErr
}

func shouldIncludeAttemptedPaths(err, ctxErr error) bool {
	if errors.Is(ctxErr, context.DeadlineExceeded) {
		return false
	}
	var exitErr *exec.ExitError
	return !errors.As(err, &exitErr)
}

// RunJSON executes args and unmarshals stdout JSON into T.
func RunJSON[T any](r *Runner, repo, op string, args ...string) (T, error) {
	return RunJSONTimeout[T](r, repo, DefaultTimeout, op, args...)
}

// RunJSONTimeout executes args with timeout and unmarshals stdout JSON into T.
func RunJSONTimeout[T any](r *Runner, repo string, timeout time.Duration, op string, args ...string) (T, error) {
	var zero T
	out, err := r.RunTimeout(repo, timeout, args...)
	if err != nil {
		return zero, err
	}
	var parsed T
	if err := json.Unmarshal(out, &parsed); err != nil {
		return zero, NewError(op, r.ResolveBin(repo), args, fmt.Sprintf("failed to parse %s: %v", op, err))
	}
	return parsed, nil
}

func opLabel(args []string) string {
	if len(args) == 0 {
		return ""
	}
	if len(args) == 1 {
		return args[0]
	}
	return args[0] + " " + args[1]
}
