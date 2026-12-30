package session

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/raggedy/console/cmd/console/session/protocol"
	"github.com/raggedy/console/internal/lines"
)

// What a session is asked for by those that only read it (console log).

// Commands are those run in the session that it remembers, oldest first,
// without their output.
func (s *Session) Commands() []protocol.Command {
	s.mu.Lock()
	defer s.mu.Unlock()
	var all []protocol.Command
	for _, c := range s.commands {
		if c.id != 0 {
			all = append(all, c.update())
		}
	}
	return all
}

// Command is one of them, and its output as text, so far if it's running; or
// false if there's none with this id.
func (s *Session) Command(id int) (c protocol.Command, output string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if run := s.command(id); id != 0 && run != nil {
		return run.update(), run.text(), true
	}
	return c, "", false
}

// text is all its output that's kept, as it shows, less its styles.
func (c *command) text() string {
	var b strings.Builder
	for _, cell := range c.cells {
		if n := cell.final.Base(); n > 0 {
			fmt.Fprintf(&b, "[%d lines, no longer kept]\n", n)
		}
		writeLine(&b, cell.head.Lead, false)
		for i := cell.final.Base(); i < cell.final.Len(); i++ {
			writeLine(&b, cell.final.Line(i), true)
		}
		if cell.r != nil {
			for _, l := range cell.r.Live() {
				writeLine(&b, l, true)
			}
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// writeLine writes a line's text, which ends unless it goes on in the next.
func writeLine(b *strings.Builder, l lines.Line, ends bool) {
	b.WriteString(l.Text())
	if n := len(l); ends && !(n > 0 && l[n-1].Style != nil && l[n-1].Style.Continues) {
		b.WriteByte('\n')
	}
}

// logCommand is how to run console log on this machine: by its name, if it's
// this program that has, or else by its path, as for one that was copied here.
func logCommand() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if path, err := exec.LookPath("console"); err == nil {
		named, err1 := os.Stat(path)
		this, err2 := os.Stat(exe)
		if err1 == nil && err2 == nil && os.SameFile(named, this) {
			return "console log"
		}
	}
	if strings.ContainsAny(exe, " \t'\"\\$`&;()<>|*?[]#~!{}") {
		exe = "'" + strings.ReplaceAll(exe, "'", `'\''`) + "'"
	}
	return exe + " log"
}
