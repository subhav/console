package session

import (
	"time"

	"github.com/raggedy/console/internal/shell"
)

// A session outlives its clients: one joins, and is sent all it needs to
// show the session as it is, then updates as they come, until it leaves.
// There may be any number, or none. All are sent the same, and any may use
// the shell. The active one is the last that did: the terminal has its size
// and colors, and it answers for it.

// A Client is a connection to one.
type Client interface{ Write(Update) error }

// A view is what a client's window looks like.
type view struct {
	cols, rows uint16 // 0 until it says
	colors     *shell.Colors
}

const (
	// maxRecords bounds the commands remembered, to be sent to a client
	// that joins.
	maxRecords = 1000
	// tailLines is how many of each cell's last lines a client that
	// joins is sent at first. It asks for others it shows.
	tailLines = 100
)

// A record is what a client that joins is told of a command.
type record struct {
	id      int
	command string
	dir     string
	seq     int   // when it ran, among cells of the shell's own output
	started int64 // ms since the epoch
	ended   int64 // ms since the epoch, once it has; with code
	code    *int
	state   map[string]commandState // its last update of each of stateTypes
}

// stateTypes are the updates that say a command's state, of which the last
// of each is kept, to tell a client that joins.
var stateTypes = []string{"screen", "keys", "job", "mode", "pager"}

func now() int64 { return time.Now().UnixMilli() }

// next is a number for ordering commands and cells. Callers hold mu.
func (s *Session) next() int {
	s.seq++
	return s.seq
}

// started remembers a command that client c runs, and tells the others. If
// another client's has its id, c has yet to hear of that: it's sent the
// session as it is, and the command isn't to run.
func (s *Session) started(c Client, id int, command string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.record(id) != nil {
		s.replay(c)
		return false
	}
	s.closeCell(0, s.output(0), false) // the shell's output before it is over
	dir := ""
	if s.hello != nil {
		dir = s.hello.Dir
	}
	s.records = append(s.records, &record{id: id, command: command, dir: dir, seq: s.next(), started: now(), state: map[string]commandState{}})
	if len(s.records) > maxRecords {
		s.records = s.records[len(s.records)-maxRecords:]
	}
	for other := range s.clients {
		if other != c {
			other.Write(Command{ID: id, Command: command, Dir: dir, Started: now(), New: true})
		}
	}
	return true
}

func (s *Session) record(id int) *record {
	for i := len(s.records) - 1; i >= 0; i-- {
		if s.records[i].id == id {
			return s.records[i]
		}
	}
	return nil
}

// keep keeps what an update sent says of the session, for a client that
// joins later. Callers hold mu.
func (s *Session) keep(u Update) {
	switch u := u.(type) {
	case Hello:
		s.hello = &u
	case Dir:
		if s.hello != nil {
			s.hello.Dir = u.Dir
		}
	case Exit:
		if r := s.record(u.ID); r != nil {
			r.code, r.ended = &u.Code, now()
		}
		if s.hello != nil {
			s.hello.Dir = u.Dir
		}
	case Error: // it didn't run
		if r := s.record(u.ID); r != nil {
			code := -1
			r.code, r.ended = &code, now()
		}
	case Pager:
		if u.State != "found" && u.State != "notfound" {
			s.keepState(u)
		}
	case commandState:
		s.keepState(u)
	}
}

// keepState keeps the last of a command's state updates of each type.
func (s *Session) keepState(u commandState) {
	if r := s.record(u.commandID()); r != nil {
		r.state[u.updateType()] = u
	}
}

// Join adds a client, sent updates from now on, starting with all it needs
// to show the session as it is, if its shell has started (else hello comes
// once it has): hello, the shell's state, and the commands remembered, with
// the last lines of their output.
func (s *Session) Join(c Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flush()
	s.clients[c] = &view{}
	s.replay(c)
	if s.fullScreen() {
		// The size changes, briefly, for the program to draw it again.
		s.shell.Resize(s.cols, s.rows+1)
		s.shell.Resize(s.cols, s.rows)
	}
}

// Leave removes a client: it's sent no more.
func (s *Session) Leave(c Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.clients, c)
	if s.active != c {
		return
	}
	s.active = nil
	for other := range s.clients { // any of them
		s.activate(other)
		break
	}
}

// activate makes a client the active one, or gives the terminal its look as
// that changed. Callers hold mu.
func (s *Session) activate(c Client) {
	s.active = c
	v := s.clients[c]
	if v.colors != nil {
		s.shell.SetColors(*v.colors)
	}
	if v.cols > 0 && v.rows > 0 {
		s.cols, s.rows = v.cols, v.rows
		s.shell.Resize(s.cols, s.rows)
	}
	s.emitTerminal()
}

// look changes a client's look. The first to say its own is active, till
// another uses the shell.
func (s *Session) look(c Client, change func(*view)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(s.clients[c])
	if s.active == nil || s.active == c {
		s.activate(c)
	}
}

// emitTerminal says the terminal's size, and whose it is. Callers hold mu.
func (s *Session) emitTerminal() {
	for c := range s.clients {
		c.Write(Terminal{Cols: s.cols, Rows: s.rows, Active: c == s.active})
	}
}

// replay sends a client the session as it is. Callers hold mu.
func (s *Session) replay(to Client) {
	if s.hello == nil {
		return
	}
	all := s.clients
	s.clients = map[Client]*view{to: nil} // it alone is sent what follows
	defer func() { s.clients = all }()
	hello := *s.hello
	hello.Attached = true
	s.emit(hello)
	s.emitTerminal()
	if s.statusSent != nil {
		s.emit(*s.statusSent)
	}
	// Commands, with the shell's own output between them, in the order
	// they came. Of the shell's own, cells with nothing kept are left out.
	var shells []*cell
	if o := s.outputs[0]; o != nil {
		shells = o.cells
	}
	n := 0
	shellCells := func(before int) {
		for ; n < len(shells) && shells[n].seq < before; n++ {
			if c := shells[n]; c.r != nil || c.final.Len() > c.final.Base() {
				s.replayCell(0, n, c)
			}
		}
	}
	for _, r := range s.records {
		shellCells(r.seq)
		s.emit(Command{ID: r.id, Command: r.command, Dir: r.dir, Started: r.started, Code: r.code, Ended: r.ended})
		if o := s.outputs[r.id]; o != nil {
			for i, c := range o.cells {
				s.replayCell(r.id, i, c)
			}
			if o.footer.r != nil {
				s.emit(Footer{ID: r.id, Content: o.footer.lines()})
			}
		}
		for _, t := range stateTypes {
			if u, ok := r.state[t]; ok && (r.code == nil || t == "pager") {
				s.emit(u)
				if u, ok := u.(Screen); ok && u.Alternate {
					s.emitModes(r.id)
				}
			}
		}
	}
	shellCells(s.seq + 1)
}

// replayCell sends a cell, with its last lines.
func (s *Session) replayCell(id, n int, c *cell) {
	s.emitCell(id, n, c)
	total, base := c.final.Len(), c.final.Base()
	if from := max(base, total-tailLines); total > from {
		s.emit(Lines{CellOf: CellOf{id, n}, From: from, Content: c.final.Lines(from, total)})
	}
	if base > 0 {
		s.emit(Dropped{CellOf: CellOf{id, n}, From: base})
	}
	if c.r != nil {
		row, col := c.r.Cursor()
		s.emit(Live{CellOf: CellOf{id, n}, Content: c.r.Live(), Cursor: [2]int{row, col}})
	}
}

// fullScreen reports whether a command is running on the full screen,
// whose program must draw it again for a client that joins. Callers hold mu.
func (s *Session) fullScreen() bool {
	for _, o := range s.outputs {
		if o.alt && !o.done {
			return true
		}
	}
	return false
}

// Info is what's said of a session in a list of them.
type Info struct {
	ID      string `json:"id"`
	Shell   string `json:"shell"`
	Dir     string `json:"dir,omitempty"`     // the shell's folder, once it has started
	Command string `json:"command,omitempty"` // the command running, if any
}

// Info says what the session is doing.
func (s *Session) Info() Info {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := Info{ID: s.id, Shell: s.name}
	if s.hello != nil {
		i.Dir = s.hello.Dir
	}
	if n := len(s.records); n > 0 && s.records[n-1].code == nil {
		i.Command = s.records[n-1].command
	}
	return i
}
