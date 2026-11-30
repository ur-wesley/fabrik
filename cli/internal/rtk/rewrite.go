package rtk

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

const rewriteTimeout = 1500 * time.Millisecond

// RewriteCommand rewrites rawCmd through `rtk rewrite` when supported.
// Accepts exit codes 0 and 3 (rtk v0.48+ hook semantics) when stdout is non-empty;
// fails open to (rawCmd, false) on exit 1, timeout, or any error.
func RewriteCommand(ctx context.Context, rtkBin, rawCmd string, ultraCompact bool) (string, bool) {
	trimmed := strings.TrimSpace(rawCmd)
	rtkBin = strings.TrimSpace(rtkBin)
	if trimmed == "" || rtkBin == "" {
		return rawCmd, false
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "rtk ") || strings.HasPrefix(lower, "rtk.exe ") {
		return rawCmd, false
	}

	rctx, cancel := context.WithTimeout(ctx, rewriteTimeout)
	defer cancel()

	var args []string
	if ultraCompact {
		args = append(args, "--ultra-compact")
	}
	args = append(args, "rewrite", trimmed)

	cmd := exec.CommandContext(rctx, rtkBin, args...) // #nosec G204 -- rtkBin is a resolved binary path, not user input.
	iexec.HideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if errors.Is(rctx.Err(), context.DeadlineExceeded) {
		return rawCmd, false
	}
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			return rawCmd, false
		}
		code := exitErr.ExitCode()
		if code != 0 && code != 3 {
			return rawCmd, false
		}
	}
	rewritten := strings.TrimSpace(stdout.String())
	if rewritten == "" || rewritten == trimmed {
		return rawCmd, false
	}
	return rewritten, true
}
