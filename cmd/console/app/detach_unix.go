//go:build !windows

package app

import (
	"os/exec"
	"syscall"
)

// detach starts cmd in a session of its own, away from the app's
// terminal and its signals.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// quiet is for commands the app runs for itself (ssh): nothing to do.
func quiet(cmd *exec.Cmd) {}
