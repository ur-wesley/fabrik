//go:build !windows

package terminal

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

func terminateTerminalPIDTree(pid int) {
	if pid <= 0 {
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
}

// processTable is one point-in-time snapshot of the local process table. A
// manager reuses a single snapshot for every open terminal session within one
// poll tick, so N shells cost one /proc or `ps` read instead of N.
type processTable struct {
	children map[int][]int
	names    map[int]string
}

// snapshotProcessTable reads the whole process table once. On Linux /proc is
// authoritative even when the scanned shell has no child; `ps` is only a
// fallback for /proc-less systems and non-Linux Unix.
func snapshotProcessTable() (*processTable, bool) {
	if runtime.GOOS == "linux" {
		if table, ok := readLinuxProcTable(); ok {
			return table, true
		}
	}
	return readUnixPSTable()
}

func readLinuxProcTable() (*processTable, bool) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, false
	}
	table := &processTable{
		children: make(map[int][]int, len(entries)),
		names:    make(map[int]string, len(entries)),
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		statBytes, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "stat"))
		if err != nil {
			continue
		}
		ppid, comm, ok := parseLinuxStat(string(statBytes))
		if !ok {
			continue
		}
		table.children[ppid] = append(table.children[ppid], pid)
		table.names[pid] = comm
	}
	return table, true
}

func readUnixPSTable() (*processTable, bool) {
	out, err := exec.Command("ps", "-axo", "pid=,ppid=,comm=").Output()
	if err != nil {
		return nil, false
	}
	table := &processTable{
		children: make(map[int][]int),
		names:    make(map[int]string),
	}
	for _, line := range bytes.Split(out, []byte{'\n'}) {
		fields := strings.Fields(string(line))
		if len(fields) < 3 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		if err1 != nil || err2 != nil {
			continue
		}
		table.children[ppid] = append(table.children[ppid], pid)
		table.names[pid] = filepath.Base(fields[2])
	}
	return table, true
}

// childTask reports the deepest running descendant of rootPID in this snapshot.
func (t *processTable) childTask(rootPID int) (bool, string) {
	if t == nil || rootPID <= 0 {
		return false, ""
	}
	return walkUnixChildren(rootPID, t.children, t.names)
}

func parseLinuxStat(raw string) (ppid int, comm string, ok bool) {
	openIdx := strings.IndexByte(raw, '(')
	closeIdx := strings.LastIndexByte(raw, ')')
	if openIdx < 0 || closeIdx <= openIdx+1 || closeIdx+2 >= len(raw) {
		return 0, "", false
	}
	comm = raw[openIdx+1 : closeIdx]
	rest := strings.Fields(raw[closeIdx+2:])
	if len(rest) < 2 {
		return 0, "", false
	}
	parsed, err := strconv.Atoi(rest[1])
	if err != nil {
		return 0, "", false
	}
	return parsed, comm, true
}

func walkUnixChildren(rootPID int, childrenMap map[int][]int, names map[int]string) (bool, string) {
	queue := append([]int(nil), childrenMap[rootPID]...)
	if len(queue) == 0 {
		return false, ""
	}
	visited := map[int]bool{rootPID: true}
	deepest := ""
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if visited[cur] {
			continue
		}
		visited[cur] = true
		if n := strings.TrimSpace(names[cur]); n != "" {
			deepest = filepath.Base(n)
		}
		for _, child := range childrenMap[cur] {
			if !visited[child] {
				queue = append(queue, child)
			}
		}
	}
	if deepest == "" {
		return false, ""
	}
	return true, deepest
}
