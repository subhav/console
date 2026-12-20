package shell

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// Bash reads requests on stdin, one line each, as lines typed at a prompt
// without line editing: see server.bash.

//go:embed server.bash
var bashScript string

// bashDriver is bash serving a session.
type bashDriver struct {
	s     *Session
	words map[int]word // completion requests: the word each completes
}

// command is bash, to serve over ch: it reads requests on stdin, and
// gets fds 3 and 4 for responses and commands' stderr, and fd 5 for
// server.bash. That's the rcfile, which sources the user's startup files
// itself (as for a login shell) so it controls their stdin and the prompts.
func (*bashDriver) command(shell string, ch channel, env []string, _ string) (*exec.Cmd, error) {
	scriptR, scriptW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	// The script is smaller than the pipe's buffer, so this doesn't block.
	_, err = io.WriteString(scriptW, bashScript)
	scriptW.Close()
	if err != nil {
		scriptR.Close()
		return nil, err
	}
	cmd := exec.Command(shell, "--noediting", "--rcfile", "/dev/fd/5", "-i")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = ch.requests, ch.tty, ch.tty
	cmd.ExtraFiles = []*os.File{ch.responses, ch.stderr, scriptR}
	cmd.Env = env
	return cmd, nil
}

// send writes a request that isn't a command as the line bash reads: a call
// of the function that serves it in server.bash, __rc_ and its kind, with
// nothing to read and its output discarded. (So completion functions can't
// read requests.)
func (sh *bashDriver) send(fields ...string) error {
	var b strings.Builder
	b.WriteString("__rc_" + fields[0])
	for _, f := range fields[1:] {
		b.WriteString(" " + ansiCQuote(f))
	}
	b.WriteString(" </dev/null >/dev/null 2>&1\n")
	_, err := io.WriteString(sh.s.req, b.String())
	return err
}

// ready: bash's startup files have run, and left the modes each command
// starts with.
func (sh *bashDriver) ready() { sh.s.saveModes() }

// suggest answers none: only fish suggests.
func (sh *bashDriver) suggest(req int, _ string) error {
	go sh.s.emit(Event{Kind: Suggestion, Req: req})
	return nil
}

func (*bashDriver) exitCode() (int, bool) { return 0, false }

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
		s.mu.Lock()
		w := sh.words[id]
		delete(sh.words, id)
		s.mu.Unlock()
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
	_, err := io.WriteString(sh.s.req, line+"\n")
	return err
}

func (sh *bashDriver) complete(id int, before string) error {
	s := sh.s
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
	fields := []string{"complete", strconv.Itoa(id), strconv.Itoa(len(words)), line, name, cur.value, arg}
	for _, w := range words {
		fields = append(fields, w.raw)
	}
	fields = append(fields, cur.raw)
	s.mu.Lock()
	sh.words[id] = cur
	s.mu.Unlock()
	if err := s.request(fields...); err != nil {
		s.mu.Lock()
		delete(sh.words, id)
		s.mu.Unlock()
		return err
	}
	return nil
}

// onlyComments reports whether command is blank lines and comments, which
// bash would parse as nothing to run. A "#" only starts a comment at the
// start of a word, and the first word of a line is what's checked here.
func onlyComments(command string) bool {
	for _, line := range strings.Split(command, "\n") {
		line = strings.TrimLeft(line, " \t\r")
		if line != "" && line[0] != '#' {
			return false
		}
	}
	return true
}

// ansiCQuote quotes s as a bash $'...' string, which can represent any byte
// except NUL and keeps the request on one line.
func ansiCQuote(s string) string {
	var b strings.Builder
	b.WriteString("$'")
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' || c == '\'':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < 0x20 || c == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('\'')
	return b.String()
}
