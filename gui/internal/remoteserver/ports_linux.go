//go:build linux

package remoteserver

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// procOwner is the process that owns a socket inode.
type procOwner struct {
	pid     int
	process string
}

// listListeningPorts parses /proc/net/tcp and /proc/net/tcp6, merges dual-stack binds by port, resolves the
// owning process best-effort from /proc/<pid>/fd, and drops excludePort and this process's own sockets.
func listListeningPorts(excludePort int) ([]ListeningPort, error) {
	var all []ListeningPort
	for _, src := range []struct {
		path string
		ipv6 bool
	}{
		{path: "/proc/net/tcp", ipv6: false},
		{path: "/proc/net/tcp6", ipv6: true},
	} {
		data, err := os.ReadFile(src.path)
		if err != nil {
			continue
		}
		all = append(all, parseProcNetTCP(data, src.ipv6)...)
	}

	merged := mergeListeningPorts(all, excludePort)
	owners := resolveProcSocketOwners(merged)
	self := os.Getpid()
	daemonMemo := make(map[int]bool, len(owners))
	out := make([]ListeningPort, 0, len(merged))
	for _, p := range merged {
		if owner, ok := owners[p.inode]; ok {
			p.PID = owner.pid
			p.Process = owner.process
			if p.PID == self {
				continue
			}
			// The internal Fabrik MCP daemon (`fabrik mcp serve`) listens on a private socket. Its port is an
			// implementation detail, so it is never offered as forwardable. The cmdline is read once per
			// owning PID: one read per resolved owner per scan.
			isDaemon, checked := daemonMemo[p.PID]
			if !checked {
				isDaemon = procIsInternalMCPDaemon(p.PID)
				daemonMemo[p.PID] = isDaemon
			}
			if isDaemon {
				continue
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// procIsInternalMCPDaemon reports whether pid runs the internal Fabrik MCP daemon. It is best-effort: an
// unreadable cmdline (a process that exited, or a /proc mounted without hidepid access) is not a daemon.
func procIsInternalMCPDaemon(pid int) bool {
	raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cmdline"))
	if err != nil {
		return false
	}
	return isInternalMCPDaemonCmdline(raw)
}

// resolveProcSocketOwners maps socket inodes to their owning process. It is best-effort: unreadable
// /proc/<pid> entries are skipped and an unresolved inode is simply absent from the result.
func resolveProcSocketOwners(ports []ListeningPort) map[string]procOwner {
	want := make(map[string]struct{}, len(ports))
	for _, p := range ports {
		if p.inode != "" {
			want[p.inode] = struct{}{}
		}
	}
	owners := make(map[string]procOwner, len(want))
	if len(want) == 0 {
		return owners
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return owners
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, err := strconv.Atoi(entry.Name()); err != nil {
			continue
		}
		fdDir := filepath.Join("/proc", entry.Name(), "fd")
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue
		}
		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
			if err != nil {
				continue
			}
			inode, ok := socketInode(link)
			if !ok {
				continue
			}
			if _, needed := want[inode]; !needed {
				continue
			}
			if _, seen := owners[inode]; seen {
				continue
			}
			pid, err := strconv.Atoi(entry.Name())
			if err != nil {
				continue
			}
			comm, _ := os.ReadFile(filepath.Join("/proc", entry.Name(), "comm"))
			owners[inode] = procOwner{pid: pid, process: strings.TrimSpace(string(comm))}
		}
		if len(owners) >= len(want) {
			break
		}
	}
	return owners
}

// socketInode extracts the inode from a "socket:[123]" fd link.
func socketInode(link string) (string, bool) {
	const prefix = "socket:["
	if !strings.HasPrefix(link, prefix) || !strings.HasSuffix(link, "]") {
		return "", false
	}
	return link[len(prefix) : len(link)-1], true
}
