//go:build !linux

package remoteserver

import (
	"context"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// portCommandTimeout bounds the external lsof/netstat calls so a hung child cannot stall the watcher.
const portCommandTimeout = 3 * time.Second

// listListeningPorts is a best-effort fallback for non-Linux hosts. It never fails the caller: an unavailable
// tool or an unparseable line yields an empty list.
func listListeningPorts(excludePort int) ([]ListeningPort, error) {
	switch runtime.GOOS {
	case "windows":
		out, ok := runPortsCommand("netstat", "-ano", "-p", "tcp")
		if !ok {
			return nil, nil
		}
		return dedupeListeningPorts(parseNetstatListening(string(out)), excludePort), nil
	case "darwin":
		out, ok := runPortsCommand("lsof", "-nP", "-iTCP", "-sTCP:LISTEN")
		if !ok {
			return nil, nil
		}
		return dedupeListeningPorts(parseLsofListening(string(out)), excludePort), nil
	default:
		return nil, nil
	}
}

// runPortsCommand runs an external port lister with a bounded timeout.
func runPortsCommand(name string, args ...string) ([]byte, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), portCommandTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return nil, false
	}
	return out, true
}

// parseNetstatListening parses `netstat -ano -p tcp` output.
func parseNetstatListening(out string) []ListeningPort {
	var ports []ListeningPort
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.EqualFold(fields[0], "TCP") || !strings.EqualFold(fields[3], "LISTENING") {
			continue
		}
		bind, port, ok := splitListeningAddr(fields[1])
		if !ok {
			continue
		}
		pid, _ := strconv.Atoi(fields[4])
		ports = append(ports, ListeningPort{Port: port, Bind: bind, PID: pid, Scheme: schemeForPort(port)})
	}
	return ports
}

// parseLsofListening parses `lsof -nP -iTCP -sTCP:LISTEN` output.
func parseLsofListening(out string) []ListeningPort {
	var ports []ListeningPort
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.EqualFold(fields[len(fields)-1], "(LISTEN)") {
			continue
		}
		bind, port, ok := splitListeningAddr(fields[len(fields)-2])
		if !ok {
			continue
		}
		pid, _ := strconv.Atoi(fields[1])
		ports = append(ports, ListeningPort{
			Port:    port,
			Bind:    bind,
			Process: fields[0],
			PID:     pid,
			Scheme:  schemeForPort(port),
		})
	}
	return ports
}

// dedupeListeningPorts keeps one entry per port, preferring a specific bind over a wildcard, and drops
// excludePort, this process's own sockets, and unparseable ports.
func dedupeListeningPorts(in []ListeningPort, excludePort int) []ListeningPort {
	self := os.Getpid()
	seen := make(map[int]int, len(in))
	out := make([]ListeningPort, 0, len(in))
	for _, p := range in {
		if p.Port <= 0 || p.Port == excludePort || p.PID == self {
			continue
		}
		if idx, ok := seen[p.Port]; ok {
			if isWildcardBind(out[idx].Bind) && !isWildcardBind(p.Bind) {
				out[idx] = p
			}
			continue
		}
		seen[p.Port] = len(out)
		out = append(out, p)
	}
	return out
}

// splitListeningAddr splits "host:port", handling bracketed IPv6 and lsof's "*" wildcard.
func splitListeningAddr(addr string) (string, int, bool) {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return "", 0, false
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return "", 0, false
	}
	switch host {
	case "":
		host = "0.0.0.0"
	case "*":
		host = "0.0.0.0"
	}
	return host, port, true
}
