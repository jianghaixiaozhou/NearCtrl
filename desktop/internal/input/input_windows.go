//go:build windows

package input

import (
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	procSendInput        = user32.NewProc("SendInput")
	procGetSystemMetrics = user32.NewProc("GetSystemMetrics")
)

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseEventMove       = 0x0001
	mouseEventLeftDown   = 0x0002
	mouseEventLeftUp     = 0x0004
	mouseEventRightDown  = 0x0008
	mouseEventRightUp    = 0x0010
	mouseEventMiddleDown = 0x0020
	mouseEventMiddleUp   = 0x0040
	mouseEventWheel      = 0x0800
	mouseEventHWheel      = 0x01000
	mouseEventVirtualDesk = 0x4000
	mouseEventAbsolute    = 0x8000

	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

	keyEventKeyUp   = 0x0002
	keyEventUnicode = 0x0004
)

type mouseInput struct {
	dx          int32
	dy          int32
	mouseData   uint32
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type inputUnion struct {
	typ uint32
	_   uint32 // padding on 64-bit Windows
	mi  mouseInput
}

type keyInputUnion struct {
	typ uint32
	_   uint32
	ki  keybdInput
	_   [8]byte // match sizeof(INPUT) = 40 bytes on amd64
}

type windowsController struct {
	mu      sync.RWMutex
	boundsX int
	boundsY int
	boundsW int
	boundsH int
}

func New() Controller {
	return &windowsController{}
}

func (c *windowsController) SetCaptureBounds(x, y, w, h int) {
	c.mu.Lock()
	c.boundsX = x
	c.boundsY = y
	c.boundsW = w
	c.boundsH = h
	c.mu.Unlock()
}

func (c *windowsController) MoveMouse(normX, normY float64) error {
	nx := Clamp01(normX)
	ny := Clamp01(normY)

	c.mu.RLock()
	bx, by, bw, bh := c.boundsX, c.boundsY, c.boundsW, c.boundsH
	c.mu.RUnlock()

	var x, y int32
	flags := uint32(mouseEventMove | mouseEventAbsolute)

	if bw > 1 && bh > 1 {
		vxRaw, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
		vyRaw, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
		vwRaw, _, _ := procGetSystemMetrics.Call(smCXVirtualScreen)
		vhRaw, _, _ := procGetSystemMetrics.Call(smCYVirtualScreen)
		vLeft := int(int32(vxRaw))
		vTop := int(int32(vyRaw))
		vWidth := int(int32(vwRaw))
		vHeight := int(int32(vhRaw))
		if vWidth > 1 && vHeight > 1 {
			px := float64(bx) + nx*float64(bw-1)
			py := float64(by) + ny*float64(bh-1)
			x = int32(Clamp01((px-float64(vLeft))/float64(vWidth-1)) * 65535)
			y = int32(Clamp01((py-float64(vTop))/float64(vHeight-1)) * 65535)
			flags |= mouseEventVirtualDesk
		} else {
			x = int32(nx * 65535)
			y = int32(ny * 65535)
		}
	} else {
		x = int32(nx * 65535)
		y = int32(ny * 65535)
	}

	in := inputUnion{
		typ: inputMouse,
		mi: mouseInput{
			dx:      x,
			dy:      y,
			dwFlags: flags,
		},
	}
	procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	return nil
}

func (c *windowsController) MouseButton(button string, down bool, normX, normY float64) error {
	_ = c.MoveMouse(normX, normY)
	var flag uint32
	switch button {
	case "right":
		if down {
			flag = mouseEventRightDown
		} else {
			flag = mouseEventRightUp
		}
	case "middle":
		if down {
			flag = mouseEventMiddleDown
		} else {
			flag = mouseEventMiddleUp
		}
	default:
		if down {
			flag = mouseEventLeftDown
		} else {
			flag = mouseEventLeftUp
		}
	}
	in := inputUnion{
		typ: inputMouse,
		mi: mouseInput{
			dwFlags: flag,
		},
	}
	procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	return nil
}

func (c *windowsController) MouseWheel(dx, dy int) error {
	if dy != 0 {
		in := inputUnion{
			typ: inputMouse,
			mi: mouseInput{
				mouseData: uint32(int32(dy)),
				dwFlags:   mouseEventWheel,
			},
		}
		procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	}
	if dx != 0 {
		in := inputUnion{
			typ: inputMouse,
			mi: mouseInput{
				mouseData: uint32(int32(dx)),
				dwFlags:   mouseEventHWheel,
			},
		}
		procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	}
	return nil
}

func (c *windowsController) KeyEvent(key, code string, down bool) error {
	vk := MapKeyToVK(key, code)
	if vk == 0 {
		return nil
	}
	var flags uint32
	if !down {
		flags = keyEventKeyUp
	}
	in := keyInputUnion{
		typ: inputKeyboard,
		ki: keybdInput{
			wVk:     vk,
			dwFlags: flags,
		},
	}
	procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	return nil
}

func (c *windowsController) TypeText(text string) error {
	for _, u := range utf16.Encode([]rune(text)) {
		down := keyInputUnion{
			typ: inputKeyboard,
			ki: keybdInput{
				wScan:   u,
				dwFlags: keyEventUnicode,
			},
		}
		up := keyInputUnion{
			typ: inputKeyboard,
			ki: keybdInput{
				wScan:   u,
				dwFlags: keyEventUnicode | keyEventKeyUp,
			},
		}
		procSendInput.Call(1, uintptr(unsafe.Pointer(&down)), unsafe.Sizeof(down))
		procSendInput.Call(1, uintptr(unsafe.Pointer(&up)), unsafe.Sizeof(up))
	}
	return nil
}

func (c *windowsController) Shortcut(keys []string) error {
	vks := make([]uint16, 0, len(keys))
	for _, k := range keys {
		if vk := MapKeyToVK(k, ""); vk != 0 {
			vks = append(vks, vk)
		}
	}
	for _, vk := range vks {
		in := keyInputUnion{typ: inputKeyboard, ki: keybdInput{wVk: vk}}
		procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	}
	for i := len(vks) - 1; i >= 0; i-- {
		in := keyInputUnion{typ: inputKeyboard, ki: keybdInput{wVk: vks[i], dwFlags: keyEventKeyUp}}
		procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	}
	return nil
}
