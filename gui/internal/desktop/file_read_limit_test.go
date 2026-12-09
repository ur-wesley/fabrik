package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

// TestBinaryReadMaxBytesFitsOneFrame: a binary read is Base64 encoded before it goes out, and Base64 grows the
// payload by a third. The cap therefore has to stay below the 32 MiB WebSocket frame limit once encoded, or a
// maximum-size preview drops the connection instead of arriving.
func TestBinaryReadMaxBytesFitsOneFrame(t *testing.T) {
	const frameLimit = 32 << 20
	encoded := (binaryReadMaxBytes + 2) / 3 * 4
	if encoded >= frameLimit {
		t.Fatalf("%d raw bytes encode to %d bytes, which does not fit the %d byte frame limit",
			binaryReadMaxBytes, encoded, frameLimit)
	}
	if binaryReadMaxBytes != 22<<20 {
		t.Fatalf("binaryReadMaxBytes = %d, want 22 MiB", binaryReadMaxBytes)
	}
}

// TestReadRepoBinaryFileRefusesFileOverTheCap: the size check runs before the read, so an oversized file is
// reported as TooLarge with no content instead of being truncated into a broken preview.
func TestReadRepoBinaryFileRefusesFileOverTheCap(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "huge.png")
	f, err := os.Create(path) //nolint:gosec // test fixture in a temp dir
	if err != nil {
		t.Fatal(err)
	}
	// A sparse file: the size is what the reader looks at, not the bytes on disk.
	if err := f.Truncate(binaryReadMaxBytes + 1); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	got, err := ReadRepoBinaryFile(root, "huge.png")
	if err != nil {
		t.Fatalf("ReadRepoBinaryFile: %v", err)
	}
	if !got.Exists || got.IsDir {
		t.Fatalf("got %+v, want an existing file", got)
	}
	if !got.TooLarge {
		t.Fatalf("TooLarge = false for a %d byte file, want true (cap %d)", got.SizeBytes, binaryReadMaxBytes)
	}
	if got.DataBase64 != "" {
		t.Fatalf("DataBase64 is %d bytes long, want none for an oversized file", len(got.DataBase64))
	}
}
