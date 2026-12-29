package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/auth"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/capture"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/config"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/input"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/protocol"
)

func dialAuthenticated(t *testing.T, srv *Server, deviceID, code string) (*httptest.Server, *websocket.Conn) {
	t.Helper()
	ts := httptest.NewServer(srv.Handler())
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/remote"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		ts.Close()
		t.Fatalf("Dial failed: %v", err)
	}

	var challenge protocol.Message
	if err := conn.ReadJSON(&challenge); err != nil {
		conn.Close()
		ts.Close()
		t.Fatalf("read challenge failed: %v", err)
	}
	resp := auth.ComputeResponse(auth.DeriveKey(deviceID, code), challenge.Nonce)
	if err := conn.WriteJSON(protocol.Message{
		Type:     "auth",
		DeviceID: deviceID,
		Response: resp,
	}); err != nil {
		conn.Close()
		ts.Close()
		t.Fatalf("write auth failed: %v", err)
	}
	var ack protocol.Message
	if err := conn.ReadJSON(&ack); err != nil || ack.Type != "auth_ok" {
		conn.Close()
		ts.Close()
		t.Fatalf("expected auth_ok, got %+v err=%v", ack, err)
	}
	return ts, conn
}

func readNextJSONMessage(t *testing.T, conn *websocket.Conn, wantType string) protocol.Message {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		_ = conn.SetReadDeadline(deadline)
		mt, raw, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read waiting for %s failed: %v", wantType, err)
		}
		if mt != websocket.TextMessage {
			continue
		}
		var msg protocol.Message
		if err := json.Unmarshal(raw, &msg); err != nil {
			continue
		}
		if msg.Type == wantType {
			return msg
		}
	}
	t.Fatalf("timed out waiting for %s", wantType)
	return protocol.Message{}
}

func TestRemoteWebSocketHandshakeAndFrameStreaming(t *testing.T) {
	cfg := &config.Config{
		DeviceID:       "482910375",
		DeviceName:     "Test-Host",
		ServicePort:    48901,
		TempEnabled:    true,
		AutoRotateTemp: true,
	}
	authMgr, err := auth.NewManager(cfg.DeviceID, true, true, "", false)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	if _, err := authMgr.SetPermanentCode("longpass2026", true); err != nil {
		t.Fatalf("SetPermanentCode failed: %v", err)
	}

	srv := New("", cfg, authMgr, nil, capture.New(), input.New())
	ts, conn := dialAuthenticated(t, srv, cfg.DeviceID, "longpass2026")
	defer ts.Close()
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var raw []byte
	for i := 0; i < 8; i++ {
		msgType, payload, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read frame failed: %v", err)
		}
		if msgType == websocket.BinaryMessage {
			raw = payload
			break
		}
	}
	if len(raw) == 0 {
		t.Fatalf("expected binary frame, got none")
	}
	w, h, jpg, err := protocol.DecodeJPEGFrame(raw)
	if err != nil || w <= 0 || h <= 0 || len(jpg) < 100 {
		t.Fatalf("invalid frame: w=%d h=%d len=%d err=%v", w, h, len(jpg), err)
	}
}

func TestClipboardSyncAndFileTransferOverWS(t *testing.T) {
	cfg := &config.Config{
		DeviceID:    "482910375",
		DeviceName:  "Test-Host",
		ServicePort: 48901,
	}
	authMgr, err := auth.NewManager(cfg.DeviceID, true, true, "", false)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	if _, err := authMgr.SetPermanentCode("secret2026", true); err != nil {
		t.Fatalf("SetPermanentCode failed: %v", err)
	}

	srv := New("", cfg, authMgr, nil, capture.New(), input.New())
	recvDir := t.TempDir()
	srv.SetReceiveDir(recvDir)

	ts, conn := dialAuthenticated(t, srv, cfg.DeviceID, "secret2026")
	defer ts.Close()
	defer conn.Close()

	// 1. Clipboard set + get
	wantClip := "Tailscale 远程剪贴板同步内容"
	if err := conn.WriteJSON(protocol.Message{Type: "clipboard_set", Text: wantClip, AutoPaste: true}); err != nil {
		t.Fatalf("write clipboard_set failed: %v", err)
	}
	ack := readNextJSONMessage(t, conn, "clipboard_ack")
	if !ack.OK {
		t.Fatalf("clipboard_ack not ok: %+v", ack)
	}

	if err := conn.WriteJSON(protocol.Message{Type: "clipboard_get"}); err != nil {
		t.Fatalf("write clipboard_get failed: %v", err)
	}
	dataMsg := readNextJSONMessage(t, conn, "clipboard_data")
	if !dataMsg.OK || dataMsg.Text != wantClip {
		t.Fatalf("clipboard_data mismatch: %+v", dataMsg)
	}

	// 2. Chunked file transfer
	payload := []byte("NearCtrl file transfer payload 2026")
	_ = conn.WriteJSON(protocol.Message{
		Type:       "file_start",
		TransferID: "f1",
		FileName:   "hello.txt",
		FileSize:   int64(len(payload)),
	})
	_ = conn.WriteJSON(protocol.Message{
		Type:       "file_chunk",
		TransferID: "f1",
		Data:       base64.StdEncoding.EncodeToString(payload),
	})
	_ = conn.WriteJSON(protocol.Message{
		Type:       "file_end",
		TransferID: "f1",
		FileName:   "hello.txt",
	})

	fileAck := readNextJSONMessage(t, conn, "file_ack")
	if !fileAck.OK || fileAck.SavedPath == "" {
		t.Fatalf("file_ack failed: %+v", fileAck)
	}
	gotBytes, err := os.ReadFile(fileAck.SavedPath)
	if err != nil || string(gotBytes) != string(payload) {
		t.Fatalf("saved file mismatch: got=%q err=%v", string(gotBytes), err)
	}
}

func TestLocalRecentDevicesAPI(t *testing.T) {
	cfg := &config.Config{
		DeviceID:    "482910375",
		DeviceName:  "Test-Host",
		ServicePort: 48901,
	}
	authMgr, err := auth.NewManager(cfg.DeviceID, true, true, "", false)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	srv := New("", cfg, authMgr, nil, capture.New(), input.New())
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	body := bytes.NewBufferString(`{"id":"111222333","name":"Tailscale-PC","address":"100.88.0.5:48901"}`)
	resp, err := http.Post(ts.URL+"/api/local/recent", "application/json", body)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("POST recent failed: err=%v status=%v", err, resp)
	}
	resp.Body.Close()

	getResp, err := http.Get(ts.URL + "/api/local/recent")
	if err != nil || getResp.StatusCode != http.StatusOK {
		t.Fatalf("GET recent failed: %v", err)
	}
	var list []config.RecentDevice
	if err := json.NewDecoder(getResp.Body).Decode(&list); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	getResp.Body.Close()
	if len(list) != 1 || list[0].Address != "100.88.0.5:48901" {
		t.Fatalf("unexpected recent list: %+v", list)
	}

	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/local/recent?id=111222333", nil)
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil || delResp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE recent failed: %v", err)
	}
	delResp.Body.Close()
	if len(cfg.RecentDevices) != 0 {
		t.Fatalf("expected empty recent list after delete")
	}
}
