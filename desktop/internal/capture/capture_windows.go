//go:build windows

package capture

import (
	"fmt"
	"image"
	"sync"
	"syscall"
	"unsafe"
)

var (
	user32                         = syscall.NewLazyDLL("user32.dll")
	gdi32                          = syscall.NewLazyDLL("gdi32.dll")
	shcore                         = syscall.NewLazyDLL("shcore.dll")
	procSetProcessDpiAwarenessCtx  = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware         = user32.NewProc("SetProcessDPIAware")
	procSetProcessDpiAwareness     = shcore.NewProc("SetProcessDpiAwareness")
	procGetSystemMetrics           = user32.NewProc("GetSystemMetrics")
	procGetDC                      = user32.NewProc("GetDC")
	procReleaseDC                  = user32.NewProc("ReleaseDC")
	procGetDeviceCaps              = gdi32.NewProc("GetDeviceCaps")
	procCreateCompatibleDC         = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC                   = gdi32.NewProc("DeleteDC")
	procCreateCompatibleBitmap     = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject               = gdi32.NewProc("SelectObject")
	procDeleteObject               = gdi32.NewProc("DeleteObject")
	procBitBlt                     = gdi32.NewProc("BitBlt")
	procGetDIBits                  = gdi32.NewProc("GetDIBits")

	dpiOnce sync.Once
)

const (
	smCXScreen     = 0
	smCYScreen     = 1
	desktopVertRes = 117
	desktopHorzRes = 118
	srcCopy        = 0x00CC0020
	captureBlt     = 0x40000000
	biRGB          = 0
	dibRGBColors   = 0

	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (DPI_AWARENESS_CONTEXT)-4
	dpiAwarenessContextPerMonitorAwareV2 = ^uintptr(3)
	processPerMonitorDPIAware            = 2
)

func init() {
	enableDPIAwareness()
}

func enableDPIAwareness() {
	dpiOnce.Do(func() {
		if err := procSetProcessDpiAwarenessCtx.Find(); err == nil {
			ret, _, _ := procSetProcessDpiAwarenessCtx.Call(dpiAwarenessContextPerMonitorAwareV2)
			if ret != 0 {
				return
			}
		}
		if err := procSetProcessDpiAwareness.Find(); err == nil {
			ret, _, _ := procSetProcessDpiAwareness.Call(processPerMonitorDPIAware)
			if ret == 0 {
				return
			}
		}
		if err := procSetProcessDPIAware.Find(); err == nil {
			procSetProcessDPIAware.Call()
		}
	})
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type windowsCapturer struct{}

func New() Capturer {
	enableDPIAwareness()
	return &windowsCapturer{}
}

func (c *windowsCapturer) Size() (int, int) {
	enableDPIAwareness()
	if hdcScreen, _, _ := procGetDC.Call(0); hdcScreen != 0 {
		w, _, _ := procGetDeviceCaps.Call(hdcScreen, desktopHorzRes)
		h, _, _ := procGetDeviceCaps.Call(hdcScreen, desktopVertRes)
		procReleaseDC.Call(0, hdcScreen)
		if w > 0 && h > 0 {
			return int(w), int(h)
		}
	}
	w, _, _ := procGetSystemMetrics.Call(smCXScreen)
	h, _, _ := procGetSystemMetrics.Call(smCYScreen)
	return int(w), int(h)
}

func (c *windowsCapturer) Capture() (*image.RGBA, error) {
	w, h := c.Size()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("invalid screen size %dx%d", w, h)
	}

	hdcScreen, _, _ := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil, fmt.Errorf("GetDC failed")
	}
	defer procReleaseDC.Call(0, hdcScreen)

	hdcMem, _, _ := procCreateCompatibleDC.Call(hdcScreen)
	if hdcMem == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(hdcMem)

	hBitmap, _, _ := procCreateCompatibleBitmap.Call(hdcScreen, uintptr(w), uintptr(h))
	if hBitmap == 0 {
		return nil, fmt.Errorf("CreateCompatibleBitmap failed")
	}
	defer procDeleteObject.Call(hBitmap)

	oldObj, _, _ := procSelectObject.Call(hdcMem, hBitmap)
	defer procSelectObject.Call(hdcMem, oldObj)

	ok, _, _ := procBitBlt.Call(
		hdcMem, 0, 0, uintptr(w), uintptr(h),
		hdcScreen, 0, 0, srcCopy|captureBlt,
	)
	if ok == 0 {
		return nil, fmt.Errorf("BitBlt failed")
	}

	hdr := bitmapInfoHeader{
		BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		BiWidth:       int32(w),
		BiHeight:      -int32(h), // top-down DIB
		BiPlanes:      1,
		BiBitCount:    32,
		BiCompression: biRGB,
	}

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	lines, _, _ := procGetDIBits.Call(
		hdcMem,
		hBitmap,
		0,
		uintptr(h),
		uintptr(unsafe.Pointer(&img.Pix[0])),
		uintptr(unsafe.Pointer(&hdr)),
		dibRGBColors,
	)
	if lines == 0 {
		return nil, fmt.Errorf("GetDIBits failed")
	}

	// Convert BGRA to RGBA in-place
	pix := img.Pix
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+2] = pix[i+2], pix[i]
		pix[i+3] = 255
	}
	return img, nil
}
