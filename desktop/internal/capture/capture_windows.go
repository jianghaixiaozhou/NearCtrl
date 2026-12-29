//go:build windows

package capture

import (
	"errors"
	"fmt"
	"image"
	"sync"
	"syscall"
	"unsafe"

	"github.com/kirides/go-d3d/d3d11"
	"github.com/kirides/go-d3d/outputduplication"
)

var (
	user32                        = syscall.NewLazyDLL("user32.dll")
	gdi32                         = syscall.NewLazyDLL("gdi32.dll")
	shcore                        = syscall.NewLazyDLL("shcore.dll")
	procSetProcessDpiAwarenessCtx = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware        = user32.NewProc("SetProcessDPIAware")
	procSetProcessDpiAwareness    = shcore.NewProc("SetProcessDpiAwareness")
	procGetSystemMetrics          = user32.NewProc("GetSystemMetrics")
	procEnumDisplayMonitors       = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW           = user32.NewProc("GetMonitorInfoW")
	procGetDC                     = user32.NewProc("GetDC")
	procReleaseDC                 = user32.NewProc("ReleaseDC")
	procGetCursorInfo             = user32.NewProc("GetCursorInfo")
	procGetIconInfo               = user32.NewProc("GetIconInfo")
	procDrawIconEx                = user32.NewProc("DrawIconEx")
	procGetDeviceCaps             = gdi32.NewProc("GetDeviceCaps")
	procCreateCompatibleDC        = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC                  = gdi32.NewProc("DeleteDC")
	procCreateCompatibleBitmap    = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject              = gdi32.NewProc("SelectObject")
	procDeleteObject              = gdi32.NewProc("DeleteObject")
	procBitBlt                    = gdi32.NewProc("BitBlt")
	procGetDIBits                 = gdi32.NewProc("GetDIBits")

	dpiOnce sync.Once
)

const (
	smCXScreen         = 0
	smCYScreen         = 1
	smXVirtualScreen   = 76
	smYVirtualScreen   = 77
	smCXVirtualScreen  = 78
	smCYVirtualScreen  = 79
	desktopVertRes     = 117
	desktopHorzRes     = 118
	srcCopy            = 0x00CC0020
	biRGB              = 0
	dibRGBColors       = 0
	cursorShowing      = 0x00000001
	diNormal           = 0x0003
	monitorInfoPrimary = 0x00000001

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

type rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type point struct {
	X int32
	Y int32
}

type monitorInfoWin struct {
	CbSize    uint32
	RcMonitor rect
	RcWork    rect
	DwFlags   uint32
}

type cursorInfo struct {
	CbSize      uint32
	Flags       uint32
	HCursor     uintptr
	PtScreenPos point
}

type iconInfo struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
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

type dxgiState struct {
	outputIdx int
	device    *d3d11.ID3D11Device
	deviceCtx *d3d11.ID3D11DeviceContext
	dup       *outputduplication.OutputDuplicator
	buf       *image.RGBA
	hasFrame  bool
}

func (d *dxgiState) release() {
	if d.dup != nil {
		d.dup.Release()
		d.dup = nil
	}
	if d.deviceCtx != nil {
		d.deviceCtx.Release()
		d.deviceCtx = nil
	}
	if d.device != nil {
		d.device.Release()
		d.device = nil
	}
	d.buf = nil
	d.hasFrame = false
	d.outputIdx = -1
}

type windowsCapturer struct {
	mu            sync.RWMutex
	activeMonitor int // 0+ = specific monitor, -1 = full virtual desktop

	dxgiMu sync.Mutex
	dxgi   dxgiState
}

func New() Capturer {
	enableDPIAwareness()
	return &windowsCapturer{
		activeMonitor: 0,
		dxgi:          dxgiState{outputIdx: -1},
	}
}

func (c *windowsCapturer) Monitors() []MonitorInfo {
	enableDPIAwareness()
	var list []MonitorInfo
	cb := syscall.NewCallback(func(hMon uintptr, hdcMon uintptr, lprc uintptr, dwData uintptr) uintptr {
		mi := monitorInfoWin{CbSize: uint32(unsafe.Sizeof(monitorInfoWin{}))}
		ret, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi)))
		if ret != 0 {
			w := int(mi.RcMonitor.Right - mi.RcMonitor.Left)
			h := int(mi.RcMonitor.Bottom - mi.RcMonitor.Top)
			if w > 0 && h > 0 {
				primary := (mi.DwFlags & monitorInfoPrimary) != 0
				list = append(list, MonitorInfo{
					X:       int(mi.RcMonitor.Left),
					Y:       int(mi.RcMonitor.Top),
					Width:   w,
					Height:  h,
					Primary: primary,
				})
			}
		}
		return 1
	})
	_, _, _ = procEnumDisplayMonitors.Call(0, 0, cb, 0)

	if len(list) == 0 {
		w, h := primaryFallbackSize()
		return []MonitorInfo{{
			Index:   0,
			Name:    "显示器 1 (主)",
			X:       0,
			Y:       0,
			Width:   w,
			Height:  h,
			Primary: true,
		}}
	}

	for i := range list {
		if list[i].Primary && i != 0 {
			list[0], list[i] = list[i], list[0]
			break
		}
	}
	for i := range list {
		list[i].Index = i
		if list[i].Primary {
			list[i].Name = fmt.Sprintf("显示器 %d (主)", i+1)
		} else {
			list[i].Name = fmt.Sprintf("显示器 %d", i+1)
		}
	}
	return list
}

func (c *windowsCapturer) ActiveMonitor() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.activeMonitor
}

func (c *windowsCapturer) SelectMonitor(index int) MonitorInfo {
	mons := c.Monitors()
	c.mu.Lock()
	if index == -1 {
		c.activeMonitor = -1
		c.mu.Unlock()
		c.dxgiMu.Lock()
		c.dxgi.release()
		c.dxgiMu.Unlock()
		vx, vy, vw, vh := virtualDesktopBounds()
		return MonitorInfo{Index: -1, Name: "全部显示器", X: vx, Y: vy, Width: vw, Height: vh}
	}
	if index < 0 || index >= len(mons) {
		index = 0
	}
	c.activeMonitor = index
	c.mu.Unlock()

	c.dxgiMu.Lock()
	if c.dxgi.outputIdx != index {
		c.dxgi.release()
	}
	c.dxgiMu.Unlock()
	return mons[index]
}

func (c *windowsCapturer) ActiveBounds() (x, y, w, h int) {
	c.mu.RLock()
	idx := c.activeMonitor
	c.mu.RUnlock()

	if idx == -1 {
		return virtualDesktopBounds()
	}
	mons := c.Monitors()
	if idx >= 0 && idx < len(mons) {
		m := mons[idx]
		return m.X, m.Y, m.Width, m.Height
	}
	m := mons[0]
	return m.X, m.Y, m.Width, m.Height
}

func (c *windowsCapturer) Size() (int, int) {
	_, _, w, h := c.ActiveBounds()
	return w, h
}

func primaryFallbackSize() (int, int) {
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

func virtualDesktopBounds() (int, int, int, int) {
	vx, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
	vy, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
	vw, _, _ := procGetSystemMetrics.Call(smCXVirtualScreen)
	vh, _, _ := procGetSystemMetrics.Call(smCYVirtualScreen)
	if int(vw) <= 0 || int(vh) <= 0 {
		w, h := primaryFallbackSize()
		return 0, 0, w, h
	}
	return int(int32(vx)), int(int32(vy)), int(int32(vw)), int(int32(vh))
}

func drawCursorOverlay(hdcMem uintptr, originX, originY int) {
	ci := cursorInfo{CbSize: uint32(unsafe.Sizeof(cursorInfo{}))}
	ret, _, _ := procGetCursorInfo.Call(uintptr(unsafe.Pointer(&ci)))
	if ret == 0 || (ci.Flags&cursorShowing) == 0 || ci.HCursor == 0 {
		return
	}

	var ii iconInfo
	hotX, hotY := int32(0), int32(0)
	if ok, _, _ := procGetIconInfo.Call(ci.HCursor, uintptr(unsafe.Pointer(&ii))); ok != 0 {
		hotX = int32(ii.XHotspot)
		hotY = int32(ii.YHotspot)
		if ii.HbmMask != 0 {
			procDeleteObject.Call(ii.HbmMask)
		}
		if ii.HbmColor != 0 {
			procDeleteObject.Call(ii.HbmColor)
		}
	}

	drawX := ci.PtScreenPos.X - hotX - int32(originX)
	drawY := ci.PtScreenPos.Y - hotY - int32(originY)
	_, _, _ = procDrawIconEx.Call(
		hdcMem,
		uintptr(drawX),
		uintptr(drawY),
		ci.HCursor,
		0, 0, 0, 0,
		diNormal,
	)
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Rect)
	copy(dst.Pix, src.Pix)
	return dst
}

// captureDXGI uses Windows DXGI Desktop Duplication (D3D11) to capture the
// true DWM-composited desktop including hardware-accelerated/MPO windows and cursor.
func (c *windowsCapturer) captureDXGI(outputIdx int) (*image.RGBA, error) {
	c.dxgiMu.Lock()
	defer c.dxgiMu.Unlock()

	if c.dxgi.dup == nil || c.dxgi.outputIdx != outputIdx {
		c.dxgi.release()
		dev, ctx, err := d3d11.NewD3D11Device()
		if err != nil {
			return nil, err
		}
		dup, err := outputduplication.NewIDXGIOutputDuplication(dev, ctx, uint(outputIdx))
		if err != nil {
			ctx.Release()
			dev.Release()
			return nil, err
		}
		dup.DrawPointer = true
		dup.UpdatePointerInfo = true

		bounds, err := dup.GetBounds()
		if err != nil || bounds.Dx() <= 0 || bounds.Dy() <= 0 {
			dup.Release()
			ctx.Release()
			dev.Release()
			return nil, fmt.Errorf("dxgi invalid bounds: %v", err)
		}

		c.dxgi = dxgiState{
			outputIdx: outputIdx,
			device:    dev,
			deviceCtx: ctx,
			dup:       dup,
			buf:       image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy())),
			hasFrame:  false,
		}
	}

	err := c.dxgi.dup.GetImage(c.dxgi.buf, 40)
	if err == nil {
		c.dxgi.hasFrame = true
		return cloneRGBA(c.dxgi.buf), nil
	}
	if errors.Is(err, outputduplication.ErrNoImageYet) {
		if c.dxgi.hasFrame {
			return nil, ErrNoChange
		}
		return nil, err
	}

	// Access lost (UAC, display change, lock screen) -> reset DXGI and fall back to GDI for this frame
	c.dxgi.release()
	return nil, err
}

func (c *windowsCapturer) Capture() (*image.RGBA, error) {
	c.mu.RLock()
	idx := c.activeMonitor
	c.mu.RUnlock()

	if idx >= 0 {
		img, err := c.captureDXGI(idx)
		if err == nil && img != nil {
			return img, nil
		}
		if errors.Is(err, ErrNoChange) {
			return nil, ErrNoChange
		}
	}
	return c.captureGDI()
}

func (c *windowsCapturer) captureGDI() (*image.RGBA, error) {
	ox, oy, w, h := c.ActiveBounds()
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

	// Pure SRCCOPY reads the live DWM desktop surface without triggering legacy CAPTUREBLT stalls
	ok, _, _ := procBitBlt.Call(
		hdcMem, 0, 0, uintptr(w), uintptr(h),
		hdcScreen, uintptr(int32(ox)), uintptr(int32(oy)), srcCopy,
	)
	if ok == 0 {
		return nil, fmt.Errorf("BitBlt failed")
	}

	drawCursorOverlay(hdcMem, ox, oy)

	hdr := bitmapInfoHeader{
		BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		BiWidth:       int32(w),
		BiHeight:      -int32(h),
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

	pix := img.Pix
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+2] = pix[i+2], pix[i]
		pix[i+3] = 255
	}
	return img, nil
}
