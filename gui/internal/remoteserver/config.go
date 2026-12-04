package remoteserver

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const configFileName = "config.yaml"

// Config is the remote server configuration stored in config.yaml.
type Config struct {
	// Addr is the listen address: "ip:port", or a bare IP when no port is chosen yet. A bare IP gets a random
	// free port at first start, and the caller saves the chosen "ip:port" here. Empty means not configured.
	Addr string `yaml:"addr"`
	// AdvertiseAddr is the host clients should reach when Addr is an internal bind (for example 0.0.0.0 inside
	// a bridge container). A bare IP reuses the bound port. Empty means Addr is advertised unchanged.
	AdvertiseAddr string `yaml:"advertise_addr,omitempty"`
	// Roots are the absolute folders that path arguments must stay inside.
	Roots []string `yaml:"roots"`
	// Terminal enables the terminal service for remote clients.
	Terminal bool `yaml:"terminal"`
	// ShareEnabled is read by the GUI; the server itself does not use it.
	ShareEnabled bool `yaml:"share_enabled"`
	// Discovery turns the UDP discovery responder on. Nil means on, so an absent key keeps discovery enabled.
	Discovery *bool `yaml:"discovery,omitempty"`
	// PortForward turns the /v1/tunnel port-forwarding service on. Nil means on, so an absent key keeps it
	// enabled; setting it false is the server-wide ceiling for CapPortForward.
	PortForward *bool `yaml:"port_forward,omitempty"`
}

// DiscoveryEnabled reports whether the discovery responder should run. It is true unless the config sets
// discovery: false.
func (c Config) DiscoveryEnabled() bool {
	return c.Discovery == nil || *c.Discovery
}

// PortForwardEnabled reports whether the port-forwarding service should run. It is true unless the config
// sets port_forward: false.
func (c Config) PortForwardEnabled() bool {
	return c.PortForward == nil || *c.PortForward
}

// ResolveListenAddr splits a configured listen address into host and port. A bare IP (IPv4, or IPv6 with or
// without brackets) has no port: it returns port "0" and persistNeeded true, meaning the server picks a free
// port and the caller must save the chosen one. An "ip:port" address is returned as written with
// persistNeeded false. An empty address is an error.
func ResolveListenAddr(cfgAddr string) (host string, port string, persistNeeded bool, err error) {
	if cfgAddr == "" {
		return "", "", false, errors.New("no listen address configured")
	}
	if h, p, splitErr := net.SplitHostPort(cfgAddr); splitErr == nil {
		if h == "" || p == "" {
			return "", "", false, fmt.Errorf("listen address %q needs a host and a port", cfgAddr)
		}
		return h, p, false, nil
	}
	if strings.HasPrefix(cfgAddr, "[") != strings.HasSuffix(cfgAddr, "]") {
		return "", "", false, fmt.Errorf("listen address %q has unbalanced brackets", cfgAddr)
	}
	h := strings.TrimSuffix(strings.TrimPrefix(cfgAddr, "["), "]")
	if h == "" || strings.ContainsAny(h, "[]") {
		return "", "", false, fmt.Errorf("listen address %q has no valid host", cfgAddr)
	}
	return h, "0", true, nil
}

// KeepSavedPort gives a bare requested IP the port the saved address already has on that same IP, so a
// restart on that IP keeps the port paired devices use. Any other requested address is returned unchanged:
// an explicit port, a different host, or no saved port.
func KeepSavedPort(saved, requested string) string {
	host, _, persist, err := ResolveListenAddr(requested)
	if err != nil || !persist {
		return requested
	}
	savedHost, savedPort, savedPersist, err := ResolveListenAddr(saved)
	if err != nil || savedPersist || savedHost != host {
		return requested
	}
	return net.JoinHostPort(host, savedPort)
}

// defaultConfig returns the built-in settings. Roots is ~/fabrik-projects.
func defaultConfig() Config {
	cfg := Config{Terminal: true}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		cfg.Roots = []string{filepath.Join(home, "fabrik-projects")}
	}
	return cfg
}

// LoadConfig reads dir/config.yaml. A missing file yields the defaults with no
// error. Keys missing from the file keep their default values.
func LoadConfig(dir string) (Config, error) {
	cfg := defaultConfig()
	raw, err := os.ReadFile(filepath.Join(dir, configFileName))
	if os.IsNotExist(err) {
		return cfg, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	return cfg, nil
}

// SaveConfig writes cfg to dir/config.yaml atomically with mode 0600.
func SaveConfig(dir string, cfg Config) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create server dir: %w", err)
	}
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	return writeFileAtomic(filepath.Join(dir, configFileName), raw, 0o600)
}
