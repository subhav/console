package shell

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// lineDriver is what bash, zsh and sh have in common: each request is a line of
// the shell's language, a call of the function that serves it in server.bash
// or its like, __rc_ and its kind, with its arguments quoted.
type lineDriver struct {
	baseDriver
	quote func(string) string // ansiCQuote, or shellWord for sh, which has no $'...'
	words map[int]word        // completion requests: the word each completes
}

// send has a request read nothing, and discards its output: completion
// functions can't read requests, then.
func (d lineDriver) send(fields ...string) error {
	return d.sendLine("{ " + d.call(fields...) + "; } </dev/null >/dev/null 2>&1")
}

// call is a request, of fields, as shell code.
func (d lineDriver) call(fields ...string) string {
	call := "__rc_" + fields[0]
	for _, f := range fields[1:] {
		call += " " + d.quote(f)
	}
	return call
}

func (d lineDriver) sendLine(line string) error {
	_, err := io.WriteString(d.s.requests, line+"\n")
	return err
}

// askCompletions sends a completion request: its id, then fields.
func (d lineDriver) askCompletions(req int, w word, fields ...string) error {
	d.s.mu.Lock()
	defer d.s.mu.Unlock()
	err := d.s.requestLocked(append([]string{"complete", strconv.Itoa(req)}, fields...)...)
	if err == nil {
		d.words[req] = w
	}
	return err
}

// takeWord is the word that completion request req completes, now answered.
func (d lineDriver) takeWord(req int) word {
	d.s.mu.Lock()
	defer d.s.mu.Unlock()
	w := d.words[req]
	delete(d.words, req)
	return w
}

// onlyComments reports whether command is blank lines and comments, which
// the shell would parse as nothing to run. A "#" only starts a comment at the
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

// ansiCQuote quotes s as a $'...' string, which can represent any byte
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
