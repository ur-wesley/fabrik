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

// ReadInfo loads the discovery record and probes /health with the recorded
// bearer token. A record that does not answer is treated as absent, so callers
// never talk to a dead daemon.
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
	ctx, cancel := context.WithTimeout(context.Background(), ProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.BaseURL+HealthPath, nil)
	if err != nil {
		return false
	}
	SetAuthHeaders(req, info)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	CloseBody(resp.Body)
	return resp.StatusCode == http.StatusOK
}

// Stop shuts the daemon down through POST /internal/shutdown and waits for it
// to stop answering and to release its lock. A missing daemon is not an error.
func Stop(ctx context.Context, infoPath string) error {
	path, err := ResolveInfoPath(infoPath)
	if err != nil {
		return err
	}
	info, ok := ReadInfoFile(path)
	if !ok {
		return nil
	}
	//nolint:contextcheck // fall back to a bounded context when the caller has none.
	if ctx == nil {
		ctx = context.Background()
	}
	if _, status, derr := DoJSON(ctx, info, http.MethodPost, ShutdownPath, nil); derr == nil && status == http.StatusOK {
		return WaitDaemonDown(path, info)
	}
	// The endpoint refused us (older daemon) or the socket closed mid-flight;
	// the probe below decides whether it actually went away.
	if WaitDaemonDown(path, info) == nil {
		return nil
	}
	return errors.New("fabrik mcp: daemon did not stop")
}

// WaitDaemonDown waits until the daemon stops answering /health and releases
// its lock, so a successor can claim the path immediately.
func WaitDaemonDown(infoPath string, info DaemonInfo) error {
	deadline := time.Now().Add(ShutdownWait)
	for time.Now().Before(deadline) {
		if !ProbeHealth(info) {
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
	if ctx == nil {
		ctx = context.Background()
	}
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
	//nolint:gosec // G204: fixed fabrik binary with fixed subcommand args.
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
	//nolint:errcheck // best-effort cleanup of a session we are done with.
	_, _, _ = DoJSON(ctx, info, http.MethodDelete, SessionsPath+"/"+sessionToken, nil)
}

// DoJSON calls one internal daemon endpoint with the bearer token.
func DoJSON(ctx context.Context, info DaemonInfo, method, path string, body []byte) ([]byte, int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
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
	resp, err := http.DefaultClient.Do(req)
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
