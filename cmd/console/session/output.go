package session

import (
	"bytes"
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/raggedy/console/cmd/console/session/protocol"
	"github.com/raggedy/console/internal/lines"
)

// Commands' output, rendered into lines here (see command), for the client
// only to draw.
//
// Clients are sent each new cell (a "cell" update), its final lines as
// they come ("lines"), and its live lines as they change ("live"), at most
// every flushDelay. When lines come faster than they could be drawn, only
// the last of them are sent, less often; the client asks for others it
// wants to show ("range"). What a program draws on the full screen isn't
// lines: it's sent as it is ("output"), for a terminal emulator.

const (
	// keptLimit bounds the lines kept, for all commands together, unless Start
	// is told another: about so many bytes (see lines.Store). Older lines are
	// dropped first.
	keptLimit = 64 << 20
	// flushDelay is how long changes wait to be sent, with any that follow.
	flushDelay = 16 * time.Millisecond
	// maxSend and maxSendBytes are how many final lines are sent at once,
	// and about how much text, of all a command's cells. Of more, only the
	// last are. After as much as floodBytes, or cells as floodCells, what
	// follows waits floodDelay.
	maxSend      = 1000
	maxSendBytes = 256 << 10
	floodBytes   = 16 << 10
	floodCells   = 20
	floodDelay   = 250 * time.Millisecond
)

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
		c = newCommand(0, "", s.dir())
		s.add(c)
	}
	if c == nil {
		return
	}
	if c.alt {
		s.flush()
		s.emit(protocol.Output{ID: id, Stream: stream, Data: data})
	}
	if c.write(stream, data, int(s.rows)) {
		s.emit(protocol.Clear{ID: id})
	}
	if c.changed {
		s.flushSoon()
	}
}

// flushSoon has what changed sent, with any that follows till then. Callers
// hold mu.
func (s *Session) flushSoon() {
	if s.timer == nil {
		s.timer = time.AfterFunc(s.delay, s.flushLater)
	}
}

// flush sends what changed, now. Callers hold mu.
func (s *Session) flush() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.delay = flushDelay
	for _, c := range s.commands {
		if !c.changed {
			continue
		}
		updates, flood := c.changes()
		for _, u := range updates {
			s.emit(u)
		}
		if flood {
			s.delay = floodDelay
		}
	}
	s.evict()
}

func (s *Session) flushLater() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flush()
}

// kept is about how much memory the lines kept take.
func (s *Session) kept() int {
	n := 0
	for _, c := range s.commands {
		for _, cell := range c.cells {
			n += cell.final.Size()
		}
	}
	return n
}

// evict drops the oldest lines kept, sent ones, while there are too many,
// and tells the client which are gone. Of the last cell, which they're
// likely coming to, it keeps the newer half.
func (s *Session) evict() {
	limit := cmp.Or(s.limit, keptLimit)
	for size := s.kept(); size > limit; size = s.kept() {
		var oldest, newest *cell
		for _, c := range s.commands {
			for _, cell := range c.cells {
				if oldest == nil && cell.final.Len() > cell.final.Base() {
					oldest = cell
				}
				newest = cell
			}
		}
		if oldest == nil {
			return
		}
		n := oldest.sent - oldest.final.Base()
		if oldest == newest {
			n /= 2
		}
		if n <= 0 {
			return
		}
		oldest.final.Drop(n)
		s.emit(oldest.dropped())
	}
}

// lineRange is a cell's final lines from one up to another, if they're kept.
func (s *Session) lineRange(of protocol.CellOf, from, to int) ([]lines.Line, bool) {
	for _, c := range slices.Backward(s.commands) {
		n := of.Cell - c.first
		if c.id != of.ID || n < 0 || n >= len(c.cells) {
			continue
		}
		final := c.cells[n].final
		if from < final.Base() || from > to {
			return nil, false
		}
		to = min(to, final.Len())
		return final.Lines(min(from, to), to), true
	}
	return nil, false
}

// maxFound bounds the matches found, so a short query in long output stays
// fast. (The client says there may be more.)
const maxFound = 10_000

// find finds query in the lines kept, ignoring case unless it has a
// capital letter, as the client and the pager do.
func (s *Session) find(query string) []protocol.Found {
	if query == "" {
		return nil
	}
	// All the lines, numbered as the client was sent them.
	s.flush()
	fold := strings.ToLower(query) == query
	q := []byte(query)
	count := func(t []byte) int {
		if fold {
			t = bytes.ToLower(t)
		}
		return bytes.Count(t, q)
	}
	var found []protocol.Found
	n := 0
	for _, command := range s.commands {
		for _, c := range command.cells {
			var live []lines.Line
			if c.r != nil {
				live = c.r.Live()
			}
			total := c.final.Len()
			for k := c.final.Base(); k < total+len(live); k++ {
				var t []byte
				if k < total {
					t = c.final.Text(k)
				} else {
					t = []byte(live[k-total].Text())
				}
				if m := count(t); m > 0 {
					found = append(found, protocol.Found{ID: c.head.ID, Cell: c.head.CellOf.Cell, Line: k, Count: m})
					if n += m; n >= maxFound {
						return found
					}
				}
			}
		}
	}
	return found
}
