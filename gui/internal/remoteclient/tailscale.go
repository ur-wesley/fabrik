package remoteclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/proc"
)

// ErrNoTailscale means the tailscale command is not installed or not on PATH.
var ErrNoTailscale = errors.New("tailscale not found")

const (
	tailscaleTimeout   = 3 * time.Second
	tailscaleCacheFor  = 30 * time.Second
	tailscalePeerLimit = 100
)

// tailscaleCGNAT is the range Tailscale assigns IPv4 addresses from.
var tailscaleCGNAT = netip.MustParsePrefix("100.64.0.0/10")

// tailscaleCandidates lists the commands to try, in order: the PATH name, then the default install location
// for goos. programFiles is the Windows %ProgramFiles% value.
func tailscaleCandidates(goos, programFiles string) []string {
	out := []string{"tailscale"}
	switch goos {
	case "windows":
		if programFiles != "" {
			out = append(out, strings.TrimRight(programFiles, "\\/")+"\\Tailscale\\tailscale.exe")
		}
	case "darwin":
		out = append(out, "/Applications/Tailscale.app/Contents/MacOS/Tailscale")
	}
	return out
}

// runTailscaleStatus runs `tailscale status --json` with the first candidate that exists. It is a package var
// so tests can substitute the output.
var runTailscaleStatus = func(ctx context.Context) ([]byte, error) {
	var lastErr error
	for _, bin := range tailscaleCandidates(runtime.GOOS, os.Getenv("ProgramFiles")) {
		cmd := exec.CommandContext(ctx, bin, "status", "--json")
		proc.HideWindow(cmd)
		out, err := cmd.Output()
		if err == nil {
			return out, nil
		}
		if !errors.Is(err, exec.ErrNotFound) && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = exec.ErrNotFound
	}
	return nil, lastErr
}

// TailscalePeers returns the first 100 online peers' Tailscale IPv4 addresses. It runs the command with a 3 second
// timeout. A missing binary returns ErrNoTailscale: the PATH lookup fails with exec.ErrNotFound, while a candidate
// path that does not exist (the default install location on Windows or macOS) fails with fs.ErrNotExist.
func TailscalePeers(ctx context.Context) ([]netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, tailscaleTimeout)
	defer cancel()
	raw, err := runTailscaleStatus(ctx)
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
			return nil, ErrNoTailscale
		}
		return nil, fmt.Errorf("tailscale status: %w", err)
	}
	return parseTailscalePeers(raw)
}

// tailscaleStatus is the part of `tailscale status --json` the discovery client reads.
type tailscaleStatus struct {
	Peer map[string]struct {
		Online       bool     `json:"Online"`
		TailscaleIPs []string `json:"TailscaleIPs"`
	} `json:"Peer"`
}

// parseTailscalePeers keeps online peers and their first 100.x IPv4 address, in a stable order.
func parseTailscalePeers(raw []byte) ([]netip.Addr, error) {
	var st tailscaleStatus
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, fmt.Errorf("parse tailscale status: %w", err)
	}
	keys := make([]string, 0, len(st.Peer))
	for k := range st.Peer {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]netip.Addr, 0, len(keys))
	for _, k := range keys {
		if len(out) == tailscalePeerLimit {
			break
		}
		peer := st.Peer[k]
		if !peer.Online {
			continue
		}
		for _, text := range peer.TailscaleIPs {
			addr, err := netip.ParseAddr(text)
			if err != nil || !addr.Is4() || !tailscaleCGNAT.Contains(addr) {
				continue
			}
			out = append(out, addr)
			break
		}
	}
	return out, nil
}

// peerCache runs the peer lookup at most once per tailscaleCacheFor. Callers share the cached result.
type peerCache struct {
	mu    sync.Mutex
	fetch func(context.Context) ([]netip.Addr, error)
	now   func() time.Time
	ok    bool
	at    time.Time
	peers []netip.Addr
	err   error
}

func (c *peerCache) get(ctx context.Context) ([]netip.Addr, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ok && c.now().Sub(c.at) < tailscaleCacheFor {
		return c.peers, c.err
	}
	c.peers, c.err = c.fetch(ctx)
	c.at = c.now()
	c.ok = true
	return c.peers, c.err
}
