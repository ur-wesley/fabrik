//go:build windows

package terminal

import (
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

type procNode struct {
	pid  uint32
	ppid uint32
	name string
}

var ignoredConsoleHelpers = map[string]bool{
	"conhost.exe":     true,
	"openconsole.exe": true,
	"wlclipboard.exe": true,
}

func detectChildTask(shellPID int) (bool, string) {
	if shellPID <= 0 {
		return false, ""
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, ""
	}
	defer windows.CloseHandle(snap)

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
