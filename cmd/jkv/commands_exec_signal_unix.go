//go:build unix

package main

import (
	"os/exec"
	"syscall"
)

// childSignal reports the signal that terminated the wrapped command.
// exitErr.ExitCode() loses the signal number (it returns -1), so pull it from
// the platform wait status.
func childSignal(exitErr *exec.ExitError) (int, bool) {
	status, ok := exitErr.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() {
		return 0, false
	}
	return int(status.Signal()), true
}
