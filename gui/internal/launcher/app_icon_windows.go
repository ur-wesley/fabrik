//go:build windows

package launcher

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"math"
	"unsafe"

	"golang.org/x/sys/windows"
)

//nolint:gochecknoglobals // Windows lazy DLL handles are process-wide by design; loading once avoids handle leaks.
var (
	shell32DLL = windows.NewLazySystemDLL("shell32.dll")
	user32DLL  = windows.NewLazySystemDLL("user32.dll")
	gdi32DLL   = windows.NewLazySystemDLL("gdi32.dll")

	procSHGetFileInfoW = shell32DLL.NewProc("SHGetFileInfoW")
	procGetIconInfo    = user32DLL.NewProc("GetIconInfo")
	procDestroyIcon    = user32DLL.NewProc("DestroyIcon")
	procGetDC          = user32DLL.NewProc("GetDC")
	procReleaseDC      = user32DLL.NewProc("ReleaseDC")
	procGetObjectW     = gdi32DLL.NewProc("GetObjectW")
	procGetDIBits      = gdi32DLL.NewProc("GetDIBits")
	procDeleteObject   = gdi32DLL.NewProc("DeleteObject")
)

const (
	shgfiIcon      = 0x000000100
	shgfiLargeIcon = 0x000000000
	dibRGBColors   = 0
	biRGB          = 0
)

type shFileInfoW struct {
	hIcon         windows.Handle
	iIcon         int32
	dwAttributes  uint32
	szDisplayName [260]uint16
	szTypeName    [80]uint16
}

type winIconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  windows.Handle
	hbmColor windows.Handle
}

type gdiBitmap struct {
	bmType       int32
	bmWidth      int32
	bmHeight     int32
	bmWidthBytes int32
	bmPlanes     uint16
	bmBitsPixel  uint16
	bmBits       uintptr
}

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

func extractPlatformIconDataURL(absPath string, _ bool) string {
	pathPtr, err := windows.UTF16PtrFromString(absPath)
	if err != nil {
		return ""
	}

	var shfi shFileInfoW
	r, _, callErr := procSHGetFileInfoW.Call( //nolint:gosec // Windows Shell API requires unsafe, path validated by caller
		uintptr(unsafe.Pointer(pathPtr)), //nolint:gosec // G103: Windows Shell API requires unsafe pointer conversion
		0,
		uintptr(unsafe.Pointer(&shfi)), //nolint:gosec // G103: Windows Shell API requires unsafe pointer conversion
		unsafe.Sizeof(shfi),
		shgfiIcon|shgfiLargeIcon,
	)
	if callErr != nil {
		// GetLastError is expected for Shell API, ignore.
		_ = callErr
	}
	if r == 0 || shfi.hIcon == 0 {
		return ""
	}
	defer func() {
		_, _, destroyErr := procDestroyIcon.Call(uintptr(shfi.hIcon)) //nolint:gosec // best-effort cleanup
		if destroyErr != nil {
			// Best-effort cleanup; nothing to report.
			_ = destroyErr
		}
	}()

	return hiconToPNGDataURL(shfi.hIcon)
}

func hiconToPNGDataURL(hIcon windows.Handle) string {
	var info winIconInfo
	ok, _, iconErr := procGetIconInfo.Call( //nolint:gosec // Windows GDI API requires unsafe
		uintptr(hIcon), uintptr(unsafe.Pointer(&info)),
	)
	if iconErr != nil {
		// GetLastError is expected for GDI API, ignore.
		_ = iconErr
	}
	if ok == 0 {
		return ""
	}
	if info.hbmColor != 0 {
		defer func() {
			_, _, delErr := procDeleteObject.Call(uintptr(info.hbmColor)) //nolint:gosec // best-effort cleanup
			if delErr != nil {
				// Best-effort cleanup; nothing to report.
				_ = delErr
			}
		}()
	}
	if info.hbmMask != 0 {
		defer func() {
			_, _, delErr := procDeleteObject.Call(uintptr(info.hbmMask)) //nolint:gosec // best-effort cleanup
			if delErr != nil {
				// Best-effort cleanup; nothing to report.
				_ = delErr
			}
		}()
	}

	var width, height int
	var colorPixels []byte

	hdcRaw, _, dcErr := procGetDC.Call(0) //nolint:gosec // Windows GDI API requires unsafe
	if dcErr != nil {
		// GetLastError is expected for GDI API, ignore.
		_ = dcErr
	}
	if hdcRaw == 0 {
		return ""
	}
	hdc := windows.Handle(hdcRaw)
	defer func() {
		_, _, relErr := procReleaseDC.Call(0, uintptr(hdc)) //nolint:gosec // best-effort cleanup
		if relErr != nil {
			// Best-effort cleanup; nothing to report.
			_ = relErr
		}
	}()

	if info.hbmColor != 0 {
		var ok bool
		width, height, colorPixels, ok = readColorBitmap(hdc, info)
		if !ok {
			return ""
		}
	} else if info.hbmMask != 0 {
		var ok bool
		width, height, colorPixels, ok = readMaskBitmap(hdc, info)
		if !ok {
			return ""
		}
	} else {
		return ""
	}

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < len(colorPixels); i += 4 {
		// Windows DIB pixel order is B, G, R, A.
		img.Pix[i] = colorPixels[i+2]
		img.Pix[i+1] = colorPixels[i+1]
		img.Pix[i+2] = colorPixels[i]
		img.Pix[i+3] = colorPixels[i+3]
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// readColorBitmap reads the color bitmap of an icon, applying mask alpha when needed.
func readColorBitmap(hdc windows.Handle, info winIconInfo) (width, height int, pixels []byte, ok bool) {
	var bmp gdiBitmap
	got, _, objErr := procGetObjectW.Call( //nolint:gosec // Windows GDI API requires unsafe
		uintptr(info.hbmColor), unsafe.Sizeof(bmp), uintptr(unsafe.Pointer(&bmp)),
	)
	if objErr != nil {
		// GetLastError is expected for GDI API, ignore.
		_ = objErr
	}
	if got == 0 || bmp.bmWidth <= 0 || bmp.bmHeight <= 0 || bmp.bmWidth > 512 || bmp.bmHeight > 512 {
		return 0, 0, nil, false
	}
	width = int(bmp.bmWidth)
	height = int(bmp.bmHeight)
	pixels = readBitmapBGRA(hdc, info.hbmColor, width, height)
	if len(pixels) == 0 {
		return 0, 0, nil, false
	}
	if !hasNonZeroAlpha(pixels) && info.hbmMask != 0 {
		applyMaskAlpha(hdc, info.hbmMask, width, height, pixels)
	}
	return width, height, pixels, true
}

// readMaskBitmap synthesizes color pixels from a monochrome icon mask.
func readMaskBitmap(hdc windows.Handle, info winIconInfo) (width, height int, pixels []byte, ok bool) {
	var maskBmp gdiBitmap
	got, _, maskErr := procGetObjectW.Call( //nolint:gosec // Windows GDI API requires unsafe
		uintptr(info.hbmMask), unsafe.Sizeof(maskBmp), uintptr(unsafe.Pointer(&maskBmp)), //nolint:gosec // GDI struct pointer
	)
	if maskErr != nil {
		// GetLastError is expected for GDI API, ignore.
		_ = maskErr
	}
	if got == 0 || maskBmp.bmWidth <= 0 || maskBmp.bmHeight <= 1 || maskBmp.bmWidth > 512 || maskBmp.bmHeight > 1024 {
		return 0, 0, nil, false
	}
	width = int(maskBmp.bmWidth)
	height = int(maskBmp.bmHeight) / 2
	fullMask := readBitmapBGRA(hdc, info.hbmMask, width, int(maskBmp.bmHeight))
	if len(fullMask) < width*height*2*4 {
		return 0, 0, nil, false
	}
	return width, height, synthesizeMonochromeIcon(width, height, fullMask), true
}

func readBitmapBGRA(hdc, hbm windows.Handle, width, height int) []byte {
	if width <= 0 || height <= 0 || width > 512 || height > 512 {
		return nil
	}
	if width > math.MaxInt32 || height > math.MaxInt32 {
		return nil
	}
	byteLen := width * height * 4
	if byteLen <= 0 || byteLen > math.MaxUint32 {
		return nil
	}
	buf := make([]byte, byteLen)
	bi := bitmapInfoHeader{
		biSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		biWidth:       int32(width),
		biHeight:      -int32(height), // top-down DIB
		biPlanes:      1,
		biBitCount:    32,
		biCompression: biRGB,
		biSizeImage:   uint32(byteLen),
	}
	//nolint:gosec // Windows GDI API requires unsafe; dimensions bounds-checked above
	rows, _, dibErr := procGetDIBits.Call(
		uintptr(hdc),
		uintptr(hbm),
		0,
		uintptr(height),
		uintptr(unsafe.Pointer(&buf[0])), //nolint:gosec // G103: Windows GDI API requires unsafe pointer conversion
		uintptr(unsafe.Pointer(&bi)),     //nolint:gosec // G103: Windows GDI API requires unsafe pointer conversion
		dibRGBColors,
	)
	if dibErr != nil {
		// GetLastError is expected for GDI API, ignore.
		_ = dibErr
	}
	if rows == 0 {
		return nil
	}
	return buf
}

func hasNonZeroAlpha(bgra []byte) bool {
	for i := 3; i < len(bgra); i += 4 {
		if bgra[i] != 0 {
			return true
		}
	}
	return false
}

func applyMaskAlpha(hdc, hbmMask windows.Handle, width, height int, bgra []byte) {
	maskPixels := readBitmapBGRA(hdc, hbmMask, width, height)
	if len(maskPixels) < len(bgra) {
		for i := 3; i < len(bgra); i += 4 {
			bgra[i] = 255
		}
		return
	}
	for i := 0; i < len(bgra); i += 4 {
		if maskPixels[i] < 128 {
			bgra[i+3] = 255
		} else {
			bgra[i+3] = 0
		}
	}
}

func synthesizeMonochromeIcon(width, height int, stackedMask []byte) []byte {
	stride := width * height * 4
	out := make([]byte, stride)
	for i := 0; i < stride; i += 4 {
		andTransparent := stackedMask[i] >= 128
		xorBit := stackedMask[stride+i] >= 128
		if andTransparent && !xorBit {
			out[i+3] = 0
			continue
		}
		val := byte(0)
		if xorBit {
			val = 255
		}
		out[i] = val
		out[i+1] = val
		out[i+2] = val
		out[i+3] = 255
	}
	return out
}
