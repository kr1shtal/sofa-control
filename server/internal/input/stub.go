//go:build !windows

package input

import "errors"

func NewDriver() (Driver, error) {
	return nil, errors.New("native input driver for this OS is scheduled for Iteration 3 (Windows supported in MVP)")
}
