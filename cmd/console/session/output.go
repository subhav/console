package session

import (
	"slices"
	"time"

	"github.com/raggedy/console/cmd/console/session/protocol"
)

// Commands' output, rendered into lines here (see command), for the client
// only to draw.
//
// Clients are sent each new cell (a "cell" update), its final lines as
// they come ("lines"), and its live lines as they change ("live"), at most
// every flushDelay.

// flushDelay is how long changes wait to be sent, with any that follow.
const flushDelay = 16 * time.Millisecond

// emit sends every client an update. Callers hold mu.
func (s *Session) emit(u protocol.Update) {
	for c := range s.clients {
		c.Write(u)
	}
}

// command is the last command with an id, or nil: the shell's own output, 0,
// may be many.
func (s *Session) command(id int) *command {
	for _, c := range slices.Backward(s.commands) {
		if c.id == id {
			return c
		}
	}
	return nil
}

// add adds a command, which ends the shell's output before it, and forgets
// the oldest of too many.
func (s *Session) add(c *command) {
	if c.id == 0 {
		c.first = s.shellCells
	} else if n := len(s.commands); n > 0 && s.commands[n-1].id == 0 {
		last := s.commands[n-1]
		last.end()
		s.shellCells = last.first + len(last.cells)
		s.flush()
	}
	s.commands = append(s.commands, c)
	s.commands = slices.Delete(s.commands, 0, max(0, len(s.commands)-maxCommands))
}

// write renders what a command wrote, or with id 0, the shell itself.
func (s *Session) write(id int, stream, data string) {
	c := s.command(id)
	if id == 0 && (c == nil || c != s.commands[len(s.commands)-1]) {
		c = newCommand(0)
		s.add(c)
	}
	if c == nil {
		return
	}
	if c.write(stream, data, int(s.rows)) {
		s.emit(protocol.Clear{ID: id})
	}
	if c.changed && s.timer == nil {
		s.timer = time.AfterFunc(flushDelay, s.flushLater)
	}
}

// flush sends what changed, now. Callers hold mu.
func (s *Session) flush() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	for _, c := range s.commands {
		if !c.changed {
			continue
		}
		for _, u := range c.changes() {
			s.emit(u)
		}
	}
}

func (s *Session) flushLater() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flush()
}
