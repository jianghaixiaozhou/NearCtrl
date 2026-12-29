package discovery

import (
	"testing"
	"time"
)

func TestDiscoveryPeerTrackingAndExpiry(t *testing.T) {
	svc := NewService("111222333", "Host-A", 48901, 48900, "1.0.0")
	now := time.Now()
	svc.nowFn = func() time.Time { return now }

	// Self beacon must be ignored
	svc.HandleBeacon(Packet{Type: PacketTypeBeacon, ID: "111222333", Name: "Host-A", Port: 48901}, "192.168.1.10")
	if len(svc.Peers()) != 0 {
		t.Fatalf("expected self beacon to be ignored")
	}

	// Remote peer added
	svc.HandleBeacon(Packet{Type: PacketTypeBeacon, ID: "444555666", Name: "Workstation", Port: 48901, Platform: "windows"}, "192.168.1.25")
	peer, ok := svc.Lookup("444555666")
	if !ok || peer.IP != "192.168.1.25" || peer.Name != "Workstation" {
		t.Fatalf("unexpected peer lookup result: ok=%v peer=%+v", ok, peer)
	}

	// After TTL, peer expires
	now = now.Add(PeerTTL + time.Second)
	if len(svc.Peers()) != 0 {
		t.Fatalf("expected peer to expire after TTL")
	}
}
