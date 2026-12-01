//go:build !windows

package tools

import (
	"errors"
	"syscall"
)

func killProcessGroup(pid int) error {
	if err := syscall.Kill(-pid, syscall.SIGKILL); err != nil {
		if fallback := syscall.Kill(pid, syscall.SIGKILL); fallback != nil && !errors.Is(fallback, syscall.ESRCH) {
			return errors.Join(err, fallback)
		}
	}
	return nil
}
