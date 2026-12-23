package session

import "time"

// A session outlives its connections: a client attaches, and is sent all it
// needs to show the session as it is, then updates as they come; it may go,
// and another attach later. Between them, updates are dropped, and what's
// kept of the session is what the next is sent.

const (
	// maxRecords bounds the commands remembered, to be sent to a client
	// that attaches.
	maxRecords = 1000
	// tailLines is how many of each cell's last lines a client that
	// attaches is sent at first. It asks for others it shows.
	tailLines = 100
)

// A record is what a client that attaches is told of a command.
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
// of each is kept, to tell a client that attaches.
var stateTypes = []string{"screen", "keys", "job", "mode", "pager"}

func now() int64 { return time.Now().UnixMilli() }

// next is a number for ordering commands and cells. Callers hold mu.
func (s *Session) next() int {
	s.seq++
	return s.seq
}

// started remembers a command run. Callers hold mu.
func (s *Session) started(id int, command string) {
	dir := ""
	if s.hello != nil {
		dir = s.hello.Dir
	}
	s.records = append(s.records, &record{id: id, command: command, dir: dir, seq: s.next(), started: now(), state: map[string]commandState{}})
	if len(s.records) > maxRecords {
		s.records = s.records[len(s.records)-maxRecords:]
	}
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
// attaches later. Callers hold mu.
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

// Attach sends updates with send from now on, starting with all a client
// needs to show the session as it is, if its shell has started (else hello
// comes once it has): hello, the shell's state, and the commands
// remembered, with the last lines of their output.
func (s *Session) Attach(send func(Update) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flush()
	s.send, s.ok = send, true
	s.redraw = true
	s.replay()
}

// Detach drops updates until the next Attach.
func (s *Session) Detach() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ok = false
}

// replay sends a client that attaches the session as it is. Callers hold
// mu.
func (s *Session) replay() {
	if s.hello == nil {
		return
	}
	hello := *s.hello
	hello.Attached = true
	s.emit(hello)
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
// whose program must draw it again for a client that attaches. Callers
// hold mu.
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
