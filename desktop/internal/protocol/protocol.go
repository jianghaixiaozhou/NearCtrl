package protocol

import (
	"encoding/binary"
	"errors"
)

const (
	FrameTypeJPEG byte = 0x01
	FrameHeader   int  = 5
)

var ErrInvalidFrame = errors.New("invalid binary frame")

// Control, handshake, clipboard, and file transfer JSON messages over /ws/remote.
type Message struct {
	Type       string   `json:"type"`
	Nonce      string   `json:"nonce,omitempty"`
	DeviceID   string   `json:"device_id,omitempty"`
	DeviceName string   `json:"device_name,omitempty"`
	ClientName string   `json:"client_name,omitempty"`
	Response   string   `json:"response,omitempty"`
	Mode       string   `json:"mode,omitempty"`
	Error      string   `json:"error,omitempty"`
	Width      int      `json:"width,omitempty"`
	Height     int      `json:"height,omitempty"`
	X          float64  `json:"x,omitempty"`
	Y          float64  `json:"y,omitempty"`
	Button     string   `json:"button,omitempty"`
	DX         int      `json:"dx,omitempty"`
	DY         int      `json:"dy,omitempty"`
	Key        string   `json:"key,omitempty"`
	Code       string   `json:"code,omitempty"`
	Ctrl       bool     `json:"ctrl,omitempty"`
	Alt        bool     `json:"alt,omitempty"`
	Shift      bool     `json:"shift,omitempty"`
	Meta       bool     `json:"meta,omitempty"`
	Text       string   `json:"text,omitempty"`
	AutoPaste  bool     `json:"auto_paste,omitempty"`
	Keys       []string `json:"keys,omitempty"`
	FPS        int      `json:"fps,omitempty"`
	Quality    int      `json:"quality,omitempty"`
	Scale      float64  `json:"scale,omitempty"`
	Timestamp  int64    `json:"ts,omitempty"`
	TransferID string   `json:"transfer_id,omitempty"`
	FileName   string   `json:"file_name,omitempty"`
	FileSize   int64    `json:"file_size,omitempty"`
	Data       string   `json:"data,omitempty"`
	SavedPath    string        `json:"saved_path,omitempty"`
	OK           bool          `json:"ok,omitempty"`
	MonitorIndex *int          `json:"monitor_index,omitempty"`
	Monitors     []MonitorDesc `json:"monitors,omitempty"`
}

// MonitorDesc mirrors capture.MonitorInfo for JSON wire messages.
type MonitorDesc struct {
	Index   int    `json:"index"`
	Name    string `json:"name"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Primary bool   `json:"primary"`
}

// EncodeJPEGFrame packs [0x01][uint16 width][uint16 height][jpeg bytes].
func EncodeJPEGFrame(width, height int, jpegBytes []byte) []byte {
	buf := make([]byte, FrameHeader+len(jpegBytes))
	buf[0] = FrameTypeJPEG
	binary.BigEndian.PutUint16(buf[1:3], uint16(width))
	binary.BigEndian.PutUint16(buf[3:5], uint16(height))
	copy(buf[FrameHeader:], jpegBytes)
	return buf
}

// DecodeJPEGFrame unpacks a binary JPEG screen frame.
func DecodeJPEGFrame(raw []byte) (width, height int, jpegBytes []byte, err error) {
	if len(raw) < FrameHeader || raw[0] != FrameTypeJPEG {
		return 0, 0, nil, ErrInvalidFrame
	}
	width = int(binary.BigEndian.Uint16(raw[1:3]))
	height = int(binary.BigEndian.Uint16(raw[3:5]))
	return width, height, raw[FrameHeader:], nil
}
