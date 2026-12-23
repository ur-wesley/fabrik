package t3engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type serverRuntimeInfo struct {
	Origin        string `json:"origin"`
	Port          int    `json:"port"`
	PID           int    `json:"pid"`
	ServerVersion string `json:"serverVersion"`
}

func serverRuntimePath(baseDir string) string {
	return filepath.Join(baseDir, "userdata", "server-runtime.json")
}

// tryAdoptRunningServer attaches to an already-running t3 serve sharing
// baseDir instead of spawning a conflicting child process.
func (s *Supervisor) tryAdoptRunningServer(ctx context.Context, bin, baseDir string) (Endpoint, int, string, error) {
	raw, err := os.ReadFile(serverRuntimePath(baseDir))
	if err != nil {
		return Endpoint{}, 0, "", fmt.Errorf("read t3 server runtime: %w", err)
	}
	var runtime serverRuntimeInfo
	if err := json.Unmarshal(raw, &runtime); err != nil {
		return Endpoint{}, 0, "", fmt.Errorf("decode t3 server runtime: %w", err)
	}
	originInput := strings.TrimSpace(runtime.Origin)
	if originInput == "" && runtime.Port > 0 {
		originInput = fmt.Sprintf("http://127.0.0.1:%d", runtime.Port)
	}
	parsedOrigin, origin, err := validateLoopbackOrigin(originInput)
	if err != nil {
		return Endpoint{}, 0, "", err
	}
	port := runtime.Port
	if port <= 0 {
		if rawPort := parsedOrigin.Port(); rawPort != "" {
			parsedPort, parseErr := strconv.Atoi(rawPort)
			if parseErr != nil || parsedPort <= 0 || parsedPort > 65535 {
				return Endpoint{}, 0, "", fmt.Errorf("invalid t3 server runtime port %q", rawPort)
			}
			port = parsedPort
		} else if strings.EqualFold(parsedOrigin.Scheme, "https") {
			port = 443
		} else {
			port = 80
		}
	}
	if port <= 0 || port > 65535 {
		return Endpoint{}, 0, "", fmt.Errorf("invalid t3 server runtime port %d", port)
	}
	if cfgPort := s.configSnapshot().Port; cfgPort > 0 && cfgPort != port {
		return Endpoint{}, 0, "", fmt.Errorf("running t3 server port %d does not match configured port %d", port, cfgPort)
	}

	probeCtx, cancelProbe := context.WithTimeout(ctx, adoptProbeTimeout)
	env, err := probeEnvironment(probeCtx, origin)
	cancelProbe()
	if err != nil {
		return Endpoint{}, 0, "", fmt.Errorf("probe running t3 server at %s: %w", origin, err)
	}
	if env.OrchestrationProtocolVersion != OrchestrationProtocolVersion {
		return Endpoint{}, 0, "", fmt.Errorf(
			"%w: running t3 reports protocol %d, want %d",
			ErrUnsupportedProtocol, env.OrchestrationProtocolVersion, OrchestrationProtocolVersion,
		)
	}

	token, err := issueAuthToken(ctx, bin, baseDir)
	if err != nil {
		return Endpoint{}, 0, "", err
	}
	serverVersion := strings.TrimSpace(env.ServerVersion)
	if serverVersion == "" {
		serverVersion = strings.TrimSpace(runtime.ServerVersion)
	}
	wsScheme := "ws"
	if strings.EqualFold(parsedOrigin.Scheme, "https") {
		wsScheme = "wss"
	}
	wsURL := fmt.Sprintf("%s://%s%s?orchestrationProtocol=%d", wsScheme, parsedOrigin.Host, t3WebSocketPath, OrchestrationProtocolVersion)
	ep := Endpoint{
		Origin:          origin,
		WSURL:           wsURL,
		Token:           token,
		EnvironmentID:   env.EnvironmentID,
		ServerVersion:   serverVersion,
		ProtocolVersion: env.OrchestrationProtocolVersion,
	}
	return ep, port, serverVersion, nil
}

func validateLoopbackOrigin(raw string) (*url.URL, string, error) {
	origin := strings.TrimRight(strings.TrimSpace(raw), "/")
	if origin == "" {
		return nil, "", errors.New("server runtime origin is empty")
	}
	parsed, err := url.Parse(origin)
	if err != nil {
		return nil, "", fmt.Errorf("parse server runtime origin: %w", err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, "", fmt.Errorf("server runtime origin %q has unsupported scheme %q", origin, parsed.Scheme)
	}
	if parsed.User != nil {
		return nil, "", fmt.Errorf("server runtime origin %q must not include user info", origin)
	}
	if (parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, "", fmt.Errorf("server runtime origin %q must not include a path, query or fragment", origin)
	}
	if parsed.Host == "" {
		return nil, "", fmt.Errorf("server runtime origin %q has no host", origin)
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "127.0.0.1", "localhost", "::1":
	default:
		return nil, "", fmt.Errorf("server runtime origin %q is not a loopback address", origin)
	}
	return parsed, origin, nil
}

func issueAuthToken(ctx context.Context, bin, baseDir string) (string, error) {
	authArgs := []string{
		"auth", "session", "issue",
		"--base-dir", baseDir,
		"--label", t3AuthSessionLabel,
		"--subject", t3AuthSessionSubject,
		"--ttl", t3AuthSessionTTL,
		"--json",
	}
	authOut, err := runCapture(ctx, authCommandTimeout, bin, authArgs...)
	if err != nil {
		return "", fmt.Errorf("issue t3 auth session: %w%s", err, outputSuffix(authOut))
	}
	var auth struct {
		SessionID string `json:"sessionId"`
		Token     string `json:"token"`
		ExpiresAt string `json:"expiresAt"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(authOut), &auth); err != nil {
		return "", fmt.Errorf("decode t3 auth session: %w", err)
	}
	if strings.TrimSpace(auth.Token) == "" {
		return "", errors.New("t3 auth session returned empty token")
	}
	return auth.Token, nil
}

// adoptAfterOwnershipConflict retries adoption briefly because a racing t3
// serve may still be writing server-runtime.json when our child exits.
func (s *Supervisor) adoptAfterOwnershipConflict(ctx context.Context, bin, baseDir string) (Endpoint, int, string, error) {
	deadline := time.Now().Add(ownershipAdoptPollWindow)
	var lastErr error
	for {
		ep, port, version, err := s.tryAdoptRunningServer(ctx, bin, baseDir)
		if err == nil {
			return ep, port, version, nil
		}
		lastErr = err
		if errors.Is(err, ErrUnsupportedProtocol) || ctx.Err() != nil || time.Now().After(deadline) {
			return Endpoint{}, 0, "", lastErr
		}
		select {
		case <-ctx.Done():
			return Endpoint{}, 0, "", ctx.Err()
		case <-time.After(ownershipAdoptPollInterval):
		}
	}
}

func startupOwnershipConflict(ph *processHandle, tail *tailBuffer) bool {
	if ph != nil {
		var exitErr *exec.ExitError
		if errors.As(ph.waitErr, &exitErr) && exitErr.ExitCode() == 78 {
			return true
		}
		if ph.waitErr != nil {
			text := ph.waitErr.Error()
			if strings.Contains(text, "acquireServerOwnership") || strings.Contains(text, "ServerAlreadyRunningError") {
				return true
			}
		}
	}
	if tail != nil {
		text := tail.String()
		if strings.Contains(text, "acquireServerOwnership") || strings.Contains(text, "ServerAlreadyRunningError") {
			return true
		}
	}
	return false
}

func (s *Supervisor) externalServerAlive(ctx context.Context, origin string) bool {
	if strings.TrimSpace(origin) == "" {
		return false
	}
	probeCtx, cancel := context.WithTimeout(ctx, externalHealthProbeTimeout)
	defer cancel()
	_, err := probeEnvironment(probeCtx, origin)
	return err == nil
}

func (s *Supervisor) finishExternalAdopt(gen uint64, bin, baseDir string, ep Endpoint, port int, version string) (Endpoint, error) {
	s.mu.Lock()
	if s.gen != gen {
		s.mu.Unlock()
		return Endpoint{}, context.Canceled
	}
	s.external = true
	s.proc = nil
	s.endpoint = ep
	s.status.State = StateRunning
	s.status.Attached = true
	s.status.BinaryPath = bin
	s.status.Version = version
	s.status.PinnedVersion = PinnedT3Version
	s.status.ProtocolVersion = ep.ProtocolVersion
	s.status.BaseDir = baseDir
	s.status.Port = port
	s.status.Origin = ep.Origin
	s.status.LastError = ""
	st := s.status
	s.mu.Unlock()
	s.emit(st)
	return ep, nil
}
