package shell

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/raggedy/console/internal/vt"
)

// Colors are the client's, as programs may ask the terminal for them (to
// pick light or dark colors): "#rrggbb".
type Colors struct {
	Fg, Bg string
}

var hexColor = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// ValidColor reports whether c is a color Colors can hold: #rgb or #rrggbb.
func ValidColor(c string) bool { return hexColor.MatchString(c) }

// xcolor is a color as a terminal answers with it: rgb:rrrr/gggg/bbbb.
func xcolor(c string) string {
	h := strings.TrimPrefix(c, "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	return fmt.Sprintf("rgb:%s%[1]s/%s%[2]s/%s%[3]s", h[0:2], h[2:4], h[4:6])
}

// answer is the terminal's answer to seq, if it's a query we answer, as a
// terminal would: Primary Device Attributes (fish waits for it before it
// reads keys), status and cursor position reports, and the foreground,
// background and cursor colors. Programs that ask (termenv's, as gh's
// output uses) wait for an answer, seconds, before going on without. The
// cursor is said to be at the start of the bottom row: output follows the
// end, as in a terminal, but where the program's last line ends isn't
// known here.
func answer(seq *vt.Sequence, rows int, colors Colors) string {
	switch {
	case seq.Kind == vt.CSI && seq.Private == 0 && len(seq.Intermediates) == 0:
		params := string(seq.Params)
		switch {
		case seq.Final == 'c' && (params == "" || params == "0"):
			return "\x1b[?62;22c" // a VT220, with color
		case seq.Final == 'n' && params == "5":
			return "\x1b[0n" // OK
		case seq.Final == 'n' && params == "6":
			return fmt.Sprintf("\x1b[%d;1R", rows)
		}
	case seq.Kind == vt.OSC && colors.Fg != "":
		// OSC 10 ; ? asks for the foreground, 11 the background, 12 the
		// cursor's; and 10 ; ? ; ? the foreground and the next.
		parts := strings.Split(string(seq.Data), ";")
		n, err := strconv.Atoi(parts[0])
		if err != nil || n < 10 || n > 12 || len(parts) < 2 {
			return ""
		}
		var b strings.Builder
		for i, p := range parts[1:] {
			if p != "?" || n+i > 12 {
				break
			}
			c := colors.Fg
			if n+i == 11 {
				c = colors.Bg
			}
			fmt.Fprintf(&b, "\x1b]%d;%s\x1b\\", n+i, xcolor(c))
		}
		return b.String()
	}
	return ""
}

// answerQuery has a query a command made of the terminal, if seq is one,
// answered.
func (s *Session) answerQuery(id int, seq *vt.Sequence) {
	if id == hidden {
		return
	}
	s.mu.Lock()
	a := answer(seq, s.rows, s.colors)
	s.mu.Unlock()
	if a == "" {
		return
	}
	select {
	case s.answers <- a:
	default: // a flood of queries: drop it, as a terminal may
	}
}

// answerQueries writes answers to programs' queries to the
// terminal, as typed there, in the order asked. Apart from reading the
// terminal, which a program blocked on a full terminal would stop.
func (s *Session) answerQueries() {
	for {
		select {
		case a := <-s.answers:
			s.ptyMu.Lock()
			s.ptmx.WriteString(a)
			s.ptyMu.Unlock()
		case <-s.stop:
			return
		}
	}
}

// SetColors sets the colors programs are told, if they ask the terminal:
// the client's, which change as the system goes light or dark.
func (s *Session) SetColors(c Colors) {
	s.mu.Lock()
	s.colors = c
	s.mu.Unlock()
}
