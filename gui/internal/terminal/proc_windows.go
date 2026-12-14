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

// processTable is one point-in-time snapshot of the local process table. A
// manager reuses a single snapshot for every open terminal session within one
// poll tick, so N shells cost one toolhelp snapshot instead of N.
type processTable struct {
	children map[uint32][]procNode
}

// snapshotProcessTable walks the process table once.
func snapshotProcessTable() (*processTable, bool) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, false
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
		return nil, false
	}

	table := &processTable{children: make(map[uint32][]procNode)}
	for {
		exe := windows.UTF16ToString(entry.ExeFile[:])
		lower := strings.ToLower(exe)
		if !ignoredConsoleHelpers[lower] && entry.ProcessID != 0 {
			table.children[entry.ParentProcessID] = append(
				table.children[entry.ParentProcessID],
				procNode{pid: entry.ProcessID, ppid: entry.ParentProcessID, name: exe},
			)
		}
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return table, true
}

// childTask reports the deepest running descendant of rootPID in this snapshot.
func (t *processTable) childTask(rootPID int) (bool, string) {
	if t == nil || rootPID <= 0 || rootPID > math.MaxUint32 {
		return false, ""
	}
	return resolveDeepestChild(uint32(rootPID), t.children)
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
