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

// uninterrupted has the terminal's ^C, or its closing, not end cmd: they're for
// the app, which says goodbye through it first. It stays on the terminal, where
// ssh may ask for a password.
func uninterrupted(cmd *exec.Cmd) {
	if cmd.Err == nil {
		sh := exec.Command("sh", append([]string{"-c", `trap "" INT HUP; exec "$@"`, "sh", cmd.Path}, cmd.Args[1:]...)...)
		cmd.Path, cmd.Args, cmd.Err = sh.Path, sh.Args, sh.Err
	}
}

// quiet is for commands the app runs for itself (ssh): nothing to do.
func quiet(cmd *exec.Cmd) {}
