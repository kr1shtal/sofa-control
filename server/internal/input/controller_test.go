package input

import (
	"math"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestSubPixelRemainderAccumulation(t *testing.T) {
	p := NewPointerPhysics(PhysicsConfig{
		BaseSensitivity: 1.0,
		AccelFactor:     0.0,
		SpeedThreshold:  100.0,
		MaxGain:         1.0,
		IdleReset:       200 * time.Millisecond,
	})

	t0 := time.Now()
	var sumX int32
	for i := 0; i < 5; i++ {
		mx, my := p.ComputeMove(0.3, 0.0, t0.Add(time.Duration(i*16)*time.Millisecond))
		if my != 0 {
			t.Fatalf("expected my=0, got %d", my)
		}
		sumX += mx
	}

	// 5 * 0.3 = 1.5 -> integer output sum must be 1, with 0.5 preserved as remainder
	if sumX != 1 {
		t.Fatalf("expected accumulated integer movement of 1, got %d", sumX)
	}

	// One more 0.5 step should tip remainder (0.5 + 0.5 = 1.0) into 1 pixel
	mx, _ := p.ComputeMove(0.5, 0.0, t0.Add(96*time.Millisecond))
	if mx != 1 {
		t.Fatalf("expected remainder rollover to 1, got %d", mx)
	}
}

func TestIdleResetsRemainder(t *testing.T) {
	p := NewPointerPhysics(PhysicsConfig{
		BaseSensitivity: 1.0,
		AccelFactor:     0.0,
		SpeedThreshold:  100.0,
		MaxGain:         1.0,
		IdleReset:       100 * time.Millisecond,
	})

	t0 := time.Now()
	mx, _ := p.ComputeMove(0.8, 0.0, t0)
	if mx != 0 {
		t.Fatalf("expected 0 on initial 0.8 fractional move, got %d", mx)
	}

	// After 250ms (> IdleReset), remainder resets so 0.4 shouldn't trigger 1px
	mx2, _ := p.ComputeMove(0.4, 0.0, t0.Add(250*time.Millisecond))
	if mx2 != 0 {
		t.Fatalf("expected remainder reset after idle gap, got %d", mx2)
	}
}

func TestVelocityAccelerationAndCap(t *testing.T) {
	p := NewPointerPhysics(DefaultPhysicsConfig())
	t0 := time.Now()

	// Slow movement: 1.0 dp over 16ms = 0.0625 dp/ms (< 0.12 threshold) -> BaseSensitivity (1.65)
	slowX, _ := p.ComputeMove(1.0, 0.0, t0)
	if slowX != 1 {
		t.Fatalf("expected slow 1dp step to yield 1px, got %d", slowX)
	}

	// Fast flick: 40 dp over 16ms = 2.5 dp/ms -> significantly accelerated (> 40 * 1.65 = 66)
	fastX, _ := p.ComputeMove(40.0, 0.0, t0.Add(16*time.Millisecond))
	if float64(fastX) <= 40.0*1.65 {
		t.Fatalf("expected fast flick to accelerate beyond linear 66px, got %d", fastX)
	}
	if math.Abs(float64(fastX)) > 40.0*7.5+1 {
		t.Fatalf("expected fast flick to respect MaxGain cap, got %d", fastX)
	}
}

func TestWin32InputStructABI(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows ABI test")
	}

	mouseSize := unsafe.Sizeof(winMouseInput{})
	keybdSize := unsafe.Sizeof(winKeybdInput{})
	if mouseSize != keybdSize {
		t.Fatalf("Win32 INPUT union mismatch: mouse=%d bytes vs keybd=%d bytes", mouseSize, keybdSize)
	}

	if runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64" {
		if mouseSize != 40 {
			t.Fatalf("expected 64-bit Win32 INPUT struct to be 40 bytes, got %d", mouseSize)
		}
		if unsafe.Offsetof(winMouseInput{}.mi) != 8 {
			t.Fatalf("expected 64-bit MOUSEINPUT union offset 8, got %d", unsafe.Offsetof(winMouseInput{}.mi))
		}
		if unsafe.Offsetof(winKeybdInput{}.ki) != 8 {
			t.Fatalf("expected 64-bit KEYBDINPUT union offset 8, got %d", unsafe.Offsetof(winKeybdInput{}.ki))
		}
	}
}

func TestLaptopBrightnessDetection(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows laptop brightness test")
	}
	t.Logf("Laptop brightness supported on this machine: %v", globalLaptopBrightness.Supported())
}
