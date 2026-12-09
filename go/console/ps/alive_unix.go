//go:build !windows

package ps

import (
	"errors"
	"os"
	"syscall"
)

// isAlive probes pid with signal 0, the canonical POSIX liveness check.
// EPERM means the process exists but belongs to another user; it counts
// as alive.
func isAlive(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = proc.Signal(syscall.Signal(0))
	if err == nil {
		return true
	}
	return errors.Is(err, syscall.EPERM)
}
