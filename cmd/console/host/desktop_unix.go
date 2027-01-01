//go:build unix

package host

import (
	"os/exec"
	"runtime"
	"syscall"
)

func openDefault(path string) error {
	switch {
	case runtime.GOOS == "darwin":
		return run(exec.Command("open", "--", path))
	case isWSL():
		return run(windowsOpener(path))
	}
	return run(exec.Command("xdg-open", path))
}

// apart has a command run in a session of its own, so ^C to this one doesn't
// reach the application.
func apart(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

// editorProgram is the program to run for an editor's command.
func editorProgram(path string) (string, bool) { return path, true }
