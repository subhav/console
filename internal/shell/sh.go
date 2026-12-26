package shell

import (
	_ "embed"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

//go:embed server.sh
var shScript string

// shDriver is a plain sh (see server.sh): it reads requests
// on stdin, as lines typed at a prompt.
type shDriver struct {
	lineDriver
	path string // sh's
}

func (sh *shDriver) launch(l launch) (*exec.Cmd, error) {
	script, err := l.writeFile("server.sh", shScript)
	if err != nil {
		return nil, err
	}
	sh.path = l.path
	cmd := exec.Command(l.path, "-i")
	cmd.Stdin, cmd.Stderr = l.requests, l.tty
	cmd.ExtraFiles = []*os.File{l.tty, l.responses, l.stderr}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 2}
	cmd.Env = append(l.serverEnv(), "ENV="+script)
	// Startup files, as for a login shell, each a request of its own, so that
	// an error in one doesn't keep the shell from what follows.
	for _, line := range []string{
		"__rc_nonce=" + l.nonce,
		startupFile("/etc/profile"),
		startupFile(`"$HOME/.profile"`),
		startupFile(`"${ENV-}"`), // which they may set, for interactive ones
		"__rc_ready",
	} {
		if err := sh.sendLine(line); err != nil {
			return nil, err
		}
	}
	return cmd, nil
}

func startupFile(path string) string {
	return "if [ -r " + path + " ]; then command . " + path + " <&9 7>&- 8>&-; fi; __rc_prompt"
}

// run asks sh to run a command. s.mu is held.
func (sh *shDriver) run(id int, command string) error {
	do := " && { __rc_return; "
	if !onlyComments(command) { // which leave $? be
		do += `eval "$__rc_cmd"; `
	}
	return sh.sendLine("{ " + sh.call("start", strconv.Itoa(id), command, sh.path) + do +
		"} <&9 >&9 2>&8 7>&- 8>&- 9>&-; __rc_prompt $?; } 2>/dev/null")
}

// started has sh say how the command ended, once it has: it's what it reads
// next, whatever became of the line the command was in. Not sent before, as
// with an error sh drops what it has read.
func (sh *shDriver) started() { sh.sendLine("{ __rc_finish $?; } 2>/dev/null") }

func (sh *shDriver) control(kind string, in *responses) Event {
	switch kind {
	case "history":
		return History{Entries: strings.FieldsFunc(in.field(), func(r rune) bool { return r == '\n' })}
	}
	return nil
}

// complete isn't done yet: it has none.
func (sh *shDriver) complete(req int, _ string) error {
	go sh.s.emit(Completions{Req: req})
	return nil
}
