package session

import (
	"fmt"
	"strings"
	"testing"

	"github.com/raggedy/console/cmd/console/session/protocol"
	"github.com/raggedy/console/internal/shell"
)

// A client that joins is sent the session as it is: hello, then the
// commands remembered, with the shell's own output between them, and the
// running one's state.
func TestAttach(t *testing.T) {
	s, sent := testSession(2)
	dir := t.TempDir()
	s.events(
		shell.Output{ID: 0, Stream: "stdout", Data: "welcome\n"},
		shell.Ready{Dir: dir},
	)
	s.started(nil, 1, "echo a")
	s.events(out("stdout", "a\nb\n"), shell.Exit{ID: 1, Code: 3, Dir: dir + "/x"})
	s.events(shell.Output{ID: 0, Stream: "stdout", Data: "between\n"})
	s.started(nil, 2, "vim")
	for c := range s.clients {
		s.Leave(c)
	}
	*sent = nil
	var again []protocol.Update
	s.Join(&recorder{&again})
	if len(*sent) != 0 {
		t.Errorf("sent to the client that left: %v", *sent)
	}
	var b strings.Builder
	for _, u := range again {
		switch u := u.(type) {
		case protocol.Hello:
			fmt.Fprintf(&b, "hello %v %s\n", u.Attached, strings.TrimPrefix(u.Dir, dir))
		case protocol.Command:
			fmt.Fprintf(&b, "command %d %q", u.ID, u.Command)
			if u.Code != nil {
				fmt.Fprintf(&b, " %d", *u.Code)
			}
			b.WriteString("\n")
		case protocol.Cell:
			fmt.Fprintf(&b, "%d %s", u.ID, summary([]protocol.Update{u}))
		case protocol.Lines:
			fmt.Fprintf(&b, "%d %s", u.ID, summary([]protocol.Update{u}))
		case protocol.Live:
			fmt.Fprintf(&b, "%d %s", u.ID, summary([]protocol.Update{u}))
		default:
			fmt.Fprintln(&b, protocol.Type(u))
		}
	}
	want := `hello true /x
0 cell 0 stdout
0 lines 0 0: welcome
command 1 "echo a" 3
1 cell 0 stdout
1 lines 0 0: a|b
0 cell 1 stdout
0 lines 1 0: between
command 2 "vim"
`
	if got := b.String(); got != want {
		t.Errorf("sent\n%s\nwant\n%s", got, want)
	}
	// The shell's cells are numbered on from one command to the next.
	if got, ok := s.lineRange(protocol.CellOf{Cell: 1}, 0, 1); !ok || texts(got) != "between" {
		t.Errorf("the shell's second cell is %q", texts(got))
	}
}

// A client that joins as the shell starts is sent what it has written.
func TestAttachEarly(t *testing.T) {
	s, _ := testSession(2)
	s.events(shell.Output{ID: 0, Stream: "stdout", Data: "welcome\n"})
	var sent []protocol.Update
	s.Join(&recorder{&sent})
	s.events(shell.Ready{Dir: t.TempDir()})
	want := "cell 0 stdout\nlive 0: welcome @[1 0]\nhello\n"
	checkSent(t, sent, want)
}

// The oldest commands are forgotten, and what's still said of them ignored.
func TestForget(t *testing.T) {
	s, _ := testSession(2)
	for id := range maxCommands + 1 {
		s.started(nil, id+1, "less")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if n := len(s.commands); n != maxCommands || s.command(1) != nil {
		t.Errorf("%d commands kept", n)
	}
	s.event(out("stdout", "a"))
}
