// The console where sessions run: on this machine.

package app

import (
	"os"
	"os/exec"
)

// A Runner runs the console, with args, where sessions run.
type Runner func(args ...string) *exec.Cmd

// A remote is the console where sessions run, and how to run it.
type remote struct {
	run Runner
}

// remoteConsole is the console where sessions run.
func remoteConsole(c Config) (*remote, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return &remote{run: func(args ...string) *exec.Cmd { return exec.Command(exe, args...) }}, nil
}
