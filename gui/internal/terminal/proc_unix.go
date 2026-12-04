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

func detectChildTask(shellPID int) (bool, string) {
	if shellPID <= 0 {
		return false, ""
	}
	if runtime.GOOS == "linux" {
		if ok, name := detectLinuxProc(shellPID); ok {
			return true, name
		}
	}
	return detectUnixPS(shellPID)
}

func detectLinuxProc(rootPID int) (bool, string) {
	childrenMap := make(map[int][]int)
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return false, ""
	}
	names := make(map[int]string)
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
		childrenMap[ppid] = append(childrenMap[ppid], pid)
		names[pid] = comm
	}
	return walkUnixChildren(rootPID, childrenMap, names)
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

func detectUnixPS(rootPID int) (bool, string) {
	out, err := exec.Command("ps", "-axo", "pid=,ppid=,comm=").Output()
	if err != nil {
		return false, ""
	}
	childrenMap := make(map[int][]int)
	names := make(map[int]string)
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
		childrenMap[ppid] = append(childrenMap[ppid], pid)
		names[pid] = filepath.Base(fields[2])
	}
	return walkUnixChildren(rootPID, childrenMap, names)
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
