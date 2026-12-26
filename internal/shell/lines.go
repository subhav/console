package shell

import (
	"fmt"
	"io"
	"strings"
)

// lineDriver asks by lines of the shell's own language: each request is a call
// of the function that serves it in server.bash, __rc_ and its kind, with its
// arguments quoted.
type lineDriver struct{ s *Shell }

// send has a request read nothing, and discards its output.
func (d lineDriver) send(fields ...string) error {
	return d.sendLine("{ " + d.call(fields...) + "; } </dev/null >/dev/null 2>&1")
}

// call is a request, of fields, as shell code.
func (d lineDriver) call(fields ...string) string {
	call := "__rc_" + fields[0]
	for _, f := range fields[1:] {
		call += " " + ansiCQuote(f)
	}
	return call
}

func (d lineDriver) sendLine(line string) error {
	_, err := io.WriteString(d.s.req, line+"\n")
	return err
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
