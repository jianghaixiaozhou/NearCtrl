package video

import (
	"sync"
	"time"
)

// Tier represents one adaptive encoding profile.
type Tier struct {
	Name       string
	Scale      float64
	FPS        int
	BitrateBps int
}

var defaultTiers = []Tier{
	{Name: "省流", Scale: 0.55, FPS: 15, BitrateBps: 700_000},
	{Name: "流畅", Scale: 0.70, FPS: 24, BitrateBps: 1_400_000},
	{Name: "均衡", Scale: 0.85, FPS: 30, BitrateBps: 2_800_000},
	{Name: "高清", Scale: 1.00, FPS: 30, BitrateBps: 4_800_000},
	{Name: "超清", Scale: 1.00, FPS: 60, BitrateBps: 8_000_000},
}

// AdaptiveController dynamically adjusts bitrate, FPS, and resolution scale
// based on live RTT, packet loss, encode duration, and in-flight frame pressure.
type AdaptiveController struct {
	mu            sync.Mutex
	auto          bool
	tierIdx       int
	bitrateBps    int
	fps           int
	scale         float64
	quality       int // fallback JPEG quality
	lastUpgradeAt time.Time
	lastAdjustAt  time.Time
	healthyStreak int
}

func NewAdaptiveController() *AdaptiveController {
	t := defaultTiers[2] // start at balanced 30fps / 2.8Mbps
	now := time.Now()
	return &AdaptiveController{
		auto:          true,
		tierIdx:       2,
		bitrateBps:    t.BitrateBps,
		fps:           t.FPS,
		scale:         t.Scale,
		quality:       72,
		lastUpgradeAt: now,
		lastAdjustAt:  now,
	}
}

func (a *AdaptiveController) SetAuto(enabled bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.auto = enabled
	if enabled {
		a.healthyStreak = 0
		a.lastAdjustAt = time.Now()
	}
}

func (a *AdaptiveController) SetManual(fps int, quality int, scale float64, bitrateBps int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.auto = false
	if fps >= 5 && fps <= 60 {
		a.fps = fps
	}
	if quality >= 20 && quality <= 95 {
		a.quality = quality
	}
	if scale >= 0.3 && scale <= 1.0 {
		a.scale = scale
	}
	if bitrateBps >= 300_000 && bitrateBps <= 15_000_000 {
		a.bitrateBps = bitrateBps
	} else {
		// Derive sensible H.264 bitrate from manual quality/scale
		a.bitrateBps = int(float64(a.quality) / 70.0 * a.scale * a.scale * 3_500_000)
		if a.bitrateBps < 500_000 {
			a.bitrateBps = 500_000
		}
		if a.bitrateBps > 10_000_000 {
			a.bitrateBps = 10_000_000
		}
	}
}

func (a *AdaptiveController) Current() (auto bool, fps int, scale float64, bitrateBps int, jpegQuality int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.auto, a.fps, a.scale, a.bitrateBps, a.quality
}

// ReportMetrics evaluates live network/encoder telemetry and returns true if
// encoding parameters changed.
func (a *AdaptiveController) ReportMetrics(rttMs int, lossPct float64, encodeMs int, inFlight int) (changed bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.auto {
		return false
	}

	now := time.Now()
	frameBudgetMs := 1000 / max(1, a.fps)
	congested := rttMs >= 130 || lossPct >= 2.0 || inFlight >= 2 || encodeMs > frameBudgetMs
	mildStress := rttMs >= 80 || lossPct >= 0.8

	if congested {
		a.healthyStreak = 0
		if now.Sub(a.lastAdjustAt) < 1200*time.Millisecond {
			return false
		}
		a.lastAdjustAt = now
		if a.tierIdx > 0 {
			a.tierIdx--
			a.applyTierLocked(defaultTiers[a.tierIdx])
			return true
		}
		// Already at lowest tier: trim bitrate down to 400kbps floor
		if a.bitrateBps > 400_000 {
			a.bitrateBps = max(400_000, a.bitrateBps*3/4)
			a.quality = max(40, a.quality-8)
			return true
		}
		return false
	}

	if mildStress {
		a.healthyStreak = 0
		if now.Sub(a.lastAdjustAt) >= 2*time.Second {
			minBps := defaultTiers[a.tierIdx].BitrateBps * 7 / 10
			if a.bitrateBps > minBps {
				a.bitrateBps = max(minBps, a.bitrateBps*85/100)
				a.lastAdjustAt = now
				return true
			}
		}
		return false
	}

	// Healthy network: accumulate streak and smoothly upgrade
	if rttMs < 55 && lossPct < 0.3 && inFlight <= 1 && encodeMs <= frameBudgetMs*7/10 {
		a.healthyStreak++
		if a.healthyStreak >= 3 && now.Sub(a.lastUpgradeAt) >= 3500*time.Millisecond {
			a.healthyStreak = 0
			a.lastUpgradeAt = now
			a.lastAdjustAt = now
			if a.bitrateBps < defaultTiers[a.tierIdx].BitrateBps {
				a.bitrateBps = defaultTiers[a.tierIdx].BitrateBps
				return true
			}
			if a.tierIdx < len(defaultTiers)-1 {
				a.tierIdx++
				a.applyTierLocked(defaultTiers[a.tierIdx])
				return true
			}
		}
	}
	return false
}

func (a *AdaptiveController) applyTierLocked(t Tier) {
	a.scale = t.Scale
	a.fps = t.FPS
	a.bitrateBps = t.BitrateBps
	switch a.tierIdx {
	case 0:
		a.quality = 48
	case 1:
		a.quality = 60
	case 2:
		a.quality = 72
	case 3:
		a.quality = 82
	default:
		a.quality = 88
	}
}
