package connectors

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/rtk"
)

var varPattern = regexp.MustCompile(`\{\{([^}]+)\}\}`)

// newShellCmd builds the exec.Cmd for a flow shell string, routing shell
// metacharacters through cmd/sh and rewriting an rtk shim when configured.
// It returns nil when the command line has no fields.
func newShellCmd(ctx context.Context, cmdLine, rtkBin string) *exec.Cmd {
	if hasShellMeta(cmdLine) {
		return newMetaShellCmd(ctx, cmdLine)
	}
	fields := strings.Fields(cmdLine)
	if len(fields) == 0 {
		return nil
	}
	if rtkBin != "" && (strings.EqualFold(fields[0], "rtk") || strings.EqualFold(fields[0], "rtk.exe")) {
		fields[0] = rtkBin
	}
	// #nosec G204 -- fields[0] is validated non-empty; args come from the authored flow command.
	return exec.CommandContext(ctx, fields[0], fields[1:]...)
}

// hasShellMeta reports whether cmdLine needs a real shell (pipes, chains).
func hasShellMeta(cmdLine string) bool {
	return strings.Contains(cmdLine, "|") || strings.Contains(cmdLine, "&&") ||
		strings.Contains(cmdLine, "||") || strings.Contains(cmdLine, ";")
}

// newMetaShellCmd routes a metacharacter command through cmd/sh.
func newMetaShellCmd(ctx context.Context, cmdLine string) *exec.Cmd {
	if runtime.GOOS == "windows" || os.Getenv("OS") == "Windows_NT" {
		// #nosec G204 -- cmdLine is an authored flow shell string; metachars intentionally route via cmd.
		return exec.CommandContext(ctx, "cmd", "/C", cmdLine)
	}
	// #nosec G204 -- same: explicit shell routing for pipelines/conditionals in flow commands.
	return exec.CommandContext(ctx, "/bin/sh", "-c", cmdLine)
}

// Interpolate replaces {{dot.path}} tokens using vars (dot segments).
func Interpolate(s string, vars map[string]string) string {
	return varPattern.ReplaceAllStringFunc(s, func(m string) string {
		key := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(m, "{{"), "}}"))
		if v, ok := vars[key]; ok {
			return v
		}
		parts := strings.Split(key, ".")
		for i := range parts {
			sub := strings.Join(parts[i:], ".")
			if v, ok := vars[sub]; ok {
				return v
			}
		}
		return m
	})
}

// ExpandEnv replaces ${VAR} from process environment.
func ExpandEnv(s string) string {
	return os.Expand(s, func(k string) string {
		if v, ok := os.LookupEnv(k); ok {
			return v
		}
		return "${" + k + "}"
	})
}

// RunShell runs a non-interactive shell command in dir.
func RunShell(ctx context.Context, req ShellRequest) (ShellResult, error) {
	cmdLine := ExpandEnv(Interpolate(strings.TrimSpace(req.Command), req.Vars))
	if cmdLine == "" {
		return ShellResult{}, fmt.Errorf("fabrik: empty shell command")
	}
	rtkBin := ""
	if req.RTK != nil && req.RTK.Enabled && strings.TrimSpace(req.RTK.Bin) != "" {
		rtkBin = filepath.Clean(strings.TrimSpace(req.RTK.Bin))
		if req.RTK.AutoRewrite {
			if rewritten, ok := rtk.RewriteCommand(ctx, rtkBin, cmdLine, req.RTK.UltraCompact); ok {
				cmdLine = rewritten
			}
		}
	}
	timeout := time.Duration(req.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := newShellCmd(ctx, cmdLine, rtkBin)
	if cmd == nil {
		return ShellResult{}, fmt.Errorf("fabrik: empty shell command")
	}
	if strings.TrimSpace(req.Dir) != "" {
		cmd.Dir = filepath.Clean(req.Dir)
	}
	iexec.HideWindow(cmd)
	baseEnv := os.Environ()
	if rtkBin != "" {
		baseEnv = rtk.PrependPathEnv(baseEnv, rtkBin)
	}
	if len(req.Env) > 0 {
		extra := make([]string, 0, len(req.Env))
		for k, v := range req.Env {
			extra = append(extra, k+"="+v)
		}
		baseEnv = iexec.MergeEnv(baseEnv, extra)
	}
	cmd.Env = baseEnv
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	null, err := os.Open(os.DevNull)
	if err != nil {
		return ShellResult{}, err
	}
	defer closeQuiet(null)
	cmd.Stdin = null
	err = cmd.Run()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
		} else {
			return ShellResult{}, err
		}
	}
	return ShellResult{ExitCode: code, Stdout: stdout.String(), Stderr: stderr.String()}, nil
}

// RunHTTP performs an outbound HTTP request.
func RunHTTP(ctx context.Context, req HTTPRequest) (HTTPResult, error) {
	method := strings.TrimSpace(req.Method)
	if method == "" {
		method = http.MethodGet
	}
	url := ExpandEnv(Interpolate(strings.TrimSpace(req.URL), req.Vars))
	timeout := time.Duration(req.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	body := ExpandEnv(Interpolate(req.Body, req.Vars))
	hreq, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
	if err != nil {
		return HTTPResult{}, err
	}
	for k, v := range req.Headers {
		hreq.Header.Set(k, ExpandEnv(Interpolate(v, req.Vars)))
	}
	res, err := http.DefaultClient.Do(hreq)
	if err != nil {
		return HTTPResult{}, err
	}
	defer closeQuiet(res.Body)
	b, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return HTTPResult{}, err
	}
	return HTTPResult{StatusCode: res.StatusCode, Body: string(b)}, nil
}

// CrossRepoPath switches active repo_path for downstream nodes.
func CrossRepoPath(current, target string) (string, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return "", fmt.Errorf("fabrik: cross-repo target required")
	}
	if !filepath.IsAbs(target) {
		if current == "" {
			return "", fmt.Errorf("fabrik: relative cross-repo path requires current repo")
		}
		target = filepath.Join(current, target)
	}
	target = filepath.Clean(target)
	if _, err := os.Stat(target); err != nil {
		return "", fmt.Errorf("fabrik: cross-repo path %s: %w", target, err)
	}
	return target, nil
}