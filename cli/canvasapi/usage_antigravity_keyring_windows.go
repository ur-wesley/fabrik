//go:build windows

package canvasapi

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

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

var (
	advapi32DLL  = windows.NewLazySystemDLL("advapi32.dll")
	procCredRead = advapi32DLL.NewProc("CredReadW")
	procCredFree = advapi32DLL.NewProc("CredFree")
)

func readSystemAntigravityKeyring() string {
	targetPtr, err := syscall.UTF16PtrFromString("gemini:antigravity")
	if err != nil {
		return ""
	}
	var cred *winCredentialW
	r1, _, _ := procCredRead.Call(
		uintptr(unsafe.Pointer(targetPtr)),
		1, // CRED_TYPE_GENERIC
		0,
		uintptr(unsafe.Pointer(&cred)),
	)
	if r1 == 0 || cred == nil {
		return ""
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(cred)))
	if cred.CredentialBlob == nil || cred.CredentialBlobSize == 0 {
		return ""
	}
	blob := unsafe.Slice(cred.CredentialBlob, cred.CredentialBlobSize)
	return string(blob)
}
