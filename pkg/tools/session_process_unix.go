//go:build !windows

package tools

import (
	"errors"
	"syscall"
)

func killProcessGroup(pid int) error {
	return killProcessGroupWith(pid, syscall.Kill)
}

func killProcessGroupWith(pid int, kill func(int, syscall.Signal) error) error {
	groupErr := kill(-pid, syscall.SIGKILL)
	if groupErr == nil {
		return nil
	}
	fallbackErr := kill(pid, syscall.SIGKILL)
	if fallbackErr == nil {
		return nil
	}
	if errors.Is(groupErr, syscall.ESRCH) && errors.Is(fallbackErr, syscall.ESRCH) {
		return ErrProcessExited
	}
	return errors.Join(groupErr, fallbackErr)
}
