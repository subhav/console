package session

import (
	"strings"
	"time"

	"github.com/raggedy/console/internal/lines"
)

// Commands' output, rendered into lines here, for the client only to draw.
//
// A command's output is a list of cells: a run of output from one stream,
// a page (after a form feed), or what a program wrote while it read keys
// and showed what was typed itself (interactive). Each cell is lines: final
// ones, numbered from 0, which no longer change, and after them, while it's
// the last cell, a few live ones that can (the last rows, as on a
// terminal's screen), with the cursor.
//
// The client is sent each new cell (a "cell" update), its final lines as
// they come ("lines"), and its live lines as they change ("live"), at most
// every flushDelay. When lines come faster than they could be drawn, only
// the last of them are sent, less often; the client asks for others it
// wants to show ("range"). What a program draws on the full screen isn't
// lines: it's sent as it is ("output"), for a terminal emulator.

const (
	// keptLimit bounds the lines kept, for all commands together: about so
	// many bytes. Older lines are dropped first.
	keptLimit = 64 << 20
	// flushDelay is how long changes wait to be sent, with any that follow.
	flushDelay = 16 * time.Millisecond
	// maxSend is how many final lines are sent at once. Of more, only the
	// last are, and the next floodDelay later.
	maxSend    = 1000
	floodDelay = 250 * time.Millisecond
)

type output struct {
	cells       []*cell
	alt         bool // on the full screen
	interactive bool // reading keys, showing what's typed itself
	page        bool // a form feed ended the last cell: the next starts a page
	dirty       bool // changed since flushed
	done        bool
}

type cell struct {
	stream      string
	page        bool
	interactive bool
	lead        lines.Line      // a prompt the input in it follows, from the cell before
	r           *lines.Renderer // nil once closed
	final       []lines.Line
	base        int // how many final lines before these were dropped
	sent        int // final lines the client was sent, or skipped
	live        bool
}

func (c *cell) total() int { return c.base + len(c.final) }

// last is the cell output goes to, if it's open.
func (o *output) last() *cell {
	if len(o.cells) == 0 || o.cells[len(o.cells)-1].r == nil {
		return nil
	}
	return o.cells[len(o.cells)-1]
}

// emit sends an update, unless one failed already. Callers hold mu.
func (s *Session) emit(u Update) {
	if s.ok {
		s.ok = s.send(u) == nil
	}
}

func (s *Session) output(id int) *output {
	o := s.outputs[id]
	if o == nil {
		o = &output{}
		s.outputs[id] = o
		s.order = append(s.order, id)
	}
	return o
}

// write renders what a command wrote.
func (s *Session) write(id int, stream, data string) {
	o := s.output(id)
	if o.alt {
		s.flush()
		s.emit(Update{Type: "output", ID: ptr(id), Stream: stream, Data: data})
		return
	}
	// A form feed starts a new page, as on a printer: here, a new cell.
	// (A terminal, with no pages, moves down a line.)
	start := 0
	for i := 0; i <= len(data); i++ {
		if i < len(data) && data[i] != '\f' {
			continue
		}
		if i > start {
			s.cellFor(id, o, stream).r.Write([]byte(data[start:i]))
			o.dirty = true
		}
		if i < len(data) {
			o.page = len(o.cells) > 0
		}
		start = i + 1
	}
	if o.dirty && s.timer == nil {
		s.timer = time.AfterFunc(s.delay, s.flushLater)
	}
}

// cellFor is the cell output from stream goes in: the last, or a new one.
func (s *Session) cellFor(id int, o *output, stream string) *cell {
	if c := o.last(); c != nil && c.stream == stream && !o.page {
		c.live = true
		return c
	}
	// Input follows the prompt it answers, as a terminal shows it: "Name: "
	// and what was typed after.
	lead := s.closeCell(id, o, stream == "stdin")
	rows := s.rows
	if stream == "pager" {
		// Paged output comes through a pipe, not the terminal, so nothing
		// goes back to change a finished line.
		rows = 1
	}
	c := &cell{stream: stream, page: o.page, interactive: o.interactive && stream == "stdout", lead: lead, r: lines.New(rows), live: true}
	o.page = false
	o.cells = append(o.cells, c)
	s.emitCell(id, len(o.cells)-1, c)
	return c
}

func (s *Session) emitCell(id, n int, c *cell) {
	s.emit(Update{Type: "cell", ID: ptr(id), Cell: ptr(n), Stream: c.stream, Page: c.page, Interactive: c.interactive, Lead: c.lead})
}

// closeCell makes all of command id's last cell final; with lead, but for
// a prompt its cursor is after, which it returns.
func (s *Session) closeCell(id int, o *output, lead bool) lines.Line {
	c := o.last()
	if c == nil {
		return nil
	}
	prompt := c.r.Close(lead && c.stream != "stdin" && c.stream != "pager")
	s.finish(id, len(o.cells)-1, c)
	return prompt
}

// finish sends the last of a cell, whose live lines its renderer made
// final or gave away, and closes it.
func (s *Session) finish(id, n int, c *cell) {
	c.live = true
	s.flushCell(id, n, c)
	c.r = nil
}

// setInteractive starts a new cell at the cursor's line as a program starts
// or stops showing what's typed itself: only what it writes meanwhile is a
// terminal's (an apt's "[Y/n] " on), not what came before or after.
func (s *Session) setInteractive(id int, on bool) {
	o := s.output(id)
	if on == o.interactive {
		return
	}
	o.interactive = on
	c := o.last()
	if c == nil || c.stream != "stdout" {
		return
	}
	n := len(o.cells) - 1
	s.flushCell(id, n, c)
	if row, _ := c.r.Cursor(); row == 0 && c.total() == 0 {
		// Nothing before the cursor: the cell is the program's from here.
		if on && !c.interactive {
			c.interactive = true
			s.emitCell(id, n, c)
		}
		return
	}
	next := &cell{stream: "stdout", interactive: on, r: c.r.Split(), live: true}
	s.finish(id, n, c)
	o.cells = append(o.cells, next)
	s.emitCell(id, n+1, next)
	o.dirty = true
	s.flush()
}

// flushCell sends what changed in a cell.
func (s *Session) flushCell(id, n int, c *cell) {
	if c.r != nil {
		for _, l := range c.r.TakeFinal() {
			c.final = append(c.final, l)
			s.size += lineSize(l)
		}
	}
	if total := c.total(); total > c.sent {
		from := c.sent
		if total-from > maxSend {
			from = total - maxSend
			s.flooded = true
		}
		s.emit(Update{Type: "lines", ID: ptr(id), Cell: ptr(n), From: ptr(from), Content: c.final[from-c.base:]})
		c.sent = total
	}
	if c.r != nil && c.live {
		row, col := c.r.Cursor()
		s.emit(Update{Type: "live", ID: ptr(id), Cell: ptr(n), Content: c.r.Live(), Cursor: &[2]int{row, col}})
		c.live = false
	}
}

// flush sends what changed, now. Callers hold mu.
func (s *Session) flush() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.flooded = false
	for _, id := range s.order {
		o := s.outputs[id]
		if !o.dirty {
			continue
		}
		if c := o.last(); c != nil {
			s.flushCell(id, len(o.cells)-1, c)
		}
		o.dirty = false
	}
	s.delay = flushDelay
	if s.flooded {
		s.delay = floodDelay
	}
	s.evict()
}

func (s *Session) flushLater() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flush()
}

// lineSize is about how much memory a line takes.
func lineSize(l lines.Line) int {
	n := 24
	for _, sp := range l {
		n += 32 + len(sp.Text)
	}
	return n
}

// evict drops the oldest lines kept, sent ones, while there are too many,
// and tells the client which are gone. Of the last cell, which they're
// likely coming to, it keeps the newer half.
func (s *Session) evict() {
	for s.size > keptLimit {
		var oldest, newest *cell
		var oldestID, oldestN int
		for _, id := range s.order {
			for i, c := range s.outputs[id].cells {
				if oldest == nil && len(c.final) > 0 {
					oldest, oldestID, oldestN = c, id, i
				}
				newest = c
			}
		}
		if oldest == nil {
			return
		}
		n := oldest.sent - oldest.base
		if oldest == newest {
			n /= 2
		}
		if n == 0 {
			return
		}
		for _, l := range oldest.final[:n] {
			s.size -= lineSize(l)
		}
		oldest.final = append([]lines.Line(nil), oldest.final[n:]...)
		oldest.base += n
		s.emit(Update{Type: "dropped", ID: ptr(oldestID), Cell: ptr(oldestN), From: ptr(oldest.base)})
	}
	// Forget commands that are done, with nothing kept.
	order := s.order[:0]
	for _, id := range s.order {
		o := s.outputs[id]
		empty := true
		for _, c := range o.cells {
			empty = empty && len(c.final) == 0
		}
		if o.done && empty {
			delete(s.outputs, id)
		} else {
			order = append(order, id)
		}
	}
	s.order = order
}

// lineRange is final lines from to to of a command's cell, if they're
// kept.
func (s *Session) lineRange(id, n, from, to int) ([]lines.Line, bool) {
	o := s.outputs[id]
	if o == nil || n < 0 || n >= len(o.cells) {
		return nil, false
	}
	c := o.cells[n]
	if from < c.base || from > to {
		return nil, false
	}
	to = min(to, c.total())
	return c.final[min(from, to)-c.base : to-c.base], true
}

// Found is a line with what was looked for in it, count times: final line
// line of a cell, or after them, live line line - final lines.
type Found struct {
	ID    int `json:"id"`
	Cell  int `json:"cell"`
	Line  int `json:"line"`
	Count int `json:"count"`
}

// maxFound bounds the matches found, so a short query in long output stays
// fast. (The client says there may be more.)
const maxFound = 10_000

// find finds query in the lines kept, ignoring case unless it has a
// capital letter, as the client and the pager do.
func (s *Session) find(query string) []Found {
	if query == "" {
		return nil
	}
	// All the lines, numbered as the client was sent them.
	s.flush()
	fold := strings.ToLower(query) == query
	count := func(l lines.Line) int {
		t := l.Text()
		if fold {
			t = strings.ToLower(t)
		}
		return strings.Count(t, query)
	}
	var found []Found
	n := 0
	for _, id := range s.order {
		for i, c := range s.outputs[id].cells {
			ls := c.final
			if c.r != nil {
				ls = append(ls[:len(ls):len(ls)], c.r.Live()...)
			}
			for k, l := range ls {
				if m := count(l); m > 0 {
					found = append(found, Found{id, i, c.base + k, m})
					if n += m; n >= maxFound {
						return found
					}
				}
			}
		}
	}
	return found
}
