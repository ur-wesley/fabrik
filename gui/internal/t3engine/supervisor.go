package t3engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/events"
)

// EngineState is the lifecycle state reported by Supervisor.Status().
type EngineState string

const (
	StateStopped      EngineState = "stopped"
	StateStarting     EngineState = "starting"
	StateRunning      EngineState = "running"
	StateNotInstalled EngineState = "not_installed"
	StateError        EngineState = "error"
)

// Sentinel errors returned by the supervisor.
var (
	ErrNotInstalled        = errors.New("t3 binary not found")
	ErrCircuitOpen         = errors.New("t3 auto-restart disabled after repeated crashes; call Restart")
	ErrUnsupportedProtocol = errors.New("unsupported t3 orchestration protocol")
)

const (
	defaultStartTimeout   = 20 * time.Second
	defaultInstallTimeout = 3 * time.Minute
	defaultRestartDelay   = 750 * time.Millisecond
	crashWindow           = 2 * time.Minute
	crashThreshold        = 3
	readinessPollInterval = 150 * time.Millisecond
	readinessProbeTimeout = 1 * time.Second
	authCommandTimeout    = 15 * time.Second
	versionCommandTimeout = 10 * time.Second
	updateCommandTimeout  = 3 * time.Minute
	stopWaitTimeout       = 5 * time.Second
	stopForceWaitTimeout  = 2 * time.Second
	captureOutputLimit    = 256 << 10
	serveLogTailLimit     = 8 << 10
	t3AuthSessionTTL      = "30d"
	t3AuthSessionLabel    = "fabrik"
	t3AuthSessionSubject  = "fabrik-host"
	t3EnvironmentPath     = "/.well-known/t3/environment"
	t3WebSocketPath       = "/ws"

	adoptProbeTimeout          = 2 * time.Second
	externalHealthProbeTimeout = 2 * time.Second
	ownershipAdoptPollWindow   = 250 * time.Millisecond
	ownershipAdoptPollInterval = 25 * time.Millisecond
)

// EngineStatus is the snapshot returned by Supervisor.Status().
type EngineStatus struct {
	State           EngineState `json:"state"`
	BinaryPath      string      `json:"binaryPath,omitempty"`
	Version         string      `json:"version,omitempty"`
	PinnedVersion   string      `json:"pinnedVersion"`
	ProtocolVersion int         `json:"protocolVersion"`
	BaseDir         string      `json:"baseDir,omitempty"`
	Port            int         `json:"port,omitempty"`
	Origin          string      `json:"origin,omitempty"`
	Attached        bool        `json:"attached"`
	LastError       string      `json:"lastError,omitempty"`
	CrashCount      int         `json:"crashCount"`
}

// Endpoint contains everything needed to talk to the running t3 server.
type Endpoint struct {
	Origin          string `json:"origin"`
	WSURL           string `json:"wsUrl"`
	Token           string `json:"token"`
	EnvironmentID   string `json:"environmentId"`
	ServerVersion   string `json:"serverVersion"`
	ProtocolVersion int    `json:"protocolVersion"`
}

// InstallResult reports the outcome of InstallOrUpdate.
type InstallResult struct {
	Installed  bool   `json:"installed"`
	Updated    bool   `json:"updated"`
	BinaryPath string `json:"binaryPath,omitempty"`
	Version    string `json:"version,omitempty"`
	Output     string `json:"output,omitempty"`
}

// Config configures a Supervisor.
type Config struct {
	BinaryPath     string
	BaseDir        string
	Port           int
	Emitter        events.Emitter
	StartTimeout   time.Duration
	RestartDelay   time.Duration
	InstallTimeout time.Duration
}

type startCall struct {
	done chan struct{}
	ep   Endpoint
	err  error
}

type processHandle struct {
	cmd         *exec.Cmd
	tree        *processTree
	done        chan struct{}
	waitErr     error
	tail        *tailBuffer
	gen         uint64
	established bool // guarded by Supervisor.mu
}

// Supervisor owns discovery, lifecycle and health of the local t3code server.
type Supervisor struct {
	cfg     Config
	emitter events.Emitter

	mu           sync.Mutex
	status       EngineStatus
	endpoint     Endpoint
	proc         *processHandle
	external     bool // attached to an already-running t3 serve we did not spawn
	startCall    *startCall
	startCancel  context.CancelFunc
	gen          uint64
	crashTimes   []time.Time
	breakerOpen  bool
	restartTimer *time.Timer
}

// New creates a Supervisor. No process is launched until EnsureRunning or
// Restart is called.
func New(cfg Config) *Supervisor {
	if cfg.Emitter == nil {
		cfg.Emitter = events.Nop()
	}
	s := &Supervisor{cfg: cfg, emitter: cfg.Emitter}
	baseDir, _ := resolveBaseDir(cfg.BaseDir)
	s.status = EngineStatus{
		State:           StateStopped,
		PinnedVersion:   PinnedT3Version,
		ProtocolVersion: OrchestrationProtocolVersion,
		BaseDir:         baseDir,
	}
	bin := discoverBinary(cfg.BinaryPath)
	s.status.BinaryPath = bin
	if bin == "" || !binaryUsable(bin) {
		s.status.State = StateNotInstalled
		s.status.LastError = ErrNotInstalled.Error()
	}
	return s
}

// Status returns a concurrency-safe snapshot of the engine status.
func (s *Supervisor) Status() EngineStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *Supervisor) emit(st EngineStatus) {
	if s.emitter != nil {
		s.emitter.Emit(EventEngineStatus, st)
	}
}

func (s *Supervisor) startTimeout() time.Duration {
	s.mu.Lock()
	d := s.cfg.StartTimeout
	s.mu.Unlock()
	if d > 0 {
		return d
	}
	return defaultStartTimeout
}

func (s *Supervisor) installTimeout() time.Duration {
	s.mu.Lock()
	d := s.cfg.InstallTimeout
	s.mu.Unlock()
	if d > 0 {
		return d
	}
	return defaultInstallTimeout
}

func (s *Supervisor) configSnapshot() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

// EnsureRunning makes sure t3 serve is running and returns its endpoint. It is
// idempotent and safe for concurrent callers; concurrent starts share one
// attempt.
func (s *Supervisor) EnsureRunning(ctx context.Context) (Endpoint, error) {
	return s.ensureRunning(ctx, 0)
}

func (s *Supervisor) ensureRunning(ctx context.Context, expectedGen uint64) (Endpoint, error) {
	if err := ctx.Err(); err != nil {
		return Endpoint{}, err
	}
	s.mu.Lock()
	for {
		if expectedGen != 0 && s.gen != expectedGen {
			s.mu.Unlock()
			return Endpoint{}, context.Canceled
		}
		if s.status.State != StateRunning || !s.external {
			break
		}
		gen := s.gen
		origin := s.status.Origin
		ep := s.endpoint
		s.mu.Unlock()
		alive := s.externalServerAlive(ctx, origin)
		s.mu.Lock()
		if (expectedGen != 0 && s.gen != expectedGen) || s.gen != gen {
			s.mu.Unlock()
			return Endpoint{}, context.Canceled
		}
		if err := ctx.Err(); err != nil {
			s.mu.Unlock()
			return Endpoint{}, err
		}
		if alive {
			if s.status.State == StateRunning && s.external && s.status.Origin == origin {
				s.mu.Unlock()
				return ep, nil
			}
			continue
		}
		if s.status.State == StateRunning && s.external && s.status.Origin == origin {
			s.external = false
			s.endpoint = Endpoint{}
			s.status.State = StateStopped
			s.status.Attached = false
			s.status.Origin = ""
			s.status.Port = 0
			st := s.status
			s.mu.Unlock()
			s.emit(st)
			s.mu.Lock()
			continue
		}
	}
	if s.status.State == StateRunning && s.proc != nil {
		select {
		case <-s.proc.done:
		default:
			ep := s.endpoint
			s.mu.Unlock()
			return ep, nil
		}
	}
	if s.breakerOpen {
		s.mu.Unlock()
		return Endpoint{}, fmt.Errorf("%w: call Restart()", ErrCircuitOpen)
	}
	if call := s.startCall; call != nil {
		s.mu.Unlock()
		select {
		case <-call.done:
			s.mu.Lock()
			ep, err := call.ep, call.err
			s.mu.Unlock()
			return ep, err
		case <-ctx.Done():
			return Endpoint{}, ctx.Err()
		}
	}
	gen := s.gen
	startCtx, cancel := context.WithCancel(ctx)
	call := &startCall{done: make(chan struct{})}
	s.startCall = call
	s.startCancel = cancel
	s.mu.Unlock()

	ep, err := s.runStart(startCtx, gen)

	s.mu.Lock()
	if s.startCall == call {
		s.startCall = nil
		s.startCancel = nil
	}
	call.ep = ep
	call.err = err
	close(call.done)
	s.mu.Unlock()
	cancel()
	return ep, err
}

func (s *Supervisor) runStart(ctx context.Context, gen uint64) (Endpoint, error) {
	cfg := s.configSnapshot()
	baseDir, baseErr := resolveBaseDir(cfg.BaseDir)
	bin := discoverBinary(cfg.BinaryPath)
	if baseErr != nil {
		return Endpoint{}, s.failStart(gen, nil, StateError, fmt.Errorf("resolve t3 base dir: %w", baseErr), bin, "")
	}
	if bin == "" || !binaryUsable(bin) {
		err := fmt.Errorf("%w: install t3 or set FABRIK_T3_BIN", ErrNotInstalled)
		return Endpoint{}, s.failStart(gen, nil, StateNotInstalled, err, bin, baseDir)
	}

	port := cfg.Port
	if port <= 0 {
		allocated, err := freePort()
		if err != nil {
			return Endpoint{}, s.failStart(gen, nil, StateError, fmt.Errorf("allocate local port for t3: %w", err), bin, baseDir)
		}
		port = allocated
	}
	if !s.beginStarting(gen, bin, baseDir, port) {
		return Endpoint{}, context.Canceled
	}
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return Endpoint{}, s.failStart(gen, nil, StateError, fmt.Errorf("create t3 base dir %s: %w", baseDir, err), bin, baseDir)
	}

	if ep, adoptedPort, version, adoptErr := s.tryAdoptRunningServer(ctx, bin, baseDir); adoptErr == nil {
		return s.finishExternalAdopt(gen, bin, baseDir, ep, adoptedPort, version)
	} else if errors.Is(adoptErr, ErrUnsupportedProtocol) {
		return Endpoint{}, s.failStart(gen, nil, StateError, adoptErr, bin, baseDir)
	}

	args := []string{
		"serve",
		"--host", "127.0.0.1",
		"--port", strconv.Itoa(port),
		"--base-dir", baseDir,
		"--no-browser",
	}
	cmd, tree := newPlatformCommand(bin, args)
	cmd.Env = EnrichedProcessEnv(os.Environ())
	tail := newTailBuffer(serveLogTailLimit)
	cmd.Stdout = tail
	cmd.Stderr = tail
	cmd.WaitDelay = stopForceWaitTimeout

	s.mu.Lock()
	if s.gen != gen {
		s.mu.Unlock()
		tree.close()
		return Endpoint{}, context.Canceled
	}
	if err := cmd.Start(); err != nil {
		s.mu.Unlock()
		tree.close()
		return Endpoint{}, s.failStart(gen, nil, StateError, fmt.Errorf("start t3 serve: %w", err), bin, baseDir)
	}
	if err := tree.attach(cmd); err != nil {
		startErr := fmt.Errorf("attach t3 process tree: %w", err)
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		s.mu.Unlock()
		tree.close()
		_ = cmd.Wait()
		return Endpoint{}, s.failStart(gen, nil, StateError, startErr, bin, baseDir)
	}
	ph := &processHandle{
		cmd:  cmd,
		tree: tree,
		done: make(chan struct{}),
		tail: tail,
		gen:  gen,
	}
	s.proc = ph
	s.mu.Unlock()
	go s.waitProcess(ph)

	origin := fmt.Sprintf("http://127.0.0.1:%d", port)
	wsURL := fmt.Sprintf("ws://127.0.0.1:%d%s?orchestrationProtocol=%d", port, t3WebSocketPath, OrchestrationProtocolVersion)

	timeout := s.startTimeout()
	probeCtx, cancelProbe := context.WithTimeout(ctx, timeout)
	defer cancelProbe()
	var env environmentInfo
	var lastErr error
	for {
		attemptCtx, attemptCancel := context.WithTimeout(probeCtx, readinessProbeTimeout)
		info, err := probeEnvironment(attemptCtx, origin)
		attemptCancel()
		if err == nil {
			env = info
			break
		}
		lastErr = err
		select {
		case <-ph.done:
			if startupOwnershipConflict(ph, tail) {
				ep, adoptedPort, version, adoptErr := s.adoptAfterOwnershipConflict(ctx, bin, baseDir)
				switch {
				case adoptErr == nil:
					return s.finishExternalAdopt(gen, bin, baseDir, ep, adoptedPort, version)
				case errors.Is(adoptErr, ErrUnsupportedProtocol):
					return Endpoint{}, s.failStart(gen, ph, StateError, adoptErr, bin, baseDir)
				}
			}
			return Endpoint{}, s.failStart(
				gen, ph, StateError,
				fmt.Errorf("t3 serve exited during startup: %s%s", describeExit(ph.waitErr), tailSuffix(tail)),
				bin, baseDir,
			)
		case <-probeCtx.Done():
			if ctx.Err() != nil {
				return Endpoint{}, s.failStart(gen, ph, StateError, ctx.Err(), bin, baseDir)
			}
			return Endpoint{}, s.failStart(
				gen, ph, StateError,
				fmt.Errorf("t3 serve did not become ready within %s: %w", timeout, lastErr),
				bin, baseDir,
			)
		case <-time.After(readinessPollInterval):
		}
	}

	if env.OrchestrationProtocolVersion != OrchestrationProtocolVersion {
		return Endpoint{}, s.failStart(
			gen, ph, StateError,
			fmt.Errorf("%w: t3 reports protocol %d, want %d", ErrUnsupportedProtocol, env.OrchestrationProtocolVersion, OrchestrationProtocolVersion),
			bin, baseDir,
		)
	}

	token, err := issueAuthToken(ctx, bin, baseDir)
	if err != nil {
		return Endpoint{}, s.failStart(gen, ph, StateError, err, bin, baseDir)
	}

	ep := Endpoint{
		Origin:          origin,
		WSURL:           wsURL,
		Token:           token,
		EnvironmentID:   env.EnvironmentID,
		ServerVersion:   env.ServerVersion,
		ProtocolVersion: env.OrchestrationProtocolVersion,
	}

	s.mu.Lock()
	if s.gen != gen || s.proc != ph {
		s.mu.Unlock()
		_ = ph.stop()
		return Endpoint{}, context.Canceled
	}
	select {
	case <-ph.done:
		s.mu.Unlock()
		return Endpoint{}, s.failStart(
			gen, ph, StateError,
			fmt.Errorf("t3 serve exited during startup: %s%s", describeExit(ph.waitErr), tailSuffix(tail)),
			bin, baseDir,
		)
	default:
	}
	ph.established = true
	s.external = false
	s.endpoint = ep
	s.status.State = StateRunning
	s.status.Attached = false
	s.status.BinaryPath = bin
	s.status.Version = env.ServerVersion
	s.status.PinnedVersion = PinnedT3Version
	s.status.ProtocolVersion = env.OrchestrationProtocolVersion
	s.status.BaseDir = baseDir
	s.status.Port = port
	s.status.Origin = origin
	s.status.LastError = ""
	st := s.status
	s.mu.Unlock()
	s.emit(st)
	return ep, nil
}

func (s *Supervisor) beginStarting(gen uint64, bin, baseDir string, port int) bool {
	s.mu.Lock()
	if s.gen != gen {
		s.mu.Unlock()
		return false
	}
	s.external = false
	s.endpoint = Endpoint{}
	s.status.State = StateStarting
	s.status.Attached = false
	s.status.BinaryPath = bin
	s.status.BaseDir = baseDir
	s.status.Port = port
	s.status.Origin = ""
	s.status.LastError = ""
	s.status.PinnedVersion = PinnedT3Version
	s.status.ProtocolVersion = OrchestrationProtocolVersion
	st := s.status
	s.mu.Unlock()
	s.emit(st)
	return true
}

func (s *Supervisor) failStart(gen uint64, ph *processHandle, state EngineState, cause error, bin, baseDir string) error {
	if ph != nil {
		s.mu.Lock()
		if s.proc == ph {
			s.proc = nil
		}
		s.mu.Unlock()
		_ = ph.stop()
	}
	if cause == nil {
		cause = errors.New("t3 start failed")
	}
	s.mu.Lock()
	if s.gen == gen {
		s.external = false
		s.status.State = state
		s.status.Attached = false
		s.status.BinaryPath = bin
		s.status.BaseDir = baseDir
		s.status.Port = 0
		s.status.Origin = ""
		s.status.LastError = cause.Error()
		s.endpoint = Endpoint{}
		st := s.status
		s.mu.Unlock()
		s.emit(st)
	} else {
		s.mu.Unlock()
	}
	return cause
}

func (s *Supervisor) waitProcess(ph *processHandle) {
	err := ph.cmd.Wait()
	ph.waitErr = err
	ph.tree.close()
	close(ph.done)

	s.mu.Lock()
	if s.proc == ph {
		s.proc = nil
	}
	crashed := ph.established && ph.gen == s.gen
	s.mu.Unlock()
	if crashed {
		s.handleCrash(ph, err)
	}
}

func (s *Supervisor) handleCrash(ph *processHandle, waitErr error) {
	s.mu.Lock()
	if ph.gen != s.gen {
		s.mu.Unlock()
		return
	}
	now := time.Now()
	recent := s.crashTimes[:0]
	for _, t := range s.crashTimes {
		if now.Sub(t) <= crashWindow {
			recent = append(recent, t)
		}
	}
	s.crashTimes = append(recent, now)
	s.status.CrashCount = len(s.crashTimes)
	s.external = false
	s.endpoint = Endpoint{}
	s.status.State = StateError
	s.status.Attached = false
	s.status.Origin = ""
	s.status.Port = 0
	msg := describeExit(waitErr)
	if tail := strings.TrimSpace(ph.tail.String()); tail != "" {
		msg += ": " + lastLine(tail)
	}
	if len(s.crashTimes) >= crashThreshold {
		s.breakerOpen = true
		s.status.LastError = fmt.Sprintf(
			"%s (crashed %d times within %s; auto-restart disabled until Restart())",
			msg, len(s.crashTimes), crashWindow,
		)
	} else {
		s.status.LastError = msg
		s.scheduleRestartLocked(ph.gen)
	}
	st := s.status
	s.mu.Unlock()
	s.emit(st)
}

func (s *Supervisor) scheduleRestartLocked(gen uint64) {
	delay := s.cfg.RestartDelay
	if delay <= 0 {
		delay = defaultRestartDelay
	}
	if s.restartTimer != nil {
		s.restartTimer.Stop()
	}
	s.restartTimer = time.AfterFunc(delay, func() {
		s.mu.Lock()
		if s.gen != gen || s.breakerOpen {
			s.mu.Unlock()
			return
		}
		s.restartTimer = nil
		s.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), s.startTimeout())
		defer cancel()
		_, _ = s.ensureRunning(ctx, gen)
	})
}

// Stop terminates t3 serve (and its entire child process tree) and marks the
// supervisor stopped. It is idempotent. When attached to an external t3 server,
// Stop only detaches and never kills that external process.
func (s *Supervisor) Stop() error {
	s.mu.Lock()
	s.gen++
	stopGen := s.gen
	if s.restartTimer != nil {
		s.restartTimer.Stop()
		s.restartTimer = nil
	}
	cancel := s.startCancel
	s.startCancel = nil
	s.startCall = nil
	var proc *processHandle
	if !s.external {
		proc = s.proc
	}
	s.proc = nil
	s.external = false
	s.endpoint = Endpoint{}
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	var killErr error
	if proc != nil {
		killErr = proc.stop()
	}

	s.mu.Lock()
	if s.gen == stopGen {
		s.status.State = StateStopped
		s.status.Attached = false
		s.status.Origin = ""
		s.status.Port = 0
		s.status.LastError = ""
		s.endpoint = Endpoint{}
		st := s.status
		s.mu.Unlock()
		s.emit(st)
	} else {
		s.mu.Unlock()
	}
	return killErr
}

// UpdateConfig updates BaseDir and BinaryPath, stops or detaches any active
// session, resets crash history, and starts/adopts with the new configuration.
func (s *Supervisor) UpdateConfig(ctx context.Context, baseDir, binaryPath string) error {
	trimmedBase := strings.TrimSpace(baseDir)
	trimmedBin := strings.TrimSpace(binaryPath)

	s.mu.Lock()
	s.cfg.BaseDir = trimmedBase
	s.cfg.BinaryPath = trimmedBin
	s.gen++
	stopGen := s.gen
	if s.restartTimer != nil {
		s.restartTimer.Stop()
		s.restartTimer = nil
	}
	cancel := s.startCancel
	s.startCancel = nil
	s.startCall = nil
	var proc *processHandle
	if !s.external {
		proc = s.proc
	}
	s.proc = nil
	s.external = false
	s.endpoint = Endpoint{}
	s.breakerOpen = false
	s.crashTimes = nil
	s.status.CrashCount = 0
	s.status.Attached = false
	s.status.Version = ""
	s.status.Port = 0
	s.status.Origin = ""

	resolvedBase, baseErr := resolveBaseDir(trimmedBase)
	bin := discoverBinary(trimmedBin)
	s.status.BinaryPath = bin
	if baseErr == nil {
		s.status.BaseDir = resolvedBase
	} else {
		s.status.BaseDir = trimmedBase
	}
	switch {
	case baseErr != nil:
		s.status.State = StateError
		s.status.LastError = fmt.Sprintf("resolve t3 base dir: %v", baseErr)
	case bin == "" || !binaryUsable(bin):
		s.status.State = StateNotInstalled
		s.status.LastError = ErrNotInstalled.Error()
	default:
		s.status.State = StateStopped
		s.status.LastError = ""
	}
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if proc != nil {
		_ = proc.stop()
	}

	s.mu.Lock()
	if s.gen == stopGen {
		st := s.status
		s.mu.Unlock()
		s.emit(st)
	} else {
		s.mu.Unlock()
	}

	_, err := s.EnsureRunning(ctx)
	return err
}

// Restart stops the current server, resets the crash circuit breaker and
// starts a fresh instance. When attached to an external server, Stop only
// detaches and EnsureRunning re-adopts it with a fresh token (or spawns a new
// supervised server if the external one is gone).
func (s *Supervisor) Restart(ctx context.Context) error {
	_ = s.Stop()
	s.mu.Lock()
	s.breakerOpen = false
	s.crashTimes = nil
	s.status.CrashCount = 0
	s.status.LastError = ""
	s.mu.Unlock()
	_, err := s.EnsureRunning(ctx)
	return err
}

func (p *processHandle) stop() error {
	if p == nil {
		return nil
	}
	killErr := p.tree.kill()
	select {
	case <-p.done:
	case <-time.After(stopWaitTimeout):
		if p.cmd != nil && p.cmd.Process != nil {
			_ = p.cmd.Process.Kill()
		}
		select {
		case <-p.done:
		case <-time.After(stopForceWaitTimeout):
		}
	}
	p.tree.close()
	return killErr
}

type environmentInfo struct {
	EnvironmentID                string `json:"environmentId"`
	ServerVersion                string `json:"serverVersion"`
	OrchestrationProtocolVersion int    `json:"orchestrationProtocolVersion"`
}

var probeHTTPClient = &http.Client{
	Transport: &http.Transport{
		Proxy:             nil,
		DisableKeepAlives: true,
	},
}

func probeEnvironment(ctx context.Context, origin string) (environmentInfo, error) {
	var info environmentInfo
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+t3EnvironmentPath, nil)
	if err != nil {
		return info, err
	}
	resp, err := probeHTTPClient.Do(req)
	if err != nil {
		return info, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return info, fmt.Errorf("read t3 environment: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return info, fmt.Errorf("t3 environment endpoint returned HTTP %d", resp.StatusCode)
	}
	if err := json.Unmarshal(body, &info); err != nil {
		return info, fmt.Errorf("decode t3 environment: %w", err)
	}
	if strings.TrimSpace(info.EnvironmentID) == "" {
		return info, errors.New("t3 environment response is missing environmentId")
	}
	return info, nil
}

func freePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = listener.Close() }()
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return 0, fmt.Errorf("unexpected listener address %T", listener.Addr())
	}
	return addr.Port, nil
}

func resolveBaseDir(explicit string) (string, error) {
	if trimmed := strings.TrimSpace(explicit); trimmed != "" {
		return filepath.Clean(expandHomePath(trimmed)), nil
	}
	if env := strings.TrimSpace(os.Getenv("T3CODE_HOME")); env != "" {
		return filepath.Clean(expandHomePath(env)), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home for t3 base dir: %w", err)
	}
	return filepath.Join(home, ".t3"), nil
}

var versionPattern = regexp.MustCompile(`(?i)v?(\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.-]+)?)`)

func parseVersion(output string) string {
	match := versionPattern.FindStringSubmatch(output)
	if len(match) < 2 {
		return ""
	}
	return match[1]
}

func describeExit(err error) string {
	if err == nil {
		return "t3 serve exited unexpectedly (exit code 0)"
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return fmt.Sprintf("t3 serve exited unexpectedly (exit code %d)", exitErr.ExitCode())
	}
	return fmt.Sprintf("t3 serve exited unexpectedly: %v", err)
}

func tailSuffix(tail *tailBuffer) string {
	if tail == nil {
		return ""
	}
	if line := lastLine(tail.String()); line != "" {
		return ": " + line
	}
	return ""
}

func outputSuffix(out []byte) string {
	if line := lastLine(string(out)); line != "" {
		return ": " + line
	}
	return ""
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if idx := strings.LastIndexAny(s, "\r\n"); idx >= 0 {
		s = strings.TrimSpace(s[idx+1:])
	}
	if len(s) > 500 {
		s = s[len(s)-500:]
	}
	return s
}

func runCapture(ctx context.Context, timeout time.Duration, binary string, args ...string) ([]byte, error) {
	if timeout <= 0 {
		timeout = versionCommandTimeout
	}
	runCtx := ctx
	var cancel context.CancelFunc
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > timeout {
		runCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	if err := runCtx.Err(); err != nil {
		return nil, err
	}
	cmd, tree := newPlatformCommand(binary, args)
	cmd.Env = EnrichedProcessEnv(os.Environ())
	buf := newCapBuffer(captureOutputLimit)
	cmd.Stdout = buf
	cmd.Stderr = buf
	cmd.WaitDelay = stopForceWaitTimeout
	if err := cmd.Start(); err != nil {
		tree.close()
		return nil, err
	}
	if err := tree.attach(cmd); err != nil {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		tree.close()
		_ = cmd.Wait()
		return buf.Bytes(), err
	}
	done := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		tree.close()
		done <- err
	}()
	select {
	case err := <-done:
		return buf.Bytes(), err
	case <-runCtx.Done():
		_ = tree.kill()
		select {
		case err := <-done:
			_ = err
		case <-time.After(stopForceWaitTimeout * 2):
			tree.close()
		}
		return buf.Bytes(), runCtx.Err()
	}
}

type tailBuffer struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func newTailBuffer(max int) *tailBuffer {
	if max <= 0 {
		max = serveLogTailLimit
	}
	return &tailBuffer{max: max}
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if len(b.buf) > b.max {
		tail := b.buf[len(b.buf)-b.max:]
		copy(b.buf, tail)
		b.buf = b.buf[:b.max]
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(append([]byte(nil), b.buf...))
}

type capBuffer struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func newCapBuffer(max int) *capBuffer {
	return &capBuffer{max: max}
}

func (b *capBuffer) Write(p []byte) (int, error) {
	original := len(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.max <= 0 || len(b.buf) >= b.max {
		return original, nil
	}
	remaining := b.max - len(b.buf)
	if len(p) > remaining {
		p = p[:remaining]
	}
	b.buf = append(b.buf, p...)
	return original, nil
}

func (b *capBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.buf...)
}
