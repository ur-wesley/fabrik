//go:build !headless

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/remoteclient"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// Type aliases keep generated bindings and frontend imports stable.
type (
	ForwardedPort       = remoteclient.ForwardedPort
	RemoteListeningPort = remoteserver.ListeningPort
)

// portsChangedEvent is host-local: it refreshes the Ports UI and is never forwarded to remote environments.
const portsChangedEvent = "ports:forwards-changed"

// errInvalidForwardURL is returned when a forward's local URL is not strictly loopback HTTP.
var errInvalidForwardURL = errors.New("refusing to open a non-loopback forward URL")

// PortForwardService exposes this machine's remote port forwards over Wails RPC. It is a local-only service and
// is never part of the remote service map: device tokens stay inside Go.
type PortForwardService struct {
	envs    *EnvironmentService
	desktop *DesktopService
	ui      events.Emitter
	mgr     *remoteclient.PortForwardManager
	// openURL opens the local forward in the user's browser. Tests inject a recorder.
	openURL func(string) error
}

// newPortForwardService builds the service. The manager reports every state change to the Ports UI.
func newPortForwardService(envs *EnvironmentService, desktop *DesktopService, ui events.Emitter) *PortForwardService {
	if ui == nil {
		ui = events.Nop()
	}
	svc := &PortForwardService{envs: envs, desktop: desktop, ui: ui}
	svc.mgr = remoteclient.NewPortForwardManager(nil, svc.changed)
	return svc
}

// Forward starts forwarding a remote loopback port to a local loopback listener. A zero localPort tries the
// remote port number first and falls back to an OS-assigned port.
func (s *PortForwardService) Forward(envID string, remotePort int, localPort int, label string) (ForwardedPort, error) {
	if envID == remoteclient.LocalEnvID {
		return ForwardedPort{}, errEnvLocal
	}
	env, token, err := s.envs.credentials(envID)
	if err != nil {
		return ForwardedPort{}, err
	}
	port, err := s.mgr.Start(env, token, remotePort, localPort, label, false)
	if err != nil {
		return ForwardedPort{}, err
	}
	// The manager reports the change through changed, so the Ports UI is already refreshed here.
	return port, nil
}

// Stop tears down one forward. The manager reports the change through changed, which refreshes the Ports UI.
func (s *PortForwardService) Stop(envID string, remotePort int) error {
	return s.mgr.Stop(envID, remotePort)
}

// List returns this environment's active forwards, sorted by remote port.
func (s *PortForwardService) List(envID string) []ForwardedPort {
	return s.mgr.List(envID)
}

// ListRemote asks the remote server for its listening TCP ports. The result is never nil.
func (s *PortForwardService) ListRemote(envID string) ([]RemoteListeningPort, error) {
	raw, err := s.envs.Invoke(envID, "ServerInfoService.ListListeningPorts", "[]")
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return []RemoteListeningPort{}, nil
	}
	var ports []RemoteListeningPort
	if err := json.Unmarshal([]byte(trimmed), &ports); err != nil {
		return nil, fmt.Errorf("decode remote listening ports: %w", err)
	}
	if ports == nil {
		ports = []RemoteListeningPort{}
	}
	return ports, nil
}

// OpenInBrowser opens an active forward's local URL. Only a loopback URL on the forward's own local port is ever
// opened, so a forwarded service can never point the browser anywhere else.
func (s *PortForwardService) OpenInBrowser(envID string, remotePort int) error {
	if envID == remoteclient.LocalEnvID {
		return errEnvLocal
	}
	for _, f := range s.mgr.List(envID) {
		if f.RemotePort != remotePort {
			continue
		}
		target, err := forwardBrowserURL(f)
		if err != nil {
			return err
		}
		open := s.openURL
		if open == nil && s.desktop != nil {
			open = s.desktop.OpenExternalURL
		}
		if open == nil {
			return errors.New("no browser opener configured")
		}
		return open(target)
	}
	return remoteclient.ErrForwardNotFound
}

// noVNCPort is the VNC server port whose web viewer lives at /vnc.html on the same port.
const noVNCPort = 6080

// forwardBrowserURL returns the URL to open for a forward. The URL must be http or https on 127.0.0.1 and the
// forward's own local port, with no credentials, query or fragment. A noVNC forward opens its web viewer, so a
// forwarded VNC server shows its desktop instead of a bare port.
func forwardBrowserURL(f ForwardedPort) (string, error) {
	u, err := url.Parse(strings.TrimSpace(f.LocalURL))
	if err != nil {
		return "", errInvalidForwardURL
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errInvalidForwardURL
	}
	if u.User != nil || u.Opaque != "" || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
		return "", errInvalidForwardURL
	}
	if u.Host != net.JoinHostPort("127.0.0.1", strconv.Itoa(f.LocalPort)) {
		return "", errInvalidForwardURL
	}
	viewer := f.RemotePort == noVNCPort && u.Path == "/vnc.html"
	if u.Path != "" && u.Path != "/" && !viewer {
		return "", errInvalidForwardURL
	}
	base := u.Scheme + "://" + u.Host
	if f.RemotePort == noVNCPort {
		return base + "/vnc.html", nil
	}
	return base, nil
}

// stopEnv tears down every forward for an environment when it is forgotten or revoked.
func (s *PortForwardService) stopEnv(envID string) {
	s.mgr.StopEnv(envID)
}

// shutdown stops every forward at app exit. It is idempotent.
func (s *PortForwardService) shutdown() {
	s.mgr.Close()
}

// changed refreshes the Ports UI for envID's new state.
func (s *PortForwardService) changed(envID string) {
	s.emit(envID)
}

// emit publishes the current forwards for one environment as a host-local event.
func (s *PortForwardService) emit(envID string) {
	s.ui.Emit(portsChangedEvent, map[string]any{
		"env_id":   envID,
		"forwards": s.mgr.List(envID),
	})
}
