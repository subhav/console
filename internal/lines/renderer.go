package lines

import (
	"bytes"
	"unicode/utf8"

	"github.com/raggedy/console/internal/vt"
)

// A Renderer turns a stream of terminal output into lines.
type Renderer struct {
	rows     int
	live     []cells // the last lines, which can still change
	row, col int     // the cursor; row indexes live
	at       int     // the screen's row it was last moved to, while it's there; or 0
	style    *Style
	final    Store  // the lines that became final
	partial  []byte // a character the last text left unfinished
	styles   map[Style]*Style
	nums     []int // for parsing
}

// New is a renderer whose last rows lines can change.
func New(rows int) *Renderer {
	return &Renderer{rows: max(1, rows), live: []cells{{}}}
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
	case seq.Kind == vt.CSI && seq.Private == 0 && len(seq.Intermediates) == 0:
		r.csi(seq.Params, seq.Final)
	case seq.Kind == vt.ESC && len(seq.Intermediates) == 0:
		switch seq.Final {
		case 'D': // index
			r.down(1)
		case 'E': // next line
			r.down(1)
			r.col = 0
		}
	case seq.Kind == vt.OSC && !seq.Truncated:
		r.osc(seq.Data)
	}
	// Others, such as private modes, are for a terminal.
}

// osc handles operating system commands: only hyperlinks, "8;params;URI" to
// start one and "8;;" to end it.
func (r *Renderer) osc(body []byte) {
	rest, ok := bytes.CutPrefix(body, []byte("8;"))
	if !ok {
		return
	}
	_, uri, _ := bytes.Cut(rest, []byte(";"))
	s := r.styleCopy()
	s.Link = string(uri)
	r.style = r.intern(s)
}

func (r *Renderer) csi(params []byte, final byte) {
	nums := r.params(params)
	first := 0
	if len(nums) > 0 {
		first = nums[0]
	}
	n := max(1, first)
	switch final {
	case 'm':
		r.style = r.sgr(params)
	case 'A':
		r.row = max(0, r.row-n)
		r.at = 0
	case 'B':
		r.down(n)
	case 'C':
		r.col = min(maxCol-1, r.col+n)
	case 'D':
		r.col = max(0, r.col-n)
	case 'G':
		r.col = min(maxCol-1, n-1)
	case 'E':
		r.down(n)
		r.col = 0
	case 'F':
		r.row = max(0, r.row-n)
		r.col = 0
		r.at = 0
	case 'H', 'f':
		// To a place on the screen, which there's none of here: the row it
		// last went to, if it's there still, or else a new line.
		col := 1
		if len(nums) > 1 {
			col = max(1, nums[1])
		}
		if r.at != n {
			if n >= r.rows && r.row < len(r.live)-1 {
				r.row = len(r.live) - 1 // the screen's last
			} else if r.col > 0 {
				r.down(1)
			}
			r.at = n
		}
		r.col = min(maxCol-1, col-1)
	case 'K':
		line := &r.live[r.row]
		switch first {
		case 0:
			line.truncate(r.col)
		case 1:
			for k := 0; k <= r.col && k < len(line.chars); k++ {
				line.chars[k] = ' '
			}
		default:
			line.truncate(0)
		}
	case '@': // as line editors type and delete partway along a line
		r.live[r.row].insert(r.col, n)
	case 'P':
		r.live[r.row].remove(r.col, n)
	case 'X':
		line := &r.live[r.row]
		for k := r.col; k-r.col < n && k < len(line.chars); k++ {
			line.chars[k], line.styles[k] = ' ', nil
		}
	case 'J':
		if first == 0 {
			r.live[r.row].truncate(r.col)
			r.live = r.live[:r.row+1]
		}
	}
	// Anything else is for full-screen programs, or the session's to see to
	// (scroll regions).
}

// params are a CSI sequence's numbers, separated by ;, or within one of sgr's,
// by :. Empty or not a number is 0.
func (r *Renderer) params(b []byte) []int {
	nums := r.nums[:0]
	if len(b) == 0 {
		return nums
	}
	n := 0
	for _, c := range b {
		switch {
		case c == ';' || c == ':':
			nums = append(nums, n)
			n = 0
		case c >= '0' && c <= '9':
			n = min(n*10+int(c-'0'), 1<<30)
		}
	}
	r.nums = append(nums, n)
	return r.nums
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
			r.live = append(r.live, cells{})
			r.row++
		default:
			// The first line scrolls above the live ones and becomes final;
			// its cells are reused for the new last line.
			first := r.live[0]
			r.final.add(first)
			copy(r.live, r.live[1:])
			first.truncate(0)
			r.live[len(r.live)-1] = first
		}
	}
}

func (r *Renderer) put(ch rune) {
	if r.col == maxCol {
		r.continueLine()
	}
	line := &r.live[r.row]
	for len(line.chars) < r.col {
		line.chars = append(line.chars, ' ')
		line.styles = append(line.styles, nil)
	}
	if r.col < len(line.chars) {
		line.chars[r.col] = ch
		line.styles[r.col] = r.style
	} else {
		line.chars = append(line.chars, ch)
		line.styles = append(line.styles, r.style)
	}
	r.col++
}

// continueLine goes on to the next line, from the end of a full one.
func (r *Renderer) continueLine() {
	// It isn't full if the cursor came from another line, or it was erased.
	if styles := r.live[r.row].styles; len(styles) == maxCol {
		s := Style{}
		if last := styles[maxCol-1]; last != nil {
			s = *last
		}
		s.Continues = true
		styles[maxCol-1] = r.intern(s)
	}
	r.down(1)
	r.col = 0
}

// Split splits off the cursor's line and those below it into a new
// renderer, which carries on from there; the lines above become final here.
func (r *Renderer) Split() *Renderer {
	rest := New(r.rows)
	rest.live = append([]cells(nil), r.live[r.row:]...)
	rest.col, rest.style = r.col, r.style
	rest.partial, r.partial = r.partial, nil
	for _, l := range r.live[:r.row] {
		r.final.add(l)
	}
	r.live = []cells{{}}
	r.row, r.col = 0, 0
	return rest
}

// Final is the lines that became final, kept on after it's closed.
func (r *Renderer) Final() *Store { return &r.final }

// Live is the lines that can still change (see liveCells).
func (r *Renderer) Live() []Line {
	live := r.liveCells()
	lines := make([]Line, len(live))
	for i, l := range live {
		lines[i] = l.spans()
	}
	return lines
}

// liveCells is the lines that can still change, but for a last line that's
// empty with the cursor on it (the usual state after a trailing newline).
func (r *Renderer) liveCells() []cells {
	if n := len(r.live); n > 0 && len(r.live[n-1].chars) == 0 && r.row == n-1 {
		return r.live[:n-1]
	}
	return r.live
}

// AtPrompt is whether the cursor is at the end of the last line, which isn't
// empty: where a program that asks for something ("Name: ") leaves it.
func (r *Renderer) AtPrompt() bool {
	line := r.live[r.row]
	return r.row == len(r.live)-1 && r.col == len(line.chars) && r.col > 0
}

// MoveTo moves the cursor to a row of the lines that can change, from 0, and
// a column.
func (r *Renderer) MoveTo(row, col int) {
	r.row = 0
	r.down(min(row, r.rows-1))
	r.col = min(maxCol-1, col)
}

// Append puts the lines of from that can change after its own, leaving the
// cursor where it is.
func (r *Renderer) Append(from *Renderer) {
	r.live = append(r.live, from.liveCells()...)
	for len(r.live) > r.rows && r.row > 0 {
		r.final.add(r.live[0])
		r.live = r.live[1:]
		r.row--
	}
}

// Close makes all its lines final; with lead, but for the line the cursor
// is after if AtPrompt, which it returns instead.
func (r *Renderer) Close(lead bool) Line {
	var prompt Line
	if lead && r.AtPrompt() {
		prompt = r.live[r.row].spans()
		r.live = r.live[:r.row]
	}
	for _, l := range r.liveCells() {
		r.final.add(l)
	}
	r.live = []cells{{}}
	r.row, r.col, r.partial = 0, 0, nil
	return prompt
}

// Cursor is where the cursor is among the live lines: row may be one past
// the last of Live, on the empty line it leaves out.
func (r *Renderer) Cursor() (row, col int) { return r.row, r.col }
