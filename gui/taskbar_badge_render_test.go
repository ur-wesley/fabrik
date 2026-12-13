package main

import (
	"bytes"
	"image/color"
	"math"
	"testing"
)

var badgeTestSizes = []int{16, 20, 24, 32}

func TestBadgeSizeForDPI(t *testing.T) {
	cases := map[int]int{
		0:   16, // unset falls back to 96 DPI
		96:  16,
		120: 20,
		144: 24,
		192: 32,
		288: 48,
	}
	for dpi, want := range cases {
		if got := badgeSizeForDPI(dpi); got != want {
			t.Errorf("badgeSizeForDPI(%d) = %d, want %d", dpi, got, want)
		}
	}
}

func TestFormatTaskbarBadgeLabel(t *testing.T) {
	cases := []struct {
		label string
		size  int
		want  string
	}{
		{"", 16, ""},
		{"   ", 24, ""},
		{"1", 16, "1"},
		{"9", 16, "9"},
		{"12", 16, "9+"},
		{"12", 20, "12"},
		{"99", 20, "99"},
		{"100", 20, "99+"},
		{"120", 24, "99+"},
		{"007", 16, "7"},
		{"AB", 16, "AB"},
		{"AB", 24, "AB"},
		{"ABCD", 24, "ABC"},
		{"9+", 16, "9+"},
		{"999+", 16, "9+"},
		{"999+", 24, "99+"},
	}
	for _, tc := range cases {
		if got := formatTaskbarBadgeLabel(tc.label, tc.size); got != tc.want {
			t.Errorf("formatTaskbarBadgeLabel(%q, %d) = %q, want %q", tc.label, tc.size, got, tc.want)
		}
	}
}

func TestRenderTaskbarBadgeDimensions(t *testing.T) {
	for _, size := range badgeTestSizes {
		img := renderTaskbarBadge("1", size)
		if img == nil {
			t.Fatalf("renderTaskbarBadge(1, %d) = nil", size)
		}
		bounds := img.Bounds()
		if bounds.Dx() != size || bounds.Dy() != size {
			t.Errorf("renderTaskbarBadge(1, %d) bounds = %v, want %dx%d", size, bounds, size, size)
		}
	}

	// Empty labels render no badge at all.
	for _, empty := range []string{"", " ", "\t"} {
		if img := renderTaskbarBadge(empty, 24); img != nil {
			t.Errorf("renderTaskbarBadge(%q, 24) = %v, want nil", empty, img.Bounds())
		}
	}
}

func TestRenderTaskbarBadgeShape(t *testing.T) {
	for _, size := range badgeTestSizes {
		img := renderTaskbarBadge("1", size)
		if img == nil {
			t.Fatalf("renderTaskbarBadge(1, %d) = nil", size)
		}

		// Corners sit outside the circle and must stay fully transparent.
		for _, corner := range [][2]int{{0, 0}, {size - 1, 0}, {0, size - 1}, {size - 1, size - 1}} {
			if alpha := img.RGBAAt(corner[0], corner[1]).A; alpha != 0 {
				t.Errorf("size %d corner %v alpha = %d, want 0", size, corner, alpha)
			}
		}

		// The circle edge must be anti-aliased, not hard-clipped.
		partial := 0
		for y := range size {
			for x := range size {
				alpha := img.RGBAAt(x, y).A
				if alpha > 0 && alpha < 255 {
					partial++
				}
			}
		}
		if partial == 0 {
			t.Errorf("size %d has no anti-aliased edge pixels", size)
		}

		// The badge body is opaque.
		if alpha := img.RGBAAt(size/2, size/2).A; alpha != 255 {
			t.Errorf("size %d center alpha = %d, want 255", size, alpha)
		}
		// Interior (away from the centred glyph) uses the alert red fill.
		probe := img.RGBAAt(size/2-size/4, size/2)
		want := color.RGBA{R: taskbarBadgeFill.R, G: taskbarBadgeFill.G, B: taskbarBadgeFill.B, A: 0xFF}
		if probe != want {
			t.Errorf("size %d interior = %v, want %v", size, probe, want)
		}
	}
}

func TestRenderTaskbarBadgeTextStaysInside(t *testing.T) {
	labels := []string{"1", "9", "12", "99+"}
	for _, size := range badgeTestSizes {
		for _, label := range labels {
			img := renderTaskbarBadge(label, size)
			if img == nil {
				t.Fatalf("renderTaskbarBadge(%q, %d) = nil", label, size)
			}
			minX, minY := size, size
			maxX, maxY := -1, -1
			center := (float64(size) - 1) / 2
			radius := center - 0.75
			for y := range size {
				for x := range size {
					c := img.RGBAAt(x, y)
					// Text ink: strongly white pixels blended over the red badge.
					if c.R < 230 || c.G < 150 || c.B < 150 || c.A < 250 {
						continue
					}
					dx := float64(x) - center
					dy := float64(y) - center
					if math.Hypot(dx, dy) > radius-0.25 {
						t.Errorf("size %d label %q: white pixel (%d,%d) outside badge interior", size, label, x, y)
					}
					if x < minX {
						minX = x
					}
					if y < minY {
						minY = y
					}
					if x > maxX {
						maxX = x
					}
					if y > maxY {
						maxY = y
					}
				}
			}
			if maxX < 0 {
				t.Fatalf("size %d label %q: no white text pixels rendered", size, label)
			}
			// Zero clipping against the outer edge: ink keeps a margin on all sides.
			if minX < 1 || minY < 1 || maxX > size-2 || maxY > size-2 {
				t.Errorf("size %d label %q: ink box (%d,%d)-(%d,%d) clips the icon edge", size, label, minX, minY, maxX, maxY)
			}
			// Balanced centring on the glyph ink box.
			inkCenterX := (float64(minX) + float64(maxX)) / 2
			inkCenterY := (float64(minY) + float64(maxY)) / 2
			if math.Abs(inkCenterX-center) > 1.5 || math.Abs(inkCenterY-center) > 1.5 {
				t.Errorf("size %d label %q: ink centre (%.1f,%.1f) not centred on %.1f", size, label, inkCenterX, inkCenterY, center)
			}
		}
	}
}

func TestRenderTaskbarBadgeUsesFormattedLabel(t *testing.T) {
	if !bytes.Equal(renderTaskbarBadge("12", 16).Pix, renderTaskbarBadge("9+", 16).Pix) {
		t.Error("16px badge for \"12\" should render as \"9+\"")
	}
	if !bytes.Equal(renderTaskbarBadge("120", 24).Pix, renderTaskbarBadge("99+", 24).Pix) {
		t.Error("24px badge for \"120\" should render as \"99+\"")
	}
	if bytes.Equal(renderTaskbarBadge("12", 24).Pix, renderTaskbarBadge("9+", 24).Pix) {
		t.Error("24px badge should keep \"12\" distinct from \"9+\"")
	}
}
