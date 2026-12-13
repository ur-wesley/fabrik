package main

// Platform-independent renderer for the Windows taskbar overlay badge.
//
// Wails v3's built-in dock renderer hardcodes a 32px canvas, mixes DPI-scaled
// font sizes with an unscaled canvas, and centres text with naive baseline
// math, so overlay badges end up blurry or clipped. This renderer produces an
// exact size x size RGBA image (16px at 100%, 20px at 125%, 24px at 150%, 32px
// at 200%) with an anti-aliased circle, a crisp contrast rim, and glyph-ink
// centred text, so Windows can hand the icon straight to the taskbar without
// rescaling.

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

const (
	// taskbarBadgeBaseSize is the small taskbar icon size at 100% display scaling.
	taskbarBadgeBaseSize = 16
	// taskbarBadgeMinSize and taskbarBadgeMaxSize bound pathological DPI values.
	taskbarBadgeMinSize = 8
	taskbarBadgeMaxSize = 64
	// taskbarBadgeSmallDigits is the largest count rendered verbatim at 100% DPI;
	// a 16px badge cannot fit more than one digit legibly.
	taskbarBadgeSmallDigits = 9
	// taskbarBadgeLargeDigits is the largest count rendered verbatim at 125%+ DPI.
	taskbarBadgeLargeDigits = 99
	// taskbarBadgeLargeDPISize is the icon size at which the two/three-character
	// label budget opens up (125% scaling and above).
	taskbarBadgeLargeDPISize = 20
)

// taskbarBadgeFill is the alert red badge body.
var taskbarBadgeFill = color.NRGBA{R: 0xE5, G: 0x48, B: 0x4D, A: 0xFF}

// taskbarBadgeText is the crisp white badge label.
var taskbarBadgeText = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}

//nolint:gochecknoglobals // parsed once per process; parsing a TTF per badge update is wasteful.
var (
	taskbarBadgeFontOnce sync.Once
	taskbarBadgeFont     *sfnt.Font
)

// badgeSizeForDPI maps a Windows display DPI to the small-icon overlay size that
// Windows expects for that scaling (16px at 96 DPI through 32px at 192 DPI).
func badgeSizeForDPI(dpi int) int {
	if dpi <= 0 {
		dpi = 96
	}
	size := (taskbarBadgeBaseSize*dpi + 48) / 96
	return clampBadgeSize(size)
}

// clampBadgeSize keeps a rendered badge inside a sane pixel range.
func clampBadgeSize(size int) int {
	if size < taskbarBadgeMinSize {
		return taskbarBadgeMinSize
	}
	if size > taskbarBadgeMaxSize {
		return taskbarBadgeMaxSize
	}
	return size
}

// formatTaskbarBadgeLabel returns the label as it should be drawn at the given
// icon size. Numeric counts are capped so digits never turn into an unreadable
// smudge: "9+" at 100% DPI (16px) and "99+" at 125%+ DPI. Empty input means no
// badge. Non-numeric labels are truncated to what the size can show.
func formatTaskbarBadgeLabel(label string, size int) string {
	label = strings.TrimSpace(label)
	if label == "" {
		return ""
	}
	if count, capped, ok := badgeCount(label); ok {
		limit := taskbarBadgeSmallDigits
		if size >= taskbarBadgeLargeDPISize {
			limit = taskbarBadgeLargeDigits
		}
		if count > limit {
			return strconv.Itoa(limit) + "+"
		}
		if capped {
			return strconv.Itoa(count) + "+"
		}
		return strconv.Itoa(count)
	}
	// Non-numeric labels keep up to two characters at 100% DPI so the capped
	// numeric form "9+" survives, and three characters from 125% DPI up.
	maxRunes := 2
	if size >= taskbarBadgeLargeDPISize {
		maxRunes = 3
	}
	runes := []rune(label)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes])
	}
	return label
}

// badgeCount reports the unread count encoded in label and whether the label is
// already capped with a trailing "+". Overflowing counts are treated as enormous
// so they still collapse to the capped form.
func badgeCount(label string) (int, bool, bool) {
	digits := label
	capped := false
	if strings.HasSuffix(digits, "+") {
		capped = true
		digits = strings.TrimSuffix(digits, "+")
	}
	if digits == "" {
		return 0, false, false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, false, false
		}
	}
	count, err := strconv.Atoi(digits)
	if err != nil {
		return math.MaxInt, capped, true
	}
	return count, capped, true
}

// renderTaskbarBadge draws an exact size x size overlay badge. It returns nil
// when there is nothing to show (empty label or invalid size).
func renderTaskbarBadge(label string, size int) *image.RGBA {
	label = formatTaskbarBadgeLabel(label, size)
	if label == "" || size <= 0 {
		return nil
	}
	size = clampBadgeSize(size)

	img := image.NewRGBA(image.Rect(0, 0, size, size))
	center := (float64(size) - 1.0) / 2.0
	outerRadius := center - 0.75
	rimWidth := math.Max(0.75, float64(size)*0.056)

	for y := range size {
		for x := range size {
			dx := float64(x) - center
			dy := float64(y) - center
			distance := math.Hypot(dx, dy)

			coverage := badgeCoverage(outerRadius - distance)
			if coverage <= 0 {
				continue
			}
			inner := badgeCoverage(outerRadius - rimWidth - distance)
			rimMix := 0.0
			if coverage > 0 {
				rimMix = math.Min(1, math.Max(0, 1-inner/coverage))
			}
			shade := rimMix * 0.55
			img.Set(x, y, color.NRGBA{
				R: uint8(math.Round(float64(taskbarBadgeFill.R) * (1 - shade))),
				G: uint8(math.Round(float64(taskbarBadgeFill.G) * (1 - shade))),
				B: uint8(math.Round(float64(taskbarBadgeFill.B) * (1 - shade))),
				A: uint8(math.Round(coverage * 255)),
			})
		}
	}

	drawTaskbarBadgeText(img, label, size, outerRadius-rimWidth-0.5)
	return img
}

// badgeCoverage converts a signed distance to the circle edge (positive inside)
// into anti-aliased alpha coverage with a one pixel feather.
func badgeCoverage(insideDistance float64) float64 {
	return math.Min(1, math.Max(0, insideDistance+0.5))
}

// drawTaskbarBadgeText centres the label on its actual glyph ink bounds so the
// white text sits inside the badge interior at every size.
func drawTaskbarBadgeText(img *image.RGBA, label string, size int, innerRadius float64) {
	face, bounds := taskbarBadgeFace(size, label, innerRadius)
	if face == nil {
		return
	}
	defer face.Close() //nolint:errcheck // font.Face Close never fails in practice.

	inkWidth := (bounds.Max.X - bounds.Min.X).Ceil()
	inkHeight := (bounds.Max.Y - bounds.Min.Y).Ceil()
	inkLeft := (size - inkWidth) / 2
	inkTop := (size - inkHeight) / 2

	drawer := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(taskbarBadgeText),
		Face: face,
		Dot: fixed.Point26_6{
			X: fixed.I(inkLeft) - bounds.Min.X,
			Y: fixed.I(inkTop) - bounds.Min.Y,
		},
	}
	drawer.DrawString(label)
}

// taskbarBadgeFace builds a face at a pixel size relative to the badge, then
// shrinks it until the glyph ink fits inside the circular interior.
func taskbarBadgeFace(size int, label string, innerRadius float64) (font.Face, fixed.Rectangle26_6) {
	ttf := taskbarBadgeUIFont()
	if ttf == nil {
		return nil, fixed.Rectangle26_6{}
	}
	fontSize := taskbarBadgeFontSize(size, len([]rune(label)))
	for attempt := 0; attempt < 8 && fontSize >= 3; attempt++ {
		face, err := opentype.NewFace(ttf, &opentype.FaceOptions{
			Size: fontSize,
			// Fixed 72 DPI: Size is then in pixels, so Windows display scaling
			// never double-scales or clips the label.
			DPI:     72,
			Hinting: font.HintingFull,
		})
		if err != nil {
			fontSize *= 0.85
			continue
		}
		bounds, _ := font.BoundString(face, label)
		inkWidth := float64((bounds.Max.X - bounds.Min.X).Ceil())
		inkHeight := float64((bounds.Max.Y - bounds.Min.Y).Ceil())
		if taskbarBadgeInkFits(inkWidth, inkHeight, innerRadius) {
			return face, bounds
		}
		//nolint:errcheck // font.Face Close never fails in practice.
		face.Close()
		fontSize *= 0.92
	}
	return nil, fixed.Rectangle26_6{}
}

// taskbarBadgeFontSize picks the pixel-relative font size for the label length.
func taskbarBadgeFontSize(size, characters int) float64 {
	factor := 0.62
	switch {
	case characters >= 3:
		factor = 0.40
	case characters == 2:
		factor = 0.50
	}
	return factor * float64(size)
}

// taskbarBadgeInkFits reports whether a glyph ink box stays inside the circular
// interior with a small safety margin, using the chord width at the box's
// vertical extremes rather than the full diameter.
func taskbarBadgeInkFits(inkWidth, inkHeight, innerRadius float64) bool {
	const margin = 0.75
	halfHeight := inkHeight / 2
	vertical := halfHeight + margin
	if vertical >= innerRadius {
		return false
	}
	chord := 2*math.Sqrt(innerRadius*innerRadius-vertical*vertical) - 2*margin
	return inkWidth <= chord
}

// taskbarBadgeUIFont loads a bold UI font once: Segoe UI Bold, then Arial Bold,
// then the embedded Go Bold face so headless test environments still render
// crisp glyphs.
func taskbarBadgeUIFont() *sfnt.Font {
	taskbarBadgeFontOnce.Do(func() {
		for _, path := range taskbarBadgeFontPaths() {
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			parsed, err := opentype.Parse(data)
			if err != nil {
				continue
			}
			taskbarBadgeFont = parsed
			return
		}
		parsed, err := opentype.Parse(gobold.TTF)
		if err != nil {
			return
		}
		taskbarBadgeFont = parsed
	})
	return taskbarBadgeFont
}

// taskbarBadgeFontPaths lists candidate system fonts; missing files fall through.
func taskbarBadgeFontPaths() []string {
	windowsDir := os.Getenv("WINDIR")
	if windowsDir == "" {
		windowsDir = `C:\Windows`
	}
	return []string{
		filepath.Join(windowsDir, "Fonts", "segoeuib.ttf"),
		filepath.Join(windowsDir, "Fonts", "arialbd.ttf"),
	}
}
