// Package lines renders terminal output into styled lines, incrementally,
// from its pieces as package vt parses them: text, control characters and
// escape sequences.
//
// Like a terminal, only the last rows lines can change: the cursor can't move
// above them. Lines that scroll past that are final.
//
// It deliberately supports only what line-oriented programs use:
//   - SGR colors and styles (16, 256 and 24-bit colors)
//   - carriage return, backspace and tabs (progress bars, spinners)
//   - cursor up/down/left/right/column within the live lines
//   - erase in line, erase below
//   - insert, delete and erase characters
//   - a move to a place on the screen, only as one on a new line
//   - hyperlinks (OSC 8)
//
// Other sequences, including other OSCs (window titles and such), are dropped
// rather than shown. What the session takes first never gets here: form feeds,
// rows kept at the bottom of the screen, and programs on the full screen, which
// a terminal emulator draws instead (the client's).
package lines

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/raggedy/console/internal/vt"
)

// Style is how text is shown. A color is one of the 256 by number ("1"), or
// "#rrggbb"; "" is the default.
type Style struct {
	Fg        string `json:"fg,omitempty"`
	Bg        string `json:"bg,omitempty"`
	Bold      bool   `json:"bold,omitempty"`
	Dim       bool   `json:"dim,omitempty"`
	Italic    bool   `json:"italic,omitempty"`
	Underline bool   `json:"underline,omitempty"`
	Inverse   bool   `json:"inverse,omitempty"`
	Strike    bool   `json:"strike,omitempty"`
	Link      string `json:"link,omitempty"` // a hyperlink's URI (OSC 8)
	// Not a style: of a line's last character, that the line is longer than
	// maxCol, and goes on in the next.
	Continues bool `json:"continues,omitempty"`
}

// Span is text in one style; Style is nil for plain text.
type Span struct {
	Text  string `json:"text"`
	Style *Style `json:"style,omitempty"`
}

// Line is a line of text, as spans.
type Line []Span

// Text is the line's text, without its styles.
func (l Line) Text() string {
	var b strings.Builder
	for _, s := range l {
		b.WriteString(s.Text)
	}
	return b.String()
}

// maxCol is how many columns a line can have. A longer one is broken there,
// as a terminal breaks it at its own width, so that a program that writes
// megabytes with no newline has what's done with a line done to little at a
// time. (And a sequence can't make a line of a billion spaces.)
const maxCol = 1 << 12

// cells is a line that can still change: a character and a style per column.
type cells struct {
	chars  []rune
	styles []*Style
}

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

func (l *cells) truncate(at int) {
	if len(l.chars) > at {
		l.chars = l.chars[:at]
		l.styles = l.styles[:at]
	}
}

// insert puts n blanks at column at, moving what's from there on right, but
// none past maxCol.
func (l *cells) insert(at, n int) {
	n = min(n, maxCol-len(l.chars))
	if at < len(l.chars) && n > 0 {
		l.chars = slices.Insert(l.chars, at, slices.Repeat([]rune{' '}, n)...)
		l.styles = slices.Insert(l.styles, at, make([]*Style, n)...)
	}
}

// remove takes out n characters at column at, moving what's after them left.
func (l *cells) remove(at, n int) {
	if at < len(l.chars) {
		end := min(at+n, len(l.chars))
		l.chars = slices.Delete(l.chars, at, end)
		l.styles = slices.Delete(l.styles, at, end)
	}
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

func (l cells) spans() Line {
	out := Line{} // not nil: an empty line is [] in JSON
	start := 0
	for k := 1; k <= len(l.chars); k++ {
		if k == len(l.chars) || !sameStyle(l.styles[k], l.styles[start]) {
			out = append(out, Span{string(l.chars[start:k]), l.styles[start]})
			start = k
		}
	}
	return out
}

func sameStyle(a, b *Style) bool {
	return a == b || a != nil && b != nil && *a == *b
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

func (r *Renderer) styleCopy() Style {
	if r.style == nil {
		return Style{}
	}
	return *r.style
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
	p := new(Style) // not &s, which would make every call allocate it
	*p = s
	r.styles[s] = p
	return p
}

// sgr applies Select Graphic Rendition parameters to the style.
func (r *Renderer) sgr(params []byte) *Style {
	s := r.styleCopy()
	for {
		// One with parts of its own, as 4:3 (a curly underline) and
		// 38:2::255:0:0, is apart from those before and after it.
		colon := bytes.IndexByte(params, ':')
		if colon < 0 {
			break
		}
		start := bytes.LastIndexByte(params[:colon], ';') + 1
		end := len(params)
		if n := bytes.IndexByte(params[colon:], ';'); n >= 0 {
			end = colon + n
		}
		if start > 0 {
			s.set(r.params(params[:start-1]))
		}
		s.setParts(r.params(params[start:end]))
		if end == len(params) {
			return r.intern(s)
		}
		params = params[end+1:]
	}
	if len(params) == 0 {
		params = []byte("0")
	}
	s.set(r.params(params))
	return r.intern(s)
}

// setParts applies one parameter given in parts.
func (s *Style) setParts(parts []int) {
	switch parts[0] {
	case 4:
		s.Underline = parts[1] != 0
	case 38, 48:
		if parts[1] == 2 && len(parts) > 5 {
			parts = slices.Delete(parts, 2, 3) // the color space
		}
		s.set(parts)
	}
}

// set applies parameters.
func (s *Style) set(params []int) {
	at := func(i int) int {
		if i < len(params) {
			return params[i]
		}
		return 0
	}
	for i := 0; i < len(params); i++ {
		switch p := params[i]; {
		case p == 0:
			*s = Style{Link: s.Link} // a link isn't a style
		case p == 1:
			s.Bold = true
		case p == 2:
			s.Dim = true
		case p == 3:
			s.Italic = true
		case p == 4 || p == 21: // 21 is double
			s.Underline = true
		case p == 7:
			s.Inverse = true
		case p == 9:
			s.Strike = true
		case p == 22:
			s.Bold, s.Dim = false, false
		case p == 23:
			s.Italic = false
		case p == 24:
			s.Underline = false
		case p == 27:
			s.Inverse = false
		case p == 29:
			s.Strike = false
		case p >= 30 && p <= 37:
			s.Fg = strconv.Itoa(p - 30)
		case p >= 90 && p <= 97:
			s.Fg = strconv.Itoa(p - 90 + 8)
		case p == 39:
			s.Fg = ""
		case p >= 40 && p <= 47:
			s.Bg = strconv.Itoa(p - 40)
		case p >= 100 && p <= 107:
			s.Bg = strconv.Itoa(p - 100 + 8)
		case p == 49:
			s.Bg = ""
		case p == 38 || p == 48 || p == 58: // 58 is the underline's, which isn't shown
			color := ""
			switch at(i + 1) {
			case 5:
				color = strconv.Itoa(min(255, at(i+2)))
				i += 2
			case 2:
				color = fmt.Sprintf("#%02x%02x%02x", min(255, at(i+2)), min(255, at(i+3)), min(255, at(i+4)))
				i += 4
			}
			if color != "" && p == 38 {
				s.Fg = color
			} else if color != "" && p == 48 {
				s.Bg = color
			}
		}
	}
}
