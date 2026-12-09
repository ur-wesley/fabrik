package launcher

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/events"
)

func TestResolveAndSubstituteVariables(t *testing.T) {
	global := []VariableEntry{
		{Key: "SHARED", Value: "from-global", Enabled: true},
		{Key: "API_TOKEN", Value: "super-secret-xyz", IsSecret: true, Enabled: true},
		{Key: "DISABLED", Value: "nope", Enabled: false},
	}
	scoped := []VariableEntry{
		{Key: "SHARED", Value: "from-stack", Enabled: true},
		{Key: "PRINT_HERE_PATH", Value: `C:\eclipse-ws\PrintHere`, Enabled: true},
	}
	overrides := map[string]string{"EXTRA": "override-val"}

	vars, secrets := ResolveVariables(global, scoped, overrides, `C:\repo`)
	if vars["SHARED"] != "from-stack" {
		t.Fatalf("expected stack var precedence, got %q", vars["SHARED"])
	}
	if vars["EXTRA"] != "override-val" || vars["REPO_PATH"] != `C:\repo` {
		t.Fatalf("unexpected vars: %#v", vars)
	}
	if _, ok := vars["DISABLED"]; ok {
		t.Fatal("disabled variable must not be included")
	}
	if len(secrets) != 1 || secrets[0] != "super-secret-xyz" {
		t.Fatalf("unexpected secrets: %#v", secrets)
	}

	got := SubstituteVariables(`code "${PRINT_HERE_PATH}" --token=${API_TOKEN}`, vars)
	want := `code "C:\eclipse-ws\PrintHere" --token=super-secret-xyz`
	if got != want {
		t.Fatalf("SubstituteVariables = %q, want %q", got, want)
	}

	redacted := RedactSecrets("using super-secret-xyz in log", secrets)
	if redacted != "using *** in log" {
		t.Fatalf("RedactSecrets = %q", redacted)
	}
}

func TestOpenSystemDefaultRejectsInvalidAndMissingPaths(t *testing.T) {
	for _, bad := range []string{"", "   ", "foo\ncalc.exe", "foo\x00bar", filepath.Join(t.TempDir(), "missing&calc.exe")} {
		if err := OpenSystemDefault(bad); err == nil {
			t.Fatalf("expected OpenSystemDefault(%q) to fail", bad)
		}
	}
}

func TestSplitCommandArgsAndExpandCustomArgs(t *testing.T) {
	bin, args, err := ExpandCustomArgs(`"C:\My Tools\nvim.exe" +{line} "{path}"`, `C:\My Repo\src\file 1.go`, 42, 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if bin != `C:\My Tools\nvim.exe` || len(args) != 2 || args[0] != "+42" || args[1] != `C:\My Repo\src\file 1.go` {
		t.Fatalf("unexpected bin/args: %q %#v", bin, args)
	}
	if _, _, err := ExpandCustomArgs(`code --goto "{path}`, `C:\repo\a.go`, 1, 0); err == nil {
		t.Fatal("expected unclosed quote error")
	}
}

func TestDiscoverExecutable(t *testing.T) {
	cmd := "sh"
	if runtime.GOOS == "windows" {
		cmd = "cmd.exe"
	}
	res := DiscoverExecutable(DiscoverRequest{Command: cmd})
	if !res.Found || res.ResolvedPath == "" {
		t.Fatalf("expected %s to be discovered, got %+v", cmd, res)
	}

	missing := DiscoverExecutable(DiscoverRequest{Command: "definitely-not-a-real-binary-xyz999"})
	if missing.Found {
		t.Fatalf("expected missing command, got %+v", missing)
	}

	extraDir := t.TempDir()
	fakeName := "mytool"
	if runtime.GOOS == "windows" {
		fakeName = "mytool.cmd"
	}
	fakePath := filepath.Join(extraDir, fakeName)
	if err := os.WriteFile(fakePath, []byte("@echo off\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	extra := DiscoverExecutable(DiscoverRequest{
		Command:    "mytool",
		ExtraPaths: []string{extraDir},
	})
	if !extra.Found {
		t.Fatalf("expected extra path discovery, got %+v", extra)
	}

	withArgs := DiscoverExecutable(DiscoverRequest{Command: cmd + " --version"})
	if !withArgs.Found || !strings.Contains(withArgs.Message, "args:") {
		t.Fatalf("expected inline-arg discovery to succeed, got %+v", withArgs)
	}
}

func TestProbePath(t *testing.T) {
	dir := t.TempDir()
	txtFile := filepath.Join(dir, "notes.md")
	imgFile := filepath.Join(dir, "shot.png")
	binName := "run.sh"
	if runtime.GOOS == "windows" {
		binName = "run.bat"
	}
	binFile := filepath.Join(dir, binName)

	if err := os.WriteFile(txtFile, []byte("# hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(imgFile, []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binFile, []byte("echo ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	pDir, err := ProbePath(dir)
	if err != nil || !pDir.Exists || !pDir.IsDir || pDir.Kind != KindDir {
		t.Fatalf("unexpected dir probe: %+v err=%v", pDir, err)
	}
	pTxt, err := ProbePath(txtFile)
	if err != nil || !pTxt.Exists || pTxt.Kind != KindFile {
		t.Fatalf("unexpected text probe: %+v err=%v", pTxt, err)
	}
	pImg, err := ProbePath(imgFile)
	if err != nil || !pImg.Exists || pImg.Kind != KindImage {
		t.Fatalf("unexpected image probe: %+v err=%v", pImg, err)
	}
	pBin, err := ProbePath(binFile)
	if err != nil || !pBin.Exists || !pBin.IsExecutable || pBin.Kind != KindBinary {
		t.Fatalf("unexpected binary probe: %+v err=%v", pBin, err)
	}
}

func TestProbePathLnkDisplayName(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("lnk display name only applies on Windows")
	}
	dir := t.TempDir()
	lnkPath := filepath.Join(dir, "Visual Studio Code.lnk")
	if err := os.WriteFile(lnkPath, []byte("shortcut"), 0o644); err != nil {
		t.Fatal(err)
	}
	probed, err := ProbePath(lnkPath)
	if err != nil {
		t.Fatal(err)
	}
	if !probed.Exists {
		t.Fatalf("expected lnk to exist: %+v", probed)
	}
	if probed.Name != "Visual Studio Code" {
		t.Fatalf("expected stripped lnk name, got %q (full %+v)", probed.Name, probed)
	}
	if probed.AbsPath != lnkPath && !strings.EqualFold(probed.AbsPath, lnkPath) {
		t.Fatalf("expected AbsPath to keep .lnk, got %q want %q", probed.AbsPath, lnkPath)
	}

	upperPath := filepath.Join(dir, "Tool.LNK")
	if err := os.WriteFile(upperPath, []byte("shortcut"), 0o644); err != nil {
		t.Fatal(err)
	}
	upper, err := ProbePath(upperPath)
	if err != nil {
		t.Fatal(err)
	}
	if upper.Name != "Tool" {
		t.Fatalf("expected case-insensitive strip, got %q", upper.Name)
	}
}

// launchTestCapture records launcher log and action-state events for assertions.
type launchTestCapture struct {
	logs   []string
	states []string
	mu     sync.Mutex
}

// newLaunchTestManager builds a Manager capturing logs and action states.
func newLaunchTestManager() (*Manager, *launchTestCapture) {
	cap := &launchTestCapture{}
	mgr := NewManager(events.Func(func(name string, data any) {
		cap.mu.Lock()
		defer cap.mu.Unlock()
		if name == "launcher:log" {
			if ev, ok := data.(LogEvent); ok {
				cap.logs = append(cap.logs, ev.Message)
			}
		}
		if name == "launcher:action-state" {
			if ev, ok := data.(ActionStateEvent); ok {
				cap.states = append(cap.states, ev.Status)
			}
		}
	}))
	return mgr, cap
}

func (c *launchTestCapture) joinedLogs() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.Join(c.logs, "\n")
}

func (c *launchTestCapture) gotStates() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.states...)
}

// shellEchoTarget returns a command printing a fake secret token.
func shellEchoTarget() (string, []string) {
	if runtime.GOOS == "windows" {
		return "cmd.exe", []string{"/C", "echo token=secret123"}
	}
	return "sh", []string{"-c", "echo token=secret123"}
}

func TestLaunchDelay(t *testing.T) {
	mgr, _ := newLaunchTestManager()

	delayRes, launchErr := mgr.LaunchSingle(context.Background(), LaunchRequest{
		Kind:       KindDelay,
		DurationMs: 15,
	}, LaunchHooks{})
	if launchErr != nil || !delayRes.Success {
		t.Fatalf("delay failed: %+v err=%v", delayRes, launchErr)
	}
}

func TestLaunchTrackedRedactsSecrets(t *testing.T) {
	mgr, cap := newLaunchTestManager()

	cmdTarget, cmdArgs := shellEchoTarget()
	done := make(chan struct{})
	res, launchErr := mgr.LaunchSingle(context.Background(), LaunchRequest{
		Kind:    KindCLI,
		Target:  cmdTarget,
		Args:    cmdArgs,
		Secrets: []string{"secret123"},
		RunID:   "run-1",
	}, LaunchHooks{
		OnState: func(ev ActionStateEvent) {
			if ev.Status == "completed" || ev.Status == "failed" {
				select {
				case <-done:
				default:
					close(done)
				}
			}
		},
	})
	if launchErr != nil || !res.Success || res.PID == 0 {
		t.Fatalf("LaunchSingle tracked failed: %+v err=%v", res, launchErr)
	}

	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for tracked command completion")
	}

	joinedLogs := cap.joinedLogs()
	gotStates := cap.gotStates()

	if !strings.Contains(joinedLogs, "token=***") || strings.Contains(joinedLogs, "secret123") {
		t.Fatalf("expected secret redaction in logs, got %q", joinedLogs)
	}
	if len(gotStates) < 2 || gotStates[0] != "running" || gotStates[len(gotStates)-1] != "completed" {
		t.Fatalf("unexpected states: %#v", gotStates)
	}
}

func TestLaunchValidation(t *testing.T) {
	mgr, _ := newLaunchTestManager()
	cmdTarget, cmdArgs := shellEchoTarget()

	// Invalid URL validation.
	if _, err := mgr.LaunchSingle(context.Background(), LaunchRequest{
		Kind:   KindURL,
		Target: "javascript:alert(1)",
	}, LaunchHooks{}); err == nil {
		t.Fatal("expected invalid URL error")
	}

	// Missing explicit working directory validation.
	missingDir := filepath.Join(t.TempDir(), "does-not-exist")
	if _, err := mgr.LaunchSingle(context.Background(), LaunchRequest{
		Kind:       KindCLI,
		Target:     cmdTarget,
		Args:       cmdArgs,
		WorkingDir: missingDir,
	}, LaunchHooks{}); err == nil {
		t.Fatal("expected missing working directory error")
	}
}

func TestLaunchDetachedTracked(t *testing.T) {
	mgr, _ := newLaunchTestManager()
	cmdTarget, cmdArgs := shellEchoTarget()
	inlineTarget := cmdTarget + " /C echo token=secret123"
	if runtime.GOOS != "windows" {
		inlineTarget = cmdTarget + " -c '" + cmdArgs[1] + "'"
	}

	// Detached + TrackProcess still streams logs cleanly.
	done2 := make(chan struct{})
	logs2Count := 0
	res2, err := mgr.LaunchSingle(context.Background(), LaunchRequest{
		Kind:         KindCLI,
		Target:       inlineTarget,
		Detached:     true,
		TrackProcess: true,
		Secrets:      []string{"secret123"},
		RunID:        "run-2",
	}, LaunchHooks{
		OnLog: func(ev LogEvent) {
			if strings.Contains(ev.Message, "token=") {
				logs2Count++
			}
		},
		OnState: func(ev ActionStateEvent) {
			if ev.Status == "completed" || ev.Status == "failed" {
				select {
				case <-done2:
				default:
					close(done2)
				}
			}
		},
	})
	if err != nil || !res2.Success || res2.PID == 0 {
		t.Fatalf("expected detached+tracked launch to succeed, got %+v err=%v", res2, err)
	}
	select {
	case <-done2:
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for detached+tracked command")
	}
	if logs2Count == 0 {
		t.Fatalf("expected stdout log capture when Detached+TrackProcess enabled")
	}
}

func TestLogEncodingAndStripANSI(t *testing.T) {
	// Vite ANSI output should strip cleanly into unbroken searchable UTF-8 text.
	rawVite := []byte("\x1b[32m\x1b[1mVITE\x1b[22m v8.2.1\x1b[39m  " +
		"\x1b[2mready in \x1b[0m\x1b[1m27521\x1b[22m\x1b[0m\x1b[2m ms\x1b[22m\r")
	decoded := decodeCapturedBytes(rawVite)
	cleaned, hadEsc := stripANSIAndControl(decoded)
	if !hadEsc || cleaned != "VITE v8.2.1  ready in 27521 ms" {
		t.Fatalf("unexpected cleaned Vite banner: hadEsc=%v cleaned=%q", hadEsc, cleaned)
	}

	// Unbombed UTF-16LE bytes (common from Windows console utilities).
	utf16Sample := []byte{'O', 0, 'K', 0, ' ', 0, '8', 0, '0', 0}
	if got := decodeCapturedBytes(utf16Sample); got != "OK 80" {
		t.Fatalf("expected UTF-16LE decode 'OK 80', got %q", got)
	}

	// Windows-1252 umlauts/euro fallback when non-UTF8 bytes arrive.
	cp1252 := []byte{'T', 'e', 's', 't', ' ', 0x80, ' ', 0xE4, 0xF6, 0xFC}
	if got := decodeCapturedBytes(cp1252); got != "Test € äöü" {
		t.Fatalf("expected Windows-1252 decode, got %q", got)
	}

	// Clear-line ANSI-only output strips cleanly to empty so noise lines are suppressed.
	if empty, esc := stripANSIAndControl("\x1b[2K\x1b[1G"); !esc || empty != "" {
		t.Fatalf("expected empty escape-only line, got %q esc=%v", empty, esc)
	}
}

func TestSnapshotListeningPortsByPIDTree(t *testing.T) {
	if runtime.GOOS != "windows" {
		if _, err := os.Stat("/proc/net/tcp"); err != nil {
			t.Skip("TCP listener port snapshot requires /proc/net/tcp on Unix")
		}
	}
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen failed: %v", err)
	}
	defer func() {
		if err := ln.Close(); err != nil {
			t.Logf("listener close: %v", err)
		}
	}()

	tcpAddr, ok := ln.Addr().(*net.TCPAddr)
	if !ok || tcpAddr.Port <= 0 {
		t.Fatalf("unexpected listener addr: %#v", ln.Addr())
	}

	pid := os.Getpid()
	portsMap := snapshotListeningPortsByPIDTree([]int{pid})
	ports := portsMap[pid]
	found := false
	for _, p := range ports {
		if p.Port == tcpAddr.Port && p.Protocol == "tcp" {
			found = true
			if p.URL == "" {
				t.Fatalf("expected formatted URL on exposed port %+v", p)
			}
		}
	}
	if !found {
		t.Fatalf("expected listening port %d for pid %d, got %+v", tcpAddr.Port, pid, ports)
	}
}
