package session

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/raggedy/console/cmd/console/session/protocol"
	"github.com/raggedy/console/internal/lines"
	"github.com/raggedy/console/internal/shell"
	"github.com/raggedy/console/internal/vt"
)

// A command is one run in the session, with its output; or with id 0, what
// the shell itself wrote between two commands. The client has the same, in
// the same order (Command, in web/src/console/session.js).
//
// Its output is a list of cells: a run of output from one stream, a page
// (after a form feed), or what a program wrote while it read keys and showed
// what was typed itself (interactive). Each cell is lines: final ones,
// numbered from 0, which no longer change, and after them, while it's the
// last cell, a few live ones that can (the last rows, as on a terminal's
// screen), with the cursor. Rows a program keeps at the bottom of the screen
// are apart from the cells (see footer).
//
// A command knows nothing of clients. What they're to be told of it is
// changes, since it was last asked for, or for one that joins, snapshot.
type command struct {
	id      int
	line    string
	dir     string
	started int64                      // ms since the epoch
	ended   int64                      // ms since the epoch, with code
	code    *int                       // once it has ended
	state   map[string]protocol.Update // its last of each of stateTypes

	cells       []*cell
	first       int // the first cell's number: the shell's go on from its last output's
	footer      footer
	alt         bool                   // on the full screen
	interactive bool                   // reading keys, showing what's typed itself
	page        bool                   // a form feed ended the last cell: the next starts a page
	scanners    map[string]*vt.Scanner // by stream; cleared once it's done
	modes       map[string]bool        // the terminal's private modes set, or reset
	paging      bool                   // its paged output is still being read
	cleared     bool                   // it cleared the terminal, scrollback and all

	changed bool // since changes
	job     bool // its state's job did
	told    int  // how many cells changes is done with
}

type cell struct {
	head  protocol.Cell   // what clients are told as it begins
	r     *lines.Renderer // nil once closed
	final *lines.Store    // the renderer's, kept

	// What clients were told, by changes.
	begun bool // head, as it is
	sent  int  // final lines, or skipped
	live  bool // its live lines changed since
}

// stateTypes are the updates that say a command's state, of which the last
// of each is kept, to tell a client that joins.
var stateTypes = []string{"screen", "keys", "job", "mode", "pager"}

func newCommand(id int, line, dir string) *command {
	return &command{id: id, line: line, dir: dir, started: now(),
		state: map[string]protocol.Update{}, scanners: map[string]*vt.Scanner{}, modes: map[string]bool{}}
}

// event follows what the shell says of it, but its output.
func (c *command) event(e shell.Event) {
	switch e := e.(type) {
	case shell.Screen:
		if e.Alternate && !c.alt {
			c.closeCell(false)
		}
		c.alt = e.Alternate
	case shell.Mode:
		c.setInteractive(!e.Canonical && !e.LineEditor && !e.Echo)
	case shell.Exit:
		c.exit(e.Code)
	case shell.Pager:
		// Paged output is read as far as asked, which may go on after the
		// command exits.
		switch e.State {
		case "open":
			c.paging = true
		case "end", "closed":
			c.paging = false
			if c.code != nil {
				c.end()
			}
		}
	}
}

// keep keeps an update of its state, to tell a client that joins.
func (c *command) keep(u protocol.Update) {
	if p, ok := u.(protocol.Pager); ok && (p.State == "found" || p.State == "notfound") {
		return // a search's answer
	}
	c.state[protocol.Type(u)] = u
}

// exit is that it ended, or with code -1, didn't run.
func (c *command) exit(code int) {
	c.code, c.ended = &code, now()
	if !c.paging {
		c.end()
	}
}

// end closes its output, once it's done: none follows.
func (c *command) end() {
	c.closeCell(false)
	clear(c.scanners)
	if c.footer.r != nil {
		c.footer = footer{changed: true}
		c.changed = true
	}
}

// write renders what it wrote, on a terminal of so many rows. On the full
// screen, whose output the client's terminal draws, it only follows the modes
// set. It reports whether that cleared the terminal, scrollback and all.
func (c *command) write(stream, data string, rows int) (cleared bool) {
	sc := c.scanner(stream)
	for p := []byte(data); len(p) > 0; {
		n, found := sc.Next(p)
		if found == vt.Seq {
			c.setModes(&sc.Seq)
		}
		if c.alt {
			// The client's terminal draws it.
		} else if found == vt.Control && p[n-1] == '\f' {
			// A form feed starts a new page, as on a printer: here, a new
			// cell. (A terminal, with no pages, moves down a line.)
			c.page = len(c.cells) > 0
		} else if stream == "stdout" && c.id != 0 && found == vt.Seq && sc.Seq.IsCSI('r') {
			c.setRegion(sc.Seq.Param(0, 1), sc.Seq.Param(1, rows), rows)
			c.changed = true
		} else if stream == "stdout" && c.footer.render(found, p[:n], &sc.Seq) {
			c.changed = true
		} else if found != vt.More {
			c.cellFor(stream, rows).r.Render(found, p[:n], &sc.Seq)
			cleared = cleared || found == vt.Seq && sc.Seq.Kind == vt.CSI && sc.Seq.Final == 'J' && string(sc.Seq.Params) == "3"
		}
		p = p[n:]
	}
	c.cleared = c.cleared || cleared
	return cleared
}

// scanner parses what stream writes: one for each, as each is a stream of
// its own, which may leave a sequence unfinished for its next write, or its
// next cell.
func (c *command) scanner(stream string) *vt.Scanner {
	sc := c.scanners[stream]
	if sc == nil {
		sc = new(vt.Scanner)
		c.scanners[stream] = sc
	}
	return sc
}

// setModes follows seq's changes to the terminal's private modes, but for
// which screen it shows.
func (c *command) setModes(seq *vt.Sequence) {
	if _, ok := seq.AltScreen(); ok {
		return
	}
	modes, on := seq.Modes()
	for _, m := range modes {
		if len(m) <= 4 { // there are no longer ones, to fill it with
			c.modes[m] = on
		}
	}
}

// restoreModes is output that sets the modes the command has set, for a new
// terminal of a client's, as the command won't again: a hidden cursor, say, or
// that it takes the mouse.
func (c *command) restoreModes() protocol.Output {
	var b strings.Builder
	for _, m := range slices.Sorted(maps.Keys(c.modes)) {
		final := "l"
		if c.modes[m] {
			final = "h"
		}
		b.WriteString("\x1b[?" + m + final)
	}
	return protocol.Output{ID: c.id, Stream: "stdout", Data: b.String()}
}

// last is the cell output goes to, if it's open.
func (c *command) last() *cell {
	if len(c.cells) == 0 || c.cells[len(c.cells)-1].r == nil {
		return nil
	}
	return c.cells[len(c.cells)-1]
}

// add adds a cell, which head says all of but its number.
func (c *command) add(head protocol.Cell, r *lines.Renderer) *cell {
	head.CellOf = protocol.CellOf{ID: c.id, Cell: c.first + len(c.cells)}
	n := &cell{head: head, r: r, final: r.Final(), live: true}
	c.cells = append(c.cells, n)
	c.changed = true
	return n
}

// cellFor is the cell output from stream goes in: the last, or a new one.
func (c *command) cellFor(stream string, rows int) *cell {
	if last := c.last(); last != nil && last.head.Stream == stream && !c.page {
		last.live, c.changed = true, true
		return last
	}
	// Input follows the prompt it answers, as a terminal shows it: "Name: "
	// and what was typed after.
	lead := c.closeCell(stream == "stdin")
	if stream == "pager" {
		// Paged output comes through a pipe, not the terminal, so nothing
		// goes back to change a finished line.
		rows = 1
	}
	head := protocol.Cell{Stream: stream, Page: c.page, Interactive: c.interactive && stream == "stdout", Lead: lead}
	c.page = false
	return c.add(head, lines.NewRenderer(rows))
}

// closeCell makes all of its last cell final; with lead, but for a prompt its
// cursor is after, which it returns.
func (c *command) closeCell(lead bool) lines.Line {
	last := c.last()
	if last == nil {
		return nil
	}
	prompt := last.r.Close(lead && last.head.Stream != "stdin" && last.head.Stream != "pager")
	last.r, last.live, c.changed = nil, true, true
	return prompt
}

// setInteractive starts a new cell at the cursor's line, as a program starts
// or stops reading keys and showing what's typed itself. So only what it writes
// meanwhile is a terminal's, from apt's "[Y/n] " on, not what's before or after.
func (c *command) setInteractive(on bool) {
	if on == c.interactive {
		return
	}
	c.interactive = on
	last := c.last()
	if last == nil || last.head.Stream != "stdout" {
		return
	}
	if row, _ := last.r.Cursor(); row == 0 && last.final.Len() == 0 {
		// Nothing before the cursor: the cell is the program's from here.
		if on && !last.head.Interactive {
			last.head.Interactive, last.begun, c.changed = true, false, true
		}
		return
	}
	rest := last.r.Split()
	c.closeCell(false)
	c.add(protocol.Cell{Stream: "stdout", Interactive: on}, rest)
}

// changes is what changed since it was last asked for; flood is if there was
// more than is to be sent at once, or often.
func (c *command) changes() (updates []protocol.Update, flood bool) {
	cells := c.cells[c.told:]
	from := make([]int, len(cells)) // the first line sent of each
	n, size := 0, 0
	for i, cell := range slices.Backward(cells) {
		from[i] = cell.final.Len()
		for ; from[i] > cell.sent && n < maxSend && size < maxSendBytes; from[i]-- {
			n++
			size += len(cell.final.Text(from[i] - 1))
		}
		flood = flood || from[i] > cell.sent
	}
	for i, cell := range cells {
		if cell.live {
			size += cell.liveSize()
		}
		updates = append(updates, cell.changes(from[i])...)
	}
	flood = flood || size > floodBytes || len(cells) > floodCells
	c.told = max(0, len(c.cells)-1) // the last may still change
	if c.footer.changed {
		updates = append(updates, protocol.Footer{ID: c.id, Content: c.footer.lines()})
		c.footer.changed = false
	}
	if c.job {
		updates = append(updates, c.state["job"])
		c.job = false
	}
	c.changed = false
	return updates, flood
}

// changes is what changed, with its final lines from one on.
func (c *cell) changes(from int) (updates []protocol.Update) {
	if !c.begun {
		updates = append(updates, c.head)
		c.begun = true
		c.live = c.r != nil // or it's closed, and has had none to clear
	}
	if total := c.final.Len(); total > c.sent {
		updates = append(updates, c.lines(from))
		c.sent = total
	}
	if c.live {
		updates = append(updates, c.liveLines())
		c.live = false
	}
	return updates
}

// liveSize is about how much text its live lines have.
func (c *cell) liveSize() int {
	n := 0
	for _, l := range c.liveLines().Content {
		for _, sp := range l {
			n += len(sp.Text)
		}
	}
	return n
}

// lines is its final lines from one on.
func (c *cell) lines(from int) protocol.Lines {
	return protocol.Lines{CellOf: c.head.CellOf, From: from, Content: c.final.Lines(from, c.final.Len())}
}

// liveLines is its live lines, none once it's closed.
func (c *cell) liveLines() protocol.Live {
	u := protocol.Live{CellOf: c.head.CellOf}
	if c.r != nil {
		u.Content = c.r.Live()
		u.Cursor[0], u.Cursor[1] = c.r.Cursor()
	}
	return u
}

// dropped says which of its lines are still kept.
func (c *cell) dropped() protocol.Dropped {
	return protocol.Dropped{CellOf: c.head.CellOf, From: c.final.Base()}
}

// snapshot is all a client that joins is to be told: the command, its cells,
// each with its last lines, and its state.
func (c *command) snapshot() []protocol.Update {
	var updates []protocol.Update
	if c.id != 0 {
		updates = append(updates, c.update())
	}
	for _, cell := range c.cells {
		// Of the shell's own, cells with nothing kept are left out.
		if c.id != 0 || cell.r != nil || cell.final.Len() > cell.final.Base() {
			updates = append(updates, cell.snapshot()...)
		}
	}
	if c.footer.r != nil {
		updates = append(updates, protocol.Footer{ID: c.id, Content: c.footer.lines()})
	}
	for _, t := range stateTypes {
		if u, ok := c.state[t]; ok && (c.code == nil || t == "pager") {
			updates = append(updates, u)
			if t == "screen" && c.alt {
				updates = append(updates, c.restoreModes())
			}
		}
	}
	if c.id != 0 && c.cleared {
		updates = append(updates, protocol.Clear{ID: c.id})
	}
	return updates
}

func (c *cell) snapshot() []protocol.Update {
	updates := []protocol.Update{c.head}
	if from := max(c.final.Base(), c.final.Len()-tailLines); from < c.final.Len() {
		updates = append(updates, c.lines(from))
	}
	if c.final.Base() > 0 {
		updates = append(updates, c.dropped())
	}
	if c.r != nil {
		updates = append(updates, c.liveLines())
	}
	return updates
}

// update is the command, but for its output.
func (c *command) update() protocol.Command {
	return protocol.Command{ID: c.id, Command: c.line, Dir: c.dir, Started: c.started, Code: c.code, Ended: c.ended}
}

// activity is what it seems to be doing, by itself: a program that reads keys,
// or lines in an editor of its own, waits for the user more than it works.
func (c *command) activity() protocol.Activity {
	mode, known := c.state["mode"].(protocol.Mode)
	prompt, asks := c.asks()
	switch {
	case asks && !mode.Echo:
		return protocol.Activity{State: "blocked", Kind: "auth", Text: prompt, Since: c.started}
	case asks:
		return protocol.Activity{State: "blocked", Kind: "question", Text: prompt, Since: c.started}
	case c.code == nil && known && (mode.LineEditor || !mode.Canonical):
		return protocol.Activity{State: "idle", Since: c.started}
	case c.code == nil:
		return protocol.Activity{State: "working", Since: c.started}
	case *c.code == 0:
		return protocol.Activity{State: "done", Since: c.ended}
	case *c.code < 0 || *c.code == 130: // it didn't run, or the user stopped it
		return protocol.Activity{State: "idle", Since: c.ended}
	}
	return protocol.Activity{State: "error", Text: fmt.Sprintf("Exit code %d", *c.code), Since: c.ended}
}

// asks reports whether the command seems to ask the user for something, and
// what with: it waits for a line, after a prompt ("Name: ") or with echo off,
// as for a password. (The client's prompting, in web/src/console/session.js, is the
// same.)
func (c *command) asks() (prompt string, asks bool) {
	mode, _ := c.state["mode"].(protocol.Mode)
	if !mode.Waiting || c.code != nil {
		return "", false
	}
	if n := len(c.cells); n > 0 {
		live := c.cells[n-1].liveLines()
		if row := live.Cursor[0]; row == len(live.Content)-1 {
			if text := live.Content[row].Text(); live.Cursor[1] == utf8.RuneCountInString(text) {
				prompt = strings.TrimSpace(text)
			}
		}
	}
	return prompt, prompt != "" || mode.Canonical && !mode.Echo
}
