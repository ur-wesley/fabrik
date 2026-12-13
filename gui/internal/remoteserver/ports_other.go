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

	"github.com/ur-wesley/fabrik/gui/internal/proc"
)

// portCommandTimeout bounds the external lsof/netstat calls so a hung child cannot stall the watcher.
const portCommandTimeout = 3 * time.Second

// listListeningPorts is a best-effort fallback for non-Linux hosts. It never fails the caller: an unavailable
// tool or an unparseable line yields an empty list.
func listListeningPorts(excludePort int) ([]ListeningPort, error) {
	switch runtime.GOOS {
	case "windows":
		// Ask for both families: `-p tcp` reports only IPv4 rows, so a listener on [::1]:5173 (Vite, Next and
		// Node 17+ default) is missing from it.
		var all []ListeningPort
		for _, proto := range []string{"tcp", "tcpv6"} {
			out, ok := runPortsCommand("netstat", "-ano", "-p", proto)
			if !ok {
				continue
			}
			all = append(all, parseNetstatListening(string(out))...)
		}
		return dedupeListeningPorts(all, excludePort), nil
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
	cmd := exec.CommandContext(ctx, name, args...)
	proc.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	return out, true
}

// parseNetstatListening parses `netstat -ano -p tcp` and `-p tcpv6` output. The state column is translated by
// netstat (German prints ABHÖREN, French ÉCOUTE), so a listening row is recognised by its peer instead: only a
// socket that accepts connections has none, printed as 0.0.0.0:0, [::]:0 or *:*.
func parseNetstatListening(out string) []ListeningPort {
	var ports []ListeningPort
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.EqualFold(fields[0], "TCP") {
			continue
		}
		if !isNetstatListenForeign(fields[2]) {
			continue
		}
		// A listening row always carries a state token and the owning PID in its last column. A row without
		// them is not a socket row (a header, or a localized summary line).
		if fields[3] == "" || !isNumericPID(fields[len(fields)-1]) {
			continue
		}
		bind, port, ok := splitListeningAddr(fields[1])
		if !ok {
			continue
		}
		pid, _ := strconv.Atoi(fields[len(fields)-1])
		ports = append(ports, ListeningPort{Port: port, Bind: bind, PID: pid, Scheme: schemeForPort(port)})
	}
	return ports
}

// isNetstatListenForeign reports whether a netstat foreign-address column is the placeholder a listening socket
// shows: a wildcard address with port 0. An established or closing socket names its peer there instead, which
// also keeps TIME_WAIT, CLOSE_WAIT, FIN_WAIT_*, SYN_* and ESTABLISHED rows out without reading the state name.
func isNetstatListenForeign(foreign string) bool {
	switch foreign {
	case "0.0.0.0:0", "[::]:0", "*:*":
		return true
	default:
		return false
	}
}

// isNumericPID reports whether field is a non-empty decimal PID.
func isNumericPID(field string) bool {
	if field == "" {
		return false
	}
	_, err := strconv.Atoi(field)
	return err == nil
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
