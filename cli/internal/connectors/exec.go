package connectors

import (
	"bytes"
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
	"sync"
	"time"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/rtk"
)

var varPattern = regexp.MustCompile(`\$?\{\{([^}]+)\}\}`)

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
	cmd := exec.CommandContext(ctx, fields[0], fields[1:]...)
	iexec.HideWindow(cmd)
	return cmd
}

// shellMetaRunes covers pipes, chains, redirections, backgrounding, backticks and newlines.
const shellMetaRunes = "|&;<>`\n\r"

// isShellBuiltin reports whether word is a shell-only builtin that can only run
// inside a real shell (exit, cd, export, ...).
func isShellBuiltin(word string) bool {
	switch word {
	case "exit", "cd", "export", "unset", "eval", "exec", "source", ".":
		return true
	default:
		return false
	}
}

// hasShellMeta reports whether cmdLine needs a real shell: builtins, pipes,
// chains, redirections, command substitution or newlines.
func hasShellMeta(cmdLine string) bool {
	if strings.ContainsAny(cmdLine, shellMetaRunes) || strings.Contains(cmdLine, "$(") {
		return true
	}
	fields := strings.Fields(cmdLine)
	if len(fields) == 0 {
		return false
	}
	return isShellBuiltin(fields[0])
}

// newMetaShellCmd routes a metacharacter command through cmd/sh.
func newMetaShellCmd(ctx context.Context, cmdLine string) *exec.Cmd {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" || os.Getenv("OS") == "Windows_NT" {
		// #nosec G204 -- cmdLine is an authored flow shell string; metachars intentionally route via cmd.
		cmd = exec.CommandContext(ctx, "cmd", "/C", cmdLine)
	} else {
		// #nosec G204 -- same: explicit shell routing for pipelines/conditionals in flow commands.
		cmd = exec.CommandContext(ctx, "/bin/sh", "-c", cmdLine)
	}
	iexec.HideWindow(cmd)
	return cmd
}

// Interpolate replaces {{dot.path}} and ${{dot.path}} tokens using vars (dot segments).
func Interpolate(s string, vars map[string]string) string {
	return varPattern.ReplaceAllStringFunc(s, func(m string) string {
		inner := strings.TrimPrefix(m, "$")
		key := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(inner, "{{"), "}}"))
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

const maxConnectorShellOutputBytes = 2 << 20

type cappedShellBuffer struct {
	buf       bytes.Buffer
	mu        sync.Mutex
	truncated bool
}

func (b *cappedShellBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rem := maxConnectorShellOutputBytes - b.buf.Len()
	if rem > 0 {
		take := len(p)
		if take > rem {
			take = rem
			b.truncated = true
		}
		_, _ = b.buf.Write(p[:take])
	} else if len(p) > 0 {
		b.truncated = true
	}
	return len(p), nil
}

func (b *cappedShellBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.truncated {
		return b.buf.String() + "\n... [truncated]"
	}
	return b.buf.String()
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
	//nolint:contextcheck // process-tree cancel closure runs after ctx cancellation.
	iexec.ConfigureProcessTree(cmd)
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
	var stdout, stderr cappedShellBuffer
	null, err := os.Open(os.DevNull)
	if err != nil {
		return ShellResult{}, err
	}
	defer closeQuiet(null)
	cmd.Stdin = null
	if req.OnChunk == nil {
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err = cmd.Run()
	} else {
		err = runShellStreaming(cmd, &stdout, &stderr, req.OnChunk)
	}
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

func runShellStreaming(cmd *exec.Cmd, stdout, stderr *cappedShellBuffer, onChunk func(stream, chunk string)) error {
	outPipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	errPipe, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	var cbMu sync.Mutex
	var wg sync.WaitGroup
	pump := func(stream string, r io.Reader, dst *cappedShellBuffer) {
		defer wg.Done()
		buf := make([]byte, 4096)
		for {
			n, rerr := r.Read(buf)
			if n > 0 {
				if _, werr := dst.Write(buf[:n]); werr != nil {
					rerr = werr
				}
				chunk := string(buf[:n])
				cbMu.Lock()
				onChunk(stream, chunk)
				cbMu.Unlock()
			}
			if rerr != nil {
				break
			}
		}
	}
	wg.Add(2)
	go pump("stdout", outPipe, stdout)
	go pump("stderr", errPipe, stderr)
	wg.Wait()
	return cmd.Wait()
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
