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

// newShellCmd builds the exec.Cmd for an already-rendered command string
// (trusted RTK rewrites or shell-mode commands), routing shell metacharacters
// through cmd/sh. It returns nil when the command line has no fields.
func newShellCmd(ctx context.Context, cmdLine, rtkBin string) *exec.Cmd {
	if hasShellMeta(cmdLine) {
		return newMetaShellCmd(ctx, cmdLine)
	}
	argv, err := splitCommandLine(cmdLine)
	if err != nil || len(argv) == 0 {
		return nil
	}
	return newArgvCmd(ctx, argv, rtkBin)
}

// newArgvCmd builds a direct exec.Cmd from an argv slice: no shell parses it.
func newArgvCmd(ctx context.Context, argv []string, rtkBin string) *exec.Cmd {
	if len(argv) == 0 {
		return nil
	}
	fields := append([]string(nil), argv...)
	if rtkBin != "" && (strings.EqualFold(fields[0], "rtk") || strings.EqualFold(fields[0], "rtk.exe")) {
		fields[0] = rtkBin
	}
	// #nosec G204 -- argv[0] is validated non-empty; args come from the authored flow command template.
	cmd := exec.CommandContext(ctx, fields[0], fields[1:]...)
	iexec.HideWindow(cmd)
	return cmd
}

// splitCommandLine tokenizes a command template with quote-aware argv rules:
// single and double quotes group words, backslash escapes quotes/whitespace and
// other backslashes, and ordinary Windows path backslashes (C:\repo) stay
// literal. It never invokes a shell.
func splitCommandLine(cmdLine string) ([]string, error) {
	p := &commandLineParser{runes: []rune(cmdLine)}
	for i := 0; i < len(p.runes); i++ {
		if p.quote != 0 {
			i = p.consumeQuoted(i)
			continue
		}
		i = p.consumeUnquoted(i)
	}
	if p.quote != 0 {
		return nil, fmt.Errorf("fabrik: unterminated quote in command")
	}
	if p.inToken {
		p.add()
	}
	return p.args, nil
}

type commandLineParser struct {
	runes   []rune
	args    []string
	cur     strings.Builder
	inToken bool
	quote   rune
}

func (p *commandLineParser) add() {
	p.args = append(p.args, p.cur.String())
	p.cur.Reset()
	p.inToken = false
}

func (p *commandLineParser) consumeQuoted(i int) int {
	r := p.runes[i]
	if p.quote == '\'' {
		if r == '\'' {
			p.quote = 0
		} else {
			p.cur.WriteRune(r)
			p.inToken = true
		}
		return i
	}
	switch r {
	case '\\':
		if p.consumeDoubleQuoteEscape(i) {
			return i + 1
		}
		p.cur.WriteRune(r)
		p.inToken = true
	case '"':
		p.quote = 0
	default:
		p.cur.WriteRune(r)
		p.inToken = true
	}
	return i
}

func (p *commandLineParser) consumeDoubleQuoteEscape(i int) bool {
	if i+1 >= len(p.runes) {
		return false
	}
	next := p.runes[i+1]
	if next != '"' && next != '\\' && next != '$' && next != '`' {
		return false
	}
	p.cur.WriteRune(next)
	p.inToken = true
	return true
}

func (p *commandLineParser) consumeUnquoted(i int) int {
	r := p.runes[i]
	switch {
	case r == '{' && i+1 < len(p.runes) && p.runes[i+1] == '{':
		// Keep spaced workflow placeholders like {{ inputs.target }} inside
		// one token so expandDirectToken can resolve them after splitting.
		return p.consumePlaceholder(i)
	case r == '\\':
		return p.consumeBackslash(i)
	case r == '\'':
		p.quote = '\''
		p.inToken = true
	case r == '"':
		p.quote = '"'
		p.inToken = true
	case r == ' ' || r == '\t' || r == '\n' || r == '\r':
		if p.inToken {
			p.add()
		}
	default:
		p.cur.WriteRune(r)
		p.inToken = true
	}
	return i
}

func (p *commandLineParser) consumePlaceholder(i int) int {
	end := -1
	for j := i + 2; j+1 < len(p.runes); j++ {
		if p.runes[j] == '}' && p.runes[j+1] == '}' {
			end = j
			break
		}
	}
	if end < 0 {
		p.cur.WriteRune('{')
		p.inToken = true
		return i
	}
	p.cur.WriteString(string(p.runes[i : end+2]))
	p.inToken = true
	return end + 1
}

func (p *commandLineParser) consumeBackslash(i int) int {
	// Preserve a leading Windows UNC prefix (\\server\share).
	if !p.inToken && i+1 < len(p.runes) && p.runes[i+1] == '\\' {
		p.cur.WriteString(`\\`)
		p.inToken = true
		return i + 1
	}
	if i+1 < len(p.runes) && isEscapableUnquoted(p.runes[i+1]) {
		p.cur.WriteRune(p.runes[i+1])
		p.inToken = true
		return i + 1
	}
	p.cur.WriteRune('\\')
	p.inToken = true
	return i
}

func isEscapableUnquoted(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\r', '\'', '"', '\\':
		return true
	default:
		return false
	}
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
// chains, redirections, command substitution or newlines. Callers must run it
// on the raw command TEMPLATE before interpolating untrusted variables.
func hasShellMeta(cmdLine string) bool {
	if strings.ContainsAny(cmdLine, shellMetaRunes) || strings.Contains(cmdLine, "$(") {
		return true
	}
	fields, err := splitCommandLine(cmdLine)
	if err != nil || len(fields) == 0 {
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
		applyPlatformShellCommand(cmd, cmdLine)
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
		if v, ok := resolvePlaceholder(m, vars); ok {
			return v
		}
		return m
	})
}

func resolvePlaceholder(match string, vars map[string]string) (string, bool) {
	inner := strings.TrimPrefix(match, "$")
	key := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(inner, "{{"), "}}"))
	if v, ok := vars[key]; ok {
		return v, true
	}
	parts := strings.Split(key, ".")
	for i := range parts {
		sub := strings.Join(parts[i:], ".")
		if v, ok := vars[sub]; ok {
			return v, true
		}
	}
	return "", false
}

// shellFlavor selects the platform quote-escaping rules.
type shellFlavor int

const (
	shellUnix shellFlavor = iota
	shellWindows
)

func currentShellFlavor() shellFlavor {
	if runtime.GOOS == "windows" || os.Getenv("OS") == "Windows_NT" {
		return shellWindows
	}
	return shellUnix
}

// expandDirectToken expands ${ENV} in the literal parts of one argv template
// element and interpolates workflow vars as literal values (never env-expanded).
func expandDirectToken(token string, vars map[string]string) string {
	locs := varPattern.FindAllStringIndex(token, -1)
	if len(locs) == 0 {
		return ExpandEnv(token)
	}
	var b strings.Builder
	prev := 0
	for _, loc := range locs {
		b.WriteString(ExpandEnv(token[prev:loc[0]]))
		match := token[loc[0]:loc[1]]
		if v, ok := resolvePlaceholder(match, vars); ok {
			b.WriteString(v)
		} else {
			b.WriteString(match)
		}
		prev = loc[1]
	}
	b.WriteString(ExpandEnv(token[prev:]))
	return b.String()
}

// interpolateShellTemplate substitutes vars into a shell-mode template with
// context-aware escaping. It is used only when the authored TEMPLATE itself has
// shell metacharacters; direct commands never pass through a shell.
func interpolateShellTemplate(template string, vars map[string]string, flavor shellFlavor) (string, error) {
	locs := varPattern.FindAllStringSubmatchIndex(template, -1)
	if len(locs) == 0 {
		return ExpandEnv(template), nil
	}
	var b strings.Builder
	var quote rune
	prev := 0
	for _, loc := range locs {
		start, end := loc[0], loc[1]
		seg := ExpandEnv(template[prev:start])
		b.WriteString(seg)
		advanceQuoteState(seg, &quote, flavor)
		match := template[start:end]
		if v, ok := resolvePlaceholder(match, vars); ok {
			escaped, err := quoteShellValue(v, quote, flavor)
			if err != nil {
				return "", err
			}
			b.WriteString(escaped)
		} else {
			b.WriteString(match)
		}
		prev = end
	}
	tail := ExpandEnv(template[prev:])
	b.WriteString(tail)
	return b.String(), nil
}

// advanceQuoteState tracks shell quoting across a literal template segment.
func advanceQuoteState(segment string, quote *rune, flavor shellFlavor) {
	for i := 0; i < len(segment); i++ {
		if flavor == shellUnix {
			i = advanceUnixQuoteState(segment, i, quote)
			continue
		}
		i = advanceWindowsQuoteState(segment, i, quote)
	}
}

func advanceUnixQuoteState(segment string, i int, quote *rune) int {
	c := segment[i]
	if *quote == '\'' {
		if c == '\'' {
			*quote = 0
		}
		return i
	}
	if c == '\\' && (*quote == '"' || *quote == 0) {
		if i+1 < len(segment) {
			return i + 1
		}
		return i
	}
	if *quote == '"' {
		if c == '"' {
			*quote = 0
		}
		return i
	}
	if c == '\'' {
		*quote = '\''
		return i
	}
	if c == '"' {
		*quote = '"'
	}
	return i
}

func advanceWindowsQuoteState(segment string, i int, quote *rune) int {
	c := segment[i]
	// Windows cmd.exe: backslash is an ordinary character (even before a
	// closing double quote such as "C:\dir\"), and caret escapes the next
	// character only outside double quotes.
	if *quote == '"' {
		if c == '"' {
			*quote = 0
		}
		return i
	}
	if c == '^' {
		if i+1 < len(segment) {
			return i + 1
		}
		return i
	}
	if c == '"' {
		*quote = '"'
	}
	return i
}

// quoteShellValue escapes one untrusted interpolated value for the shell quote
// context it lands in. Unix uses POSIX single-quote escaping outside quotes and
// backslash escaping inside double quotes. Windows rejects control characters
// and unsafe cmd metacharacters and wraps unquoted values in double quotes.
func quoteShellValue(value string, quote rune, flavor shellFlavor) (string, error) {
	if flavor == shellWindows {
		for _, r := range value {
			if r == 0 || r < 0x20 || r == 0x7f {
				return "", fmt.Errorf("fabrik: unsafe control character in shell variable value")
			}
		}
		if strings.ContainsAny(value, "\"%!") {
			return "", fmt.Errorf("fabrik: unsafe shell character in shell variable value")
		}
		if strings.HasSuffix(value, `\`) {
			return "", fmt.Errorf("fabrik: trailing backslash is unsafe in a Windows shell variable value")
		}
		if quote == '"' {
			return value, nil
		}
		return `"` + value + `"`, nil
	}
	if quote == '\'' {
		return strings.ReplaceAll(value, "'", `'\''`), nil
	}
	if quote == '"' {
		var b strings.Builder
		for _, r := range value {
			if r == '\\' || r == '"' || r == '$' || r == '`' {
				b.WriteByte('\\')
			}
			b.WriteRune(r)
		}
		return b.String(), nil
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'", nil
}

func quoteArgForShell(value string, flavor shellFlavor) string {
	if flavor == shellWindows {
		if value == "" || strings.ContainsAny(value, " \t&|<>^()") {
			return `"` + value + `"`
		}
		return value
	}
	if value == "" {
		return "''"
	}
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("_@%+=:,./-", r):
		default:
			return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
		}
	}
	return value
}

func renderArgvForRewrite(argv []string, flavor shellFlavor) string {
	parts := make([]string, len(argv))
	for i, arg := range argv {
		parts[i] = quoteArgForShell(arg, flavor)
	}
	return strings.Join(parts, " ")
}

// argvSafeForRTKRewrite reports whether every argv element is free of shell
// syntax that could turn an RTK rewrite into command injection.
func argvSafeForRTKRewrite(argv []string) bool {
	for _, arg := range argv {
		if strings.ContainsAny(arg, "\"'%!\r\n\x00") ||
			strings.Contains(arg, "$(") ||
			strings.ContainsAny(arg, shellMetaRunes) {
			return false
		}
	}
	return true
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

// buildShellModeCmd builds the command for templates that need a real shell,
// interpolating untrusted values with per-platform escaping.
func buildShellModeCmd(
	ctx context.Context, template string, req ShellRequest, flavor shellFlavor, rtkBin string,
) (*exec.Cmd, error) {
	var cmdLine string
	if req.Trusted {
		cmdLine = ExpandEnv(Interpolate(template, req.Vars))
	} else {
		interpolated, ierr := interpolateShellTemplate(template, req.Vars, flavor)
		if ierr != nil {
			return nil, ierr
		}
		cmdLine = interpolated
	}
	cmdLine = strings.TrimSpace(cmdLine)
	if cmdLine == "" {
		return nil, fmt.Errorf("fabrik: empty shell command")
	}
	if rtkBin != "" && req.RTK.AutoRewrite {
		if rewritten, ok := rtk.RewriteCommand(ctx, rtkBin, cmdLine, req.RTK.UltraCompact); ok {
			cmdLine = rewritten
		}
	}
	return newShellCmd(ctx, cmdLine, rtkBin), nil
}

// buildArgvCmd tokenizes a direct template and interpolates each argv element
// verbatim (zero shell parsing).
func buildArgvCmd(
	ctx context.Context, template string, req ShellRequest, flavor shellFlavor, rtkBin string,
) (*exec.Cmd, error) {
	tokens, terr := splitCommandLine(template)
	if terr != nil {
		return nil, terr
	}
	if len(tokens) == 0 {
		return nil, fmt.Errorf("fabrik: empty shell command")
	}
	argv := make([]string, len(tokens))
	for i, token := range tokens {
		if req.Trusted {
			argv[i] = ExpandEnv(Interpolate(token, req.Vars))
		} else {
			argv[i] = expandDirectToken(token, req.Vars)
		}
	}
	if cmd := rewrittenArgvCmd(ctx, argv, flavor, rtkBin, req); cmd != nil {
		return cmd, nil
	}
	return newArgvCmd(ctx, argv, rtkBin), nil
}

func rewrittenArgvCmd(
	ctx context.Context, argv []string, flavor shellFlavor, rtkBin string, req ShellRequest,
) *exec.Cmd {
	if rtkBin == "" || !req.RTK.AutoRewrite || !argvSafeForRTKRewrite(argv) {
		return nil
	}
	rendered := renderArgvForRewrite(argv, flavor)
	rewritten, ok := rtk.RewriteCommand(ctx, rtkBin, rendered, req.RTK.UltraCompact)
	if !ok || hasShellMeta(rewritten) {
		return nil
	}
	rtokens, rerr := splitCommandLine(rewritten)
	if rerr != nil || len(rtokens) == 0 {
		return nil
	}
	return newArgvCmd(ctx, rtokens, rtkBin)
}

// RunShell runs a non-interactive command in dir.
//
// The shell decision is made on the raw command TEMPLATE before untrusted
// variables are interpolated. A direct template is tokenized first and each
// argv element is interpolated verbatim (zero shell parsing). A template that
// itself uses shell metacharacters interpolates escaped values per platform.
func RunShell(ctx context.Context, req ShellRequest) (ShellResult, error) {
	template := strings.TrimSpace(req.Command)
	if template == "" {
		return ShellResult{}, fmt.Errorf("fabrik: empty shell command")
	}
	flavor := currentShellFlavor()
	shellMode := hasShellMeta(template)
	rtkBin := ""
	if req.RTK != nil && req.RTK.Enabled && strings.TrimSpace(req.RTK.Bin) != "" {
		rtkBin = filepath.Clean(strings.TrimSpace(req.RTK.Bin))
	}
	timeout := time.Duration(req.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var (
		cmd *exec.Cmd
		err error
	)
	if shellMode {
		cmd, err = buildShellModeCmd(ctx, template, req, flavor, rtkBin)
	} else {
		cmd, err = buildArgvCmd(ctx, template, req, flavor, rtkBin)
	}
	if err != nil {
		return ShellResult{}, err
	}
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
