//go:build !windows

package selfupdate

import (
	"errors"
	"syscall"
	"time"
)

// WaitForExit returns once the process pid has gone, or after timeout.
func WaitForExit(pid int, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
