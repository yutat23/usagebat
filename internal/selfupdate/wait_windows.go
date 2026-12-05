//go:build windows

package selfupdate

import (
	"os"
	"time"
)

// WaitForExit returns once the process pid has gone, or after timeout.
func WaitForExit(pid int, timeout time.Duration) {
	process, err := os.FindProcess(pid)
	if err != nil {
		// It has already exited, or it was never there.
		return
	}
	done := make(chan struct{})
	go func() {
		_, _ = process.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
	}
}
