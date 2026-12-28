package input

import (
	"math"
	"time"
)

type PhysicsConfig struct {
	BaseSensitivity float64
	AccelFactor     float64
	SpeedThreshold  float64
	MaxGain         float64
	ScrollScale     float64
	IdleReset       time.Duration
}

func DefaultPhysicsConfig() PhysicsConfig {
	return PhysicsConfig{
		BaseSensitivity: 1.65,
		AccelFactor:     1.50,
		SpeedThreshold:  0.12, // dp/ms: slow movement stays 1:1 linear for precision clicking
		MaxGain:         7.50, // fast thumb flick crosses 1080p/4K screen smoothly
		ScrollScale:     5.50, // converts touch dp into smooth Win32 WHEEL_DELTA (120 = 1 notch)
		IdleReset:       150 * time.Millisecond,
	}
}

type PointerPhysics struct {
	cfg        PhysicsConfig
	remX       float64
	remY       float64
	remScroll  float64
	lastMoveAt time.Time
	lastScrlAt time.Time
}

func NewPointerPhysics(cfg PhysicsConfig) *PointerPhysics {
	def := DefaultPhysicsConfig()
	if cfg.BaseSensitivity <= 0 {
		cfg.BaseSensitivity = def.BaseSensitivity
	}
	if cfg.AccelFactor < 0 {
		cfg.AccelFactor = def.AccelFactor
	}
	if cfg.SpeedThreshold < 0 {
		cfg.SpeedThreshold = def.SpeedThreshold
	}
	if cfg.MaxGain <= 0 {
		cfg.MaxGain = def.MaxGain
	}
	if cfg.ScrollScale <= 0 {
		cfg.ScrollScale = def.ScrollScale
	}
	if cfg.IdleReset <= 0 {
		cfg.IdleReset = def.IdleReset
	}
	return &PointerPhysics{cfg: cfg}
}

// ComputeMove applies velocity-based pointer acceleration and preserves fractional pixel remainders.
func (p *PointerPhysics) ComputeMove(dx, dy float64, now time.Time) (int32, int32) {
	if dx == 0 && dy == 0 {
		return 0, 0
	}

	dtMs := 16.0
	if !p.lastMoveAt.IsZero() {
		gap := now.Sub(p.lastMoveAt)
		if gap > p.cfg.IdleReset {
			p.remX = 0
			p.remY = 0
		} else {
			dtMs = float64(gap.Microseconds()) / 1000.0
			if dtMs < 4.0 {
				dtMs = 4.0
			} else if dtMs > 50.0 {
				dtMs = 50.0
			}
		}
	}
	p.lastMoveAt = now

	dist := math.Hypot(dx, dy)
	speed := dist / dtMs // dp per ms

	gain := p.cfg.BaseSensitivity
	if speed > p.cfg.SpeedThreshold {
		gain = p.cfg.BaseSensitivity * (1.0 + p.cfg.AccelFactor*(speed-p.cfg.SpeedThreshold))
	}
	if gain > p.cfg.MaxGain {
		gain = p.cfg.MaxGain
	}

	totalX := dx*gain + p.remX
	totalY := dy*gain + p.remY

	outX := math.Trunc(totalX)
	outY := math.Trunc(totalY)

	p.remX = totalX - outX
	p.remY = totalY - outY

	return int32(outX), int32(outY)
}

// ComputeScroll converts two-finger vertical drag deltas into smooth wheel units.
// Positive dy (dragging fingers downward) scrolls up (natural trackpad scrolling).
func (p *PointerPhysics) ComputeScroll(dy float64, now time.Time) int32 {
	if dy == 0 {
		return 0
	}
	if !p.lastScrlAt.IsZero() && now.Sub(p.lastScrlAt) > p.cfg.IdleReset {
		p.remScroll = 0
	}
	p.lastScrlAt = now

	total := dy*p.cfg.ScrollScale + p.remScroll
	out := math.Trunc(total)
	p.remScroll = total - out

	return int32(out)
}
