// The console where sessions run: over ssh (ssh.go), or here.

package app

import (
	"log"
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
	switch {
	case c.SSH != "":
		return sshCommand(c), nil
	}
	return &remote{run: func(args ...string) *exec.Cmd { return exec.Command(exe, args...) }}, nil
}

// Sessions runs console sessions with args where sessions run, over ssh,
// and writes what it does. It returns the exit status.
func Sessions(c Config, args []string) int {
	err := runSessions(c, args)
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.ExitCode()
	}
	if err != nil {
		log.Print(err)
		return 1
	}
	return 0
}

func runSessions(c Config, args []string) error {
	r, err := remoteConsole(c)
	if err != nil {
		return err
	}
	cmd := r.run(append([]string{"sessions"}, args...)...)
	quiet(cmd)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
