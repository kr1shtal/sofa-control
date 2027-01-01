package power

import (
	"sync"
	"testing"
	"time"
)

type mockExecutor struct {
	mu              sync.Mutex
	blockedBrowsers []string
	sleepCalls      int
	shutdownCalls   int
	doneCh          chan struct{}
}

func newMockExecutor(blocked []string) *mockExecutor {
	return &mockExecutor{
		blockedBrowsers: blocked,
		doneCh:          make(chan struct{}, 8),
	}
}

func (m *mockExecutor) signal() {
	select {
	case m.doneCh <- struct{}{}:
	default:
	}
}

func (m *mockExecutor) EnterSleep() error {
	m.mu.Lock()
	m.sleepCalls++
	m.mu.Unlock()
	m.signal()
	return nil
}

func (m *mockExecutor) TryGracefulBrowserClose(_ time.Duration) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.blockedBrowsers, nil
}

func (m *mockExecutor) ShutdownNormal() error {
	m.mu.Lock()
	m.shutdownCalls++
	m.mu.Unlock()
	m.signal()
	return nil
}

func TestComputeNextClockTargetWrapAround(t *testing.T) {
	loc := time.FixedZone("UTC+2", 2*3600)
	now := time.Date(2027, 1, 1, 23, 50, 0, 0, loc)

	// 02:12 is tomorrow morning -> 2h 22m from 23:50
	target, err := ComputeNextClockTarget(now, "02:12")
	if err != nil {
		t.Fatalf("ComputeNextClockTarget: %v", err)
	}
	diff := target.Sub(now)
	expected := 2*time.Hour + 22*time.Minute
	if diff != expected {
		t.Fatalf("expected %v until 02:12 tomorrow, got %v", expected, diff)
	}

	// 23:55 is later tonight -> 5m
	sameDay, err := ComputeNextClockTarget(now, "23:55")
	if err != nil {
		t.Fatalf("ComputeNextClockTarget same day: %v", err)
	}
	if sameDay.Sub(now) != 5*time.Minute {
		t.Fatalf("expected 5m, got %v", sameDay.Sub(now))
	}
}

func TestShutdownAbortsAndNotifiesWhenBrowserBlocked(t *testing.T) {
	exec := newMockExecutor([]string{"chrome.exe"})
	blockedCh := make(chan BlockedEvent, 2)

	sched := NewScheduler(exec, nil, func(ev BlockedEvent) {
		blockedCh <- ev
	})
	sched.browserWait = 10 * time.Millisecond

	// FallbackSleep = false -> must notify user and NOT shut down or sleep
	sched.ExecuteNow(ModeShutdown, false)

	select {
	case ev := <-blockedCh:
		if ev.FellBackToSleep || len(ev.Browsers) != 1 || ev.Browsers[0] != "chrome.exe" {
			t.Fatalf("unexpected blocked event: %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for blocked browser notification")
	}

	exec.mu.Lock()
	if exec.shutdownCalls != 0 || exec.sleepCalls != 0 {
		t.Fatalf("expected 0 shutdown and 0 sleep calls when blocked, got shutdown=%d sleep=%d", exec.shutdownCalls, exec.sleepCalls)
	}
	exec.mu.Unlock()
}

func TestShutdownFallsBackToSleepWhenConfigured(t *testing.T) {
	exec := newMockExecutor([]string{"firefox.exe"})
	blockedCh := make(chan BlockedEvent, 2)

	sched := NewScheduler(exec, nil, func(ev BlockedEvent) {
		blockedCh <- ev
	})
	sched.browserWait = 10 * time.Millisecond

	sched.ExecuteNow(ModeShutdown, true)

	select {
	case ev := <-blockedCh:
		if !ev.FellBackToSleep {
			t.Fatalf("expected FellBackToSleep=true, got %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for blocked event")
	}

	select {
	case <-exec.doneCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for fallback EnterSleep")
	}

	exec.mu.Lock()
	defer exec.mu.Unlock()
	if exec.shutdownCalls != 0 || exec.sleepCalls != 1 {
		t.Fatalf("expected shutdown=0 sleep=1, got shutdown=%d sleep=%d", exec.shutdownCalls, exec.sleepCalls)
	}
}

func TestScheduledDurationFiresCleanShutdownWhenUnblocked(t *testing.T) {
	exec := newMockExecutor(nil)
	sched := NewScheduler(exec, nil, nil)
	sched.browserWait = 10 * time.Millisecond

	snap, err := sched.ScheduleDuration(ModeShutdown, 1, false)
	if err != nil || !snap.Active || snap.Mode != ModeShutdown {
		t.Fatalf("ScheduleDuration failed: snap=%+v err=%v", snap, err)
	}

	select {
	case <-exec.doneCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for scheduled shutdown")
	}

	exec.mu.Lock()
	defer exec.mu.Unlock()
	if exec.shutdownCalls != 1 {
		t.Fatalf("expected 1 clean shutdown call, got %d", exec.shutdownCalls)
	}
}
