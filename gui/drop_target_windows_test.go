//go:build windows && !headless

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUnpackPointL(t *testing.T) {
	pack := func(x, y int32) uintptr {
		return uintptr(uint32(x)) | (uintptr(uint32(y)) << 32)
	}
	cases := []struct {
		x, y int32
	}{
		{0, 0},
		{100, 200},
		{-100, -200},
		{-1920, 480},
		{-1, 1},
		{32767, -32768},
		{-3840, 1080},
	}
	for _, c := range cases {
		gotX, gotY := unpackPointL(pack(c.x, c.y))
		if gotX != c.x || gotY != c.y {
			t.Fatalf("unpackPointL(%d,%d) = (%d,%d)", c.x, c.y, gotX, gotY)
		}
	}
}

func TestExtractDropTextLines(t *testing.T) {
	tmpDir := t.TempDir()
	existing := filepath.Join(tmpDir, "notes.md")
	if err := os.WriteFile(existing, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	input := "https://example.com/a\n" +
		"http://example.org/b\n" +
		"mailto:team@example.com\n" +
		"This is just prose about a drop\n" +
		"another prose line\n" +
		existing + "\n" +
		"   \n" +
		filepath.Join(tmpDir, "does-not-exist-xyz.txt") + "\n"

	got := extractDropTextLines(input)
	want := []string{
		"https://example.com/a",
		"http://example.org/b",
		"mailto:team@example.com",
		existing,
	}
	if len(got) != len(want) {
		t.Fatalf("extractDropTextLines = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("extractDropTextLines[%d] = %q, want %q (full %#v)", i, got[i], want[i], got)
		}
	}
}

func TestExtractDropTextLinesCRLF(t *testing.T) {
	got := extractDropTextLines("https://example.com/x\r\nmailto:a@b.c\r\nprose\r\n")
	if len(got) != 2 || got[0] != "https://example.com/x" || got[1] != "mailto:a@b.c" {
		t.Fatalf("unexpected CRLF parse: %#v", got)
	}
}

func TestShouldThrottleDragOver(t *testing.T) {
	base := time.Now()
	if shouldThrottleDragOver(time.Time{}, 0, 0, base, 10, 10) {
		t.Fatal("zero last time must not throttle")
	}
	// Old enough -> no throttle even without movement.
	if shouldThrottleDragOver(base, 0, 0, base.Add(31*time.Millisecond), 0, 0) {
		t.Fatal(">=30ms must not throttle")
	}
	// Recent + small movement -> throttle.
	if !shouldThrottleDragOver(base, 100, 100, base.Add(5*time.Millisecond), 101, 102) {
		t.Fatal("recent small movement must throttle")
	}
	// Recent + >=4px delta -> no throttle.
	if shouldThrottleDragOver(base, 100, 100, base.Add(5*time.Millisecond), 104, 100) {
		t.Fatal(">=4px dx must not throttle")
	}
	if shouldThrottleDragOver(base, 100, 100, base.Add(5*time.Millisecond), 100, 96) {
		t.Fatal(">=4px dy must not throttle")
	}
}
