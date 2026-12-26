package shell

import (
	_ "embed"
	"os"
	"os/exec"
	"strconv"
)

//go:embed server.bash
var bashScript string

// bashDriver is bash: it reads requests on stdin, as lines
// typed at a prompt without line editing (see server.bash).
type bashDriver struct{ lineDriver }

// launch is bash, to serve: fd 0 is for requests, 3 for responses, and 4 is
// commands' stderr. server.bash is its rcfile, which sources the user's
// startup files itself (as for a login shell) so it controls their stdin and
// the prompts. (Not a pipe: bash 3.2, macOS's, can't source one, not even to
// say it's too old.)
func (sh *bashDriver) launch(l launch) (*exec.Cmd, error) {
	script, err := l.writeFile("server.bash", bashScript)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(l.path, "--noediting", "--rcfile", script, "-i")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = l.requests, l.tty, l.tty
	cmd.ExtraFiles = []*os.File{l.responses, l.stderr}
	cmd.Env = l.env
	return cmd, sh.sendLine(l.nonce)
}

// run asks bash to run a command. s.mu is held.
func (sh *bashDriver) run(id int, command string) error {
	line := "{ " + sh.call("start", strconv.Itoa(id), command) + "; "
	if !onlyComments(command) {
		line += `__rc_state=sourced; source <(__rc_text) <&"$__rc_tty" >&"$__rc_tty" {__rc_resp}>&-; { __rc_adopt_hooks; } 2>/dev/null; `
	}
	return sh.sendLine(line + "} 2>/dev/null")
}
