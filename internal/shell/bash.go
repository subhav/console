package shell

import (
	_ "embed"
	"fmt"
	"io"
	"strings"
)

// Bash reads requests on stdin, one line each, as lines typed at a prompt
// without line editing: see server.bash.

//go:embed server.bash
var bashScript string

// bashRun asks bash to run a command. s.mu is held.
func (s *Session) bashRun(id int, command string) error {
	// The command runs as one brace group, so bash parses all of it before
	// running any of it: a syntax error on line 3 doesn't run lines 1-2. The
	// "{" shares the first line so error messages give the right line number.
	// An empty group is a syntax error, so a command with nothing to run only
	// goes through __rc_start, which keeps $? and adds it to history.
	line := fmt.Sprintf("__rc_start %d %s", id, ansiCQuote(command))
	if !onlyComments(command) {
		line += `; source <(printf '{ %s\n}' "$__rc_cmd") <&"$__rc_tty" >&"$__rc_tty" 2>&"$__rc_err"`
	}
	_, err := io.WriteString(s.req, line+"\n")
	return err
}

func (s *Session) bashHistory() error {
	return s.request("__rc_history </dev/null >/dev/null 2>&1\n")
}

func (s *Session) bashComplete(id int, before string) error {
	words, cur, line := splitWords(before)
	var b strings.Builder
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
	fmt.Fprintf(&b, "__rc_complete %d %d %s %s %s %s", id, len(words), ansiCQuote(line), ansiCQuote(name), ansiCQuote(cur.value), ansiCQuote(arg))
	for _, w := range words {
		b.WriteString(" " + ansiCQuote(w.raw))
	}
	b.WriteString(" " + ansiCQuote(cur.raw))
	// Completion functions run with stdin off our request pipe, so they
	// can't read requests, and their output is discarded.
	b.WriteString(" </dev/null >/dev/null 2>&1\n")
	s.mu.Lock()
	s.words[id] = cur
	s.mu.Unlock()
	if err := s.request(b.String()); err != nil {
		s.mu.Lock()
		delete(s.words, id)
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
