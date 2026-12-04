package terminal

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestRingBufferTruncatesOnUTF8Boundary(t *testing.T) {
	rb := newRingBuffer(5)
	// "ab" (2 bytes) + "€" (3 bytes) + "cd" (2 bytes) = 7 bytes -> drops 2+ bytes, must not leave partial € bytes.
	rb.Write([]byte("ab€cd"))
	got := rb.String()
	if !utf8.ValidString(got) {
		t.Fatalf("expected valid UTF-8, got %q", got)
	}
	if !strings.HasSuffix(got, "cd") {
		t.Fatalf("expected suffix cd, got %q", got)
	}

	// Single oversized chunk starting mid-rune when sliced to cap.
	rb2 := newRingBuffer(4)
	rb2.Write([]byte("x€yz")) // 6 bytes; last 4 bytes start inside € continuation bytes
	got2 := rb2.String()
	if !utf8.ValidString(got2) {
		t.Fatalf("expected valid UTF-8 on oversized write, got %q", got2)
	}
	if got2 != "yz" {
		t.Fatalf("expected yz, got %q", got2)
	}
}
