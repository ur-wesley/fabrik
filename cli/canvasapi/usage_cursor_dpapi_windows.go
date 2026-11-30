//go:build windows

package canvasapi

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func unprotectWindowsDPAPI(cipher []byte) ([]byte, error) {
	if len(cipher) == 0 {
		return nil, nil
	}
	in := windows.DataBlob{
		Size: uint32(len(cipher)),
		Data: &cipher[0],
	}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, 0, &out); err != nil {
		return nil, err
	}
	defer func() {
		if out.Data != nil {
			_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
		}
	}()
	plain := make([]byte, out.Size)
	copy(plain, unsafe.Slice(out.Data, out.Size))
	return plain, nil
}

func readCursorDPAPIAccessTokenFile(path string) (string, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	var wrapper struct {
		Version int    `json:"version"`
		DPAPI   string `json:"dpapi"`
	}
	if err := json.Unmarshal(b, &wrapper); err != nil {
		return "", false
	}
	rawB64 := strings.TrimSpace(wrapper.DPAPI)
	if rawB64 == "" {
		return "", false
	}
	cipher, err := base64.StdEncoding.DecodeString(rawB64)
	if err != nil {
		return "", false
	}
	plain, err := unprotectWindowsDPAPI(cipher)
	if err != nil {
		return "", false
	}
	var inner struct {
		AccessToken string `json:"accessToken"`
	}
	if err := json.Unmarshal(plain, &inner); err != nil {
		return "", false
	}
	tok := strings.TrimSpace(inner.AccessToken)
	return tok, tok != ""
}
