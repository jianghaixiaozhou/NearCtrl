package rtc

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

// Session manages one WebRTC H.264 video peer connection for a remote viewer.
type Session struct {
	pc        *webrtc.PeerConnection
	track     *webrtc.TrackLocalStaticSample
	connected atomic.Bool
	closed    atomic.Bool
	mu        sync.Mutex
}

// NewSession creates a Pion WebRTC PeerConnection with H.264 video codec support
// across all common browser H.264 profiles (42e01f, 42001f, 4d001f, 64001f) and PLI/FIR feedback.
func NewSession(onICE func(webrtc.ICECandidateInit), onConnected func(bool), onPLI func()) (*Session, error) {
	m := &webrtc.MediaEngine{}
	videoRTCPFeedback := []webrtc.RTCPFeedback{
		{Type: "goog-remb", Parameter: ""},
		{Type: "ccm", Parameter: "fir"},
		{Type: "nack", Parameter: ""},
		{Type: "nack", Parameter: "pli"},
	}
	for _, cp := range []webrtc.RTPCodecParameters{
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{
				MimeType:     webrtc.MimeTypeH264,
				ClockRate:    90000,
				SDPFmtpLine:  "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
				RTCPFeedback: videoRTCPFeedback,
			},
			PayloadType: 102,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{
				MimeType:     webrtc.MimeTypeH264,
				ClockRate:    90000,
				SDPFmtpLine:  "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42001f",
				RTCPFeedback: videoRTCPFeedback,
			},
			PayloadType: 104,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{
				MimeType:     webrtc.MimeTypeH264,
				ClockRate:    90000,
				SDPFmtpLine:  "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=4d001f",
				RTCPFeedback: videoRTCPFeedback,
			},
			PayloadType: 106,
		},
	} {
		if err := m.RegisterCodec(cp, webrtc.RTPCodecTypeVideo); err != nil {
			return nil, err
		}
	}

	api := webrtc.NewAPI(webrtc.WithMediaEngine(m))
	pc, err := api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return nil, err
	}

	// Omit SDPFmtpLine on the track so Pion matches whichever H.264 profile-level-id the browser prefers.
	track, err := webrtc.NewTrackLocalStaticSample(
		webrtc.RTPCodecCapability{
			MimeType:  webrtc.MimeTypeH264,
			ClockRate: 90000,
		},
		"video",
		"nearctrl-screen",
	)
	if err != nil {
		_ = pc.Close()
		return nil, err
	}

	sender, err := pc.AddTrack(track)
	if err != nil {
		_ = pc.Close()
		return nil, err
	}

	s := &Session{
		pc:    pc,
		track: track,
	}

	// Read incoming RTCP packets (PLI / FIR) so packet loss recovers on the very next frame
	go func() {
		buf := make([]byte, 1500)
		for {
			n, _, rErr := sender.Read(buf)
			if rErr != nil {
				return
			}
			pkts, pErr := rtcp.Unmarshal(buf[:n])
			if pErr != nil {
				continue
			}
			for _, pkt := range pkts {
				switch pkt.(type) {
				case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
					if onPLI != nil {
						onPLI()
					}
				}
			}
		}
	}()

	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c != nil && onICE != nil {
			onICE(c.ToJSON())
		}
	})

	pc.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		switch st {
		case webrtc.PeerConnectionStateConnected:
			s.connected.Store(true)
			if onConnected != nil {
				onConnected(true)
			}
		case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateDisconnected, webrtc.PeerConnectionStateClosed:
			s.connected.Store(false)
			if onConnected != nil {
				onConnected(false)
			}
		}
	})

	return s, nil
}

// AcceptOffer applies the viewer's SDP offer and returns the host's SDP answer.
func (s *Session) AcceptOffer(offerSDP string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.pc.SetRemoteDescription(webrtc.SessionDescription{
		Type: webrtc.SDPTypeOffer,
		SDP:  offerSDP,
	}); err != nil {
		return "", err
	}
	answer, err := s.pc.CreateAnswer(nil)
	if err != nil {
		return "", err
	}
	if err := s.pc.SetLocalDescription(answer); err != nil {
		return "", err
	}
	return answer.SDP, nil
}

// AddICECandidate adds a trickle ICE candidate from the viewer.
func (s *Session) AddICECandidate(cand webrtc.ICECandidateInit) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed.Load() {
		return nil
	}
	return s.pc.AddICECandidate(cand)
}

func (s *Session) IsConnected() bool {
	return s.connected.Load() && !s.closed.Load()
}

// WriteSample writes one H.264 Annex-B access unit to the WebRTC UDP video track.
func (s *Session) WriteSample(annexB []byte, duration time.Duration) error {
	if !s.IsConnected() || len(annexB) == 0 {
		return nil
	}
	if duration <= 0 {
		duration = 33 * time.Millisecond
	}
	return s.track.WriteSample(media.Sample{
		Data:     annexB,
		Duration: duration,
	})
}

func (s *Session) Close() {
	if s.closed.Swap(true) {
		return
	}
	s.connected.Store(false)
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.pc.Close()
}
