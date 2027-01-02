// The console where sessions run: over ssh (ssh.go), in WSL (wsl.go) or here.

package app

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// A Runner runs the console, with args, where sessions run.
type Runner func(args ...string) *exec.Cmd

// A remote is the console where sessions run, and how to run it.
type remote struct {
	run    Runner
	advice string // what to do if it's too old
	// send, if it's set, sends the console to one that says, when run, that
	// it's absent; or has it run another, and returns the advice for that.
	send func(a absent, to io.Writer) (advice string, err error)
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
	case c.WSL:
		run, advice := wslCommand(c.Distro, exe)
		return &remote{run: run, advice: advice}, nil
	case runtime.GOOS == "windows":
		exe = consoleProgram(exe)
	}
	return &remote{run: func(args ...string) *exec.Cmd { return exec.Command(exe, args...) }}, nil
}

// consoleProgram is the console to run sessions with on Windows: console.com beside
// this one, as shells' consoles have programs of ours in them, and console.exe is a
// windowed program, which Windows never gives a console. Or this one, as in a test.
func consoleProgram(exe string) string {
	if com := strings.TrimSuffix(exe, ".exe") + ".com"; fileExists(com) {
		return com
	}
	return exe
}

// supply answers one that said it's absent, on its input. If it can't, that's
// closed, and the host says why it has no console.
func (r *remote) supply(said []byte, to io.WriteCloser) {
	err := fmt.Errorf("the console didn't start: it said %s", said)
	if r.send != nil {
		var a absent
		json.Unmarshal(said, &a)
		r.advice, err = r.send(a, to)
	}
	if err != nil {
		log.Print(err)
		to.Close()
	}
}

// failure is why the console didn't start, from its exit status and the last it
// said (a tail).
func (r *remote) failure(status int, said string) error {
	// 127 is sh's, for one that's not found (126 is a Mac's); or that is,
	// but not the system's loader for the C library it's linked to. If only
	// the library is too old, the loader says so.
	notFound := r.send != nil && (status == 126 || status == 127 || strings.Contains(said, "version `GLIBC_"))
	switch {
	case r.advice != "" && strings.Contains(said, "not defined: -mux"):
		return fmt.Errorf("The console there is older than this one: it can't run sessions for it (console server -mux). %s", r.advice)
	case r.advice != "" && notFound:
		return fmt.Errorf("There's no console there, and none here that runs there. %s", r.advice)
	case notFound:
		return errors.New("The console copied there needs libraries that aren't there, as on some small or old systems. Build one that needs none (CGO_ENABLED=0 go build ./cmd/console).")
	}
	return fmt.Errorf("the console didn't start%s", said)
}

// Sessions runs console sessions with args where sessions run, over ssh
// or in WSL, and writes what it does. It returns the exit status.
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
	cmd.Stderr = os.Stderr
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		return err
	}
	for from := bufio.NewReader(out); err == nil; {
		var line []byte
		line, err = from.ReadBytes('\n')
		if isAbsent(line) {
			r.supply(line, in)
		} else {
			os.Stdout.Write(line)
		}
	}
	in.Close()
	return cmd.Wait()
}
