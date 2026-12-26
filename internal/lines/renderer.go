package lines

import (
	"bytes"
	"slices"
	"unicode/utf8"

	"github.com/raggedy/console/internal/vt"
)

// A Renderer turns a stream of terminal output into lines.
type Renderer struct {
	rows     int
	live     []liveLine // the last lines, which can still change
	row, col int        // the cursor; row indexes live
	at       int        // the screen's row it was last moved to, while it's there; or 0
	style    *Style     // of what's written next
	final    Store      // the lines that became final
	partial  []byte     // a character the last text left unfinished
	styles   map[Style]*Style
}

// NewRenderer is a renderer for a screen of so many rows: that many lines can change.
func NewRenderer(rows int) *Renderer {
	return &Renderer{rows: max(1, rows), live: []liveLine{{}}}
}

// Render renders a piece of output as vt.Scanner.Next found it: p is the
// bytes Next took, and seq the scanner's Seq.
func (r *Renderer) Render(found vt.Found, p []byte, seq *vt.Sequence) {
	switch found {
	case vt.Text:
		r.text(p)
	case vt.Control:
		r.control(p[len(p)-1])
	case vt.Seq:
		r.sequence(seq)
	}
}

// Final is the lines that became final, kept on after it's closed.
func (r *Renderer) Final() *Store { return &r.final }

// Live is the lines that can still change (see liveLines).
func (r *Renderer) Live() []Line {
	live := r.liveLines()
	lines := make([]Line, len(live))
	for i, l := range live {
		lines[i] = l.spans()
	}
	return lines
}

// liveLines is the lines that can still change, but for a last line that's
// empty with the cursor on it (the usual state after a trailing newline).
func (r *Renderer) liveLines() []liveLine {
	if n := len(r.live); n > 0 && len(r.live[n-1]) == 0 && r.row == n-1 {
		return r.live[:n-1]
	}
	return r.live
}

// Cursor is where the cursor is among the live lines: row may be one past
// the last of Live, on the empty line it leaves out.
func (r *Renderer) Cursor() (row, col int) { return r.row, r.col }

// text renders printable text, which may end in the middle of a character
// the next text finishes.
func (r *Renderer) text(p []byte) {
	if len(r.partial) > 0 {
		p = append(r.partial, p...)
		r.partial = nil
	}
	for i := 0; i < len(p); {
		ch, size := rune(p[i]), 1
		if ch >= utf8.RuneSelf {
			if !utf8.FullRune(p[i:]) {
				r.partial = bytes.Clone(p[i:])
				return
			}
			ch, size = utf8.DecodeRune(p[i:])
		}
		r.put(ch)
		i += size
	}
}

// put writes a character at the cursor.
func (r *Renderer) put(ch rune) {
	if r.col == maxCol {
		r.continueLine()
	}
	line := &r.live[r.row]
	for len(*line) <= r.col {
		*line = append(*line, char{' ', nil})
	}
	(*line)[r.col] = char{ch, r.style}
	r.col++
}

// continueLine goes on to the next line, from the end of a full one.
func (r *Renderer) continueLine() {
	// It isn't full if the cursor came from another line, or it was erased.
	if line := r.live[r.row]; len(line) == maxCol {
		last := &line[maxCol-1]
		s := last.style.orPlain()
		s.Continues = true
		last.style = r.intern(s)
	}
	r.down(1)
	r.col = 0
}

// up goes up n lines, but not above the live ones.
func (r *Renderer) up(n int) {
	r.at = 0
	r.row = max(0, r.row-n)
}

// down goes down n lines, adding those there aren't, but no more than a screen
// has, which is as far as a terminal would go.
func (r *Renderer) down(n int) {
	r.at = 0
	for range min(n, r.rows) {
		switch {
		case r.row+1 < len(r.live):
			r.row++
		case len(r.live) < r.rows:
			r.live = append(r.live, nil)
			r.row++
		default:
			// The first line scrolls above the live ones and becomes final;
			// its memory is reused for the new last line.
			first := r.live[0]
			r.final.add(first)
			copy(r.live, r.live[1:])
			r.live[len(r.live)-1] = first[:0]
		}
	}
}

func (r *Renderer) control(c byte) {
	switch c {
	case '\r':
		r.col = 0
	case '\n':
		r.down(1)
		r.col = 0
	case '\v': // down, in the same column
		r.down(1)
	case '\b':
		r.col = max(0, r.col-1)
	case '\t':
		if r.col == maxCol {
			r.continueLine()
		}
		for stop := (r.col/8 + 1) * 8; r.col < stop; {
			r.put(' ')
		}
	}
	// Others are ignored; a form feed starts another cell (package session).
}

func (r *Renderer) sequence(seq *vt.Sequence) {
	switch {
	case seq.IsCSI('m'):
		s := r.style.orPlain()
		s.sgr(seq.Params)
		r.style = r.intern(s)
	case seq.IsCSI(seq.Final): // any other, but private ones
		r.csi(seq)
	case seq.Kind == vt.ESC && len(seq.Intermediates) == 0:
		switch seq.Final {
		case 'D': // index
			r.down(1)
		case 'E': // next line
			r.down(1)
			r.col = 0
		}
	case seq.Kind == vt.OSC && !seq.Truncated:
		// Only hyperlinks: "8;params;URI" to start one and "8;;" to end it.
		if link, ok := bytes.CutPrefix(seq.Data, []byte("8;")); ok {
			_, uri, _ := bytes.Cut(link, []byte(";"))
			s := r.style.orPlain()
			s.Link = string(uri)
			r.style = r.intern(s)
		}
	}
	// Others, such as private modes, are for a terminal.
}

// intern is a pointer to s, shared with other text in the same style, or nil
// if it's plain.
func (r *Renderer) intern(s Style) *Style {
	if s == (Style{}) {
		return nil
	}
	if p := r.styles[s]; p != nil {
		return p
	}
	if r.styles == nil || len(r.styles) > 1000 {
		r.styles = map[Style]*Style{}
	}
	p := new(s) // not &s, which would make every call allocate it
	r.styles[s] = p
	return p
}

// csi moves the cursor, or changes the lines around it.
func (r *Renderer) csi(seq *vt.Sequence) {
	line := &r.live[r.row]
	at := min(r.col, len(*line)) // the cursor, or the line's end before it
	n := seq.Param(0, 1)
	switch seq.Final {
	// The cursor's movements.
	case 'A':
		r.up(n)
	case 'B':
		r.down(n)
	case 'C':
		r.col = min(maxCol-1, r.col+n)
	case 'D':
		r.col = max(0, r.col-n)
	case 'E':
		r.down(n)
		r.col = 0
	case 'F':
		r.up(n)
		r.col = 0
	case 'G':
		r.col = min(maxCol-1, n-1)
	case 'H', 'f':
		// To a place on the screen, which there's none of here: the row it
		// last went to, if it's there still, or else a new line.
		if r.at != n {
			if n >= r.rows && r.row < len(r.live)-1 {
				r.row = len(r.live) - 1 // the screen's last
			} else if r.col > 0 {
				r.down(1)
			}
			r.at = n
		}
		r.col = min(maxCol-1, seq.Param(1, 1)-1)

	// Erasing.
	case 'J':
		if seq.Param(0, 0) == 0 { // all after the cursor
			*line = (*line)[:at]
			r.live = r.live[:r.row+1]
		}
	case 'K':
		switch seq.Param(0, 0) {
		case 0:
			*line = (*line)[:at]
		case 1: // to the cursor
			for i := range min(r.col+1, len(*line)) {
				(*line)[i] = char{' ', nil}
			}
		default:
			*line = (*line)[:0]
		}
	case 'X':
		for i := at; i < min(at+n, len(*line)); i++ {
			(*line)[i] = char{' ', nil}
		}

	// Inserting and deleting, as line editors do partway along a line.
	case '@':
		if n = min(n, maxCol-len(*line)); at < len(*line) && n > 0 {
			*line = slices.Insert(*line, at, slices.Repeat(liveLine{{' ', nil}}, n)...)
		}
	case 'P':
		*line = slices.Delete(*line, at, min(at+n, len(*line)))
	}
	// Anything else is for full-screen programs, or the session's to see to
	// (scroll regions).
}

// MoveTo moves the cursor to a row of the lines that can change, from 0, and
// a column.
func (r *Renderer) MoveTo(row, col int) {
	r.row = 0
	r.down(min(row, r.rows-1))
	r.col = min(maxCol-1, col)
}

// AtPrompt is whether the cursor is at the end of the last line, which isn't
// empty: where a program that asks for something ("Name: ") leaves it.
func (r *Renderer) AtPrompt() bool {
	return r.row == len(r.live)-1 && r.col == len(r.live[r.row]) && r.col > 0
}

// Split moves the cursor's line and those below it to a new renderer, which
// carries on from there. The lines above become final here.
func (r *Renderer) Split() *Renderer {
	rest := NewRenderer(r.rows)
	rest.live = slices.Clone(r.live[r.row:])
	rest.col, rest.style = r.col, r.style
	rest.partial, r.partial = r.partial, nil
	for _, l := range r.live[:r.row] {
		r.final.add(l)
	}
	r.live = []liveLine{{}}
	r.row, r.col = 0, 0
	return rest
}

// Append puts the lines of from that can change after its own, leaving the
// cursor where it is.
func (r *Renderer) Append(from *Renderer) {
	r.live = append(r.live, from.liveLines()...)
	for len(r.live) > r.rows && r.row > 0 {
		r.final.add(r.live[0])
		r.live = r.live[1:]
		r.row--
	}
}

// Close makes all its lines final. With lead, a last line that's a prompt (see
// AtPrompt) isn't one of them: it's returned.
func (r *Renderer) Close(lead bool) Line {
	var prompt Line
	if lead && r.AtPrompt() {
		prompt = r.live[r.row].spans()
		r.live = r.live[:r.row]
	}
	for _, l := range r.liveLines() {
		r.final.add(l)
	}
	r.live = []liveLine{{}}
	r.row, r.col, r.partial = 0, 0, nil
	return prompt
}
