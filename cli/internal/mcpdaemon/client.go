package mcpdaemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/mcpsession"
	"github.com/ur-wesley/fabrik/cli/internal/store"
	"github.com/ur-wesley/fabrik/cli/internal/version"
)

// ResolveInfoPath resolves the discovery file path: an explicit path, then the
// FABRIK_MCP_DAEMON_JSON override (inherited by a spawned `fabrik mcp serve`),
// then the Fabrik directory default.
func ResolveInfoPath(path string) (string, error) {
	if p := strings.TrimSpace(path); p != "" {
		return filepath.Clean(p), nil
	}
	if p := strings.TrimSpace(os.Getenv(InfoPathEnv)); p != "" {
		return filepath.Clean(p), nil
	}
	return store.MCPDaemonJSONPath()
}

// controlClient is the client for one-shot daemon control calls: health probes,
// session register/delete, and shutdown. Keep-alives are off on purpose, because
// a socket parked in an idle pool keeps a stopping daemon counting down its
// graceful drain.
//
//nolint:gochecknoglobals // shared control-plane client, stateless and read-only
var controlClient = &http.Client{
	Transport: &http.Transport{DisableKeepAlives: true},
}

// orContext substitutes a background context when a caller passes nil, so the
// exported helpers stay nil-tolerant instead of panicking in net/http.
//
//nolint:contextcheck // a nil context has nothing to inherit, which is the point
func orContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

// ReadInfo loads the discovery record and probes /health with the recorded
// bearer token. A record that does not answer is treated as absent, so callers
// never talk to a dead daemon.
//
//nolint:contextcheck // discovery entry points stay ctx-less; ProbeHealth bounds its own probe.
func ReadInfo(infoPath string) (DaemonInfo, bool) {
	path, err := ResolveInfoPath(infoPath)
	if err != nil {
		return DaemonInfo{}, false
	}
	info, ok := ReadInfoFile(path)
	if !ok {
		return DaemonInfo{}, false
	}
	if !ProbeHealth(info) {
		return DaemonInfo{}, false
	}
	return info, true
}

// DaemonBusy reports whether the discovery path is owned by a live daemon,
// using the health probe first and a short re-probe for a starting owner.
func DaemonBusy(infoPath string) bool {
	info, ok := ReadInfoFile(infoPath)
	if !ok {
		return false
	}
	if ProbeHealth(info) {
		return true
	}
	if info.PID > 0 && processAlive(info.PID) {
		time.Sleep(150 * time.Millisecond)
		return ProbeHealth(info)
	}
	return false
}

// ProbeHealth reports whether the daemon behind info answers /health.
func ProbeHealth(info DaemonInfo) bool {
	return probeHealth(context.Background(), info)
}

// probeHealth answers /health bounded by both ctx and ProbeTimeout.
func probeHealth(ctx context.Context, info DaemonInfo) bool {
	ctx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.BaseURL+HealthPath, nil)
	if err != nil {
		return false
	}
	SetAuthHeaders(req, info)
	//nolint:bodyclose // CloseBody closes the response body below.
	resp, err := controlClient.Do(req)
	if err != nil {
		return false
	}
	defer CloseBody(resp.Body)
	return resp.StatusCode == http.StatusOK
}

// Stop shuts the daemon down through POST /internal/shutdown and waits for it
// to stop answering and to release its lock. A missing daemon is not an error.
func Stop(ctx context.Context, infoPath string) error {
	ctx = orContext(ctx)
	path, err := ResolveInfoPath(infoPath)
	if err != nil {
		return err
	}
	info, ok := ReadInfoFile(path)
	if !ok {
		return nil
	}
	if _, status, derr := DoJSON(ctx, info, http.MethodPost, ShutdownPath, nil); derr == nil && status == http.StatusOK {
		return WaitDaemonDown(ctx, path, info)
	}
	// The endpoint refused us (older daemon) or the socket closed mid-flight;
	// the probe below decides whether it actually went away.
	if WaitDaemonDown(ctx, path, info) == nil {
		return nil
	}
	return errors.New("fabrik mcp: daemon did not stop")
}

// WaitDaemonDown waits until the daemon stops answering /health and releases
// its lock, so a successor can claim the path immediately.
func WaitDaemonDown(ctx context.Context, infoPath string, info DaemonInfo) error {
	ctx = orContext(ctx)
	deadline := time.Now().Add(ShutdownWait)
	for time.Now().Before(deadline) {
		if !probeHealth(ctx, info) {
			if WaitLockReleased(infoPath, time.Until(deadline)) {
				return nil
			}
			return errors.New("fabrik mcp: daemon lock not released")
		}
		time.Sleep(20 * time.Millisecond)
	}
	return errors.New("fabrik mcp: daemon still healthy after shutdown")
}

// EnsureRunning returns a healthy, up-to-date daemon, spawning a detached
// `fabrik mcp serve` when none is running and replacing an older one.
func EnsureRunning(ctx context.Context, opts EnsureOptions) (DaemonInfo, error) {
	infoPath, err := ResolveInfoPath(opts.InfoPath)
	if err != nil {
		return DaemonInfo{}, err
	}
	if info, ok := ReadInfo(infoPath); ok {
		if !NeedsUpgrade(info, version.Get(), SchemaVersion()) {
			return info, nil
		}
		if serr := Stop(ctx, infoPath); serr != nil {
			return DaemonInfo{}, serr
		}
	}
	if err := spawnDaemon(infoPath, opts); err != nil {
		return DaemonInfo{}, err
	}
	return WaitForDaemon(ctx, infoPath)
}

// WaitForDaemon polls the discovery path until a spawned daemon publishes a
// healthy record or StartupWait elapses.
func WaitForDaemon(ctx context.Context, infoPath string) (DaemonInfo, error) {
	ctx = orContext(ctx)
	deadline := time.Now().Add(StartupWait)
	for time.Now().Before(deadline) {
		if info, ok := ReadInfo(infoPath); ok {
			return info, nil
		}
		select {
		case <-ctx.Done():
			return DaemonInfo{}, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	return DaemonInfo{}, errors.New("fabrik mcp: daemon did not start")
}

// spawnDaemon starts a detached `fabrik mcp serve` that outlives this process.
// The child inherits the environment (including FABRIK_MEMORY_DIR and
// FABRIK_CANVAS_DIR) plus the resolved discovery path, so it publishes where
// this process looks for it.
func spawnDaemon(infoPath string, opts EnsureOptions) error {
	bin := strings.TrimSpace(opts.BinPath)
	if bin == "" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		bin = exe
	}
	args := []string{"mcp", "serve"}
	if addr := strings.TrimSpace(opts.BindAddr); addr != "" {
		args = append(args, "--addr", addr)
	}
	// The daemon is detached on purpose: binding the command to the spawning
	// context would kill it as soon as that context ends.
	//nolint:gosec,noctx // G204: fixed binary and args; a detached child outlives the caller.
	cmd := osexec.Command(bin, args...)
	cmd.Env = append(os.Environ(), InfoPathEnv+"="+infoPath)
	configureDetached(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		//nolint:errcheck // detached daemon: nothing actionable on exit status.
		_ = cmd.Wait()
	}()
	return nil
}

// RegisterSession mints a scoped session on the daemon for cfg.
func RegisterSession(
	ctx context.Context, info DaemonInfo, cfg mcpsession.SessionConfig,
) (SessionRegisterResponse, error) {
	// Older daemons accept an unknown tool spec as an empty list. Decline
	// before registration so both Canvas and the stdio proxy can use the
	// current local server without restarting a daemon used by other clients.
	if !info.ChatTools && len(cfg.Tools) == 0 && strings.EqualFold(strings.TrimSpace(cfg.RawTools), "chat") {
		return SessionRegisterResponse{}, errors.New("fabrik mcp: running daemon lacks chat tools")
	}
	if cfg.SessionID != "" && cfg.TurnID != "" && !info.ChatTurnPolicy {
		// An ordinary agent-led chat turn needs the daemon's per-turn policy to
		// gate every requested chat action (git_inspect/git_commit/local_build/
		// implement). An older daemon that lacks it would silently serve the
		// session without those validated operations, so refuse the session and
		// let the caller keep a matching local server.
		return SessionRegisterResponse{}, errors.New("fabrik mcp: running daemon lacks per-turn chat permissions")
	}
	body, err := json.Marshal(cfg)
	if err != nil {
		return SessionRegisterResponse{}, err
	}
	raw, status, err := DoJSON(ctx, info, http.MethodPost, SessionsPath, body)
	if err != nil {
		return SessionRegisterResponse{}, err
	}
	if status != http.StatusOK {
		return SessionRegisterResponse{}, fmt.Errorf("fabrik mcp: session registration failed (HTTP %d): %s",
			status, strings.TrimSpace(string(raw)))
	}
	var resp SessionRegisterResponse
	if uerr := json.Unmarshal(raw, &resp); uerr != nil {
		return SessionRegisterResponse{}, uerr
	}
	if resp.SessionToken == "" || resp.MCPURL == "" {
		return SessionRegisterResponse{}, errors.New("fabrik mcp: daemon returned an incomplete session")
	}
	return resp, nil
}

// DeleteSession drops a scoped session, best-effort: the daemon also forgets it
// on shutdown.
func DeleteSession(ctx context.Context, info DaemonInfo, sessionToken string) {
	if sessionToken == "" {
		return
	}
	// Best-effort: the daemon also forgets every session on shutdown.
	if _, _, err := DoJSON(ctx, info, http.MethodDelete, SessionsPath+"/"+sessionToken, nil); err != nil {
		return
	}
}

// UpdateSessionTurn atomically re-binds one live scoped session to the host
// turn that is about to run. The session keeps its URL and token, so a provider
// server that was started for an earlier turn stays valid; only the turn-scoped
// config (turn id, tool surface, access mode, parent agent, subagent policy)
// moves. It refuses a daemon that does not advertise ChatTurnRebind, so an
// older daemon can never be fed a turn it would ignore.
func UpdateSessionTurn(
	ctx context.Context, info DaemonInfo, sessionToken string, cfg mcpsession.SessionConfig,
) error {
	if !info.ChatTurnRebind {
		return errors.New("fabrik mcp: running daemon cannot rebind a chat turn")
	}
	token := strings.TrimSpace(sessionToken)
	if token == "" {
		return errors.New("fabrik mcp: session token is required to rebind a turn")
	}
	if !info.ChatTools && len(cfg.Tools) == 0 && strings.EqualFold(strings.TrimSpace(cfg.RawTools), "chat") {
		// The same capability gate RegisterSession applies: a daemon without
		// the chat surface must not be moved onto it by a turn rebind.
		return errors.New("fabrik mcp: running daemon lacks chat tools")
	}
	if cfg.SessionID != "" && cfg.TurnID != "" && !info.ChatTurnPolicy {
		// The same per-turn policy gate RegisterSession applies: a daemon that
		// cannot police the posted turn must not silently serve it.
		return errors.New("fabrik mcp: running daemon lacks per-turn chat permissions")
	}
	body, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	raw, status, err := DoJSON(ctx, info, http.MethodPost, SessionTurnPath(token), body)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("fabrik mcp: turn rebind failed (HTTP %d): %s",
			status, strings.TrimSpace(string(raw)))
	}
	return nil
}

// DoJSON calls one internal daemon endpoint with the bearer token.
func DoJSON(ctx context.Context, info DaemonInfo, method, path string, body []byte) ([]byte, int, error) {
	ctx = orContext(ctx)
	var reader io.Reader
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, info.BaseURL+path, reader)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	SetAuthHeaders(req, info)
	//nolint:bodyclose // CloseBody closes the response body below.
	resp, err := controlClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer CloseBody(resp.Body)
	raw, err := io.ReadAll(io.LimitReader(resp.Body, MaxInternalBody))
	return raw, resp.StatusCode, err
}

// SetAuthHeaders adds the daemon bearer token to req.
func SetAuthHeaders(req *http.Request, info DaemonInfo) {
	if info.Token == "" {
		return
	}
	req.Header.Set("Authorization", "Bearer "+info.Token)
	req.Header.Set(TokenHeader, info.Token)
}
