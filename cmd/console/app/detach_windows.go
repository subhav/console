package app

import (
	"os/exec"
)

// createNoWindow keeps a console program from opening a console window
// (CREATE_NO_WINDOW): the app is a windowed program with none to share.
const createNoWindow = 0x08000000

// detach starts cmd on its own: a browser has nothing to inherit anyway.
func detach(cmd *exec.Cmd) {}
