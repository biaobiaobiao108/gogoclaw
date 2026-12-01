//go:build !windows

package tools

import (
	"errors"
	"syscall"
	"testing"
)

func TestKillProcessGroupErrors(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		group, fallback, want error
	}{
		{"already exited", syscall.ESRCH, syscall.ESRCH, ErrProcessExited},
		{"group permission denied", syscall.EPERM, syscall.ESRCH, syscall.EPERM},
		{"fallback permission denied", syscall.ESRCH, syscall.EPERM, syscall.EPERM},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := killProcessGroupWith(123, func(pid int, _ syscall.Signal) error {
				if pid < 0 {
					return tc.group
				}
				return tc.fallback
			})
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}
