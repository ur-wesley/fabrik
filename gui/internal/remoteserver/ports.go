package remoteserver

import (
	"cmp"
	"encoding/hex"
	"net"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// RemotePortsChangedEvent is emitted on the server broadcaster when the set of listening TCP ports changes.
// It is delivered only to devices with CapPortForward while the server-wide PortForward ceiling is on.
const RemotePortsChangedEvent = "remote-ports-changed"

// portPollInterval is how often the PortWatcher re-reads the listening ports while an authorized device is
// connected.
const portPollInterval = 2 * time.Second

// ListeningPort is one TCP port accepting connections on this host.
type ListeningPort struct {
	Port    int    `json:"port"`
	Bind    string `json:"bind"`
	Process string `json:"process"`
	PID     int    `json:"pid,omitempty"`
	Scheme  string `json:"scheme,omitempty"`

	// inode is the Linux socket inode used to resolve the owning process. It is never exported.
	inode string
}

// ListListeningPorts returns the TCP ports in LISTEN state, excluding excludePort and this process's own
// sockets. The result is sorted by port and then bind address.
func ListListeningPorts(excludePort int) ([]ListeningPort, error) {
	ports, err := listListeningPorts(excludePort)
	if err != nil {
		return nil, err
	}
	return sortListeningPorts(ports), nil
}

// schemeForPort guesses the URL scheme a typical service on port would speak. It is advisory only.
func schemeForPort(port int) string {
	switch port {
	case 443, 8443, 9443:
		return "https"
	case 80, 3000, 4200, 5000, 5173, 8000, 8080, 8888:
		return "http"
	default:
		return ""
	}
}

// isWildcardBind reports whether bind is the IPv4 or IPv6 wildcard address.
func isWildcardBind(bind string) bool {
	return bind == "0.0.0.0" || bind == "::"
}

// isInternalMCPDaemonCmdline reports whether a /proc/<pid>/cmdline belongs to the internal Fabrik MCP daemon,
// `fabrik mcp serve`. That daemon serves agent tool calls over a private loopback socket, so its port is an
// implementation detail and must never be offered as a forwardable port. cmdline is argv with NUL separators and
// a trailing NUL; the executable is matched by base name so a versioned or symlinked install still matches.
func isInternalMCPDaemonCmdline(cmdline []byte) bool {
	args := splitProcCmdline(cmdline)
	if len(args) < 3 {
		return false
	}
	if !isFabrikExecutable(args[0]) {
		return false
	}
	return args[1] == "mcp" && args[2] == "serve"
}

// splitProcCmdline splits a NUL-separated /proc/<pid>/cmdline into argv, dropping the empty tail.
func splitProcCmdline(cmdline []byte) []string {
	var args []string
	for _, field := range strings.Split(string(cmdline), "\x00") {
		if field == "" {
			continue
		}
		args = append(args, field)
	}
	return args
}

// isFabrikExecutable reports whether argv0 names the fabrik binary, handling
// both POSIX and Windows path separators regardless of the host OS.
func isFabrikExecutable(argv0 string) bool {
	name := strings.ToLower(path.Base(strings.ReplaceAll(argv0, "\\", "/")))
	return name == "fabrik" || name == "fabrik.exe"
}

// parseProcNetTCP parses /proc/net/tcp (ipv6 false) or /proc/net/tcp6 (ipv6 true). It keeps only sockets in
// LISTEN state (0A) and deduplicates a port bound on both a wildcard and a specific address, preferring the
// specific one. Malformed lines are skipped. It is pure so tests can run it on any platform.
func parseProcNetTCP(data []byte, ipv6 bool) []ListeningPort {
	seen := make(map[int]int)
	out := make([]ListeningPort, 0)
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 10 || fields[3] != "0A" {
			continue
		}
		bind, port, ok := parseProcLocalAddr(fields[1], ipv6)
		if !ok {
			continue
		}
		lp := ListeningPort{Port: port, Bind: bind, Scheme: schemeForPort(port)}
		if fields[9] != "0" {
			lp.inode = fields[9]
		}
		if idx, dup := seen[port]; dup {
			if isWildcardBind(out[idx].Bind) && !isWildcardBind(lp.Bind) {
				out[idx] = lp
			}
			continue
		}
		seen[port] = len(out)
		out = append(out, lp)
	}
	return out
}

// parseProcLocalAddr decodes a /proc/net/tcp local_address field ("HEXIP:HEXPORT").
func parseProcLocalAddr(field string, ipv6 bool) (string, int, bool) {
	addrHex, portHex, ok := strings.Cut(field, ":")
	if !ok {
		return "", 0, false
	}
	ip := decodeProcIP(addrHex, ipv6)
	if ip == nil {
		return "", 0, false
	}
	port, err := strconv.ParseUint(portHex, 16, 16)
	if err != nil || port == 0 {
		return "", 0, false
	}
	return ip.String(), int(port), true
}

// decodeProcIP decodes the kernel's address encoding. Each 32-bit word is stored little-endian, so the bytes
// of every 4-byte group are reversed.
func decodeProcIP(addrHex string, ipv6 bool) net.IP {
	raw, err := hex.DecodeString(addrHex)
	if err != nil {
		return nil
	}
	if ipv6 {
		if len(raw) != net.IPv6len {
			return nil
		}
		for i := 0; i < len(raw); i += 4 {
			raw[i], raw[i+3] = raw[i+3], raw[i]
			raw[i+1], raw[i+2] = raw[i+2], raw[i+1]
		}
		return net.IP(raw)
	}
	if len(raw) != net.IPv4len {
		return nil
	}
	raw[0], raw[3] = raw[3], raw[0]
	raw[1], raw[2] = raw[2], raw[1]
	return net.IP(raw)
}

// mergeListeningPorts merges entries from several files, keeping one per port and preferring a specific bind
// over a wildcard. excludePort is dropped.
func mergeListeningPorts(in []ListeningPort, excludePort int) []ListeningPort {
	seen := make(map[int]int, len(in))
	out := make([]ListeningPort, 0, len(in))
	for _, p := range in {
		if p.Port <= 0 || p.Port == excludePort {
			continue
		}
		if idx, dup := seen[p.Port]; dup {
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

// sortListeningPorts sorts ports by port, then bind address, so a diff is stable.
func sortListeningPorts(ports []ListeningPort) []ListeningPort {
	slices.SortFunc(ports, func(a, b ListeningPort) int {
		if c := cmp.Compare(a.Port, b.Port); c != 0 {
			return c
		}
		return cmp.Compare(a.Bind, b.Bind)
	})
	return ports
}

// hasPortForwardClient reports whether at least one live connection belongs to a device that currently has
// CapPortForward. Permissions are read fresh so a change applies on the next poll.
func (s *Server) hasPortForwardClient() bool {
	s.mu.Lock()
	conns := make([]*conn, 0)
	for _, set := range s.conns {
		for c := range set {
			conns = append(conns, c)
		}
	}
	s.mu.Unlock()
	for _, c := range conns {
		dev, found, err := s.devices.Lookup(c.token)
		if err != nil || !found {
			continue
		}
		if dev.EffectivePermissions().Has(CapPortForward) {
			return true
		}
	}
	return false
}

// PortWatcher polls the listening ports and emits RemotePortsChangedEvent when they change. It pauses while no
// connected device may use port forwarding, so an idle server does no scanning.
type PortWatcher struct {
	interval time.Duration
	enabled  func() bool
	active   func() bool
	list     func(excludePort int) ([]ListeningPort, error)
	exclude  func() int
	emit     func([]ListeningPort)

	stopCh chan struct{}
	done   chan struct{}
	once   sync.Once

	last []ListeningPort
	live bool
}

// startPortWatcher starts a watcher for s. It only scans while PortForward is enabled and an authorized device
// is connected.
func startPortWatcher(s *Server) *PortWatcher {
	w := &PortWatcher{
		interval: portPollInterval,
		enabled:  func() bool { return s.cfg.PortForwardEnabled() },
		active:   s.hasPortForwardClient,
		list:     ListListeningPorts,
		exclude:  s.listenPort,
		emit: func(ports []ListeningPort) {
			s.deps.Broadcaster.Emit(RemotePortsChangedEvent, ports)
		},
		stopCh: make(chan struct{}),
		done:   make(chan struct{}),
	}
	go w.run()
	return w
}

// stop ends the watcher and waits for its loop to exit.
func (w *PortWatcher) stop() {
	w.once.Do(func() { close(w.stopCh) })
	<-w.done
}

func (w *PortWatcher) run() {
	defer close(w.done)
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-w.stopCh:
			return
		case <-ticker.C:
		}
		w.poll()
	}
}

// poll performs one scan and emits only on a change. It is a no-op while forwarding is disabled or no
// authorized device is connected.
func (w *PortWatcher) poll() {
	if !w.enabled() || !w.active() {
		w.live = false
		w.last = nil
		return
	}
	ports, err := w.list(w.exclude())
	if err != nil {
		return
	}
	ports = sortListeningPorts(append([]ListeningPort(nil), ports...))
	if w.live && slices.Equal(ports, w.last) {
		return
	}
	if !w.live && len(ports) == 0 {
		w.live = true
		w.last = ports
		return
	}
	w.live = true
	w.last = ports
	w.emit(ports)
}
