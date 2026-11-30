package connectors

import (
	"context"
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
)

var varPattern = regexp.MustCompile(`\{\{([^}]+)\}\}`)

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
	timeout := time.Duration(req.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var cmd *exec.Cmd
	if strings.Contains(cmdLine, "|") || strings.Contains(cmdLine, "&&") || strings.Contains(cmdLine, "||") || strings.Contains(cmdLine, ";") {
		if runtime.GOOS == "windows" || os.Getenv("OS") == "Windows_NT" {
			cmd = exec.CommandContext(ctx, "cmd", "/C", cmdLine)
		} else {
			cmd = exec.CommandContext(ctx, "/bin/sh", "-c", cmdLine)
		}
	} else {
		fields := strings.Fields(cmdLine)
		if len(fields) == 0 {
			return ShellResult{}, fmt.Errorf("fabrik: empty shell command")
		}
		cmd = exec.CommandContext(ctx, fields[0], fields[1:]...)
	}
	if strings.TrimSpace(req.Dir) != "" {
		cmd.Dir = filepath.Clean(req.Dir)
	}
	cmd.Env = os.Environ()
	for k, v := range req.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	null, err := os.Open(os.DevNull)
	if err != nil {
		return ShellResult{}, err
	}
	defer null.Close()
	cmd.Stdin = null
	err = cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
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
	defer res.Body.Close()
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