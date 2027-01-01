//go:build !windows

package power

import (
	"errors"
	"time"
)

type stubExecutor struct{}

func NewExecutor() Executor {
	return &stubExecutor{}
}

func (s *stubExecutor) EnterSleep() error {
	return errors.New("power management not yet implemented on this OS")
}

func (s *stubExecutor) TryGracefulBrowserClose(_ time.Duration) ([]string, error) {
	return nil, nil
}

func (s *stubExecutor) ShutdownNormal() error {
	return errors.New("power management not yet implemented on this OS")
}
