package session

import (
	"fmt"
	"strings"
	"testing"

	"github.com/raggedy/console/internal/shell"
)

func (s *Session) run(id int, command string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeCell(0, s.output(0), false)
	s.started(id, command)
}

// A client that attaches is sent the session as it is: hello, then the
// commands remembered, with the shell's own output between them, and the
// running one's state.
func TestAttach(t *testing.T) {
	s, sent := testSession(2)
	dir := t.TempDir()
	s.events(
		shell.Event{Kind: shell.Output, ID: 0, Stream: "stdout", Data: "welcome\n"},
		shell.Event{Kind: shell.Ready, Dir: dir},
	)
	s.run(1, "echo a")
	s.events(out("stdout", "a\nb\n"), shell.Event{Kind: shell.Exit, ID: 1, Code: 3, Dir: dir + "/x"})
	s.events(shell.Event{Kind: shell.Output, ID: 0, Stream: "stdout", Data: "between\n"})
	s.run(2, "vim")
	s.events(
		shell.Event{Kind: shell.Mode, ID: 2},
		shell.Event{Kind: shell.Screen, ID: 2, Alternate: true},
	)
	// The cursor hidden, and the mouse taken, then not.
	s.events(shell.Event{Kind: shell.Output, ID: 2, Stream: "stdout", Data: "\x1b[?25l\x1b[?1000;1006h~\x1b[?1000l"})
	s.Detach()
	*sent = nil
	var again []Update
	s.Attach(func(u Update) error {
		again = append(again, u)
		return nil
	})
	if len(*sent) != 0 {
		t.Errorf("sent to the client detached: %v", *sent)
	}
	var b strings.Builder
	for _, u := range again {
		switch u := u.(type) {
		case Hello:
			fmt.Fprintf(&b, "hello %v %s\n", u.Attached, strings.TrimPrefix(u.Dir, dir))
		case Command:
			fmt.Fprintf(&b, "command %d %q", u.ID, u.Command)
			if u.Code != nil {
				fmt.Fprintf(&b, " %d", *u.Code)
			}
			b.WriteString("\n")
		case Cell:
			b.WriteString(fmt.Sprintf("%d ", u.ID) + summary([]Update{u}))
		case Lines:
			b.WriteString(fmt.Sprintf("%d ", u.ID) + summary([]Update{u}))
		case Live:
			b.WriteString(fmt.Sprintf("%d ", u.ID) + summary([]Update{u}))
		case Output:
			fmt.Fprintf(&b, "%d %q\n", u.ID, u.Data)
		default:
			fmt.Fprintln(&b, Type(u))
		}
	}
	want := `hello true /x
status
0 cell 0 stdout
0 lines 0 0: welcome
command 1 "echo a" 3
1 cell 0 stdout
1 lines 0 0: a|b
0 cell 1 stdout
0 lines 1 0: between
command 2 "vim"
screen
2 "\x1b[?1000l\x1b[?1006h\x1b[?25l"
mode
`
	if got := b.String(); got != want {
		t.Errorf("sent\n%s\nwant\n%s", got, want)
	}
	if !s.redraw || !s.fullScreen() {
		t.Error("the full screen isn't to be drawn again")
	}
}
