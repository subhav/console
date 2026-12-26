package session

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/raggedy/console/cmd/console/session/protocol"
	"github.com/raggedy/console/internal/lines"
	"github.com/raggedy/console/internal/shell"
)

// A recorder is a client that keeps what it's sent.
type recorder struct{ sent *[]protocol.Update }

func (r *recorder) Write(u protocol.Update) { *r.sent = append(*r.sent, u) }

// testSession is a session without a shell, whose updates are kept in sent.
func testSession(rows uint16) (*Session, *[]protocol.Update) {
	var sent []protocol.Update
	s := &Session{shell: &shell.Shell{}, clients: map[Client]*view{}, rows: rows, delay: flushDelay}
	c := &recorder{&sent}
	s.Join(c)
	s.active = c
	return s, &sent
}

func (s *Session) events(es ...shell.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range es {
		if e.Command() != 0 && s.command(e.Command()) == nil {
			s.add(newCommand(e.Command(), "", ""))
		}
		s.event(e)
	}
	s.flush()
}

func out(stream, data string) shell.Event {
	return shell.Output{ID: 1, Stream: stream, Data: data}
}

func texts(ls []lines.Line) string {
	t := make([]string, len(ls))
	for i, l := range ls {
		t[i] = l.Text()
	}
	return strings.Join(t, "|")
}

// summary is the updates sent, briefly.
func summary(sent []protocol.Update) string {
	var b strings.Builder
	for _, u := range sent {
		switch u := u.(type) {
		case protocol.Cell:
			fmt.Fprintf(&b, "cell %d %s", u.Cell, u.Stream)
			if u.Page {
				b.WriteString(" page")
			}
			if u.Interactive {
				b.WriteString(" interactive")
			}
			if u.Lead != nil {
				fmt.Fprintf(&b, " lead %q", u.Lead.Text())
			}
		case protocol.Lines:
			fmt.Fprintf(&b, "lines %d %d: %s", u.Cell, u.From, texts(u.Content))
		case protocol.Live:
			fmt.Fprintf(&b, "live %d: %s @%v", u.Cell, texts(u.Content), u.Cursor)
		case protocol.Footer:
			fmt.Fprintf(&b, "footer: %s", texts(u.Content))
		default:
			b.WriteString(protocol.Type(u))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func checkSent(t *testing.T, sent []protocol.Update, want string) {
	t.Helper()
	if got := summary(sent); got != want {
		t.Errorf("sent\n%s\nwant\n%s", got, want)
	}
}

func TestCells(t *testing.T) {
	s, sent := testSession(2)
	s.events(
		out("stdout", "a\nb\nName: "),
		out("stdin", "x\n"),
		out("stdout", "c\fd\n"),
		shell.Exit{ID: 1},
	)
	// A cell that's closed by now has no live lines.
	want := `cell 0 stdout
lines 0 0: a|b
cell 1 stdin lead "Name: "
lines 1 0: x
cell 2 stdout
lines 2 0: c
cell 3 stdout page
lines 3 0: d
exit
`
	checkSent(t, *sent, want)
}

// A command that clears the scrollback, as clear does, says so.
func TestClear(t *testing.T) {
	s, sent := testSession(2)
	s.events(out("stdout", "a\n\x1b[H\x1b[2J\x1b[3Jb\n"), shell.Exit{ID: 1})
	want := `clear
cell 0 stdout
lines 0 0: a|b
exit
`
	checkSent(t, *sent, want)
}

// Each stream is parsed on its own: a sequence it leaves unfinished is
// finished by its next output, though that's in another cell.
func TestStreams(t *testing.T) {
	s, sent := testSession(2)
	s.events(
		out("stdout", "a\x1b[3"),
		out("stderr", "oops\n"),
		out("stdout", "1mb\n"),
		shell.Exit{ID: 1},
	)
	want := `cell 0 stdout
lines 0 0: a
cell 1 stderr
lines 1 0: oops
cell 2 stdout
lines 2 0: b
exit
`
	checkSent(t, *sent, want)
	if l := (*sent)[5].(protocol.Lines).Content[0]; l[0].Style == nil || l[0].Style.Fg != "1" {
		t.Errorf("b is %+v, not red", l)
	}
}

// Paged output is read as far as the client asks, which may be after the
// command exits: it goes on in the same cell.
func TestPagedAfterExit(t *testing.T) {
	s, sent := testSession(2)
	pager := func(state string) shell.Event { return shell.Pager{ID: 1, State: state} }
	s.events(
		pager("open"),
		out("pager", "1\n"),
		pager("paused"),
		shell.Exit{ID: 1},
		out("pager", "2\n"),
		pager("end"),
	)
	var cells []string
	for _, u := range *sent {
		if u, ok := u.(protocol.Cell); ok {
			cells = append(cells, u.Stream)
		}
	}
	if len(cells) != 1 {
		t.Errorf("cells %q, want one", cells)
	}
	if s.command(1).last() != nil {
		t.Error("open once the pager ended")
	}
}

func TestInteractive(t *testing.T) {
	s, sent := testSession(24)
	mode := func(raw bool) shell.Event {
		return shell.Mode{ID: 1, Canonical: !raw, Echo: !raw}
	}
	s.events(out("stdout", "Reading\nContinue? "), mode(true), out("stdout", "y\n"), mode(false), out("stdout", "done\n"))
	want := `cell 0 stdout
lines 0 0: Reading
cell 1 stdout interactive
live 1: Continue?  @[0 10]
mode
lines 1 0: Continue? y
live 1:  @[0 0]
cell 2 stdout
live 2:  @[0 0]
mode
live 2: done @[1 0]
`
	checkSent(t, *sent, want)
}

// Lines that come faster than they're sent are skipped, and can be asked
// for.
func TestFlood(t *testing.T) {
	s, sent := testSession(24)
	var b strings.Builder
	for i := range 5000 {
		fmt.Fprintf(&b, "%d\n", i)
	}
	s.events(out("stdout", b.String()))
	// The last 24 lines, the last empty, are live.
	if u, ok := (*sent)[1].(protocol.Lines); !ok || u.From != 5001-24-maxSend || len(u.Content) != maxSend {
		t.Fatalf("%+v", (*sent)[1])
	}
	if s.delay != floodDelay {
		t.Errorf("next flush in %v", s.delay)
	}
	got, ok := s.lineRange(protocol.CellOf{ID: 1}, 10, 13)
	if !ok || texts(got) != "10|11|12" {
		t.Errorf("range %q %v", texts(got), ok)
	}
}

// So are those of many cells, taken together, but not the cells.
func TestFloodOfCells(t *testing.T) {
	s, sent := testSession(24)
	page := strings.Repeat("x\n", 100) + "\f"
	s.events(out("stdout", strings.Repeat(page, 30)))
	cells, sentLines := 0, 0
	for _, u := range *sent {
		switch u := u.(type) {
		case protocol.Cell:
			cells++
		case protocol.Lines:
			sentLines += len(u.Content)
		}
	}
	if cells != 30 || sentLines != maxSend || s.delay != floodDelay {
		t.Errorf("%d cells, %d lines, next flush in %v", cells, sentLines, s.delay)
	}
}

// A loop's processes come faster than is worth telling: only the last is, with
// the output.
func TestJobs(t *testing.T) {
	s, sent := testSession(2)
	s.delay = time.Hour // only when asked to
	s.add(newCommand(1, "", ""))
	s.event(shell.Job{ID: 1, Pgid: 7, Name: "seq"})
	s.event(out("stdout", "a\n"))
	s.event(shell.Job{ID: 1, Pgid: 8, Name: "seq"})
	if len(*sent) > 0 {
		t.Errorf("sent at once\n%s", summary(*sent))
	}
	s.flush()
	if n := len(*sent); n == 0 || (*sent)[n-1] != (protocol.Job{ID: 1, Pgid: 8, Name: "seq"}) {
		t.Errorf("sent\n%s", summary(*sent))
	}
	*sent = nil
	s.write(1, "stdout", "b\n")
	s.flush()
	if strings.Contains(summary(*sent), "job") {
		t.Error("sent again")
	}
}

// Older lines are dropped first, and of the last cell, the older half.
func TestEvict(t *testing.T) {
	s, sent := testSession(1)
	line := strings.Repeat("x", 1000) + "\n"
	s.events(out("stdout", strings.Repeat(line, 100)), shell.Exit{ID: 1})
	s.events(shell.Output{ID: 2, Stream: "stdout", Data: strings.Repeat(line, keptLimit/1000)})
	if _, ok := s.lineRange(protocol.CellOf{ID: 1}, 0, 1); ok {
		t.Error("the first command's lines are kept")
	}
	if _, ok := s.lineRange(protocol.CellOf{ID: 2}, 0, 1); ok {
		t.Error("the second's first line is kept")
	}
	if got, ok := s.lineRange(protocol.CellOf{ID: 2}, keptLimit/1000-2, keptLimit/1000); !ok || len(got) != 2 {
		t.Errorf("the second's last lines aren't kept: %d", len(got))
	}
	if size := s.kept(); size > keptLimit {
		t.Errorf("size %d", size)
	}
	// The client is told what's gone: all of the first, the second's first.
	dropped := map[int]int{}
	for _, u := range *sent {
		if u, ok := u.(protocol.Dropped); ok {
			dropped[u.ID] = u.From
		}
	}
	if dropped[1] != 100 || dropped[2] == 0 {
		t.Errorf("dropped %v", dropped)
	}
}

func TestFind(t *testing.T) {
	s, _ := testSession(2)
	s.events(out("stdout", "Go go\nno\nGOGO\nlive go"))
	for query, want := range map[string]string{
		"go": "[{1 0 0 2} {1 0 2 2} {1 0 3 1}]",
		"Go": "[{1 0 0 1}]",
		"":   "[]",
	} {
		if got := fmt.Sprint(s.find(query)); got != want {
			t.Errorf("%q: %s, want %s", query, got, want)
		}
	}
}

// What console log prints of a command: each stream's output, input after
// the prompt it answers, and what's still changing.
func TestText(t *testing.T) {
	s, _ := testSession(24)
	long := strings.Repeat("x", 3000)
	s.events(out("stdout", "\x1b[31mred\x1b[m\nName: "), out("stdin", "bob\n"), out("stderr", "no\n"), out("stdout", long+"\n10%"), out("stdout", "\r20%"))
	want := "red\nName: bob\nno\n" + long + "\n20%"
	if c, text, ok := s.Command(1); !ok || c.Code != nil || text != want {
		t.Errorf("%+v %v\n%q", c, ok, text)
	}
	if _, _, ok := s.Command(2); ok {
		t.Error("there's a command that wasn't run")
	}
}
