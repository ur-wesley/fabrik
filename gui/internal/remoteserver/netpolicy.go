// Package remoteserver holds the network policy and TLS identity used by the
// remote fabrik-server. It must not import Wails or any GUI package.
package remoteserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/proc"
)

// errBindPolicy is the message shown for any bind address outside the allowlist.
const errBindPolicy = "bind address must be an IP on loopback, Tailscale or a private LAN"

// tailscaleCGNAT is the range Tailscale assigns IPv4 addresses from.
var tailscaleCGNAT = mustCIDR("100.64.0.0/10")

// IsTailscaleCGNAT reports whether ip is inside Tailscale's IPv4 CGNAT range (100.64.0.0/10).
func IsTailscaleCGNAT(ip net.IP) bool {
	return ip != nil && tailscaleCGNAT.Contains(ip)
}

// allowedNets is the bind/peer allowlist. Loopback is checked separately.
var allowedNets = []*net.IPNet{
	tailscaleCGNAT,
	mustCIDR("fd7a:115c:a1e0::/48"),
	mustCIDR("10.0.0.0/8"),
	mustCIDR("172.16.0.0/12"),
	mustCIDR("192.168.0.0/16"),
	mustCIDR("fc00::/7"),
}

func mustCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

// AllowedIP reports whether ip is loopback, Tailscale, or private LAN.
// Unspecified addresses (0.0.0.0, ::) and everything else are refused.
func AllowedIP(ip net.IP) bool {
	if ip == nil || ip.IsUnspecified() {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	for _, n := range allowedNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// ValidateListenAddr checks a configured listen address from ResolveListenAddr. A bare IP is accepted and
// gets its port at first start. An "ip:port" address must pass ValidateBindAddr.
func ValidateListenAddr(cfgAddr string) error {
	host, port, persist, err := ResolveListenAddr(cfgAddr)
	if err != nil {
		return err
	}
	if persist {
		return validateBindHost(host)
	}
	return ValidateBindAddr(net.JoinHostPort(host, port))
}

// validateBindHost checks that host is an IP literal on an allowed network.
func validateBindHost(host string) error {
	ip := net.ParseIP(host)
	if ip == nil || !AllowedIP(ip) {
		return errors.New(errBindPolicy)
	}
	return nil
}

// ValidateBindAddr checks that addr is "ip:port" with an allowed IP literal
// and a port in 1-65535. Hostnames are rejected.
func ValidateBindAddr(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid bind address %q: %w", addr, err)
	}
	if err := validateBindHost(host); err != nil {
		return err
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		return fmt.Errorf("invalid bind port %q: must be 1-65535", port)
	}
	return nil
}

// AllowedPeer reports whether a "host:port" remote address belongs to an
// allowed network. Unparseable addresses are refused.
func AllowedPeer(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return false
	}
	return AllowedIP(net.ParseIP(host))
}

// runTailscaleIP executes `tailscale ip -4`. It is a package var so tests can
// substitute the command output without a real Tailscale binary.
var runTailscaleIP = func(ctx context.Context) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "tailscale", "ip", "-4")
	proc.HideWindow(cmd)
	return cmd.Output()
}

// DetectTailscaleIP returns this machine's Tailscale IPv4 address, as reported
// by `tailscale ip -4`, with a 3 second timeout.
func DetectTailscaleIP(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := runTailscaleIP(ctx)
	if err != nil {
		return "", fmt.Errorf("tailscale ip -4: %w", err)
	}
	return parseTailscaleIP(out)
}

// parseTailscaleIP takes the first non-empty line of tailscale output and
// requires it to be an IPv4 address inside 100.64.0.0/10.
func parseTailscaleIP(out []byte) (string, error) {
	for _, line := range strings.Split(string(bytes.TrimSpace(out)), "\n") {
		s := strings.TrimSpace(line)
		if s == "" {
			continue
		}
		// Dotted IPv4 only: reject IPv6 forms, including IPv4-mapped ones.
		ip := net.ParseIP(s)
		if strings.Contains(s, ":") || ip == nil || ip.To4() == nil || !IsTailscaleCGNAT(ip) {
			return "", fmt.Errorf("tailscale address %q is not in 100.64.0.0/10", s)
		}
		return s, nil
	}
	return "", errors.New("tailscale returned no address")
}
