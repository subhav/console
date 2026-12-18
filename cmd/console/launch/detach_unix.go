//go:build !windows

package launch

import (
	"os/exec"
	"syscall"
)

// detach starts cmd in a session of its own, away from the launcher's
// terminal and its signals.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// quiet is for commands the launcher runs for itself (ssh): nothing to do.
func quiet(cmd *exec.Cmd) {}
