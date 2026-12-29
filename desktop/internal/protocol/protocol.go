package protocol

import (
	"encoding/binary"
	"encoding/json"
	"errors"
)

const (
	FrameTypeJPEG  byte = 0x01
	FrameTypeTiles byte = 0x02
	FrameTypeH264  byte = 0x03
	FrameHeader    int  = 5
)

// TileFrame carries one dirty rectangle JPEG payload inside a FrameTypeTiles packet.
type TileFrame struct {
	X    int
	Y    int
	W    int
	H    int
	JPEG []byte
}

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
	MonitorIndex *int            `json:"monitor_index,omitempty"`
	Monitors     []MonitorDesc   `json:"monitors,omitempty"`
	H264         bool            `json:"h264,omitempty"`
	WebRTC       bool            `json:"webrtc,omitempty"`
	SDP          string          `json:"sdp,omitempty"`
	Candidate    json.RawMessage `json:"candidate,omitempty"`
	Auto         *bool           `json:"auto,omitempty"`
	BitrateKbps  int             `json:"bitrate_kbps,omitempty"`
	RTTMs        int             `json:"rtt_ms,omitempty"`
	LossPct      float64         `json:"loss_pct,omitempty"`
	Codec        string          `json:"codec,omitempty"`
	Transport    string          `json:"transport,omitempty"`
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

// EncodeTilesFrame packs [0x02][uint16 fullW][uint16 fullH][uint16 count]
// followed by [uint16 x][uint16 y][uint16 w][uint16 h][uint32 len][jpeg] per tile.
func EncodeTilesFrame(fullW, fullH int, tiles []TileFrame) []byte {
	total := 7
	for _, t := range tiles {
		total += 12 + len(t.JPEG)
	}
	buf := make([]byte, total)
	buf[0] = FrameTypeTiles
	binary.BigEndian.PutUint16(buf[1:3], uint16(fullW))
	binary.BigEndian.PutUint16(buf[3:5], uint16(fullH))
	binary.BigEndian.PutUint16(buf[5:7], uint16(len(tiles)))
	off := 7
	for _, t := range tiles {
		binary.BigEndian.PutUint16(buf[off:off+2], uint16(t.X))
		binary.BigEndian.PutUint16(buf[off+2:off+4], uint16(t.Y))
		binary.BigEndian.PutUint16(buf[off+4:off+6], uint16(t.W))
		binary.BigEndian.PutUint16(buf[off+6:off+8], uint16(t.H))
		binary.BigEndian.PutUint32(buf[off+8:off+12], uint32(len(t.JPEG)))
		copy(buf[off+12:off+12+len(t.JPEG)], t.JPEG)
		off += 12 + len(t.JPEG)
	}
	return buf
}

// DecodeTilesFrame unpacks a FrameTypeTiles packet.
func DecodeTilesFrame(raw []byte) (fullW, fullH int, tiles []TileFrame, err error) {
	if len(raw) < 7 || raw[0] != FrameTypeTiles {
		return 0, 0, nil, ErrInvalidFrame
	}
	fullW = int(binary.BigEndian.Uint16(raw[1:3]))
	fullH = int(binary.BigEndian.Uint16(raw[3:5]))
	count := int(binary.BigEndian.Uint16(raw[5:7]))
	off := 7
	tiles = make([]TileFrame, 0, count)
	for i := 0; i < count; i++ {
		if off+12 > len(raw) {
			return 0, 0, nil, ErrInvalidFrame
		}
		x := int(binary.BigEndian.Uint16(raw[off : off+2]))
		y := int(binary.BigEndian.Uint16(raw[off+2 : off+4]))
		w := int(binary.BigEndian.Uint16(raw[off+4 : off+6]))
		h := int(binary.BigEndian.Uint16(raw[off+6 : off+8]))
		n := int(binary.BigEndian.Uint32(raw[off+8 : off+12]))
		off += 12
		if n < 0 || off+n > len(raw) {
			return 0, 0, nil, ErrInvalidFrame
		}
		tiles = append(tiles, TileFrame{X: x, Y: y, W: w, H: h, JPEG: raw[off : off+n]})
		off += n
	}
	return fullW, fullH, tiles, nil
}

// EncodeH264Frame packs [0x03][flags(bit0=keyframe)][uint16 w][uint16 h][Annex-B bytes].
func EncodeH264Frame(keyframe bool, width, height int, annexB []byte) []byte {
	buf := make([]byte, 6+len(annexB))
	buf[0] = FrameTypeH264
	if keyframe {
		buf[1] = 1
	}
	binary.BigEndian.PutUint16(buf[2:4], uint16(width))
	binary.BigEndian.PutUint16(buf[4:6], uint16(height))
	copy(buf[6:], annexB)
	return buf
}

// DecodeH264Frame unpacks a FrameTypeH264 packet.
func DecodeH264Frame(raw []byte) (keyframe bool, width, height int, annexB []byte, err error) {
	if len(raw) < 7 || raw[0] != FrameTypeH264 {
		return false, 0, 0, nil, ErrInvalidFrame
	}
	keyframe = (raw[1] & 1) != 0
	width = int(binary.BigEndian.Uint16(raw[2:4]))
	height = int(binary.BigEndian.Uint16(raw[4:6]))
	return keyframe, width, height, raw[6:], nil
}
