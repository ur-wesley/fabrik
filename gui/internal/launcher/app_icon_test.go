package launcher

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestResolveIconDataURL_ImageThumbnail(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "sample.png")
	src := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 32, G: 140, B: 240, A: 255})
		}
	}
	f, createErr := os.Create(imgPath)
	if createErr != nil {
		t.Fatalf("create sample png: %v", createErr)
	}
	if err := png.Encode(f, src); err != nil {
		if cerr := f.Close(); cerr != nil {
			t.Fatalf("close sample png after encode failure: %v", cerr)
		}
		t.Fatalf("encode sample png: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close sample png: %v", err)
	}

	dataURL := ResolveIconDataURL(IconLookupRequest{
		Key:    "img",
		Kind:   "image",
		Target: imgPath,
	})
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(dataURL, prefix) {
		t.Fatalf("expected png data url, got %q", dataURL)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, prefix))
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode png thumbnail: %v", err)
	}
	if decoded.Bounds().Dx() > 40 || decoded.Bounds().Dy() > 40 {
		t.Fatalf("expected thumbnail <= 40px, got %dx%d", decoded.Bounds().Dx(), decoded.Bounds().Dy())
	}
}

func TestResolveIconDataURL_SkipsURLAndMissing(t *testing.T) {
	if got := ResolveIconDataURL(IconLookupRequest{Key: "u", Kind: "url", Target: "https://github.com"}); got != "" {
		t.Fatalf("expected empty icon for url, got %d bytes", len(got))
	}
	if got := ResolveIconDataURL(IconLookupRequest{
		Key: "m", Kind: "binary", Target: "nonexistent-fabrik-tool-xyz",
	}); got != "" {
		t.Fatalf("expected empty icon for missing tool, got %d bytes", len(got))
	}
}

func TestResolveIconDataURL_WindowsExeIcon(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows native icon extraction test")
	}
	notepad := filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe")
	if _, err := os.Stat(notepad); err != nil {
		t.Skipf("notepad.exe unavailable: %v", err)
	}
	dataURL := ResolveIconDataURL(IconLookupRequest{
		Key:    "notepad",
		Kind:   "binary",
		Target: notepad,
	})
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(dataURL, prefix) {
		t.Fatalf("expected native PNG icon for notepad.exe, got %q", dataURL)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, prefix))
	if err != nil {
		t.Fatalf("decode native icon base64: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode native icon png: %v", err)
	}
	b := decoded.Bounds()
	if b.Dx() < 16 || b.Dy() < 16 {
		t.Fatalf("expected icon >= 16x16, got %dx%d", b.Dx(), b.Dy())
	}
	hasOpaque := false
	for y := b.Min.Y; y < b.Max.Y && !hasOpaque; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			_, _, _, a := decoded.At(x, y).RGBA()
			if a > 0 {
				hasOpaque = true
				break
			}
		}
	}
	if !hasOpaque {
		t.Fatalf("expected notepad.exe icon to have opaque pixels")
	}
}
