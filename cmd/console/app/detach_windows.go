package app

import (
	"os/exec"
	"syscall"
)

// createNoWindow keeps a console program from opening a console window
// (CREATE_NO_WINDOW): the app is a windowed program with none to share.
const createNoWindow = 0x08000000

// detach starts cmd on its own: a browser has nothing to inherit anyway.
func detach(cmd *exec.Cmd) {}

// uninterrupted has nothing to do: the app's ^C doesn't reach what has a console
// of its own (see quiet).
func uninterrupted(cmd *exec.Cmd) {}

// quiet starts a console program (ssh) without a window of its own.
func quiet(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow, HideWindow: true}
}
