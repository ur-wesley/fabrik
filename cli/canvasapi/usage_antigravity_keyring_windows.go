//go:build windows

package canvasapi

import (
	"context"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

//nolint:govet // field order mirrors the Windows CREDENTIALW ABI; reordering misreads keyring memory.
type winCredentialW struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

//nolint:gochecknoglobals // lazy-loaded Windows API handles, intentionally package-level.
var (
	advapi32DLL  = windows.NewLazySystemDLL("advapi32.dll")
	procCredRead = advapi32DLL.NewProc("CredReadW")
	procCredFree = advapi32DLL.NewProc("CredFree")
)

func readSystemAntigravityKeyring(_ context.Context) string {
	targetPtr, err := syscall.UTF16PtrFromString("gemini:antigravity")
	if err != nil {
		return ""
	}
	var cred *winCredentialW
	//nolint:errcheck,gosec // r1/cred carry the failure signal; Call's errno duplicates r1==0.
	r1, _, _ := procCredRead.Call(
		uintptr(unsafe.Pointer(targetPtr)),
		1, // CRED_TYPE_GENERIC
		0,
		uintptr(unsafe.Pointer(&cred)),
	)
	if r1 == 0 || cred == nil {
		return ""
	}
	defer func() {
		//nolint:errcheck,gosec // best-effort: freeing keyring memory; nothing to do on failure.
		procCredFree.Call(uintptr(unsafe.Pointer(cred)))
	}()
	if cred.CredentialBlob == nil || cred.CredentialBlobSize == 0 {
		return ""
	}
	//nolint:gosec // G103: Windows CREDENTIALW blob read; length comes from CredentialBlobSize.
	blob := unsafe.Slice(cred.CredentialBlob, cred.CredentialBlobSize)
	return string(blob)
}
