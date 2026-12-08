//go:build windows

package main

import "os/exec"

// childSignal never fires on Windows: child processes there exit with a
// status code rather than dying to a signal.
func childSignal(*exec.ExitError) (int, bool) {
	return 0, false
}
