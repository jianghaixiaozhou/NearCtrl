package input

import "strings"

// Controller injects remote mouse and keyboard events into the local OS.
type Controller interface {
	MoveMouse(normX, normY float64) error
	MouseButton(button string, down bool, normX, normY float64) error
	MouseWheel(dx, dy int) error
	KeyEvent(key, code string, down bool) error
	TypeText(text string) error
	Shortcut(keys []string) error
}

// BoundsAwareController maps normalized [0,1] coordinates onto a specific monitor
// rectangle within the OS virtual desktop.
type BoundsAwareController interface {
	SetCaptureBounds(x, y, w, h int)
}

// Clamp01 clamps normalized coordinates to [0, 1].
func Clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// MapKeyToVK maps DOM key/code or shorthand names to Windows Virtual-Key codes.
func MapKeyToVK(key, code string) uint16 {
	k := strings.ToLower(strings.TrimSpace(key))
	c := strings.ToLower(strings.TrimSpace(code))

	switch k {
	case "enter", "return":
		return 0x0D
	case "backspace":
		return 0x08
	case "tab":
		return 0x09
	case "escape", "esc":
		return 0x1B
	case " ", "space", "spacebar":
		return 0x20
	case "arrowleft", "left":
		return 0x25
	case "arrowup", "up":
		return 0x26
	case "arrowright", "right":
		return 0x27
	case "arrowdown", "down":
		return 0x28
	case "delete", "del":
		return 0x2E
	case "home":
		return 0x24
	case "end":
		return 0x23
	case "pageup":
		return 0x21
	case "pagedown":
		return 0x22
	case "control", "ctrl":
		return 0x11
	case "alt":
		return 0x12
	case "shift":
		return 0x10
	case "meta", "win", "windows", "os":
		return 0x5B
	case "capslock":
		return 0x14
	case "f1":
		return 0x70
	case "f2":
		return 0x71
	case "f3":
		return 0x72
	case "f4":
		return 0x73
	case "f5":
		return 0x74
	case "f6":
		return 0x75
	case "f7":
		return 0x76
	case "f8":
		return 0x77
	case "f9":
		return 0x78
	case "f10":
		return 0x79
	case "f11":
		return 0x7A
	case "f12":
		return 0x7B
	}

	if len(k) == 1 {
		ch := k[0]
		if ch >= 'a' && ch <= 'z' {
			return uint16('A' + (ch - 'a'))
		}
		if ch >= '0' && ch <= '9' {
			return uint16(ch)
		}
	}

	if strings.HasPrefix(c, "key") && len(c) == 4 {
		ch := c[3]
		if ch >= 'a' && ch <= 'z' {
			return uint16('A' + (ch - 'a'))
		}
	}
	if strings.HasPrefix(c, "digit") && len(c) == 6 {
		ch := c[5]
		if ch >= '0' && ch <= '9' {
			return uint16(ch)
		}
	}

	return 0
}
