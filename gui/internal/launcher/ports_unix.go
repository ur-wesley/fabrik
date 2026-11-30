//go:build !windows

package launcher

import (
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// snapshotListeningPortsByPIDTree discovers active TCP listening ports held by each root PID
// or its child processes via /proc on Linux, returning empty gracefully on unsupported platforms.
func snapshotListeningPortsByPIDTree(rootPIDs []int) map[int][]ExposedPort {
	result := make(map[int][]ExposedPort, len(rootPIDs))
	if len(rootPIDs) == 0 {
		return result
	}
	if _, err := os.Stat("/proc/net/tcp"); err != nil {
		return result
	}

	inodeListeners := readProcNetTCPListeners("/proc/net/tcp", false)
	for k, v := range readProcNetTCPListeners("/proc/net/tcp6", true) {
		if _, exists := inodeListeners[k]; !exists {
			inodeListeners[k] = v
		}
	}
	if len(inodeListeners) == 0 {
		return result
	}

	children := readProcChildren()
	for _, root := range rootPIDs {
		if root <= 0 {
			continue
		}
		seenPort := make(map[int]ExposedPort)
		for _, member := range collectProcSubtree(root, children) {
			fdDir := fmt.Sprintf("/proc/%d/fd", member)
			entries, err := os.ReadDir(fdDir)
			if err != nil {
				continue
			}
			for _, ent := range entries {
				target, err := os.Readlink(filepath.Join(fdDir, ent.Name()))
				if err != nil || !strings.HasPrefix(target, "socket:[") || !strings.HasSuffix(target, "]") {
					continue
				}
				inode := strings.TrimSuffix(strings.TrimPrefix(target, "socket:["), "]")
				ep, ok := inodeListeners[inode]
				if !ok {
					continue
				}
				ep.PID = member
				if _, exists := seenPort[ep.Port]; !exists {
					seenPort[ep.Port] = ep
				}
			}
		}
		if len(seenPort) > 0 {
			list := make([]ExposedPort, 0, len(seenPort))
			for _, ep := range seenPort {
				list = append(list, ep)
			}
			sort.Slice(list, func(i, j int) bool { return list[i].Port < list[j].Port })
			result[root] = list
		}
	}
	return result
}

func readProcNetTCPListeners(path string, isV6 bool) map[string]ExposedPort {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	out := make(map[string]ExposedPort)
	lines := strings.Split(string(data), "\n")
	for _, line := range lines[1:] {
		fields := strings.Fields(line)
		if len(fields) < 10 || fields[3] != "0A" { // 0A == TCP_LISTEN
			continue
		}
		hostHex, portHex, ok := strings.Cut(fields[1], ":")
		if !ok {
			continue
		}
		p, err := strconv.ParseInt(portHex, 16, 32)
		if err != nil || p <= 0 {
			continue
		}
		addr := decodeProcHexIP(hostHex, isV6)
		inode := fields[9]
		out[inode] = ExposedPort{
			Port:     int(p),
			Protocol: "tcp",
			Address:  addr,
			URL:      formatUnixPortURL(addr, int(p)),
		}
	}
	return out
}

func decodeProcHexIP(hexStr string, isV6 bool) string {
	if !isV6 && len(hexStr) == 8 {
		v, err := strconv.ParseUint(hexStr, 16, 32)
		if err == nil {
			ip := net.IPv4(byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
			return ip.String()
		}
	}
	if isV6 && len(hexStr) == 32 {
		ip := make(net.IP, net.IPv6len)
		ok := true
		for i := range 4 {
			word, err := strconv.ParseUint(hexStr[i*8:(i+1)*8], 16, 32)
			if err != nil {
				ok = false
				break
			}
			binary.NativeEndian.PutUint32(ip[i*4:(i+1)*4], uint32(word))
		}
		if ok {
			return ip.String()
		}
	}
	return "::"
}

func formatUnixPortURL(addr string, port int) string {
	switch addr {
	case "", "0.0.0.0", "127.0.0.1", "::", "::1":
		return fmt.Sprintf("http://localhost:%d", port)
	default:
		return fmt.Sprintf("http://%s:%d", addr, port)
	}
}

func readProcChildren() map[int][]int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	children := make(map[int][]int, 128)
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(ent.Name())
		if err != nil || pid <= 0 {
			continue
		}
		raw, err := os.ReadFile(filepath.Join("/proc", ent.Name(), "stat"))
		if err != nil {
			continue
		}
		text := string(raw)
		rp := strings.LastIndex(text, ")")
		if rp < 0 || rp+2 >= len(text) {
			continue
		}
		rest := strings.Fields(text[rp+2:])
		if len(rest) < 2 {
			continue
		}
		ppid, err := strconv.Atoi(rest[1])
		if err == nil && ppid > 0 && ppid != pid {
			children[ppid] = append(children[ppid], pid)
		}
	}
	return children
}

func collectProcSubtree(root int, children map[int][]int) []int {
	queue := []int{root}
	seen := map[int]struct{}{root: {}}
	var out []int
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		out = append(out, cur)
		for _, child := range children[cur] {
			if _, ok := seen[child]; ok {
				continue
			}
			seen[child] = struct{}{}
			queue = append(queue, child)
		}
	}
	return out
}
