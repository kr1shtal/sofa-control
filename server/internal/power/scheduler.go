package power

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Mode string

const (
	ModeSleep    Mode = "sleep"
	ModeShutdown Mode = "shutdown"
)

// Executor abstracts OS sleep, graceful browser closing, and system shutdown.
type Executor interface {
	EnterSleep() error
	// TryGracefulBrowserClose sends WM_CLOSE to visible browser windows and returns any browser
	// executable names that still have visible windows open after the grace timeout (blocked by popup).
	TryGracefulBrowserClose(timeout time.Duration) ([]string, error)
	ShutdownNormal() error
}

type StateSnapshot struct {
	Type          string `json:"t"`
	Active        bool   `json:"active"`
	Mode          Mode   `json:"mode,omitempty"`
	RemainingSec  int    `json:"remainingSec"`
	TargetClock   string `json:"targetTime,omitempty"`
	PCTime        string `json:"pcTime"`
	FallbackSleep bool   `json:"fallbackSleep"`
}

type BlockedEvent struct {
	Type            string   `json:"t"`
	Browsers        []string `json:"browsers"`
	FellBackToSleep bool     `json:"fellBackToSleep"`
	Message         string   `json:"message"`
}

type Scheduler struct {
	mu            sync.Mutex
	exec          Executor
	nowFn         func() time.Time
	browserWait   time.Duration
	onState       func(StateSnapshot)
	onBlocked     func(BlockedEvent)
	active        bool
	mode          Mode
	deadline      time.Time
	targetClock   string
	fallbackSleep bool
	timer         *time.Timer
	gen           uint64
}

func NewScheduler(
	exec Executor,
	onState func(StateSnapshot),
	onBlocked func(BlockedEvent),
) *Scheduler {
	return &Scheduler{
		exec:        exec,
		nowFn:       time.Now,
		browserWait: 4500 * time.Millisecond,
		onState:     onState,
		onBlocked:   onBlocked,
	}
}

func (s *Scheduler) Snapshot() StateSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

func (s *Scheduler) snapshotLocked() StateSnapshot {
	now := s.nowFn()
	snap := StateSnapshot{
		Type:   "pwr_state",
		Active: s.active,
		PCTime: now.Format("15:04"),
	}
	if s.active {
		rem := int(s.deadline.Sub(now).Round(time.Second).Seconds())
		if rem < 0 {
			rem = 0
		}
		snap.Mode = s.mode
		snap.RemainingSec = rem
		snap.TargetClock = s.targetClock
		snap.FallbackSleep = s.fallbackSleep
	}
	return snap
}

func (s *Scheduler) emitState(snap StateSnapshot) {
	if s.onState != nil {
		s.onState(snap)
	}
}

func (s *Scheduler) emitBlocked(ev BlockedEvent) {
	if s.onBlocked != nil {
		s.onBlocked(ev)
	}
}

func (s *Scheduler) Cancel() StateSnapshot {
	s.mu.Lock()
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.active = false
	s.gen++
	snap := s.snapshotLocked()
	s.mu.Unlock()

	s.emitState(snap)
	return snap
}

func (s *Scheduler) ScheduleDuration(mode Mode, totalSeconds int, fallbackSleep bool) (StateSnapshot, error) {
	if mode != ModeSleep && mode != ModeShutdown {
		return StateSnapshot{}, fmt.Errorf("invalid power mode %q", mode)
	}
	if totalSeconds < 1 || totalSeconds > 86400 {
		return StateSnapshot{}, fmt.Errorf("duration must be between 1 second and 24 hours")
	}

	now := s.nowFn()
	dur := time.Duration(totalSeconds) * time.Second
	deadline := now.Add(dur)

	return s.setDeadline(mode, dur, deadline, deadline.Format("15:04"), fallbackSleep), nil
}

// ComputeNextClockTarget calculates the next occurrence of HH:MM in now's local timezone.
func ComputeNextClockTarget(now time.Time, hhmm string) (time.Time, error) {
	parts := strings.Split(strings.TrimSpace(hhmm), ":")
	if len(parts) != 2 {
		return time.Time{}, fmt.Errorf("time must be in HH:MM format")
	}
	hour, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	min, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || hour < 0 || hour > 23 || min < 0 || min > 59 {
		return time.Time{}, fmt.Errorf("invalid clock time %q (use 00:00 to 23:59)", hhmm)
	}

	target := time.Date(now.Year(), now.Month(), now.Day(), hour, min, 0, 0, now.Location())
	if !target.After(now) {
		target = target.Add(24 * time.Hour)
	}
	return target, nil
}

func (s *Scheduler) ScheduleClock(mode Mode, hhmm string, fallbackSleep bool) (StateSnapshot, error) {
	if mode != ModeSleep && mode != ModeShutdown {
		return StateSnapshot{}, fmt.Errorf("invalid power mode %q", mode)
	}
	now := s.nowFn()
	target, err := ComputeNextClockTarget(now, hhmm)
	if err != nil {
		return StateSnapshot{}, err
	}
	dur := target.Sub(now)
	return s.setDeadline(mode, dur, target, target.Format("15:04"), fallbackSleep), nil
}

func (s *Scheduler) Extend(addSeconds int) (StateSnapshot, error) {
	s.mu.Lock()
	if !s.active {
		s.mu.Unlock()
		return StateSnapshot{}, fmt.Errorf("no active timer to extend")
	}
	now := s.nowFn()
	newDeadline := s.deadline.Add(time.Duration(addSeconds) * time.Second)
	if !newDeadline.After(now) {
		newDeadline = now.Add(10 * time.Second)
	}
	dur := newDeadline.Sub(now)
	mode := s.mode
	fb := s.fallbackSleep
	s.mu.Unlock()

	return s.setDeadline(mode, dur, newDeadline, newDeadline.Format("15:04"), fb), nil
}

func (s *Scheduler) setDeadline(mode Mode, dur time.Duration, deadline time.Time, label string, fallbackSleep bool) StateSnapshot {
	s.mu.Lock()
	if s.timer != nil {
		s.timer.Stop()
	}
	s.gen++
	currentGen := s.gen
	s.active = true
	s.mode = mode
	s.deadline = deadline
	s.targetClock = label
	s.fallbackSleep = fallbackSleep

	s.timer = time.AfterFunc(dur, func() {
		s.onTimerFired(currentGen)
	})
	snap := s.snapshotLocked()
	s.mu.Unlock()

	s.emitState(snap)
	return snap
}

func (s *Scheduler) ExecuteNow(mode Mode, fallbackSleep bool) {
	s.Cancel()
	go s.runPowerAction(mode, fallbackSleep)
}

func (s *Scheduler) onTimerFired(expectedGen uint64) {
	s.mu.Lock()
	if !s.active || s.gen != expectedGen {
		s.mu.Unlock()
		return
	}
	mode := s.mode
	fb := s.fallbackSleep
	s.active = false
	s.timer = nil
	snap := s.snapshotLocked()
	s.mu.Unlock()

	s.emitState(snap)
	s.runPowerAction(mode, fb)
}

func (s *Scheduler) runPowerAction(mode Mode, fallbackSleep bool) {
	if mode == ModeSleep {
		_ = s.exec.EnterSleep()
		return
	}

	// ModeShutdown: attempt graceful browser close first so tabs are saved and popups are detected.
	blockedBrowsers, _ := s.exec.TryGracefulBrowserClose(s.browserWait)
	if len(blockedBrowsers) > 0 {
		names := strings.Join(blockedBrowsers, ", ")
		if fallbackSleep {
			s.emitBlocked(BlockedEvent{
				Type:            "pwr_blocked",
				Browsers:        blockedBrowsers,
				FellBackToSleep: true,
				Message:         fmt.Sprintf("Browser popup blocked closing (%s) — putting PC to Sleep instead.", names),
			})
			time.Sleep(450 * time.Millisecond)
			_ = s.exec.EnterSleep()
			return
		}

		s.emitBlocked(BlockedEvent{
			Type:            "pwr_blocked",
			Browsers:        blockedBrowsers,
			FellBackToSleep: false,
			Message:         fmt.Sprintf("Cannot Power Off automatically: %s has an open popup or unsaved tab. Close it manually or put PC to Sleep.", names),
		})
		return
	}

	_ = s.exec.ShutdownNormal()
}
