// The console where sessions run: on this machine.

package app

import (
	"os/exec"
)

// A Runner runs the console, with args, where sessions run.
type Runner func(args ...string) *exec.Cmd

// A remote is the console where sessions run, and how to run it.
type remote struct {
	run Runner
}
