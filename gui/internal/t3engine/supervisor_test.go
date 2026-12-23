package t3engine

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/events"
)

const (
	envFakeHelper           = "T3_FAKE_HELPER"
	envFakeVersion          = "T3_FAKE_VERSION"
	envFakeProtocol         = "T3_FAKE_PROTOCOL"
	envFakeAuthToken        = "T3_FAKE_AUTH_TOKEN"
	envFakeArgsLog          = "T3_FAKE_ARGS_LOG"
	envFakeStartLog         = "T3_FAKE_START_LOG"
	envFakeChildPID         = "T3_FAKE_CHILD_PID_FILE"
	envFakeUpdateFail       = "T3_FAKE_UPDATE_FAIL"
	envFakeServeFail        = "T3_FAKE_SERVE_FAIL"
	envFakeOwnershipRuntime = "T3_FAKE_OWNERSHIP_RUNTIME"
	envFakeCrashNow         = "crash-now"
	envFakeAuthMarker       = ".fake-auth"
	fakeDefaultVersion      = "0.1.16"
	fakeDefaultToken        = "fake-token"
)

// TestHelperProcess is the entry point for the fake t3 binary used by
// supervisor tests. It exits immediately during normal test runs.
func TestHelperProcess(t *testing.T) {
	if os.Getenv(envFakeHelper) != "1" {
		return
	}
	args := os.Args
	sep := -1
	for i, arg := range args {
		if arg == "--" {
			sep = i
			break
		}
	}
	if sep < 0 || sep+1 >= len(args) {
		os.Exit(2)
	}
	os.Exit(runFakeT3(args[sep+1:]))
}

func runFakeT3(args []string) int {
	if logPath := os.Getenv(envFakeArgsLog); logPath != "" {
		if data, err := json.Marshal(args); err == nil {
			appendFakeLogLine(logPath, string(data))
		}
	}
	if len(args) == 0 {
		return 2
	}
	switch args[0] {
	case "--version", "-v":
		fmt.Printf("t3 v%s\n", fakeVersion())
		return 0
	case "serve":
		return fakeServe(args[1:])
	case "auth":
		return fakeAuth(args[1:])
	case "update":
		if os.Getenv(envFakeUpdateFail) != "" {
			fmt.Fprintln(os.Stderr, "update failed: network down")
			return 1
		}
		fmt.Println("t3 updated")
		return 0
	case "child":
		for {
			time.Sleep(time.Hour)
		}
	default:
		fmt.Fprintf(os.Stderr, "fake t3: unknown args %v\n", args)
		return 2
	}
}

func fakeServe(rest []string) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	host := fs.String("host", "127.0.0.1", "")
	port := fs.Int("port", 0, "")
	baseDir := fs.String("base-dir", "", "")
	noBrowser := fs.Bool("no-browser", false, "")
	if err := fs.Parse(rest); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	_ = noBrowser
	if *port == 0 {
		fmt.Fprintln(os.Stderr, "fake serve: missing port")
		return 2
	}
	if startLog := os.Getenv(envFakeStartLog); startLog != "" {
		appendFakeLogLine(startLog, "start")
	}
	if os.Getenv(envFakeServeFail) != "" {
		fmt.Fprintln(os.Stderr, "fake serve: forced startup failure")
		return 1
	}
	if runtimeTemplate := os.Getenv(envFakeOwnershipRuntime); runtimeTemplate != "" {
		if data, err := os.ReadFile(runtimeTemplate); err == nil {
			runtimePath := filepath.Join(*baseDir, "userdata", "server-runtime.json")
			if err := os.MkdirAll(filepath.Dir(runtimePath), 0o755); err == nil {
				_ = os.WriteFile(runtimePath, data, 0o644)
			}
		}
		fmt.Fprintln(os.Stderr, "ServerAlreadyRunningError: failed at acquireServerOwnership")
		return 78
	}
	authMarker := filepath.Join(*baseDir, envFakeAuthMarker)
	_ = os.Remove(authMarker)

	listener, err := net.Listen("tcp", net.JoinHostPort(*host, strconv.Itoa(*port)))
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake serve listen:", err)
		return 1
	}
	defer listener.Close()

	if pidFile := os.Getenv(envFakeChildPID); pidFile != "" {
		spawnFakeChild(pidFile)
	}

	if _, err := os.Stat(filepath.Join(*baseDir, envFakeCrashNow)); err == nil {
		go func() {
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				if _, err := os.Stat(authMarker); err == nil {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			time.Sleep(1200 * time.Millisecond)
			os.Exit(1)
		}()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/t3/environment", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"environmentId":"env-fake","serverVersion":%q,"orchestrationProtocolVersion":%s}`, fakeVersion(), fakeProtocol())
	})
	server := &http.Server{Handler: mux}
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return 1
	}
	return 0
}

func fakeAuth(rest []string) int {
	if len(rest) < 2 || rest[0] != "session" || rest[1] != "issue" {
		fmt.Fprintf(os.Stderr, "fake auth: unexpected args %v\n", rest)
		return 2
	}
	fs := flag.NewFlagSet("auth session issue", flag.ContinueOnError)
	baseDir := fs.String("base-dir", "", "")
	label := fs.String("label", "", "")
	subject := fs.String("subject", "", "")
	ttl := fs.String("ttl", "", "")
	asJSON := fs.Bool("json", false, "")
	if err := fs.Parse(rest[2:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	_, _, _, _, _ = baseDir, label, subject, ttl, asJSON
	if *baseDir != "" {
		_ = os.MkdirAll(*baseDir, 0o755)
		_ = os.WriteFile(filepath.Join(*baseDir, envFakeAuthMarker), []byte("issued"), 0o644)
	}
	payload := map[string]string{
		"sessionId": "fake-session",
		"token":     fakeToken(),
		"expiresAt": "2027-01-17T00:00:00.000Z",
	}
	data, _ := json.Marshal(payload)
	fmt.Println(string(data))
	return 0
}

func fakeVersion() string {
	if v := strings.TrimSpace(os.Getenv(envFakeVersion)); v != "" {
		return v
	}
	return fakeDefaultVersion
}

func fakeProtocol() string {
	if v := strings.TrimSpace(os.Getenv(envFakeProtocol)); v != "" {
		return v
	}
	return strconv.Itoa(OrchestrationProtocolVersion)
}

func fakeToken() string {
	if v := strings.TrimSpace(os.Getenv(envFakeAuthToken)); v != "" {
		return v
	}
	return fakeDefaultToken
}

func spawnFakeChild(pidFile string) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(exe, "-test.run=^TestHelperProcess$", "--", "child")
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.Stdin = nil
	if err := cmd.Start(); err != nil {
		return
	}
	_ = os.WriteFile(pidFile, []byte(strconv.Itoa(cmd.Process.Pid)), 0o644)
	go func() { _ = cmd.Wait() }()
}

func appendFakeLogLine(path, line string) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line + "\n")
}

func writeFakeWrapper(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		path := filepath.Join(dir, "t3.cmd")
		content := "@echo off\r\n" +
			"setlocal\r\n" +
			"set \"" + envFakeHelper + "=1\"\r\n" +
			"\"" + exe + "\" \"-test.run=^TestHelperProcess$\" -- %*\r\n" +
			"exit /b %ERRORLEVEL%\r\n"
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatalf("write fake wrapper: %v", err)
		}
		return path
	}
	path := filepath.Join(dir, "t3")
	content := "#!/bin/sh\n" +
		envFakeHelper + "=1 exec " + shellSingleQuote(exe) + " \"-test.run=^TestHelperProcess$\" -- \"$@\"\n"
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatalf("write fake wrapper: %v", err)
	}
	return path
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

type statusRecorder struct {
	mu       sync.Mutex
	statuses []EngineStatus
}

func (r *statusRecorder) record(name string, data any) {
	if name != EventEngineStatus {
		return
	}
	st, ok := data.(EngineStatus)
	if !ok {
		return
	}
	r.mu.Lock()
	r.statuses = append(r.statuses, st)
	r.mu.Unlock()
}

func (r *statusRecorder) snapshot() []EngineStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]EngineStatus(nil), r.statuses...)
}

func (r *statusRecorder) states() []EngineState {
	statuses := r.snapshot()
	states := make([]EngineState, 0, len(statuses))
	for _, st := range statuses {
		states = append(states, st.State)
	}
	return states
}

func readFakeArgLines(t *testing.T, path string) [][]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatalf("read args log: %v", err)
	}
	var lines [][]string
	for _, raw := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		var args []string
		if err := json.Unmarshal([]byte(raw), &args); err != nil {
			t.Fatalf("parse args log line %q: %v", raw, err)
		}
		lines = append(lines, args)
	}
	return lines
}

func readFakeStartCount(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	count := 0
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	return count
}

func waitStatus(t *testing.T, sup *Supervisor, timeout time.Duration, condition func(EngineStatus) bool, description string) EngineStatus {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var last EngineStatus
	for {
		last = sup.Status()
		if condition(last) {
			return last
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s; last status: %+v", description, last)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitPortClosed(t *testing.T, port int) {
	t.Helper()
	waitFor(t, 5*time.Second, func() bool {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 100*time.Millisecond)
		if err != nil {
			return true
		}
		_ = conn.Close()
		return false
	}, fmt.Sprintf("port %d closed", port))
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if runtime.GOOS == "windows" {
		out, err := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/NH").Output()
		if err != nil {
			return false
		}
		return strings.Contains(string(out), strconv.Itoa(pid))
	}
	return exec.Command("kill", "-0", strconv.Itoa(pid)).Run() == nil
}

func fakeEnvDir(t *testing.T) (baseDir, wrapper, argsLog, startLog string) {
	t.Helper()
	baseDir = t.TempDir()
	wrapper = writeFakeWrapper(t)
	logDir := t.TempDir()
	argsLog = filepath.Join(logDir, "args.log")
	startLog = filepath.Join(logDir, "start.log")
	t.Setenv(envFakeArgsLog, argsLog)
	t.Setenv(envFakeStartLog, startLog)
	t.Setenv(envFakeVersion, "")
	t.Setenv(envFakeProtocol, "")
	t.Setenv(envFakeAuthToken, "")
	t.Setenv(envFakeChildPID, "")
	t.Setenv(envFakeUpdateFail, "")
	t.Setenv(envFakeServeFail, "")
	t.Setenv(envFakeOwnershipRuntime, "")
	t.Setenv("FABRIK_T3_BIN", "")
	return baseDir, wrapper, argsLog, startLog
}

func writeRuntimeJSON(t *testing.T, baseDir string, payload map[string]any) {
	t.Helper()
	path := filepath.Join(baseDir, "userdata", "server-runtime.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir runtime dir: %v", err)
	}
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal runtime json: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write runtime json: %v", err)
	}
}

func expectedAuthArgs(baseDir string) []string {
	return []string{
		"auth", "session", "issue",
		"--base-dir", baseDir,
		"--label", "fabrik",
		"--subject", "fabrik-host",
		"--ttl", "30d",
		"--json",
	}
}

func runtimePayload(origin string, port int, version string) map[string]any {
	return map[string]any{
		"version":       1,
		"pid":           4242,
		"host":          "127.0.0.1",
		"port":          port,
		"origin":        origin,
		"startedAt":     "2026-12-18T11:30:53.803Z",
		"serverVersion": version,
		"managedPolicy": nil,
		"ownerId":       "test-owner",
	}
}

func newExternalT3Server(t *testing.T, version string, protocol int) (*httptest.Server, string, int) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/t3/environment", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(
			w,
			`{"environmentId":"env-external","serverVersion":%q,"orchestrationProtocolVersion":%d}`,
			version, protocol,
		)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	addr, ok := srv.Listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("unexpected httptest listener address %T", srv.Listener.Addr())
	}
	return srv, srv.URL, addr.Port
}

func freshClosedLoopbackPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for closed port: %v", err)
	}
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		_ = listener.Close()
		t.Fatalf("unexpected listener address %T", listener.Addr())
	}
	_ = listener.Close()
	return addr.Port
}

func supervisorExternal(t *testing.T, sup *Supervisor) bool {
	t.Helper()
	sup.mu.Lock()
	defer sup.mu.Unlock()
	return sup.external
}

func assertExternalServerAlive(t *testing.T, origin string) {
	t.Helper()
	probeCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	info, err := probeEnvironment(probeCtx, origin)
	if err != nil {
		t.Fatalf("external server at %s is no longer reachable: %v", origin, err)
	}
	if info.EnvironmentID != "env-external" {
		t.Fatalf("external server environmentId = %q, want env-external", info.EnvironmentID)
	}
}

func newTestSupervisor(t *testing.T, cfg Config) (*Supervisor, *statusRecorder) {
	t.Helper()
	rec := &statusRecorder{}
	cfg.Emitter = events.Func(rec.record)
	if cfg.StartTimeout <= 0 {
		cfg.StartTimeout = 10 * time.Second
	}
	if cfg.RestartDelay <= 0 {
		cfg.RestartDelay = 30 * time.Millisecond
	}
	sup := New(cfg)
	t.Cleanup(func() { _ = sup.Stop() })
	return sup, rec
}

func TestDiscoverBinaryPrecedenceAndBaseDir(t *testing.T) {
	wantName := "t3"
	if runtime.GOOS == "windows" {
		wantName = "t3.cmd"
	}
	makeFakeDirFile := func(t *testing.T, dir, name string) string {
		t.Helper()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("fake"), 0o755); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
		return path
	}

	t.Run("home t3 fallback and T3CODE_HOME", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		t.Setenv("FABRIK_T3_BIN", "")
		t.Setenv("T3CODE_HOME", "")
		expected := makeFakeDirFile(t, filepath.Join(home, ".t3", "bin"), wantName)
		sup := New(Config{})
		st := sup.Status()
		if st.BinaryPath != expected {
			t.Fatalf("BinaryPath = %q, want %q", st.BinaryPath, expected)
		}
		if st.State != StateStopped {
			t.Fatalf("State = %q, want stopped", st.State)
		}
		if st.PinnedVersion != PinnedT3Version || st.ProtocolVersion != OrchestrationProtocolVersion {
			t.Fatalf("pins = %q/%d, want %q/%d", st.PinnedVersion, st.ProtocolVersion, PinnedT3Version, OrchestrationProtocolVersion)
		}
		if want := filepath.Join(home, ".t3"); st.BaseDir != want {
			t.Fatalf("BaseDir = %q, want %q", st.BaseDir, want)
		}

		customBase := filepath.Join(t.TempDir(), "custom-base")
		t.Setenv("T3CODE_HOME", customBase)
		sup = New(Config{})
		if got := sup.Status().BaseDir; got != customBase {
			t.Fatalf("BaseDir with T3CODE_HOME = %q, want %q", got, customBase)
		}
	})

	t.Run("fabrik tools dir wins over t3 dir", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		t.Setenv("FABRIK_T3_BIN", "")
		t.Setenv("T3CODE_HOME", "")
		makeFakeDirFile(t, filepath.Join(home, ".t3", "bin"), wantName)
		preferred := makeFakeDirFile(t, filepath.Join(home, ".fabrik", "tools", "t3", "bin"), wantName)
		sup := New(Config{})
		if got := sup.Status().BinaryPath; got != preferred {
			t.Fatalf("BinaryPath = %q, want %q", got, preferred)
		}
	})

	t.Run("explicit config and env override", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		t.Setenv("T3CODE_HOME", "")
		homeBin := makeFakeDirFile(t, filepath.Join(home, ".fabrik", "tools", "t3", "bin"), wantName)

		explicitDir := t.TempDir()
		explicit := makeFakeDirFile(t, explicitDir, wantName)
		sup := New(Config{BinaryPath: explicit, BaseDir: filepath.Join(explicitDir, "base")})
		st := sup.Status()
		if st.BinaryPath != explicit {
			t.Fatalf("BinaryPath = %q, want %q", st.BinaryPath, explicit)
		}
		if want := filepath.Join(explicitDir, "base"); st.BaseDir != want {
			t.Fatalf("BaseDir = %q, want %q", st.BaseDir, want)
		}

		envDir := t.TempDir()
		envBin := makeFakeDirFile(t, envDir, wantName)
		t.Setenv("FABRIK_T3_BIN", envBin)
		sup = New(Config{})
		if got := sup.Status().BinaryPath; got != envBin {
			t.Fatalf("BinaryPath with FABRIK_T3_BIN = %q, want %q", got, envBin)
		}

		t.Setenv("FABRIK_T3_BIN", "")
		sup = New(Config{})
		if got := sup.Status().BinaryPath; got != homeBin {
			t.Fatalf("BinaryPath without env = %q, want %q", got, homeBin)
		}
	})

	t.Run("lookpath fallback", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		t.Setenv("FABRIK_T3_BIN", "")
		t.Setenv("T3CODE_HOME", "")
		pathDir := t.TempDir()
		expected := makeFakeDirFile(t, pathDir, wantName)
		t.Setenv("PATH", pathDir)
		sup := New(Config{})
		if got := sup.Status().BinaryPath; got != expected {
			t.Fatalf("BinaryPath = %q, want %q", got, expected)
		}
	})

	t.Run("not installed", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		t.Setenv("FABRIK_T3_BIN", "")
		t.Setenv("T3CODE_HOME", "")
		emptyPath := filepath.Join(t.TempDir(), "empty")
		if err := os.MkdirAll(emptyPath, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", emptyPath)
		sup := New(Config{})
		st := sup.Status()
		if st.State != StateNotInstalled {
			t.Fatalf("State = %q, want not_installed (binaryPath=%q)", st.State, st.BinaryPath)
		}
		if st.LastError == "" {
			t.Fatal("LastError should explain missing binary")
		}
	})

	t.Run("missing explicit path stays not installed", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing-t3")
		sup := New(Config{BinaryPath: missing})
		st := sup.Status()
		if st.State != StateNotInstalled || st.BinaryPath != missing {
			t.Fatalf("status = %+v, want not_installed at %q", st, missing)
		}
	})
}

func TestEnsureRunningStartsAuthenticatesAndIsIdempotent(t *testing.T) {
	baseDir, wrapper, argsLog, startLog := fakeEnvDir(t)
	t.Setenv(envFakeAuthToken, "endpoint-token")
	sup, rec := newTestSupervisor(t, Config{BinaryPath: wrapper, BaseDir: baseDir})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ep, err := sup.EnsureRunning(ctx)
	if err != nil {
		t.Fatalf("EnsureRunning: %v", err)
	}
	st := sup.Status()
	if st.State != StateRunning {
		t.Fatalf("State = %q, want running (lastError=%q)", st.State, st.LastError)
	}
	if st.BinaryPath != wrapper {
		t.Fatalf("BinaryPath = %q, want %q", st.BinaryPath, wrapper)
	}
	if st.Version != fakeDefaultVersion || st.PinnedVersion != PinnedT3Version {
		t.Fatalf("Version/Pinned = %q/%q", st.Version, st.PinnedVersion)
	}
	if st.ProtocolVersion != OrchestrationProtocolVersion {
		t.Fatalf("ProtocolVersion = %d, want %d", st.ProtocolVersion, OrchestrationProtocolVersion)
	}
	if st.BaseDir != baseDir {
		t.Fatalf("BaseDir = %q, want %q", st.BaseDir, baseDir)
	}
	if st.Port <= 0 || st.Origin != fmt.Sprintf("http://127.0.0.1:%d", st.Port) {
		t.Fatalf("Port/Origin = %d/%q", st.Port, st.Origin)
	}
	if st.LastError != "" || st.CrashCount != 0 {
		t.Fatalf("LastError/CrashCount = %q/%d", st.LastError, st.CrashCount)
	}
	wantWS := fmt.Sprintf("ws://127.0.0.1:%d/ws?orchestrationProtocol=2", st.Port)
	if ep.Origin != st.Origin || ep.WSURL != wantWS {
		t.Fatalf("endpoint = %+v, want origin=%q ws=%q", ep, st.Origin, wantWS)
	}
	if ep.Token != "endpoint-token" || ep.EnvironmentID != "env-fake" || ep.ServerVersion != fakeDefaultVersion || ep.ProtocolVersion != 2 {
		t.Fatalf("unexpected endpoint: %+v", ep)
	}

	probeCtx, probeCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer probeCancel()
	info, err := probeEnvironment(probeCtx, ep.Origin)
	if err != nil {
		t.Fatalf("probe running server: %v", err)
	}
	if info.EnvironmentID != "env-fake" || info.OrchestrationProtocolVersion != 2 {
		t.Fatalf("readiness info = %+v", info)
	}

	argLines := readFakeArgLines(t, argsLog)
	if len(argLines) != 2 {
		t.Fatalf("arg lines = %v, want serve then auth", argLines)
	}
	wantServe := []string{
		"serve",
		"--host", "127.0.0.1",
		"--port", strconv.Itoa(st.Port),
		"--base-dir", baseDir,
		"--no-browser",
	}
	if !equalStrings(argLines[0], wantServe) {
		t.Fatalf("serve args = %v, want %v", argLines[0], wantServe)
	}
	wantAuth := []string{
		"auth", "session", "issue",
		"--base-dir", baseDir,
		"--label", "fabrik",
		"--subject", "fabrik-host",
		"--ttl", "30d",
		"--json",
	}
	if !equalStrings(argLines[1], wantAuth) {
		t.Fatalf("auth args = %v, want %v", argLines[1], wantAuth)
	}

	states := rec.states()
	if len(states) < 2 || states[0] != StateStarting || states[len(states)-1] != StateRunning {
		t.Fatalf("emitted states = %v, want starting ... running", states)
	}

	second, err := sup.EnsureRunning(ctx)
	if err != nil {
		t.Fatalf("second EnsureRunning: %v", err)
	}
	if second != ep {
		t.Fatalf("second endpoint = %+v, want %+v", second, ep)
	}
	if count := readFakeStartCount(startLog); count != 1 {
		t.Fatalf("start count = %d, want 1 after idempotent EnsureRunning", count)
	}
	if lines := readFakeArgLines(t, argsLog); len(lines) != 2 {
		t.Fatalf("arg lines after second EnsureRunning = %d, want 2", len(lines))
	}

	if err := sup.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	stopped := sup.Status()
	if stopped.State != StateStopped || stopped.Origin != "" || stopped.Port != 0 {
		t.Fatalf("stopped status = %+v", stopped)
	}
	waitPortClosed(t, st.Port)
	states = rec.states()
	if states[len(states)-1] != StateStopped {
		t.Fatalf("last emitted state = %q, want stopped", states[len(states)-1])
	}
}

func TestEnsureRunningConcurrentSingleStart(t *testing.T) {
	baseDir, wrapper, argsLog, startLog := fakeEnvDir(t)
	sup, _ := newTestSupervisor(t, Config{BinaryPath: wrapper, BaseDir: baseDir})

	const callers = 6
	type result struct {
		ep  Endpoint
		err error
	}
	results := make(chan result, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			ep, err := sup.EnsureRunning(ctx)
			results <- result{ep: ep, err: err}
		}()
	}
	wg.Wait()
	close(results)
	var first Endpoint
	for res := range results {
		if res.err != nil {
			t.Fatalf("EnsureRunning: %v", res.err)
		}
		if first.Origin == "" {
			first = res.ep
		} else if res.ep != first {
			t.Fatalf("endpoint mismatch: %+v vs %+v", res.ep, first)
		}
	}
	if count := readFakeStartCount(startLog); count != 1 {
		t.Fatalf("start count = %d, want 1 for concurrent EnsureRunning", count)
	}
	if lines := readFakeArgLines(t, argsLog); len(lines) != 2 {
		t.Fatalf("arg lines = %d, want 2 (one serve, one auth)", len(lines))
	}
}

func TestRestartStartsFreshServer(t *testing.T) {
	baseDir, wrapper, _, startLog := fakeEnvDir(t)
	sup, _ := newTestSupervisor(t, Config{BinaryPath: wrapper, BaseDir: baseDir})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	first, err := sup.EnsureRunning(ctx)
	if err != nil {
		t.Fatalf("EnsureRunning: %v", err)
	}
	firstPort := sup.Status().Port

	if err := sup.Restart(ctx); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	st := sup.Status()
	if st.State != StateRunning {
		t.Fatalf("State after Restart = %q, want running (lastError=%q)", st.State, st.LastError)
	}
	if count := readFakeStartCount(startLog); count != 2 {
		t.Fatalf("start count after Restart = %d, want 2", count)
	}
	second, err := sup.EnsureRunning(ctx)
	if err != nil {
		t.Fatalf("EnsureRunning after Restart: %v", err)
	}
	if second.WSURL == first.WSURL && st.Port == firstPort && st.Origin == first.Origin {
		// Reusing the same port is allowed if the OS immediately hands it back.
		t.Logf("restart reused origin %s", second.Origin)
	}
	if second.EnvironmentID != "env-fake" || second.Token != fakeDefaultToken {
		t.Fatalf("endpoint after Restart = %+v", second)
	}
	if firstPort != st.Port {
		waitPortClosed(t, firstPort)
	}

	if err := sup.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if err := sup.Stop(); err != nil {
		t.Fatalf("second Stop: %v", err)
	}
	if got := sup.Status().State; got != StateStopped {
		t.Fatalf("State after Stop = %q, want stopped", got)
	}
	waitPortClosed(t, st.Port)
}

func TestCrashCircuitBreakerAndExplicitRestart(t *testing.T) {
	baseDir, wrapper, _, startLog := fakeEnvDir(t)
	crashFile := filepath.Join(baseDir, envFakeCrashNow)
	if err := os.WriteFile(crashFile, []byte("crash"), 0o644); err != nil {
		t.Fatal(err)
	}
	sup, rec := newTestSupervisor(t, Config{BinaryPath: wrapper, BaseDir: baseDir})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := sup.EnsureRunning(ctx); err != nil {
		t.Fatalf("initial EnsureRunning: %v", err)
	}

	final := waitStatus(t, sup, 20*time.Second, func(st EngineStatus) bool {
		return st.State == StateError && st.CrashCount == crashThreshold
	}, "circuit breaker after 3 crashes")
	if !strings.Contains(final.LastError, "auto-restart disabled") || !strings.Contains(final.LastError, "Restart()") {
		t.Fatalf("breaker LastError = %q", final.LastError)
	}
	if count := readFakeStartCount(startLog); count != crashThreshold {
		t.Fatalf("start count = %d, want %d", count, crashThreshold)
	}
	time.Sleep(350 * time.Millisecond)
	if count := readFakeStartCount(startLog); count != crashThreshold {
		t.Fatalf("start count after breaker wait = %d, want %d (auto-restart must stop)", count, crashThreshold)
	}
	if _, err := sup.EnsureRunning(ctx); !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("EnsureRunning while breaker open = %v, want ErrCircuitOpen", err)
	}
	if count := readFakeStartCount(startLog); count != crashThreshold {
		t.Fatalf("EnsureRunning while breaker open started a process (count=%d)", count)
	}

	sawCrashStates := map[int]bool{}
	for _, st := range rec.snapshot() {
		if st.State == StateError && st.CrashCount > 0 {
			sawCrashStates[st.CrashCount] = true
		}
	}
	for n := 1; n <= crashThreshold; n++ {
		if !sawCrashStates[n] {
			t.Fatalf("missing emitted crash state for CrashCount=%d; states=%v", n, rec.states())
		}
	}

	if err := os.Remove(crashFile); err != nil {
		t.Fatal(err)
	}
	if err := sup.Restart(ctx); err != nil {
		t.Fatalf("Restart after breaker: %v", err)
	}
	st := sup.Status()
	if st.State != StateRunning || st.CrashCount != 0 || st.LastError != "" {
		t.Fatalf("status after Restart = %+v, want running with reset crash state", st)
	}
	if count := readFakeStartCount(startLog); count != crashThreshold+1 {
		t.Fatalf("start count after Restart = %d, want %d", count, crashThreshold+1)
	}
	time.Sleep(450 * time.Millisecond)
	if got := sup.Status(); got.State != StateRunning {
		t.Fatalf("server did not stay running after Restart: %+v", got)
	}
	if count := readFakeStartCount(startLog); count != crashThreshold+1 {
		t.Fatalf("unexpected restart after breaker reset (count=%d)", count)
	}
}

func TestStopKillsChildProcessTree(t *testing.T) {
	baseDir, wrapper, _, _ := fakeEnvDir(t)
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	t.Setenv(envFakeChildPID, pidFile)
	sup, _ := newTestSupervisor(t, Config{BinaryPath: wrapper, BaseDir: baseDir})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := sup.EnsureRunning(ctx); err != nil {
		t.Fatalf("EnsureRunning: %v", err)
	}
	port := sup.Status().Port

	var childPID int
	waitFor(t, 5*time.Second, func() bool {
		data, err := os.ReadFile(pidFile)
		if err != nil {
			return false
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil || pid <= 0 {
			return false
		}
		childPID = pid
		return true
	}, "fake child pid file")
	if !processAlive(childPID) {
		t.Fatalf("fake child process %d is not alive before Stop", childPID)
	}

	if err := sup.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	waitPortClosed(t, port)
	waitFor(t, 5*time.Second, func() bool { return !processAlive(childPID) }, "fake child process tree terminated")
	if sup.Status().State != StateStopped {
		t.Fatalf("State = %q, want stopped", sup.Status().State)
	}
}

func TestStartupFailures(t *testing.T) {
	t.Run("protocol mismatch", func(t *testing.T) {
		baseDir, wrapper, _, startLog := fakeEnvDir(t)
		t.Setenv(envFakeProtocol, "3")
		sup, rec := newTestSupervisor(t, Config{BinaryPath: wrapper, BaseDir: baseDir})
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, err := sup.EnsureRunning(ctx)
		if !errors.Is(err, ErrUnsupportedProtocol) {
			t.Fatalf("EnsureRunning error = %v, want ErrUnsupportedProtocol", err)
		}
		st := sup.Status()
		if st.State != StateError || st.CrashCount != 0 || !strings.Contains(st.LastError, "protocol") {
			t.Fatalf("status = %+v, want error mentioning protocol", st)
		}
		if count := readFakeStartCount(startLog); count != 1 {
			t.Fatalf("start count = %d, want 1", count)
		}
		time.Sleep(250 * time.Millisecond)
		if count := readFakeStartCount(startLog); count != 1 {
			t.Fatalf("startup failure triggered auto-restart (count=%d)", count)
		}
		if got := rec.states(); len(got) == 0 || got[len(got)-1] != StateError {
			t.Fatalf("emitted states = %v, want trailing error", got)
		}
	})

	t.Run("missing binary", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing-t3")
		sup, rec := newTestSupervisor(t, Config{BinaryPath: missing, BaseDir: t.TempDir()})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := sup.EnsureRunning(ctx)
		if !errors.Is(err, ErrNotInstalled) {
			t.Fatalf("EnsureRunning error = %v, want ErrNotInstalled", err)
		}
		st := sup.Status()
		if st.State != StateNotInstalled || !strings.Contains(st.LastError, "t3 binary not found") {
			t.Fatalf("status = %+v, want not_installed", st)
		}
		states := rec.states()
		if len(states) == 0 || states[len(states)-1] != StateNotInstalled {
			t.Fatalf("emitted states = %v, want trailing not_installed", states)
		}
	})

	t.Run("serve exits during startup", func(t *testing.T) {
		baseDir, wrapper, _, startLog := fakeEnvDir(t)
		t.Setenv(envFakeServeFail, "1")
		sup, _ := newTestSupervisor(t, Config{BinaryPath: wrapper, BaseDir: baseDir})
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, err := sup.EnsureRunning(ctx)
		if err == nil || !strings.Contains(err.Error(), "exited during startup") {
			t.Fatalf("EnsureRunning error = %v, want startup exit", err)
		}
		st := sup.Status()
		if st.State != StateError || st.CrashCount != 0 || st.LastError == "" {
			t.Fatalf("status = %+v, want error with no crash count", st)
		}
		if count := readFakeStartCount(startLog); count != 1 {
			t.Fatalf("start count = %d, want 1", count)
		}
		time.Sleep(250 * time.Millisecond)
		if count := readFakeStartCount(startLog); count != 1 {
			t.Fatalf("startup process exit triggered auto-restart (count=%d)", count)
		}
	})
}

func TestInstallOrUpdate(t *testing.T) {
	t.Run("updated existing binary", func(t *testing.T) {
		baseDir, wrapper, argsLog, _ := fakeEnvDir(t)
		sup, _ := newTestSupervisor(t, Config{BinaryPath: wrapper, BaseDir: baseDir})
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		result, err := sup.InstallOrUpdate(ctx)
		if err != nil {
			t.Fatalf("InstallOrUpdate: %v", err)
		}
		if !result.Installed || !result.Updated || result.BinaryPath != wrapper || result.Version != fakeDefaultVersion {
			t.Fatalf("result = %+v", result)
		}
		if !strings.Contains(result.Output, "updated") {
			t.Fatalf("result output = %q, want update output", result.Output)
		}
		st := sup.Status()
		if st.Version != fakeDefaultVersion || st.LastError != "" || st.BinaryPath != wrapper {
			t.Fatalf("status = %+v", st)
		}
		lines := readFakeArgLines(t, argsLog)
		if len(lines) != 2 || !equalStrings(lines[0], []string{"update", "--yes"}) || !equalStrings(lines[1], []string{"--version"}) {
			t.Fatalf("arg lines = %v, want update then version", lines)
		}

		t.Setenv(envFakeUpdateFail, "1")
		failed, err := sup.InstallOrUpdate(ctx)
		if err == nil || !strings.Contains(err.Error(), "update t3") {
			t.Fatalf("failing InstallOrUpdate error = %v", err)
		}
		if failed.Updated || failed.Installed {
			t.Fatalf("failing result = %+v, want not updated", failed)
		}
		if !strings.Contains(failed.Output, "update failed") {
			t.Fatalf("failing output = %q", failed.Output)
		}
		if sup.Status().LastError == "" {
			t.Fatal("LastError should be set after failed update")
		}
	})

	t.Run("installs missing binary via script runner", func(t *testing.T) {
		baseDir, _, _, _ := fakeEnvDir(t)
		wrapper := writeFakeWrapper(t)
		targetExt := ""
		if runtime.GOOS == "windows" {
			targetExt = ".cmd"
		}
		target := filepath.Join(t.TempDir(), "t3"+targetExt)
		sup, _ := newTestSupervisor(t, Config{BinaryPath: target, BaseDir: baseDir})
		if sup.Status().State != StateNotInstalled {
			t.Fatalf("initial state = %q, want not_installed", sup.Status().State)
		}

		originalRunner := installScriptRunner
		defer func() { installScriptRunner = originalRunner }()
		var gotTimeout time.Duration
		installScriptRunner = func(ctx context.Context, timeout time.Duration) ([]byte, error) {
			gotTimeout = timeout
			data, err := os.ReadFile(wrapper)
			if err != nil {
				return nil, err
			}
			if err := os.WriteFile(target, data, 0o755); err != nil {
				return nil, err
			}
			return []byte("installed fake t3"), nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		result, err := sup.InstallOrUpdate(ctx)
		if err != nil {
			t.Fatalf("InstallOrUpdate: %v", err)
		}
		if gotTimeout <= 0 {
			t.Fatalf("installer timeout = %v, want positive", gotTimeout)
		}
		if !result.Installed || result.Updated || result.BinaryPath != target || result.Version != fakeDefaultVersion {
			t.Fatalf("result = %+v", result)
		}
		if !strings.Contains(result.Output, "installed fake t3") {
			t.Fatalf("result output = %q", result.Output)
		}
		st := sup.Status()
		if st.State != StateStopped || st.BinaryPath != target || st.Version != fakeDefaultVersion || st.LastError != "" {
			t.Fatalf("status after install = %+v", st)
		}
	})

	t.Run("installer without binary reports missing binary", func(t *testing.T) {
		baseDir, _, _, _ := fakeEnvDir(t)
		target := filepath.Join(t.TempDir(), "nowhere-t3")
		sup, _ := newTestSupervisor(t, Config{BinaryPath: target, BaseDir: baseDir})
		originalRunner := installScriptRunner
		defer func() { installScriptRunner = originalRunner }()
		installScriptRunner = func(ctx context.Context, timeout time.Duration) ([]byte, error) {
			return []byte("script done"), nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		result, err := sup.InstallOrUpdate(ctx)
		if err == nil || !strings.Contains(err.Error(), "was not found") {
			t.Fatalf("InstallOrUpdate error = %v, want missing binary", err)
		}
		if result.Installed || result.Updated {
			t.Fatalf("result = %+v, want not installed", result)
		}
		st := sup.Status()
		if st.State != StateNotInstalled || st.LastError == "" {
			t.Fatalf("status = %+v, want not_installed with error", st)
		}
	})
}

func TestSupervisorAdoptsRunningExternalServer(t *testing.T) {
	baseDir, wrapper, argsLog, startLog := fakeEnvDir(t)
	t.Setenv(envFakeAuthToken, "adopted-token")
	const externalVersion = "0.1.99"
	_, origin, port := newExternalT3Server(t, externalVersion, OrchestrationProtocolVersion)
	writeRuntimeJSON(t, baseDir, runtimePayload(origin, port, externalVersion))

	sup, rec := newTestSupervisor(t, Config{BinaryPath: wrapper, BaseDir: baseDir})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	ep, err := sup.EnsureRunning(ctx)
	if err != nil {
		t.Fatalf("EnsureRunning: %v", err)
	}
	st := sup.Status()
	if st.State != StateRunning {
		t.Fatalf("State = %q, want running (lastError=%q)", st.State, st.LastError)
	}
	if st.Port != port || st.Origin != origin || st.Version != externalVersion {
		t.Fatalf("status port/origin/version = %d/%q/%q, want %d/%q/%q", st.Port, st.Origin, st.Version, port, origin, externalVersion)
	}
	if st.LastError != "" || st.CrashCount != 0 {
		t.Fatalf("LastError/CrashCount = %q/%d", st.LastError, st.CrashCount)
	}
	wantWS := fmt.Sprintf("ws://127.0.0.1:%d/ws?orchestrationProtocol=%d", port, OrchestrationProtocolVersion)
	if ep.Origin != origin || ep.WSURL != wantWS {
		t.Fatalf("endpoint origin/ws = %q/%q, want %q/%q", ep.Origin, ep.WSURL, origin, wantWS)
	}
	if ep.Token != "adopted-token" || ep.EnvironmentID != "env-external" || ep.ServerVersion != externalVersion || ep.ProtocolVersion != OrchestrationProtocolVersion {
		t.Fatalf("unexpected endpoint: %+v", ep)
	}
	if !supervisorExternal(t, sup) {
		t.Fatal("supervisor should mark adopted server as external")
	}
	if count := readFakeStartCount(startLog); count != 0 {
		t.Fatalf("start count = %d, want 0 (must not spawn t3 serve)", count)
	}
	argLines := readFakeArgLines(t, argsLog)
	if len(argLines) != 1 {
		t.Fatalf("arg lines = %v, want only auth session issue", argLines)
	}
	if !equalStrings(argLines[0], expectedAuthArgs(baseDir)) {
		t.Fatalf("auth args = %v, want %v", argLines[0], expectedAuthArgs(baseDir))
	}

	if err := sup.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	stopped := sup.Status()
	if stopped.State != StateStopped || stopped.Origin != "" || stopped.Port != 0 {
		t.Fatalf("stopped status = %+v", stopped)
	}
	if supervisorExternal(t, sup) {
		t.Fatal("Stop should clear external attachment")
	}
	assertExternalServerAlive(t, origin)
	states := rec.states()
	foundRunning := false
	for _, state := range states {
		if state == StateRunning {
			foundRunning = true
		}
	}
	if !foundRunning || states[len(states)-1] != StateStopped {
		t.Fatalf("emitted states = %v, want running then trailing stopped", states)
	}
}

func TestSupervisorIgnoresStaleRuntimeJSONAndSpawns(t *testing.T) {
	baseDir, wrapper, _, startLog := fakeEnvDir(t)
	closedPort := freshClosedLoopbackPort(t)
	writeRuntimeJSON(t, baseDir, runtimePayload(fmt.Sprintf("http://127.0.0.1:%d", closedPort), closedPort, fakeDefaultVersion))

	sup, _ := newTestSupervisor(t, Config{BinaryPath: wrapper, BaseDir: baseDir})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	ep, err := sup.EnsureRunning(ctx)
	if err != nil {
		t.Fatalf("EnsureRunning: %v", err)
	}
	st := sup.Status()
	if st.State != StateRunning {
		t.Fatalf("State = %q, want running (lastError=%q)", st.State, st.LastError)
	}
	if ep.EnvironmentID != "env-fake" {
		t.Fatalf("EnvironmentID = %q, want env-fake from spawned server", ep.EnvironmentID)
	}
	if supervisorExternal(t, sup) {
		t.Fatal("supervisor must not attach to a stale runtime file")
	}
	if count := readFakeStartCount(startLog); count != 1 {
		t.Fatalf("start count = %d, want 1 (own t3 serve)", count)
	}
	if st.CrashCount != 0 || st.LastError != "" {
		t.Fatalf("status after spawn = %+v", st)
	}
}

func TestSupervisorRejectsNonLoopbackRuntimeOrigin(t *testing.T) {
	baseDir, wrapper, argsLog, startLog := fakeEnvDir(t)
	sup, _ := newTestSupervisor(t, Config{BinaryPath: wrapper, BaseDir: baseDir})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	badOrigins := []string{
		"http://evil.example:3773",
		"https://10.1.2.3:3773",
		"ftp://127.0.0.1:3773",
	}
	for _, badOrigin := range badOrigins {
		writeRuntimeJSON(t, baseDir, runtimePayload(badOrigin, 3773, fakeDefaultVersion))
		if _, _, _, err := sup.tryAdoptRunningServer(ctx, wrapper, baseDir); err == nil {
			t.Fatalf("tryAdoptRunningServer accepted non-loopback origin %q", badOrigin)
		}
	}
	if lines := readFakeArgLines(t, argsLog); len(lines) != 0 {
		t.Fatalf("rejected origins invoked t3 commands: %v", lines)
	}

	writeRuntimeJSON(t, baseDir, runtimePayload("http://evil.example:3773", 3773, fakeDefaultVersion))
	ep, err := sup.EnsureRunning(ctx)
	if err != nil {
		t.Fatalf("EnsureRunning: %v", err)
	}
	if strings.Contains(ep.Origin, "evil.example") {
		t.Fatalf("endpoint adopted non-loopback origin %q", ep.Origin)
	}
	if ep.EnvironmentID != "env-fake" {
		t.Fatalf("EnvironmentID = %q, want env-fake from spawned server", ep.EnvironmentID)
	}
	if count := readFakeStartCount(startLog); count != 1 {
		t.Fatalf("start count = %d, want 1 after rejecting non-loopback origin", count)
	}
}

func TestSupervisorAdoptsOnExit78OwnershipRace(t *testing.T) {
	baseDir, wrapper, argsLog, startLog := fakeEnvDir(t)
	t.Setenv(envFakeAuthToken, "race-token")
	const externalVersion = "0.1.17"
	_, origin, port := newExternalT3Server(t, externalVersion, OrchestrationProtocolVersion)
	template := filepath.Join(t.TempDir(), "runtime-template.json")
	data, err := json.Marshal(runtimePayload(origin, port, externalVersion))
	if err != nil {
		t.Fatalf("marshal runtime template: %v", err)
	}
	if err := os.WriteFile(template, data, 0o644); err != nil {
		t.Fatalf("write runtime template: %v", err)
	}
	t.Setenv(envFakeOwnershipRuntime, template)

	sup, _ := newTestSupervisor(t, Config{BinaryPath: wrapper, BaseDir: baseDir})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	ep, err := sup.EnsureRunning(ctx)
	if err != nil {
		t.Fatalf("EnsureRunning: %v", err)
	}
	st := sup.Status()
	if st.State != StateRunning {
		t.Fatalf("State = %q, want running (lastError=%q)", st.State, st.LastError)
	}
	if st.CrashCount != 0 || st.LastError != "" {
		t.Fatalf("ownership race must not count as a crash: %+v", st)
	}
	if st.Origin != origin || st.Port != port || st.Version != externalVersion {
		t.Fatalf("status port/origin/version = %d/%q/%q, want %d/%q/%q", st.Port, st.Origin, st.Version, port, origin, externalVersion)
	}
	if ep.Token != "race-token" || ep.Origin != origin || ep.EnvironmentID != "env-external" {
		t.Fatalf("unexpected endpoint after adoption: %+v", ep)
	}
	if !supervisorExternal(t, sup) {
		t.Fatal("supervisor should mark raced server as external")
	}
	if count := readFakeStartCount(startLog); count != 1 {
		t.Fatalf("start count = %d, want 1 spawn attempt before adopting", count)
	}
	argLines := readFakeArgLines(t, argsLog)
	if len(argLines) != 2 || len(argLines[0]) == 0 || argLines[0][0] != "serve" || !equalStrings(argLines[1], expectedAuthArgs(baseDir)) {
		t.Fatalf("arg lines = %v, want serve then auth", argLines)
	}
	time.Sleep(250 * time.Millisecond)
	final := sup.Status()
	if final.State != StateRunning || final.CrashCount != 0 {
		t.Fatalf("status after ownership race settled = %+v, want running without crash", final)
	}
	if count := readFakeStartCount(startLog); count != 1 {
		t.Fatalf("start count after settle = %d, want 1 (no auto-restart)", count)
	}
}

func TestSupervisorRecoversWhenAdoptedServerStops(t *testing.T) {
	baseDir, wrapper, _, startLog := fakeEnvDir(t)
	const externalVersion = "0.1.98"
	srv, origin, port := newExternalT3Server(t, externalVersion, OrchestrationProtocolVersion)
	writeRuntimeJSON(t, baseDir, runtimePayload(origin, port, externalVersion))

	sup, _ := newTestSupervisor(t, Config{BinaryPath: wrapper, BaseDir: baseDir})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ep, err := sup.EnsureRunning(ctx)
	if err != nil {
		t.Fatalf("initial EnsureRunning: %v", err)
	}
	if ep.Origin != origin || ep.EnvironmentID != "env-external" {
		t.Fatalf("initial endpoint = %+v, want adopted external server %q", ep, origin)
	}
	if count := readFakeStartCount(startLog); count != 0 {
		t.Fatalf("start count after adoption = %d, want 0", count)
	}

	srv.Close()

	ep2, err := sup.EnsureRunning(ctx)
	if err != nil {
		t.Fatalf("EnsureRunning after external stop: %v", err)
	}
	st := sup.Status()
	if st.State != StateRunning {
		t.Fatalf("State = %q, want running (lastError=%q)", st.State, st.LastError)
	}
	if ep2.EnvironmentID != "env-fake" {
		t.Fatalf("EnvironmentID after external stop = %q, want env-fake from spawned server", ep2.EnvironmentID)
	}
	if st.Origin != ep2.Origin || !strings.HasPrefix(st.Origin, "http://127.0.0.1:") {
		t.Fatalf("status origin = %q, endpoint origin = %q, want loopback spawned server", st.Origin, ep2.Origin)
	}
	if supervisorExternal(t, sup) {
		t.Fatal("supervisor must not stay marked external after spawning replacement")
	}
	if st.CrashCount != 0 || st.LastError != "" {
		t.Fatalf("status after recovery = %+v", st)
	}
	if count := readFakeStartCount(startLog); count != 1 {
		t.Fatalf("start count after recovery = %d, want 1", count)
	}
}

func TestSupervisorRestartExternalReattachesOrSpawns(t *testing.T) {
	baseDir, wrapper, argsLog, startLog := fakeEnvDir(t)
	const externalVersion = "0.1.97"
	srv, origin, port := newExternalT3Server(t, externalVersion, OrchestrationProtocolVersion)
	writeRuntimeJSON(t, baseDir, runtimePayload(origin, port, externalVersion))

	sup, _ := newTestSupervisor(t, Config{BinaryPath: wrapper, BaseDir: baseDir})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := sup.EnsureRunning(ctx); err != nil {
		t.Fatalf("initial EnsureRunning: %v", err)
	}

	if err := sup.Restart(ctx); err != nil {
		t.Fatalf("Restart external: %v", err)
	}
	st := sup.Status()
	if st.State != StateRunning || st.Origin != origin || st.Port != port || !supervisorExternal(t, sup) {
		t.Fatalf("status after external Restart = %+v, external=%v", st, supervisorExternal(t, sup))
	}
	assertExternalServerAlive(t, origin)
	if count := readFakeStartCount(startLog); count != 0 {
		t.Fatalf("start count after external Restart = %d, want 0", count)
	}
	lines := readFakeArgLines(t, argsLog)
	if len(lines) != 2 {
		t.Fatalf("arg lines after external Restart = %v, want two auth commands", lines)
	}
	for _, line := range lines {
		if !equalStrings(line, expectedAuthArgs(baseDir)) {
			t.Fatalf("auth args = %v, want %v", line, expectedAuthArgs(baseDir))
		}
	}

	srv.Close()
	if err := sup.Restart(ctx); err != nil {
		t.Fatalf("Restart after external stop: %v", err)
	}
	st = sup.Status()
	if st.State != StateRunning || st.CrashCount != 0 || st.LastError != "" {
		t.Fatalf("status after spawning Restart = %+v", st)
	}
	if supervisorExternal(t, sup) {
		t.Fatal("supervisor should spawn a supervised server when external is gone")
	}
	if count := readFakeStartCount(startLog); count != 1 {
		t.Fatalf("start count after spawning Restart = %d, want 1", count)
	}
	ep, err := sup.EnsureRunning(ctx)
	if err != nil {
		t.Fatalf("EnsureRunning after Restart: %v", err)
	}
	if ep.EnvironmentID != "env-fake" {
		t.Fatalf("EnvironmentID after Restart = %q, want env-fake", ep.EnvironmentID)
	}
}

func TestSupervisorAttachedAndUpdateConfig(t *testing.T) {
	baseDir1, wrapper1, _, _ := fakeEnvDir(t)
	baseDir2 := filepath.Join(t.TempDir(), "t3-home-2")
	wrapper2 := writeFakeWrapper(t)

	// 1. Managed server reports Attached == false.
	sup, rec := newTestSupervisor(t, Config{BinaryPath: wrapper1, BaseDir: baseDir1})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := sup.EnsureRunning(ctx); err != nil {
		t.Fatalf("EnsureRunning managed: %v", err)
	}
	st := sup.Status()
	if st.State != StateRunning || st.Attached {
		t.Fatalf("managed status = %+v, want running with Attached=false", st)
	}

	// 2. UpdateConfig to new baseDir containing an external running server adopts it with Attached == true.
	const externalVersion = "0.1.99"
	srv, origin, port := newExternalT3Server(t, externalVersion, OrchestrationProtocolVersion)
	writeRuntimeJSON(t, baseDir2, runtimePayload(origin, port, externalVersion))

	if err := sup.UpdateConfig(ctx, baseDir2, wrapper2); err != nil {
		t.Fatalf("UpdateConfig external: %v", err)
	}
	st = sup.Status()
	if st.State != StateRunning || !st.Attached {
		t.Fatalf("adopted status = %+v, want running with Attached=true", st)
	}
	if st.BaseDir != baseDir2 || st.BinaryPath != wrapper2 || st.Origin != origin || st.Port != port {
		t.Fatalf("unexpected status after UpdateConfig: %+v", st)
	}
	assertExternalServerAlive(t, origin)

	// 3. UpdateConfig to a managed directory clears Attached and spawns a managed server.
	srv.Close()
	baseDir3 := filepath.Join(t.TempDir(), "t3-home-3")
	if err := sup.UpdateConfig(ctx, baseDir3, wrapper2); err != nil {
		t.Fatalf("UpdateConfig managed: %v", err)
	}
	st = sup.Status()
	if st.State != StateRunning || st.Attached || st.BaseDir != baseDir3 {
		t.Fatalf("managed status after UpdateConfig = %+v, want running Attached=false BaseDir=%s", st, baseDir3)
	}

	// 4. UpdateConfig with a missing binary returns an error and emits StateNotInstalled.
	missingBin := filepath.Join(t.TempDir(), "does-not-exist")
	t.Setenv("FABRIK_T3_BIN", "")
	if err := sup.UpdateConfig(ctx, baseDir3, missingBin); err == nil {
		t.Fatal("expected error when UpdateConfig uses missing binary")
	}
	st = sup.Status()
	if st.State != StateNotInstalled || st.Attached {
		t.Fatalf("status after missing binary UpdateConfig = %+v, want not_installed Attached=false", st)
	}
	snaps := rec.snapshot()
	if len(snaps) == 0 || snaps[len(snaps)-1].State != StateNotInstalled {
		t.Fatalf("expected emitted status to end with StateNotInstalled, got %+v", snaps)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
