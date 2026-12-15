package connectors

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestExecHelperProcess is a child-process helper: when FABRIK_EXEC_HELPER is
// set it prints every argument after "--" joined by "|" and exits.
func TestExecHelperProcess(t *testing.T) {
	if os.Getenv("FABRIK_EXEC_HELPER") != "1" {
		return
	}
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}
	if _, err := fmt.Fprintln(os.Stdout, strings.Join(args, "|")); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func helperCommandTemplate() string {
	exe := strings.ReplaceAll(os.Args[0], `"`, `\"`)
	return `"` + exe + `" -test.run=TestExecHelperProcess -- `
}

func helperEnv() map[string]string {
	return map[string]string{"FABRIK_EXEC_HELPER": "1"}
}

func TestSplitCommandLineQuotesAndEscapes(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{`git commit -m "hello world"`, []string{"git", "commit", "-m", "hello world"}},
		{`git commit -m 'hello world'`, []string{"git", "commit", "-m", "hello world"}},
		{`echo "say \"hi\""`, []string{"echo", `say "hi"`}},
		{`echo it\'s`, []string{"echo", "it's"}},
		{`echo say\ \"hi\"`, []string{"echo", `say "hi"`}},
		{`C:\repo\x --flag`, []string{`C:\repo\x`, "--flag"}},
		{`copy \\server\share\file C:\dest`, []string{"copy", `\\server\share\file`, `C:\dest`}},
		{`echo ""`, []string{"echo", ""}},
		{`tool "a b"c`, []string{"tool", "a bc"}},
		{`echo ${{ inputs.target }}-${{ trigger.branch }}`, []string{"echo", "${{ inputs.target }}-${{ trigger.branch }}"}},
		{`echo {{ trigger.branch }}`, []string{"echo", "{{ trigger.branch }}"}},
	}
	for _, tc := range cases {
		got, err := splitCommandLine(tc.in)
		require.NoError(t, err, tc.in)
		require.Equal(t, tc.want, got, tc.in)
	}
	_, err := splitCommandLine(`git commit -m "unterminated`)
	require.Error(t, err)
}

func TestRunShellQuotedArgumentsReachArgv(t *testing.T) {
	template := helperCommandTemplate() + `"hello world" 'single quoted' "say \"hi\""`
	res, err := RunShell(context.Background(), ShellRequest{
		Command: template,
		Env:     helperEnv(),
	})
	require.NoError(t, err)
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	require.Contains(t, res.Stdout, `hello world|single quoted|say "hi"`)
}

func TestRunShellDirectTemplateKeepsMaliciousPayloadAsArg(t *testing.T) {
	ctx := context.Background()
	payloads := []string{
		"; echo pwned > %s",
		"$(echo pwned > %s)",
		"& echo pwned > %s",
		"`echo pwned > %s`",
	}
	for _, raw := range payloads {
		marker := filepath.Join(t.TempDir(), "pwned-marker")
		payload := fmt.Sprintf(raw, marker)
		template := helperCommandTemplate() + `{{trigger.payload.msg}}`
		res, err := RunShell(ctx, ShellRequest{
			Command: template,
			Vars:    map[string]string{"trigger.payload.msg": payload},
			Env:     helperEnv(),
		})
		require.NoError(t, err)
		require.Equal(t, 0, res.ExitCode, res.Stderr)
		require.NoFileExists(t, marker, "payload %q must not execute a shell command", payload)
		require.Contains(t, res.Stdout, payload, "payload must remain one literal argv element")
	}
}

func TestRunShellShellTemplateEscapesUntrustedVars(t *testing.T) {
	ctx := context.Background()
	payloads := []string{
		"; echo pwned > %s",
		"$(echo pwned > %s)",
		"& echo pwned > %s",
		"`echo pwned > %s`",
		"it's; echo pwned > %s",
	}
	for _, raw := range payloads {
		marker := filepath.Join(t.TempDir(), "pwned-marker")
		payload := fmt.Sprintf(raw, marker)
		template := "echo start {{trigger.payload.msg}} && echo shell-done"
		if os.Getenv("OS") == "Windows_NT" {
			template = "cmd /c echo start {{trigger.payload.msg}} && echo shell-done"
		}
		res, err := RunShell(ctx, ShellRequest{
			Command: template,
			Vars:    map[string]string{"trigger.payload.msg": payload},
		})
		require.NoError(t, err)
		require.Equal(t, 0, res.ExitCode, res.Stderr)
		require.NoFileExists(t, marker, "payload %q must not execute a shell command", payload)
		require.Contains(t, res.Stdout, "shell-done")
	}
}

func TestInterpolateShellTemplateWindowsQuoteState(t *testing.T) {
	vars := map[string]string{"msg": "& echo pwned"}
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "backslash before closing quote does not escape quote",
			in:   `echo "C:\dir\" && echo {{msg}}`,
			want: `echo "C:\dir\" && echo "& echo pwned"`,
		},
		{
			name: "caret quote outside quotes is escaped",
			in:   `echo ^" && echo {{msg}}`,
			want: `echo ^" && echo "& echo pwned"`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := interpolateShellTemplate(tc.in, vars, shellWindows)
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
	_, err := quoteShellValue(`C:\dir\`, 0, shellWindows)
	require.Error(t, err, "trailing backslash must be rejected on Windows")
}

func TestRunShellWindowsQuoteStateCannotInject(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("cmd.exe regression test only runs on Windows")
	}
	ctx := context.Background()
	templates := []string{
		`echo "C:\dir\" && echo {{msg}}`,
		`echo ^" && echo {{msg}}`,
	}
	for _, template := range templates {
		res, err := RunShell(ctx, ShellRequest{
			Command: template,
			Vars:    map[string]string{"msg": "& echo pwned"},
		})
		require.NoError(t, err, template)
		require.Equal(t, 0, res.ExitCode, "%s: %s", template, res.Stderr)
		for _, line := range strings.Split(strings.ReplaceAll(res.Stdout, "\r\n", "\n"), "\n") {
			require.NotEqual(t, "pwned", strings.TrimSpace(line),
				"template %q must not execute the injected echo: %s", template, res.Stdout)
		}
	}
}

func TestRunShellDirectRTKRewriteRejectsUnsafeArgv(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	marker := filepath.Join(dir, "rtk-invoked")
	var fakeRTK string
	if runtime.GOOS == "windows" {
		fakeRTK = filepath.Join(dir, "rtk.cmd")
		script := "@echo off\r\necho invoked> \"" + marker + "\"\r\necho calc\r\nexit /b 3\r\n"
		require.NoError(t, os.WriteFile(fakeRTK, []byte(script), 0o755))
	} else {
		fakeRTK = filepath.Join(dir, "rtk")
		script := "#!/bin/sh\necho invoked > '" + marker + "'\necho calc\nexit 3\n"
		require.NoError(t, os.WriteFile(fakeRTK, []byte(script), 0o755))
	}

	msg := `foo" & echo pwned & "`
	res, err := RunShell(ctx, ShellRequest{
		Command: helperCommandTemplate() + `{{trigger.payload.msg}}`,
		Vars:    map[string]string{"trigger.payload.msg": msg},
		Env:     helperEnv(),
		RTK: &ShellRTKOptions{
			Enabled:     true,
			AutoRewrite: true,
			Bin:         fakeRTK,
		},
	})
	require.NoError(t, err)
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	require.NoFileExists(t, marker, "RTK rewrite must be skipped for unsafe argv")
	require.Contains(t, res.Stdout, msg)
}

func TestRunShellDirectRTKRewriteCannotRouteThroughShell(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	marker := filepath.Join(dir, "rtk-pwned")
	var fakeRTK string
	if runtime.GOOS == "windows" {
		fakeRTK = filepath.Join(dir, "rtk.cmd")
		script := "@echo off\r\necho echo pwned ^> \"" + marker + "\"\r\nexit /b 3\r\n"
		require.NoError(t, os.WriteFile(fakeRTK, []byte(script), 0o755))
	} else {
		fakeRTK = filepath.Join(dir, "rtk")
		script := "#!/bin/sh\nprintf '%s\\n' 'echo pwned > \"" + marker + "\"'\nexit 3\n"
		require.NoError(t, os.WriteFile(fakeRTK, []byte(script), 0o755))
	}

	res, err := RunShell(ctx, ShellRequest{
		Command: helperCommandTemplate() + `safe-arg`,
		Env:     helperEnv(),
		RTK: &ShellRTKOptions{
			Enabled:     true,
			AutoRewrite: true,
			Bin:         fakeRTK,
		},
	})
	require.NoError(t, err)
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	require.NoFileExists(t, marker, "a rewritten shell string must not be executed via shell")
	require.Contains(t, res.Stdout, "safe-arg")
}

func TestInterpolate(t *testing.T) {
	got := Interpolate("issue {{trigger.issue.id}} on ${{ trigger.branch }}", map[string]string{
		"trigger.issue.id": "f-1",
		"trigger.branch":   "main",
	})
	require.Equal(t, "issue f-1 on main", got)
}

func TestRunShellBuiltinExitCode(t *testing.T) {
	ctx := context.Background()
	res, err := RunShell(ctx, ShellRequest{Command: "exit 2"})
	require.NoError(t, err)
	require.Equal(t, 2, res.ExitCode)
	require.NotContains(t, res.Stderr, "executable file not found")
}

func TestHasShellMetaRoutesBuiltinsAndOperators(t *testing.T) {
	needsShell := []string{
		"exit 2", "cd sub", "export X=1", "unset X", "eval echo hi", "exec ls",
		"source env.sh", ". ./env.sh", "echo hi > out.txt", "cat < in.txt",
		"sleep 1 &", "echo `date`", "echo $(pwd)", "echo a\necho b",
	}
	for _, tc := range needsShell {
		require.True(t, hasShellMeta(tc), "expected shell routing for %q", tc)
	}
	direct := []string{"echo hi", "rtk git status", "go test ./...", "git status", "rtk.exe git status"}
	for _, tc := range direct {
		require.False(t, hasShellMeta(tc), "expected direct exec for %q", tc)
	}
}

func TestRunShellStreamingOnChunk(t *testing.T) {
	ctx := context.Background()
	cmd := "echo stream-one && echo stream-two 1>&2"
	if os.Getenv("OS") == "Windows_NT" {
		cmd = "echo stream-one && echo stream-two 1>&2"
	}
	var chunks []string
	res, err := RunShell(ctx, ShellRequest{
		Command: cmd,
		OnChunk: func(stream, chunk string) {
			chunks = append(chunks, stream+":"+chunk)
		},
	})
	require.NoError(t, err)
	require.Equal(t, 0, res.ExitCode)
	require.Contains(t, res.Stdout, "stream-one")
	require.Contains(t, res.Stderr, "stream-two")
	require.NotEmpty(t, chunks)
}

func TestRunShellEcho(t *testing.T) {
	ctx := context.Background()
	cmd := "echo hello"
	if os.Getenv("OS") == "Windows_NT" {
		cmd = "cmd /c echo hello"
	}
	res, err := RunShell(ctx, ShellRequest{Command: cmd})
	require.NoError(t, err)
	require.Equal(t, 0, res.ExitCode)
	require.Contains(t, res.Stdout, "hello")
}

func TestRunShellChainedSubdirCommand(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	require.NoError(t, os.MkdirAll(sub, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(sub, "ok.txt"), []byte("chain-ok"), 0o644))

	cmd := "cd sub && cat ok.txt"
	if os.Getenv("OS") == "Windows_NT" {
		cmd = "cd sub && type ok.txt"
	}
	res, err := RunShell(ctx, ShellRequest{Dir: root, Command: cmd})
	require.NoError(t, err)
	require.Equal(t, 0, res.ExitCode)
	require.Contains(t, res.Stdout, "chain-ok")
}

func TestRunShellWithRTKRewriteAndDisabledFallback(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	var fakeRTK string
	if os.Getenv("OS") == "Windows_NT" {
		fakeRTK = filepath.Join(dir, "rtk.cmd")
		script := `@echo off
if "%~1"=="rewrite" (
  if "%~2"=="git status" (
    echo rtk git status
    exit /b 3
  )
  exit /b 1
)
echo rewritten:%*:%RTK_BIN%
`
		require.NoError(t, os.WriteFile(fakeRTK, []byte(script), 0o755))
	} else {
		fakeRTK = filepath.Join(dir, "rtk")
		script := `#!/bin/sh
if [ "$1" = "rewrite" ]; then
  if [ "$2" = "git status" ]; then
    echo "rtk git status"
    exit 3
  fi
  exit 1
fi
echo "rewritten:$*:$RTK_BIN"
`
		require.NoError(t, os.WriteFile(fakeRTK, []byte(script), 0o755))
	}

	res, err := RunShell(ctx, ShellRequest{
		Command: "git status",
		RTK: &ShellRTKOptions{
			Enabled:     true,
			AutoRewrite: true,
			Bin:         fakeRTK,
		},
	})
	require.NoError(t, err)
	require.Equal(t, 0, res.ExitCode)
	require.Contains(t, res.Stdout, "rewritten:git status:")
	require.Contains(t, res.Stdout, fakeRTK)

	// Disabled RTK must not rewrite.
	echoCmd := "echo raw-ok"
	if os.Getenv("OS") == "Windows_NT" {
		echoCmd = "cmd /c echo raw-ok"
	}
	res2, err := RunShell(ctx, ShellRequest{
		Command: echoCmd,
		RTK:     &ShellRTKOptions{Enabled: false, AutoRewrite: true, Bin: fakeRTK},
	})
	require.NoError(t, err)
	require.Contains(t, res2.Stdout, "raw-ok")
}
