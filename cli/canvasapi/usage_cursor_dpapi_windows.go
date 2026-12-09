//go:build windows

package canvasapi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var errDPAPIBlobTooLarge = errors.New("fabrik: DPAPI blob exceeds maximum size")

func unprotectWindowsDPAPI(cipher []byte) ([]byte, error) {
	if len(cipher) == 0 {
		return nil, nil
	}
	if uint64(len(cipher)) > uint64(math.MaxUint32) {
		return nil, errDPAPIBlobTooLarge
	}
	in := windows.DataBlob{
		//nolint:gosec // G115: guarded above against overflow.
		Size: uint32(len(cipher)),
		Data: &cipher[0],
	}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, 0, &out); err != nil {
		return nil, err
	}
	defer func() {
		if out.Data != nil {
			//nolint:errcheck,gosec // best-effort: freeing the DPAPI buffer; nothing to do on failure.
			windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
		}
	}()
	plain := make([]byte, out.Size)
	//nolint:gosec // G103: DPAPI output buffer copy; length comes from the decrypted blob header.
	copy(plain, unsafe.Slice(out.Data, out.Size))
	return plain, nil
}

func readCursorDPAPIAccessTokenFile(path string) (string, bool) {
	access, _, ok := readCursorDPAPITokensFile(path)
	if !ok || strings.TrimSpace(access) == "" {
		return "", false
	}
	return strings.TrimSpace(access), true
}

func readCursorDPAPITokensFile(path string) (accessToken, refreshToken string, ok bool) {
	//nolint:gosec // G304: path comes from our own auth-file config, not user input.
	b, err := os.ReadFile(path)
	if err != nil {
		return "", "", false
	}
	var wrapper struct {
		DPAPI   string `json:"dpapi"`
		Version int    `json:"version"`
	}
	if uerr := json.Unmarshal(b, &wrapper); uerr != nil {
		return "", "", false
	}
	rawB64 := strings.TrimSpace(wrapper.DPAPI)
	if rawB64 == "" {
		return "", "", false
	}
	cipher, err := base64.StdEncoding.DecodeString(rawB64)
	if err != nil {
		return "", "", false
	}
	plain, err := unprotectWindowsDPAPI(cipher)
	if err != nil {
		return "", "", false
	}
	var inner struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
	}
	if err := json.Unmarshal(plain, &inner); err != nil {
		return "", "", false
	}
	accessToken = strings.TrimSpace(inner.AccessToken)
	refreshToken = strings.TrimSpace(inner.RefreshToken)
	if accessToken == "" && refreshToken == "" {
		return "", "", false
	}
	return accessToken, refreshToken, true
}
