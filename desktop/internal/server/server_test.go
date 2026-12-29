package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/remote"

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Dial failed: %v", err)
	}
	defer conn.Close()

	var challenge protocol.Message
	if err := conn.ReadJSON(&challenge); err != nil {
		t.Fatalf("read challenge failed: %v", err)
	}
	if challenge.Type != "challenge" || challenge.Nonce == "" {
		t.Fatalf("unexpected challenge: %+v", challenge)
	}

	resp := auth.ComputeResponse(auth.DeriveKey(cfg.DeviceID, "longpass2026"), challenge.Nonce)
	if err := conn.WriteJSON(protocol.Message{
		Type:     "auth",
		DeviceID: cfg.DeviceID,
		Response: resp,
	}); err != nil {
		t.Fatalf("write auth failed: %v", err)
	}

	var ack protocol.Message
	if err := conn.ReadJSON(&ack); err != nil {
		t.Fatalf("read auth_ok failed: %v", err)
	}
	if ack.Type != "auth_ok" || ack.Mode != string(auth.ModePermanent) {
		t.Fatalf("expected permanent auth_ok, got %+v", ack)
	}

	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	msgType, raw, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read frame failed: %v", err)
	}
	if msgType != websocket.BinaryMessage {
		t.Fatalf("expected binary frame, got type %d", msgType)
	}
	w, h, jpg, err := protocol.DecodeJPEGFrame(raw)
	if err != nil || w <= 0 || h <= 0 || len(jpg) < 100 {
		t.Fatalf("invalid frame: w=%d h=%d len=%d err=%v", w, h, len(jpg), err)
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
