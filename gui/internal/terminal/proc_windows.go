//go:build windows

package terminal

import (
	"context"
	"math"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"github.com/ur-wesley/fabrik/gui/internal/proc"
	"golang.org/x/sys/windows"
)

func terminateTerminalPIDTree(pid int) {
	if pid <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	//nolint:gosec // G204: fixed taskkill binary with numeric PID to clean up terminal shell descendants.
	cmd := exec.CommandContext(ctx, "taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")
	proc.HideWindow(cmd)
	_ = cmd.Run()
}

type procNode struct {
	name string
	pid  uint32
	ppid uint32
}

//nolint:gochecknoglobals // process-wide helper table; immutable after init, safe for concurrent reads.
var ignoredConsoleHelpers = map[string]bool{
	"conhost.exe":     true,
	"openconsole.exe": true,
	"wlclipboard.exe": true,
}

func detectChildTask(shellPID int) (bool, string) {
	if shellPID <= 0 || shellPID > math.MaxUint32 {
		return false, ""
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, ""
	}
	defer func() {
		if err := windows.CloseHandle(snap); err != nil {
			// Best-effort cleanup; nothing to report.
			_ = err
		}
	}()

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return false, ""
	}

	childrenOf := make(map[uint32][]procNode)
	for {
		exe := windows.UTF16ToString(entry.ExeFile[:])
		lower := strings.ToLower(exe)
		if !ignoredConsoleHelpers[lower] && entry.ProcessID != 0 {
			childrenOf[entry.ParentProcessID] = append(childrenOf[entry.ParentProcessID], procNode{
				pid:  entry.ProcessID,
				ppid: entry.ParentProcessID,
				name: exe,
			})
		}
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}

	return resolveDeepestChild(uint32(shellPID), childrenOf)
}

func resolveDeepestChild(rootPID uint32, childrenOf map[uint32][]procNode) (bool, string) {
	queue := append([]procNode(nil), childrenOf[rootPID]...)
	if len(queue) == 0 {
		return false, ""
	}
	visited := map[uint32]bool{rootPID: true}
	deepestName := ""
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if visited[cur.pid] {
			continue
		}
		visited[cur.pid] = true
		deepestName = cleanCommandName(cur.name)
		for _, child := range childrenOf[cur.pid] {
			if !visited[child.pid] {
				queue = append(queue, child)
			}
		}
	}
	if deepestName == "" {
		return false, ""
	}
	return true, deepestName
}

func cleanCommandName(raw string) string {
	base := filepath.Base(strings.TrimSpace(raw))
	ext := filepath.Ext(base)
	if strings.EqualFold(ext, ".exe") || strings.EqualFold(ext, ".cmd") || strings.EqualFold(ext, ".bat") {
		base = strings.TrimSuffix(base, ext)
	}
	return base
}
