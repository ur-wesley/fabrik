//go:build windows

package launcher

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"unsafe"

	"golang.org/x/sys/windows"
)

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
	r, _, _ := procSHGetFileInfoW.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		0,
		uintptr(unsafe.Pointer(&shfi)),
		unsafe.Sizeof(shfi),
		shgfiIcon|shgfiLargeIcon,
	)
	if r == 0 || shfi.hIcon == 0 {
		return ""
	}
	defer procDestroyIcon.Call(uintptr(shfi.hIcon))

	return hiconToPNGDataURL(shfi.hIcon)
}

func hiconToPNGDataURL(hIcon windows.Handle) string {
	var info winIconInfo
	ok, _, _ := procGetIconInfo.Call(uintptr(hIcon), uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return ""
	}
	if info.hbmColor != 0 {
		defer procDeleteObject.Call(uintptr(info.hbmColor))
	}
	if info.hbmMask != 0 {
		defer procDeleteObject.Call(uintptr(info.hbmMask))
	}

	var width, height int
	var colorPixels []byte

	hdcRaw, _, _ := procGetDC.Call(0)
	if hdcRaw == 0 {
		return ""
	}
	hdc := windows.Handle(hdcRaw)
	defer procReleaseDC.Call(0, uintptr(hdc))

	if info.hbmColor != 0 {
		var bmp gdiBitmap
		got, _, _ := procGetObjectW.Call(uintptr(info.hbmColor), unsafe.Sizeof(bmp), uintptr(unsafe.Pointer(&bmp)))
		if got == 0 || bmp.bmWidth <= 0 || bmp.bmHeight <= 0 || bmp.bmWidth > 512 || bmp.bmHeight > 512 {
			return ""
		}
		width = int(bmp.bmWidth)
		height = int(bmp.bmHeight)
		colorPixels = readBitmapBGRA(hdc, info.hbmColor, width, height)
		if len(colorPixels) == 0 {
			return ""
		}
		if !hasNonZeroAlpha(colorPixels) && info.hbmMask != 0 {
			applyMaskAlpha(hdc, info.hbmMask, width, height, colorPixels)
		}
	} else if info.hbmMask != 0 {
		var maskBmp gdiBitmap
		got, _, _ := procGetObjectW.Call(uintptr(info.hbmMask), unsafe.Sizeof(maskBmp), uintptr(unsafe.Pointer(&maskBmp)))
		if got == 0 || maskBmp.bmWidth <= 0 || maskBmp.bmHeight <= 1 || maskBmp.bmWidth > 512 || maskBmp.bmHeight > 1024 {
			return ""
		}
		width = int(maskBmp.bmWidth)
		height = int(maskBmp.bmHeight) / 2
		fullMask := readBitmapBGRA(hdc, info.hbmMask, width, int(maskBmp.bmHeight))
		if len(fullMask) < width*height*2*4 {
			return ""
		}
		colorPixels = synthesizeMonochromeIcon(width, height, fullMask)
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

func readBitmapBGRA(hdc, hbm windows.Handle, width, height int) []byte {
	byteLen := width * height * 4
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
	rows, _, _ := procGetDIBits.Call(
		uintptr(hdc),
		uintptr(hbm),
		0,
		uintptr(height),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&bi)),
		dibRGBColors,
	)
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
