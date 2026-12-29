package server

import (
	"errors"
	"context"
	"encoding/json"
	"image"
	"io/fs"
	"net"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/auth"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/capture"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/clipboard"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/config"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/discovery"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/input"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/protocol"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/rtc"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/transfer"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/ui"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/updater"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/video"
	"github.com/pion/webrtc/v4"
)

const AppVersion = "2.0.2"

type Server struct {
	cfgPath    string
	cfg        *config.Config
	authMgr    *auth.Manager
	discovery  *discovery.Service
	capturer   capture.Capturer
	inputCtrl  input.Controller
	clipboard  clipboard.Manager
	updater    *updater.Updater
	receiveDir string
	onQuit     func()
	upgrader   websocket.Upgrader
	mu         sync.Mutex
}

func New(cfgPath string, cfg *config.Config, authMgr *auth.Manager, disc *discovery.Service, cap capture.Capturer, inp input.Controller) *Server {
	return &Server{
		cfgPath:    cfgPath,
		cfg:        cfg,
		authMgr:    authMgr,
		discovery:  disc,
		capturer:   cap,
		inputCtrl:  inp,
		clipboard:  clipboard.New(),
		updater:    updater.New(updater.DefaultRepo, AppVersion),
		receiveDir: transfer.DefaultReceiveDir(),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

func (s *Server) SetReceiveDir(dir string) {
	s.receiveDir = dir
}

func (s *Server) SetOnQuit(fn func()) {
	s.onQuit = fn
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Public LAN / Tailscale info & remote desktop websocket
	mux.HandleFunc("/api/ping", s.handlePing)
	mux.HandleFunc("/ws/remote", s.handleRemoteWS)

	// Loopback-only local management API
	mux.HandleFunc("/api/local/status", s.loopbackOnly(s.handleLocalStatus))
	mux.HandleFunc("/api/local/peers", s.loopbackOnly(s.handleLocalPeers))
	mux.HandleFunc("/api/local/recent", s.loopbackOnly(s.handleLocalRecent))
	mux.HandleFunc("/api/local/temp/refresh", s.loopbackOnly(s.handleRefreshTemp))
	mux.HandleFunc("/api/local/temp/policy", s.loopbackOnly(s.handleTempPolicy))
	mux.HandleFunc("/api/local/permanent", s.loopbackOnly(s.handleSetPermanent))
	mux.HandleFunc("/api/local/permanent/toggle", s.loopbackOnly(s.handleTogglePermanent))
	mux.HandleFunc("/api/local/update/check", s.loopbackOnly(s.handleUpdateCheck))
	mux.HandleFunc("/api/local/update/apply", s.loopbackOnly(s.handleUpdateApply))

	// Embedded UI served on loopback
	sub, _ := fs.Sub(ui.Files, "static")
	fileServer := http.FileServer(http.FS(sub))
	mux.Handle("/", s.loopbackOnly(fileServer.ServeHTTP))

	return mux
}

func (s *Server) loopbackOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		ip := net.ParseIP(strings.Trim(host, "[]"))
		if ip == nil || !ip.IsLoopback() {
			http.Error(w, "forbidden: local interface only", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func (s *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"device_id":   s.authMgr.DeviceID(),
		"device_name": s.cfg.DeviceName,
		"platform":    runtime.GOOS,
		"version":     AppVersion,
	})
}

func (s *Server) handleLocalStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"device_id":          s.authMgr.DeviceID(),
		"device_name":        s.cfg.DeviceName,
		"service_port":       s.cfg.ServicePort,
		"temp_code":          s.authMgr.TempCode(),
		"temp_enabled":       s.authMgr.TempEnabled(),
		"auto_rotate_temp":   s.authMgr.AutoRotateTemp(),
		"has_permanent_code": s.authMgr.HasPermanentCode(),
		"permanent_enabled":  s.authMgr.PermanentEnabled(),
		"local_ips":          discovery.LocalIPv4s(),
		"receive_dir":        s.receiveDir,
		"version":            AppVersion,
	})
}

func (s *Server) handleLocalPeers(w http.ResponseWriter, r *http.Request) {
	if s.discovery == nil {
		writeJSON(w, http.StatusOK, []discovery.Peer{})
		return
	}
	writeJSON(w, http.StatusOK, s.discovery.Peers())
}

func (s *Server) handleLocalRecent(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.mu.Lock()
		list := make([]config.RecentDevice, len(s.cfg.RecentDevices))
		copy(list, s.cfg.RecentDevices)
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, list)
	case http.MethodPost:
		var req config.RecentDevice
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		s.cfg.UpsertRecent(req)
		list := make([]config.RecentDevice, len(s.cfg.RecentDevices))
		copy(list, s.cfg.RecentDevices)
		if s.cfgPath != "" {
			_ = config.Save(s.cfgPath, s.cfg)
		}
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, list)
	case http.MethodDelete:
		id := r.URL.Query().Get("id")
		s.mu.Lock()
		s.cfg.RemoveRecent(id)
		list := make([]config.RecentDevice, len(s.cfg.RecentDevices))
		copy(list, s.cfg.RecentDevices)
		if s.cfgPath != "" {
			_ = config.Save(s.cfgPath, s.cfg)
		}
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, list)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleRefreshTemp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	code, err := s.authMgr.RefreshTempCode()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"temp_code": code})
}

func (s *Server) handleTempPolicy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		TempEnabled    bool `json:"temp_enabled"`
		AutoRotateTemp bool `json:"auto_rotate_temp"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	s.authMgr.SetTempPolicy(req.TempEnabled, req.AutoRotateTemp)
	s.persistConfig()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSetPermanent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Code    string `json:"code"`
		Enabled bool   `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if _, err := s.authMgr.SetPermanentCode(req.Code, req.Enabled); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.persistConfig()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleTogglePermanent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if err := s.authMgr.SetPermanentEnabled(req.Enabled); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.persistConfig()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	res, err := s.updater.Check(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleUpdateApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		DownloadURL string `json:"download_url"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	dlURL := strings.TrimSpace(req.DownloadURL)
	if dlURL == "" {
		res, err := s.updater.Check(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		if !res.HasUpdate || res.DownloadURL == "" {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "message": "当前已是最新版本"})
			return
		}
		dlURL = res.DownloadURL
	}

	if _, err := s.updater.DownloadAndStage(r.Context(), dlURL); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "新版本已下载，正在自动替换并重启…"})
	if s.onQuit != nil {
		go func() {
			time.Sleep(500 * time.Millisecond)
			s.onQuit()
		}()
	}
}

func (s *Server) persistConfig() {
	if s.cfgPath == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.TempEnabled = s.authMgr.TempEnabled()
	s.cfg.AutoRotateTemp = s.authMgr.AutoRotateTemp()
	s.cfg.PermanentHash = s.authMgr.PermanentHashHex()
	s.cfg.PermanentEnabled = s.authMgr.PermanentEnabled()
	_ = config.Save(s.cfgPath, s.cfg)
}

func (s *Server) handleRemoteWS(w http.ResponseWriter, r *http.Request) {
	defer func() {
		_ = recover()
	}()
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	remoteIP, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remoteIP = r.RemoteAddr
	}

	nonce, err := auth.GenerateNonce()
	if err != nil {
		return
	}

	sw, sh := s.capturer.Size()
	if err := conn.WriteJSON(protocol.Message{
		Type:       "challenge",
		Nonce:      nonce,
		DeviceID:   s.authMgr.DeviceID(),
		DeviceName: s.cfg.DeviceName,
		Width:      sw,
		Height:     sh,
	}); err != nil {
		return
	}

	// Authenticate within 10s
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	var authReq protocol.Message
	if err := conn.ReadJSON(&authReq); err != nil || authReq.Type != "auth" {
		_ = conn.WriteJSON(protocol.Message{Type: "auth_error", Error: "invalid auth message"})
		return
	}
	mode, err := s.authMgr.VerifyChallenge(remoteIP, authReq.DeviceID, nonce, authReq.Response)
	if err != nil {
		_ = conn.WriteJSON(protocol.Message{Type: "auth_error", Error: err.Error()})
		return
	}
	defer s.authMgr.OnSessionClosed(mode)

	var monDescs []protocol.MonitorDesc
	var activeMonIdx *int
	if mm, ok := s.capturer.(capture.MultiMonitorCapturer); ok {
		for _, m := range mm.Monitors() {
			monDescs = append(monDescs, protocol.MonitorDesc{
				Index:   m.Index,
				Name:    m.Name,
				Width:   m.Width,
				Height:  m.Height,
				Primary: m.Primary,
			})
		}
		curIdx := mm.ActiveMonitor()
		activeMonIdx = &curIdx
		if ba, ok := s.inputCtrl.(input.BoundsAwareController); ok {
			bx, by, bw, bh := mm.ActiveBounds()
			ba.SetCaptureBounds(bx, by, bw, bh)
		}
	}

	_ = conn.SetReadDeadline(time.Time{})
	hasH264 := video.H264Available()
	if err := conn.WriteJSON(protocol.Message{
		Type:         "auth_ok",
		DeviceID:     s.authMgr.DeviceID(),
		DeviceName:   s.cfg.DeviceName,
		Mode:         string(mode),
		Width:        sw,
		Height:       sh,
		MonitorIndex: activeMonIdx,
		Monitors:     monDescs,
		H264:         hasH264,
		WebRTC:       hasH264,
	}); err != nil {
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	receiver := transfer.NewReceiver(s.receiveDir)
	defer receiver.AbortAll()

	abr := video.NewAdaptiveController()
	h264Enc := video.NewH264Encoder()
	defer h264Enc.Close()

	var writeMu sync.Mutex
	var rtcMu sync.Mutex
	var rtcSess *rtc.Session
	defer func() {
		rtcMu.Lock()
		if rtcSess != nil {
			rtcSess.Close()
		}
		rtcMu.Unlock()
	}()

	var streamMode atomic.Value // "tiles" | "h264_ws" | "webrtc"
	streamMode.Store("tiles")

	var forceFrame atomic.Bool
	var forceKeyframe atomic.Bool
	var h264Disabled atomic.Bool
	var inFlight atomic.Int32
	var lastAckAt atomic.Int64
	lastAckAt.Store(time.Now().UnixMilli())
	var lastEncodeMs atomic.Int32

	writeJSONMsg := func(m protocol.Message) {
		writeMu.Lock()
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_ = conn.WriteJSON(m)
		writeMu.Unlock()
	}

	sendStreamInfo := func(codec, transport string) {
		auto, fps, scale, bps, _ := abr.Current()
		a := auto
		writeJSONMsg(protocol.Message{
			Type:        "stream_info",
			Codec:       codec,
			Transport:   transport,
			Auto:        &a,
			FPS:         fps,
			Scale:       scale,
			BitrateKbps: bps / 1000,
		})
	}

	// Screen streaming goroutine: WebRTC H.264 / WS H.264 / Dirty-Tile MJPEG fallback
	go func() {
		defer func() {
			_ = recover()
		}()
		tileEnc := capture.NewTileEncoder(128)
		streamStart := time.Now()
		lastInfoAt := time.Time{}
		lastInfoMode := ""
		var lastImg *image.RGBA
		h264ErrCount := 0

		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			_, curFPS, curScale, curBps, curQuality := abr.Current()
			curMode := streamMode.Load().(string)

			rtcMu.Lock()
			activeRTC := rtcSess
			rtcMu.Unlock()
			useWebRTC := activeRTC != nil && activeRTC.IsConnected() && !h264Disabled.Load()
			useH264WS := !useWebRTC && curMode == "h264_ws" && !h264Disabled.Load()

			// Backpressure for WebSocket modes (WebRTC uses UDP + RTCP ABR)
			if !useWebRTC && inFlight.Load() >= 2 && time.Now().UnixMilli()-lastAckAt.Load() < 350 {
				select {
				case <-ctx.Done():
					return
				case <-time.After(10 * time.Millisecond):
					continue
				}
			}

			start := time.Now()
			interval := time.Second / time.Duration(max(10, curFPS))
			needFull := forceFrame.Swap(false)
			if needFull {
				tileEnc.Reset()
				forceKeyframe.Store(true)
			}

			img, capErr := s.capturer.Capture()
			if capErr == nil && img != nil {
				lastImg = img
			} else if errors.Is(capErr, capture.ErrNoChange) && lastImg != nil && (needFull || forceKeyframe.Load()) {
				// Static screen right after WebRTC connect, Surface attach, or PLI: reuse cached frame for instant keyframe
				img = lastImg
				capErr = nil
			}

			if capErr == nil && img != nil {
				encStart := time.Now()
				if useWebRTC || useH264WS {
					ts := time.Since(streamStart)
					fk := forceKeyframe.Swap(false)
					pkts, fw, fh, hErr := h264Enc.EncodeRGBA(img, curScale, curFPS, curBps, ts, interval, fk)
					lastEncodeMs.Store(int32(time.Since(encStart).Milliseconds()))

					if hErr != nil {
						h264ErrCount++
						if errors.Is(hErr, video.ErrH264Unavailable) || h264ErrCount >= 2 {
							h264Disabled.Store(true)
							streamMode.Store("tiles")
							tileEnc.Reset()
							forceFrame.Store(true)
							rtcMu.Lock()
							if rtcSess != nil {
								rtcSess.Close()
								rtcSess = nil
							}
							rtcMu.Unlock()
							lastInfoMode = "Tiles"
							lastInfoAt = time.Now()
							sendStreamInfo("增量图块", "WS")
						}
					} else if len(pkts) > 0 {
						h264ErrCount = 0
						codecLabel := "H.264"
						if h264Enc.Hardware() {
							codecLabel = "H.264 硬编"
						}
						transportLabel := "WS"
						if useWebRTC {
							transportLabel = "WebRTC"
						}
						if lastInfoMode != transportLabel || time.Since(lastInfoAt) >= 3*time.Second {
							lastInfoMode = transportLabel
							lastInfoAt = time.Now()
							sendStreamInfo(codecLabel, transportLabel)
						}

						if useWebRTC {
							for _, pkt := range pkts {
								_ = activeRTC.WriteSample(pkt.Data, interval)
							}
						} else {
							for _, pkt := range pkts {
								frame := protocol.EncodeH264Frame(pkt.Keyframe, fw, fh, pkt.Data)
								inFlight.Add(1)
								writeMu.Lock()
								_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
								writeErr := conn.WriteMessage(websocket.BinaryMessage, frame)
								writeMu.Unlock()
								if writeErr != nil {
									cancel()
									_ = conn.Close()
									return
								}
							}
						}
					}
				} else {
					changed, isFull, fw, fh, fullJPG, tiles, encErr := tileEnc.Encode(img, curScale, curQuality, needFull)
					lastEncodeMs.Store(int32(time.Since(encStart).Milliseconds()))
					if encErr == nil && changed {
						if lastInfoMode != "Tiles" || time.Since(lastInfoAt) >= 4*time.Second {
							lastInfoMode = "Tiles"
							lastInfoAt = time.Now()
							sendStreamInfo("增量图块", "WS")
						}
						var frame []byte
						if isFull {
							frame = protocol.EncodeJPEGFrame(fw, fh, fullJPG)
						} else {
							pt := make([]protocol.TileFrame, len(tiles))
							for i, t := range tiles {
								pt[i] = protocol.TileFrame{X: t.X, Y: t.Y, W: t.W, H: t.H, JPEG: t.JPEG}
							}
							frame = protocol.EncodeTilesFrame(fw, fh, pt)
						}
						inFlight.Add(1)
						writeMu.Lock()
						_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
						writeErr := conn.WriteMessage(websocket.BinaryMessage, frame)
						writeMu.Unlock()
						if writeErr != nil {
							cancel()
							_ = conn.Close()
							return
						}
					}
				}
			} else if capErr != nil && !errors.Is(capErr, capture.ErrNoChange) {
				select {
				case <-ctx.Done():
					return
				case <-time.After(30 * time.Millisecond):
					continue
				}
			}

			if elapsed := time.Since(start); elapsed < interval {
				select {
				case <-ctx.Done():
					return
				case <-time.After(interval - elapsed):
				}
			}
		}
	}()

	// Control, signaling, telemetry, clipboard, and file transfer loop
	for {
		var msg protocol.Message
		if err := conn.ReadJSON(&msg); err != nil {
			cancel()
			return
		}
		switch msg.Type {
		case "ping":
			writeJSONMsg(protocol.Message{Type: "pong", Timestamp: msg.Timestamp})
		case "frame_ack":
			if cur := inFlight.Add(-1); cur < 0 {
				inFlight.Store(0)
			}
			lastAckAt.Store(time.Now().UnixMilli())
		case "net_stats":
			if abr.ReportMetrics(msg.RTTMs, msg.LossPct, int(lastEncodeMs.Load()), int(inFlight.Load())) {
				_, _, _, newBps, _ := abr.Current()
				h264Enc.SetBitrate(newBps)
			}
		case "request_keyframe":
			forceKeyframe.Store(true)
		case "stream_mode":
			switch msg.Mode {
			case "h264_ws":
				if hasH264 && !h264Disabled.Load() {
					streamMode.Store("h264_ws")
					forceKeyframe.Store(true)
				} else {
					streamMode.Store("tiles")
					forceFrame.Store(true)
					sendStreamInfo("增量图块", "WS")
				}
			case "tiles":
				streamMode.Store("tiles")
				rtcMu.Lock()
				if rtcSess != nil {
					rtcSess.Close()
					rtcSess = nil
				}
				rtcMu.Unlock()
				forceFrame.Store(true)
			}
		case "webrtc_offer":
			if hasH264 && !h264Disabled.Load() && msg.SDP != "" {
				sess, err := rtc.NewSession(
					func(cand webrtc.ICECandidateInit) {
						raw, mErr := json.Marshal(cand)
						if mErr == nil {
							writeJSONMsg(protocol.Message{Type: "webrtc_ice", Candidate: raw})
						}
					},
					func(connected bool) {
						if connected {
							streamMode.Store("webrtc")
							forceKeyframe.Store(true)
						} else {
							streamMode.Store("tiles")
							forceFrame.Store(true)
						}
					},
					func() {
						forceKeyframe.Store(true)
					},
				)
				if err == nil {
					if ansSDP, aErr := sess.AcceptOffer(msg.SDP); aErr == nil {
						rtcMu.Lock()
						if rtcSess != nil {
							rtcSess.Close()
						}
						rtcSess = sess
						rtcMu.Unlock()
						writeJSONMsg(protocol.Message{Type: "webrtc_answer", SDP: ansSDP})
					} else {
						sess.Close()
					}
				}
			}
		case "webrtc_ice":
			if len(msg.Candidate) > 0 {
				var cand webrtc.ICECandidateInit
				if err := json.Unmarshal(msg.Candidate, &cand); err == nil {
					rtcMu.Lock()
					if rtcSess != nil {
						_ = rtcSess.AddICECandidate(cand)
					}
					rtcMu.Unlock()
				}
			}
		case "mouse_move":
			_ = s.inputCtrl.MoveMouse(msg.X, msg.Y)
		case "mouse_down":
			_ = s.inputCtrl.MouseButton(msg.Button, true, msg.X, msg.Y)
		case "mouse_up":
			_ = s.inputCtrl.MouseButton(msg.Button, false, msg.X, msg.Y)
		case "mouse_wheel":
			_ = s.inputCtrl.MouseWheel(msg.DX, msg.DY)
		case "key_down":
			_ = s.inputCtrl.KeyEvent(msg.Key, msg.Code, true)
		case "key_up":
			_ = s.inputCtrl.KeyEvent(msg.Key, msg.Code, false)
		case "text":
			_ = s.inputCtrl.TypeText(msg.Text)
		case "shortcut":
			_ = s.inputCtrl.Shortcut(msg.Keys)
		case "clipboard_set":
			if err := s.clipboard.SetText(msg.Text); err != nil {
				writeJSONMsg(protocol.Message{Type: "clipboard_ack", OK: false, Error: err.Error()})
			} else {
				if msg.AutoPaste {
					_ = s.inputCtrl.Shortcut([]string{"ctrl", "v"})
				}
				writeJSONMsg(protocol.Message{Type: "clipboard_ack", OK: true})
			}
		case "clipboard_get":
			text, err := s.clipboard.GetText()
			if err != nil {
				writeJSONMsg(protocol.Message{Type: "clipboard_data", OK: false, Error: err.Error()})
			} else {
				writeJSONMsg(protocol.Message{Type: "clipboard_data", OK: true, Text: text})
			}
		case "file_start":
			if err := receiver.Start(msg.TransferID, msg.FileName, msg.FileSize); err != nil {
				writeJSONMsg(protocol.Message{
					Type:       "file_ack",
					TransferID: msg.TransferID,
					FileName:   msg.FileName,
					OK:         false,
					Error:      err.Error(),
				})
			}
		case "file_chunk":
			if err := receiver.WriteChunk(msg.TransferID, msg.Data); err != nil {
				writeJSONMsg(protocol.Message{
					Type:       "file_ack",
					TransferID: msg.TransferID,
					FileName:   msg.FileName,
					OK:         false,
					Error:      err.Error(),
				})
			}
		case "file_end":
			savedPath, err := receiver.Finish(msg.TransferID)
			if err != nil {
				writeJSONMsg(protocol.Message{
					Type:       "file_ack",
					TransferID: msg.TransferID,
					FileName:   msg.FileName,
					OK:         false,
					Error:      err.Error(),
				})
			} else {
				writeJSONMsg(protocol.Message{
					Type:       "file_ack",
					TransferID: msg.TransferID,
					FileName:   msg.FileName,
					SavedPath:  savedPath,
					OK:         true,
				})
			}
		case "select_monitor":
			if msg.MonitorIndex != nil {
				if mm, ok := s.capturer.(capture.MultiMonitorCapturer); ok {
					m := mm.SelectMonitor(*msg.MonitorIndex)
					if ba, ok := s.inputCtrl.(input.BoundsAwareController); ok {
						ba.SetCaptureBounds(m.X, m.Y, m.Width, m.Height)
					}
					forceFrame.Store(true)
					forceKeyframe.Store(true)
					idx := m.Index
					writeJSONMsg(protocol.Message{
						Type:         "monitor_changed",
						MonitorIndex: &idx,
						Width:        m.Width,
						Height:       m.Height,
					})
				}
			}
		case "settings":
			if msg.Auto != nil && *msg.Auto {
				abr.SetAuto(true)
			} else {
				abr.SetManual(msg.FPS, msg.Quality, msg.Scale, msg.BitrateKbps*1000)
				_, _, _, newBps, _ := abr.Current()
				h264Enc.SetBitrate(newBps)
			}
			forceKeyframe.Store(true)
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
