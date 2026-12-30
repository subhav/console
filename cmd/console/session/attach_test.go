package session

import (
	"fmt"
	"strings"
	"testing"

	"github.com/raggedy/console/cmd/console/session/protocol"
	"github.com/raggedy/console/internal/shell"
	"github.com/raggedy/console/internal/vt"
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
	s.started(s.active, 1, "echo a")
	s.events(out("stdout", "a\nb\n"), shell.Exit{ID: 1, Code: 3, Dir: dir + "/x"})
	s.events(shell.Output{ID: 0, Stream: "stdout", Data: "between\n"})
	s.started(s.active, 2, "clear")
	s.events(shell.Output{ID: 2, Stream: "stdout", Data: "\x1b[H\x1b[2J\x1b[3J"}, shell.Exit{ID: 2, Dir: dir + "/x"})
	s.started(s.active, 3, "vim")
	s.events(
		shell.Mode{ID: 3},
		shell.Screen{ID: 3, Alternate: true},
	)
	// The cursor hidden, and the mouse taken, then not.
	s.events(shell.Output{ID: 3, Stream: "stdout", Data: "\x1b[?25l\x1b[?1000;1006h~\x1b[?1000l"})
	s.Leave(s.active)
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
		case protocol.Output:
			fmt.Fprintf(&b, "%d %q\n", u.ID, u.Data)
		default:
			fmt.Fprintln(&b, protocol.Type(u))
		}
	}
	want := `hello true /x
terminal
status
0 cell 0 stdout
0 lines 0 0: welcome
command 1 "echo a" 3
1 cell 0 stdout
1 lines 0 0: a|b
0 cell 1 stdout
0 lines 1 0: between
command 2 "clear" 0
2 cell 0 stdout
clear
command 3 "vim"
screen
3 "\x1b[?1000l\x1b[?1006h\x1b[?25l"
mode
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
	want := "cell 0 stdout\nlive 0: welcome @[1 0]\nhello\nstatus\n"
	checkSent(t, sent, want)
}

// The oldest commands are forgotten, and what's still said of them ignored.
func TestForget(t *testing.T) {
	s, _ := testSession(2)
	for id := range maxCommands + 1 {
		s.started(s.active, id+1, "less")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if n := len(s.commands); n != maxCommands || s.command(1) != nil {
		t.Errorf("%d commands kept", n)
	}
	s.event(out("pager", "a"))
	s.event(shell.Pager{ID: 1, State: "closed"})
}

// Clients are sent the same, with the commands others run. The terminal has
// the size of the last to use the shell.
func TestTwoClients(t *testing.T) {
	s, sent := testSession(2)
	s.events(shell.Ready{Dir: t.TempDir()})
	var others []protocol.Update
	a, b := s.active, &recorder{&others}
	s.Join(b)
	*sent, others = nil, nil

	s.started(a, 1, "vim")
	s.events(out("stdout", "a\n"))
	s.Handle(b, &protocol.Resize{Cols: 40, Rows: 10}) // it isn't active yet
	if s.cols == 40 {
		t.Error("the terminal has the size of a client that hasn't used it")
	}
	s.Handle(b, &protocol.Input{ID: 1, Data: "x"})
	if s.cols != 40 || s.active != b {
		t.Error("the terminal hasn't the size of the client that types")
	}
	s.events(shell.Exit{ID: 1})
	s.Handle(b, &protocol.AskLines{Asks: protocol.Asks{Req: 7}, CellOf: protocol.CellOf{ID: 1}, To: 1})
	if s.started(a, 2, "echo a"); s.started(b, 2, "echo b") {
		t.Error("two commands have one id")
	}
	all := "cell 0 stdout\nlive 0: a @[1 0]\nterminal\nlines 0 0: a\nlive 0:  @[0 0]\nexit\n"
	checkSent(t, *sent, all)
	want := "command\n" + all + "range\ncommand\nhello\n"
	if got := summary(others); !strings.HasPrefix(got, want) {
		t.Errorf("the other was sent\n%s\nwant\n%s", got, want)
	}
	s.Leave(b)
	if s.active != a {
		t.Error("the one left isn't active")
	}
}

// What a list of sessions says of one: whether it needs the user, and what for.
func TestInfo(t *testing.T) {
	s, _ := testSession(24)
	s.events(shell.Ready{Dir: t.TempDir()})
	check := func(when, command, activity string) {
		t.Helper()
		i := s.Info()
		if got := strings.TrimSpace(i.Activity.State + " " + i.Activity.Kind + " " + i.Activity.Text); i.Command != command || strings.Join(strings.Fields(got), " ") != activity {
			t.Errorf("%s: %q %q", when, i.Command, got)
		}
	}
	if s.Info().Last != nil {
		t.Error("a command, before any")
	}
	check("at first", "", "idle")
	waits := shell.Mode{ID: 1, Echo: true, Canonical: true, Waiting: true}
	s.started(s.active, 1, "deploy")
	s.events(out("stdout", "building\nOverwrite? [y/N] "))
	check("running", "deploy", "working")
	s.events(waits)
	check("asking", "deploy", "blocked question Overwrite? [y/N]")
	s.events(out("stdout", "n\n"))
	check("waiting, with no prompt", "deploy", "working") // as cat does
	waits.Echo = false
	s.events(waits)
	check("with echo off", "deploy", "blocked auth")
	s.events(shell.Mode{ID: 1})
	check("reading keys", "deploy", "idle")
	s.events(shell.Exit{ID: 1, Code: 2}, shell.Output{Stream: "stdout", Data: "the shell's own\n"})
	check("done", "", "error Exit code 2")
	if last := s.Info().Last; last == nil || last.Command != "deploy" || last.Code == nil || *last.Code != 2 {
		t.Errorf("last: %+v", last)
	}
}

// What programs report is told as it is, over how their command looks.
func TestReports(t *testing.T) {
	s, sent := testSession(24)
	s.events(shell.Ready{Dir: t.TempDir()})
	run := func(id int) { s.started(s.active, id, "agent") }
	report := func(state, id, message string) shell.Event {
		return shell.Report{ID: 1, Report: vt.Report{State: state, ID: id, Message: message, Progress: -1}}
	}
	check := func(when, want string) {
		t.Helper()
		if a := s.Info().Activity; a.State+" "+a.Text != want {
			t.Errorf("%s: %q, want %q", when, a.State+" "+a.Text, want)
		}
	}
	run(1)
	s.events(report("idle", "", "ready"))
	check("at rest", "idle ready")
	s.events(report("working", "a", "one"), report("blocked", "b/1", "Go on?"), report("working", "c", "three"))
	check("one of three blocked", "blocked Go on?")
	s.events(report("clear", "b", ""))
	check("that and all below it cleared", "working three")
	s.events(report("done", "a", "one"), report("error", "b", "broke"), shell.Exit{ID: 1})
	check("ended", "error broke")
	*sent = nil
	s.events(report("error", "b", "broke"))
	if len(*sent) > 0 {
		t.Errorf("told again of the same: %v", *sent)
	}
	run(2)
	check("another command", "working ")
	if len(*sent) != 1 || (*sent)[0] != protocol.Update(protocol.Activity{}) {
		t.Errorf("told %v, not that nothing's reported", *sent)
	}
	s.events(report("idle", "", ""))
	s.events(shell.Exit{ID: 2})
	check("ended at rest", "done ")
}
