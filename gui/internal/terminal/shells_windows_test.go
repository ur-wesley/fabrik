//go:build windows

package terminal

import "testing"

func TestDecodeWSLListOutput(t *testing.T) {
	sample := "Ubuntu-24.04\r\ndocker-desktop\r\nDebian\r\n"
	utf16Bytes := make([]byte, 0, len(sample)*2+2)
	utf16Bytes = append(utf16Bytes, 0xff, 0xfe)
	for _, r := range sample {
		utf16Bytes = append(utf16Bytes, byte(r), byte(r>>8))
	}
	got := decodeWSLListOutput(utf16Bytes)
	if len(got) != 2 || got[0] != "Ubuntu-24.04" || got[1] != "Debian" {
		t.Fatalf("decodeWSLListOutput = %+v, want [Ubuntu-24.04 Debian]", got)
	}
}
