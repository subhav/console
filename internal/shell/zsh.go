package shell

import (
	_ "embed"
	"os/exec"
	"slices"
	"strconv"
)

//go:embed server.zsh
var zshScript string

// zshDriver is zsh: it reads requests as lines of a file
// it sources (see server.zsh).
type zshDriver struct{ lineDriver }

// launch is zsh, to serve: fds 0 and 1 are the terminal, and 2 commands'
// stderr; see givePipes for the others. It sources server.zsh once it has run
// the user's startup files.
func (z *zshDriver) launch(l launch) (*exec.Cmd, error) {
	script, err := l.writeFile("server.zsh", zshScript)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(l.path, "--login", "--interactive", "-c", "builtin source "+shellWord(script))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = l.tty, l.tty, l.stderr
	cmd.Env = l.serverEnv()
	if err := z.givePipes(cmd, l); err != nil {
		return nil, err
	}
	return cmd, z.sendLine(l.nonce)
}

// run asks zsh to run a command. eval parses all of it before running any.
// s.mu is held.
func (z *zshDriver) run(id int, command string) error {
	line := z.call("start", strconv.Itoa(id), command) + "; {"
	if onlyComments(command) {
		line += " __rc_return $__rc_status"
	} else {
		line += ` builtin eval '{ [[ -z $__rc_xtrace ]] || setopt xtrace; __rc_begin "$__rc_last" } 2>/dev/null; '"$__rc_cmd"; () { __rc_end "$@" } $? "$_" 2>/dev/null`
	}
	return z.sendLine(line + ` } always { { __rc_finish; __rc_xtrace=${options[xtrace]:#off}; unsetopt xtrace } 2>/dev/null }`)
}

// control handles zsh's answers to history requests.
func (z *zshDriver) control(kind string, in *responses) Event {
	switch kind {
	case "history":
		entries := in.fields()
		slices.Reverse(entries)
		return History{Entries: entries}
	}
	return nil
}

// complete isn't done yet: it has none.
func (z *zshDriver) complete(req int, _ string) error {
	go z.s.emit(Completions{Req: req})
	return nil
}
