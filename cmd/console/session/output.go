package session

import (
	"bytes"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/raggedy/console/internal/lines"
	"github.com/raggedy/console/internal/vt"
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
// lines: it's sent as it is ("output"), for a terminal emulator. Rows it
// keeps at the bottom of the screen are apart from the cells (see footer).

const (
	// keptLimit bounds the lines kept, for all commands together: about so
	// many bytes (see lines.Store). Older lines are dropped first.
	keptLimit = 64 << 20
	// flushDelay is how long changes wait to be sent, with any that follow.
	flushDelay = 16 * time.Millisecond
	// maxSend and maxSendBytes are how many final lines are sent at once,
	// and about how much text. Of more, only the last are. After as much as
	// floodBytes, what follows waits floodDelay.
	maxSend      = 1000
	maxSendBytes = 256 << 10
	floodBytes   = 16 << 10
	floodDelay   = 250 * time.Millisecond
)

type output struct {
	cells       []*cell
	footer      footer
	alt         bool                   // on the full screen
	interactive bool                   // reading keys, showing what's typed itself
	page        bool                   // a form feed ended the last cell: the next starts a page
	scanners    map[string]*vt.Scanner // by stream; cleared once it's done
	modes       map[string]bool        // the terminal's private modes set, or reset
	paging      bool                   // its paged output is still being read
	dirty       bool                   // changed since flushed
	done        bool
}

type cell struct {
	stream      string
	page        bool
	interactive bool
	lead        lines.Line      // a prompt the input in it follows, from the cell before
	r           *lines.Renderer // nil once closed
	final       *lines.Store    // the renderer's, kept
	sent        int             // final lines the client was sent, or skipped
	live        bool            // its live lines changed since sent
	seq         int             // when it began, among commands (see attach.go)
}

func newCell(stream string, r *lines.Renderer) *cell {
	return &cell{stream: stream, r: r, final: r.Final(), live: true}
}

// scanner parses what stream writes: one for each, as each is a stream of
// its own, which may leave a sequence unfinished for its next write, or its
// next cell.
func (o *output) scanner(stream string) *vt.Scanner {
	sc := o.scanners[stream]
	if sc == nil {
		sc = new(vt.Scanner)
		o.scanners[stream] = sc
	}
	return sc
}

// last is the cell output goes to, if it's open.
func (o *output) last() *cell {
	if len(o.cells) == 0 || o.cells[len(o.cells)-1].r == nil {
		return nil
	}
	return o.cells[len(o.cells)-1]
}

// emit sends every client an update. Callers hold mu.
func (s *Session) emit(u Update) {
	for c := range s.clients {
		c.Write(u)
	}
}

func (s *Session) output(id int) *output {
	o := s.outputs[id]
	if o == nil {
		o = &output{scanners: map[string]*vt.Scanner{}, modes: map[string]bool{}}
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
		s.emit(Output{ID: id, Stream: stream, Data: data})
	}
	sc := o.scanner(stream)
	for p := []byte(data); len(p) > 0; {
		n, found := sc.Next(p)
		if found == vt.Seq {
			o.setModes(&sc.Seq)
		}
		if o.alt {
			// The client's terminal draws it.
		} else if found == vt.Control && p[n-1] == '\f' {
			// A form feed starts a new page, as on a printer: here, a new
			// cell. (A terminal, with no pages, moves down a line.)
			o.page = len(o.cells) > 0
		} else if stream == "stdout" && id != 0 && found == vt.Seq && sc.Seq.IsCSI('r') {
			s.setRegion(id, o, sc.Seq.Param(0, 1), sc.Seq.Param(1, int(s.rows)))
			o.dirty = true
		} else if stream == "stdout" && o.footer.render(found, p[:n], &sc.Seq) {
			o.dirty = true
		} else if found != vt.More {
			s.cellFor(id, o, stream).r.Render(found, p[:n], &sc.Seq)
			o.dirty = true
			if found == vt.Seq && sc.Seq.Kind == vt.CSI && sc.Seq.Final == 'J' && string(sc.Seq.Params) == "3" {
				s.emit(Clear{ID: id})
			}
		}
		p = p[n:]
	}
	if o.dirty && s.timer == nil {
		s.timer = time.AfterFunc(s.delay, s.flushLater)
	}
}

// setModes follows seq's changes to the terminal's private modes, but for
// which screen it shows.
func (o *output) setModes(seq *vt.Sequence) {
	if _, ok := seq.AltScreen(); ok {
		return
	}
	modes, on := seq.Modes()
	for _, m := range modes {
		if len(m) <= 4 { // there are no longer ones, to fill it with
			o.modes[m] = on
		}
	}
}

// emitModes gives a new terminal, of the client's, the modes command id has
// set, which it doesn't set again: a hidden cursor, say, or that it takes
// the mouse.
func (s *Session) emitModes(id int) {
	var b strings.Builder
	modes := s.output(id).modes
	for _, m := range slices.Sorted(maps.Keys(modes)) {
		final := "l"
		if modes[m] {
			final = "h"
		}
		b.WriteString("\x1b[?" + m + final)
	}
	if b.Len() > 0 {
		s.emit(Output{ID: id, Stream: "stdout", Data: b.String()})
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
	rows := int(s.rows)
	if stream == "pager" {
		// Paged output comes through a pipe, not the terminal, so nothing
		// goes back to change a finished line.
		rows = 1
	}
	c := newCell(stream, lines.New(rows))
	c.page, c.interactive, c.lead = o.page, o.interactive && stream == "stdout", lead
	c.seq = s.next()
	o.page = false
	o.cells = append(o.cells, c)
	s.emitCell(id, len(o.cells)-1, c)
	return c
}

func (s *Session) emitCell(id, n int, c *cell) {
	s.emit(Cell{CellOf: CellOf{id, n}, Stream: c.stream, Page: c.page, Interactive: c.interactive, Lead: c.lead})
}

// end closes command id's output, once it's done: none follows.
func (s *Session) end(id int, o *output) {
	s.closeCell(id, o, false)
	clear(o.scanners)
	if o.footer.r != nil {
		o.footer = footer{changed: true}
		o.dirty = true
	}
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
	if row, _ := c.r.Cursor(); row == 0 && c.final.Len() == 0 {
		// Nothing before the cursor: the cell is the program's from here.
		if on && !c.interactive {
			c.interactive = true
			s.emitCell(id, n, c)
		}
		return
	}
	next := newCell("stdout", c.r.Split())
	next.interactive = on
	next.seq = s.next()
	s.finish(id, n, c)
	o.cells = append(o.cells, next)
	s.emitCell(id, n+1, next)
	o.dirty = true
	s.flush()
}

// flushCell sends what changed in a cell.
func (s *Session) flushCell(id, n int, c *cell) {
	if total := c.final.Len(); total > c.sent {
		from := total
		for size := 0; from > c.sent && total-from < maxSend && size < maxSendBytes; from-- {
			size += len(c.final.Text(from - 1))
			s.flooded = s.flooded || size > floodBytes
		}
		s.flooded = s.flooded || from > c.sent
		s.emit(Lines{CellOf: CellOf{id, n}, From: from, Content: c.final.Lines(from, total)})
		c.sent = total
	}
	if c.r != nil && c.live {
		live := c.r.Live()
		row, col := c.r.Cursor()
		s.emit(Live{CellOf: CellOf{id, n}, Content: live, Cursor: [2]int{row, col}})
		c.live = false
		size := 0
		for _, l := range live {
			for _, sp := range l {
				size += len(sp.Text)
			}
		}
		s.flooded = s.flooded || size > floodBytes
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
		if o.footer.changed {
			s.emit(Footer{ID: id, Content: o.footer.lines()})
			o.footer.changed = false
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

// kept is about how much memory the lines kept take.
func (s *Session) kept() int {
	n := 0
	for _, o := range s.outputs {
		for _, c := range o.cells {
			n += c.final.Size()
		}
	}
	return n
}

// evict drops the oldest lines kept, sent ones, while there are too many,
// and tells the client which are gone. Of the last cell, which they're
// likely coming to, it keeps the newer half.
func (s *Session) evict() {
	for size := s.kept(); size > keptLimit; size = s.kept() {
		var oldest, newest *cell
		var oldestID, oldestN int
		for _, id := range s.order {
			for i, c := range s.outputs[id].cells {
				if oldest == nil && c.final.Len() > c.final.Base() {
					oldest, oldestID, oldestN = c, id, i
				}
				newest = c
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
		s.emit(Dropped{CellOf: CellOf{oldestID, oldestN}, From: oldest.final.Base()})
	}
	// Forget commands that are done, with nothing kept.
	order := s.order[:0]
	for _, id := range s.order {
		o := s.outputs[id]
		empty := true
		for _, c := range o.cells {
			empty = empty && c.final.Len() == c.final.Base()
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
	if from < c.final.Base() || from > to {
		return nil, false
	}
	to = min(to, c.final.Len())
	return c.final.Lines(min(from, to), to), true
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
	q := []byte(query)
	count := func(t []byte) int {
		if fold {
			t = bytes.ToLower(t)
		}
		return bytes.Count(t, q)
	}
	var found []Found
	n := 0
	for _, id := range s.order {
		for i, c := range s.outputs[id].cells {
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
					found = append(found, Found{id, i, k, m})
					if n += m; n >= maxFound {
						return found
					}
				}
			}
		}
	}
	return found
}
