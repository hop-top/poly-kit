//go:build windows

package ps

import (
	"errors"

	"golang.org/x/sys/windows"
)

// isAlive opens pid with limited query rights and checks that it has
// not exited. Windows has no signal 0. Access-denied means the process
// exists but is protected from us; it counts as alive.
func isAlive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return errors.Is(err, windows.ERROR_ACCESS_DENIED)
	}
	defer windows.CloseHandle(h) //nolint:errcheck // best-effort close
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == 259 // STILL_ACTIVE
}
