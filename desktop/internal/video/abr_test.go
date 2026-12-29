package video

import (
	"testing"
	"time"
)

func TestAdaptiveControllerDowngradeAndUpgrade(t *testing.T) {
	abr := NewAdaptiveController()
	auto, fps0, scale0, bps0, _ := abr.Current()
	if !auto || fps0 != 30 || scale0 != 0.85 || bps0 != 2_800_000 {
		t.Fatalf("unexpected initial state: auto=%v fps=%d scale=%v bps=%d", auto, fps0, scale0, bps0)
	}

	// Backdate timers so test runs immediately without sleeping
	abr.lastAdjustAt = time.Now().Add(-5 * time.Second)
	if !abr.ReportMetrics(180, 3.5, 10, 2) {
		t.Fatalf("expected downgrade under high RTT/loss")
	}
	_, fps1, scale1, bps1, _ := abr.Current()
	if bps1 >= bps0 || fps1 > fps0 || scale1 > scale0 {
		t.Fatalf("expected lower tier after congestion: got fps=%d scale=%v bps=%d", fps1, scale1, bps1)
	}

	// Healthy streak should upgrade back
	abr.lastUpgradeAt = time.Now().Add(-5 * time.Second)
	abr.ReportMetrics(18, 0.0, 4, 0)
	abr.ReportMetrics(18, 0.0, 4, 0)
	if !abr.ReportMetrics(18, 0.0, 4, 0) {
		t.Fatalf("expected upgrade after 3 healthy samples")
	}
	_, _, _, bps2, _ := abr.Current()
	if bps2 <= bps1 {
		t.Fatalf("expected higher bitrate after recovery: got %d <= %d", bps2, bps1)
	}

	// Manual mode locks settings against telemetry changes
	abr.SetManual(20, 65, 0.7, 1_500_000)
	abr.lastAdjustAt = time.Now().Add(-5 * time.Second)
	if abr.ReportMetrics(300, 10.0, 50, 3) {
		t.Fatalf("manual mode should ignore adaptive telemetry")
	}
}
