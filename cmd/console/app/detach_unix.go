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
