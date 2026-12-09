//go:build !headless

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestBuildFilesDroppedPayload(t *testing.T) {
	tmp := t.TempDir()
	f1 := filepath.Join(tmp, "app.exe")
	f2 := filepath.Join(tmp, "readme.md")

	payload := buildFilesDroppedPayload(
		[]string{f1, "", "  ", f1, f2},
		&application.DropTargetDetails{
			Attributes: map[string]string{
				"data-drop-zone":   "quick-reach-dir",
				"data-group-id":    "qrg-tools",
				"data-item-id":     "qri-repo",
				"data-pin-to-rail": "true",
			},
		},
	)

	if payload.Zone != "quick-reach-dir" {
		t.Fatalf("expected zone quick-reach-dir, got %q", payload.Zone)
	}
	if payload.GroupID != "qrg-tools" {
		t.Fatalf("expected group_id qrg-tools, got %q", payload.GroupID)
	}
	if payload.ItemID != "qri-repo" {
		t.Fatalf("expected item_id qri-repo, got %q", payload.ItemID)
	}
	if !payload.PinToRail {
		t.Fatalf("expected PinToRail=true")
	}
	if len(payload.Files) != 2 || payload.Files[0] != f1 || payload.Files[1] != f2 {
		t.Fatalf("unexpected cleaned files: %+v", payload.Files)
	}

	nilDetails := buildFilesDroppedPayload([]string{f2}, nil)
	if nilDetails.Zone != "" || nilDetails.GroupID != "" || nilDetails.PinToRail || len(nilDetails.Files) != 1 {
		t.Fatalf("unexpected nil details payload: %+v", nilDetails)
	}
}

func TestBuildFilesDroppedPayloadPreservesURLs(t *testing.T) {
	tmp := t.TempDir()
	exe := filepath.Join(tmp, "tool.exe")
	doc := filepath.Join(tmp, "doc.md")
	dir := filepath.Join(tmp, "sub")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := []string{
		"https://example.com/app.exe",
		"http://example.org/readme",
		"mailto:team@example.com",
		"https://example.com/app.exe",
		exe,
		exe,
		doc,
		dir,
		"",
		"   ",
	}
	payload := buildFilesDroppedPayload(raw, nil)
	want := []string{
		"https://example.com/app.exe",
		"http://example.org/readme",
		"mailto:team@example.com",
		exe,
		doc,
		dir,
	}
	if len(payload.Files) != len(want) {
		t.Fatalf("expected %d files, got %+v", len(want), payload.Files)
	}
	for i := range want {
		if payload.Files[i] != want[i] {
			t.Fatalf("files[%d] = %q, want %q (full %+v)", i, payload.Files[i], want[i], payload.Files)
		}
	}
}
