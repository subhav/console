package shell

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"strconv"
)

// Bash reads requests on stdin, as lines typed at a prompt without line
// editing: see server.bash.

//go:embed server.bash
var bashScript string

// bashDriver is bash serving a session.
type bashDriver struct{ lineDriver }

// launch is bash, to serve: it reads requests on stdin, and gets fds 3 and 4
// for responses and commands' stderr. server.bash is its rcfile, which
// sources the user's startup files itself (as for a login shell) so it
// controls their stdin and the prompts. (Not a pipe: bash 3.2, macOS's, can't
// source one, not even to say it's too old.)
func (*bashDriver) launch(l launch) (*exec.Cmd, error) {
	script, err := l.writeFile("server.bash", bashScript)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(l.path, "--noediting", "--rcfile", script, "-i")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = l.requests, l.tty, l.tty
	cmd.ExtraFiles = []*os.File{l.responses, l.stderr}
	cmd.Env = l.serverEnv()
	return cmd, nil
}

// send has a request read nothing, and discards its output: completion
// functions can't read requests, then.
func (sh *bashDriver) send(fields ...string) error {
	return sh.sendLine(call(fields) + " </dev/null >/dev/null 2>&1")
}

// control handles bash's answers to history and completion requests.
func (sh *bashDriver) control(kind string, in *responses) error {
	s := sh.s
	switch kind {
	case "history":
		text, err := in.field()
		if err != nil {
			return err
		}
		s.emit(Event{Kind: History, Entries: parseHistory(text)})
	case "completions":
		idStr, _ := in.field()
		opts, _ := in.field()
		id, _ := strconv.Atoi(idStr)
		items, err := in.fields()
		if err != nil {
			return err
		}
		w := sh.takeWord(id)
		s.emit(Event{Kind: Completions, Req: id, Word: w.raw, Items: completions(w, items, opts)})
	}
	return nil
}

// run asks bash to run a command. s.mu is held.
func (sh *bashDriver) run(id int, command string) error {
	// The command runs as one brace group, so bash parses all of it before
	// running any of it: a syntax error on line 3 doesn't run lines 1-2. The
	// "{" shares the first line so error messages give the right line number.
	// An empty group is a syntax error, so a command with nothing to run only
	// goes through __rc_start, which keeps $? and adds it to history.
	line := fmt.Sprintf("__rc_start %d %s", id, ansiCQuote(command))
	if !onlyComments(command) {
		line += `; source <(printf '{ %s\n}' "$__rc_cmd") <&"$__rc_tty" >&"$__rc_tty" 2>&"$__rc_err"`
	}
	return sh.sendLine(line)
}

func (sh *bashDriver) complete(req int, before string) error {
	words, cur, line := splitWords(before)
	// As readline gives them to completion functions: the words as typed,
	// and the word being completed ($2) as typed but for an open quote. The
	// command's name and the word, unquoted, are for finding its compspec
	// and for compgen.
	arg := cur.raw
	if cur.quote != 0 {
		arg = cur.value
	}
	name := cur.value
	if len(words) > 0 {
		name = words[0].value
	}
	fields := []string{strconv.Itoa(len(words)), line, name, cur.value, arg}
	for _, w := range words {
		fields = append(fields, w.raw)
	}
	return sh.askCompletions(req, cur, append(fields, cur.raw)...)
}
