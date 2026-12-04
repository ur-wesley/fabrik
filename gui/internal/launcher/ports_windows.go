//go:build windows

package launcher

import (
	"encoding/binary"
	"fmt"
	"net"
	"sort"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

//nolint:gochecknoglobals // Windows lazy DLL handles are process-wide by design; loading once avoids handle leaks.
var (
	iphlpapiDLL             = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetExtendedTcpTable = iphlpapiDLL.NewProc("GetExtendedTcpTable")
)

const (
	tcpTableOwnerPIDListener = 3
	mibTCPStateListen        = 2
	errInsufficientBuffer    = syscall.Errno(122)
)

// mibTCPRowOwnerPID matches Windows MIB_TCPROW_OWNER_PID (6 x DWORD = 24 bytes).
type mibTCPRowOwnerPID struct {
	State      uint32
	LocalAddr  uint32
	LocalPort  uint32
	RemoteAddr uint32
	RemotePort uint32
	OwningPID  uint32
}

// mibTCP6RowOwnerPID matches Windows MIB_TCP6ROW_OWNER_PID (56 bytes).
type mibTCP6RowOwnerPID struct {
	LocalAddr     [16]byte
	LocalScopeID  uint32
	LocalPort     uint32
	RemoteAddr    [16]byte
	RemoteScopeID uint32
	RemotePort    uint32
	State         uint32
	OwningPID     uint32
}

// snapshotListeningPortsByPIDTree discovers active TCP listening ports held by each root PID
// or any of its descendant child processes.
func snapshotListeningPortsByPIDTree(rootPIDs []int) map[int][]ExposedPort {
	result := make(map[int][]ExposedPort, len(rootPIDs))
	if len(rootPIDs) == 0 {
		return result
	}

	children, err := snapshotProcessChildren()
	if err != nil {
		// Fall back to direct root PID matching if process enumeration fails.
		children = nil
	}

	pidToRoots := make(map[int][]int, len(rootPIDs)*4)
	for _, root := range rootPIDs {
		if root <= 0 {
			continue
		}
		collectPIDSubtree(root, children, func(memberPID int) {
			pidToRoots[memberPID] = append(pidToRoots[memberPID], root)
		})
	}
	if len(pidToRoots) == 0 {
		return result
	}

	perRoot := make(map[int]map[string]ExposedPort)
	addPort := func(ownerPID int, ep ExposedPort) {
		roots := pidToRoots[ownerPID]
		if len(roots) == 0 || ep.Port <= 0 {
			return
		}
		key := fmt.Sprintf("%s:%d", ep.Protocol, ep.Port)
		for _, root := range roots {
			byKey := perRoot[root]
			if byKey == nil {
				byKey = make(map[string]ExposedPort)
				perRoot[root] = byKey
			}
			existing, exists := byKey[key]
			if !exists || preferExposedPort(ep, existing) {
				byKey[key] = ep
			}
		}
	}

	for _, ep := range readTCPv4Listeners() {
		addPort(ep.PID, ep)
	}
	for _, ep := range readTCPv6Listeners() {
		addPort(ep.PID, ep)
	}

	for root, byKey := range perRoot {
		list := make([]ExposedPort, 0, len(byKey))
		for _, ep := range byKey {
			list = append(list, ep)
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].Port != list[j].Port {
				return list[i].Port < list[j].Port
			}
			return list[i].Protocol < list[j].Protocol
		})
		result[root] = list
	}
	return result
}

func preferExposedPort(candidate, current ExposedPort) bool {
	// Prefer specific loopback / IPv4 address when dual-stack listeners share the same port.
	cLoop := candidate.Address == "127.0.0.1"
	curLoop := current.Address == "127.0.0.1"
	if cLoop != curLoop {
		return cLoop
	}
	cV4 := net.ParseIP(candidate.Address).To4() != nil
	curV4 := net.ParseIP(current.Address).To4() != nil
	return cV4 && !curV4
}

func snapshotProcessChildren() (map[int][]int, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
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
		return nil, err
	}

	children := make(map[int][]int, 256)
	for {
		pid := int(entry.ProcessID)
		ppid := int(entry.ParentProcessID)
		if pid > 0 && ppid > 0 && pid != ppid {
			children[ppid] = append(children[ppid], pid)
		}
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return children, nil
}

func collectPIDSubtree(rootPID int, children map[int][]int, visit func(int)) {
	queue := []int{rootPID}
	seen := map[int]struct{}{rootPID: {}}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		visit(cur)
		for _, child := range children[cur] {
			if _, ok := seen[child]; ok {
				continue
			}
			seen[child] = struct{}{}
			queue = append(queue, child)
		}
	}
}

func queryExtendedTCPTable(family uint32) ([]byte, error) {
	var size uint32
	r0, _, tblErr := procGetExtendedTcpTable.Call( //nolint:gosec // IP Helper API requires unsafe
		0,
		uintptr(unsafe.Pointer(&size)), //nolint:gosec // G103: Windows IP Helper API requires unsafe pointer conversion
		0,
		uintptr(family),
		uintptr(tcpTableOwnerPIDListener),
		0,
	)
	if tblErr != nil {
		// GetLastError is expected for size-probe API, ignore.
		_ = tblErr
	}
	if r0 != uintptr(errInsufficientBuffer) && r0 != 0 {
		return nil, syscall.Errno(r0)
	}
	if size < 4 {
		return nil, nil
	}
	buf := make([]byte, size)
	r1, _, tblErr := procGetExtendedTcpTable.Call( //nolint:gosec // IP Helper API requires unsafe
		uintptr(unsafe.Pointer(&buf[0])), //nolint:gosec // G103: Windows IP Helper API requires unsafe pointer conversion
		uintptr(unsafe.Pointer(&size)),   //nolint:gosec // G103: Windows IP Helper API requires unsafe pointer conversion
		0,
		uintptr(family),
		uintptr(tcpTableOwnerPIDListener),
		0,
	)
	if tblErr != nil {
		// GetLastError is expected for IP Helper API, ignore.
		_ = tblErr
	}
	if r1 != 0 {
		return nil, syscall.Errno(r1)
	}
	if int(size) <= len(buf) {
		return buf[:size], nil
	}
	return buf, nil
}

func readTCPv4Listeners() []ExposedPort {
	buf, err := queryExtendedTCPTable(windows.AF_INET)
	if err != nil || len(buf) < 4 {
		return nil
	}
	count := int(binary.LittleEndian.Uint32(buf[:4]))
	rowSize := int(unsafe.Sizeof(mibTCPRowOwnerPID{}))
	if count <= 0 || len(buf) < 4+count*rowSize {
		return nil
	}
	out := make([]ExposedPort, 0, count)
	for i := range count {
		offset := 4 + i*rowSize
		row := *(*mibTCPRowOwnerPID)(unsafe.Pointer(&buf[offset])) //nolint:gosec // G103 IP Helper parsing
		if row.State != mibTCPStateListen && row.State != 0 {
			continue
		}
		port := decodeWinPort(row.LocalPort)
		if port <= 0 {
			continue
		}
		ipBytes := [4]byte{}
		binary.LittleEndian.PutUint32(ipBytes[:], row.LocalAddr)
		addr := net.IP(ipBytes[:]).String()
		out = append(out, ExposedPort{
			Port:     port,
			Protocol: "tcp",
			Address:  addr,
			PID:      int(row.OwningPID),
			URL:      formatPortURL(addr, port),
		})
	}
	return out
}

func readTCPv6Listeners() []ExposedPort {
	buf, err := queryExtendedTCPTable(windows.AF_INET6)
	if err != nil || len(buf) < 4 {
		return nil
	}
	count := int(binary.LittleEndian.Uint32(buf[:4]))
	rowSize := int(unsafe.Sizeof(mibTCP6RowOwnerPID{}))
	if count <= 0 || len(buf) < 4+count*rowSize {
		return nil
	}
	out := make([]ExposedPort, 0, count)
	for i := range count {
		offset := 4 + i*rowSize
		row := *(*mibTCP6RowOwnerPID)(unsafe.Pointer(&buf[offset])) //nolint:gosec // G103 IP Helper parsing
		if row.State != mibTCPStateListen && row.State != 0 {
			continue
		}
		port := decodeWinPort(row.LocalPort)
		if port <= 0 {
			continue
		}
		addr := net.IP(row.LocalAddr[:]).String()
		out = append(out, ExposedPort{
			Port:     port,
			Protocol: "tcp",
			Address:  addr,
			PID:      int(row.OwningPID),
			URL:      formatPortURL(addr, port),
		})
	}
	return out
}

func decodeWinPort(raw uint32) int {
	b := byte(raw & 0xFF)
	a := byte((raw >> 8) & 0xFF)
	return int(uint16(b)<<8 | uint16(a))
}

func formatPortURL(addr string, port int) string {
	switch addr {
	case "", "0.0.0.0", "127.0.0.1", "::", "::1":
		return fmt.Sprintf("http://localhost:%d", port)
	default:
		if net.ParseIP(addr).To4() == nil {
			return fmt.Sprintf("http://[%s]:%d", addr, port)
		}
		return fmt.Sprintf("http://%s:%d", addr, port)
	}
}
