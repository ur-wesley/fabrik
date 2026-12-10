//go:build windows

package canvasapi

import (
	"context"
	"errors"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

//nolint:govet // field order mirrors the Windows CREDENTIALW ABI; reordering misreads keyring memory.
type winCredentialW struct {
	TargetName         *uint16
	Comment            *uint16
	CredentialBlob     *byte
	TargetAlias        *uint16
	UserName           *uint16
	Attributes         uintptr
	LastWritten        windows.Filetime
	Flags              uint32
	Type               uint32
	CredentialBlobSize uint32
	Persist            uint32
	AttributeCount     uint32
}

//nolint:gochecknoglobals // lazy-loaded Windows API handles, intentionally package-level.
var (
	advapi32DLL    = windows.NewLazySystemDLL("advapi32.dll")
	procCredRead   = advapi32DLL.NewProc("CredReadW")
	procCredFree   = advapi32DLL.NewProc("CredFree")
	procCredDelete = advapi32DLL.NewProc("CredDeleteW")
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

// deleteSystemAntigravityKeyring removes the "gemini:antigravity" generic
// credential. Missing credentials (ERROR_NOT_FOUND=1168) are not an error.
func deleteSystemAntigravityKeyring(_ context.Context) error {
	targetPtr, err := syscall.UTF16PtrFromString("gemini:antigravity")
	if err != nil {
		return err
	}
	//nolint:errcheck,gosec // r1 carries the failure signal; lastErr duplicates r1==0.
	r1, _, lastErr := procCredDelete.Call(
		uintptr(unsafe.Pointer(targetPtr)),
		1, // CRED_TYPE_GENERIC
		0,
	)
	if r1 == 0 {
		const errNotFound = syscall.Errno(1168) // ERROR_NOT_FOUND
		var errno syscall.Errno
		if errors.As(lastErr, &errno) && errno == errNotFound {
			return nil
		}
		if lastErr != nil {
			return lastErr
		}
		return syscall.EINVAL
	}
	return nil
}
