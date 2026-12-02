//go:build !headless

package main

import (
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
