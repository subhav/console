// Package lines renders terminal output, text with escape sequences, into
// styled lines, incrementally.
//
// Like a terminal, only the last rows lines can change: the cursor can't move
// above them. Lines that scroll past that are final.
//
// It deliberately supports only what line-oriented programs use:
//   - SGR colors and styles (16, 256 and 24-bit colors)
//   - carriage return and backspace (progress bars, spinners)
//   - cursor up/down/left/right/column within the live lines
//   - erase in line, erase below
//   - hyperlinks (OSC 8)
//
// Other sequences, including other OSCs (window titles and such), are dropped
// rather than shown. A program on the full screen is drawn by a terminal
// emulator instead (the client's).
package lines

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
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

// maxCol bounds how far right the cursor can go, so a sequence can't make a
// line of a billion spaces.
const maxCol = 1 << 16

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
	style    *Style
	final    Store  // the lines that became final
	pending  []byte // an escape sequence or character the last write left unfinished
	styles   map[Style]*Style
	nums     []int // for parsing
}

// New is a renderer whose last rows lines can change.
func New(rows int) *Renderer {
	return &Renderer{rows: max(1, rows), live: []cells{{}}}
}

// Rows is how many lines at the end can change.
func (r *Renderer) Rows() int { return r.rows }

// Write renders more output.
func (r *Renderer) Write(p []byte) {
	if len(r.pending) > 0 {
		p = append(r.pending, p...)
		r.pending = nil
	}
	for i := 0; i < len(p); i++ {
		switch c := p[i]; {
		case c == 0x1b:
			end := r.escape(p, i)
			if end < 0 {
				r.pending = bytes.Clone(p[i:])
				return
			}
			i = end
		case c == '\r':
			r.col = 0
		case c == '\n':
			r.down(1)
			r.col = 0
		case c == '\b':
			r.col = max(0, r.col-1)
		case c == '\t':
			for stop := (r.col/8 + 1) * 8; r.col < stop; {
				r.put(' ')
			}
		case c < 0x20 || c == 0x7f:
			// other control characters: ignored
		case c < utf8.RuneSelf:
			r.put(rune(c))
		default:
			if !utf8.FullRune(p[i:]) {
				r.pending = bytes.Clone(p[i:])
				return
			}
			ch, size := utf8.DecodeRune(p[i:])
			r.put(ch)
			i += size - 1
		}
	}
}

// escape handles the escape sequence at p[i], returning the index of its
// last byte, or -1 if it's unfinished.
func (r *Renderer) escape(p []byte, i int) int {
	if i+1 >= len(p) {
		return -1
	}
	switch next := p[i+1]; next {
	case '[':
		for j := i + 2; j < len(p); j++ {
			if p[j] >= 0x40 && p[j] <= 0x7e {
				r.csi(p[i+2:j], p[j])
				return j
			}
		}
		return -1
	case ']', 'P', 'X', '^', '_':
		// Strings run to BEL or ST (ESC \).
		for j := i + 2; j < len(p); j++ {
			end := -1
			if p[j] == 0x07 {
				end = j
			} else if p[j] == 0x1b {
				if j+1 >= len(p) {
					return -1
				}
				if p[j+1] != '\\' {
					return j - 1 // ESC without \ starts a new sequence
				}
				end = j + 1
			}
			if end < 0 {
				continue
			}
			if next == ']' {
				r.osc(string(p[i+2 : j]))
			}
			return end
		}
		return -1
	}
	// ESC with intermediates, then a final character.
	j := i + 1
	for j < len(p) && p[j] >= 0x20 && p[j] <= 0x2f {
		j++
	}
	if j >= len(p) || !utf8.FullRune(p[j:]) {
		return -1
	}
	_, size := utf8.DecodeRune(p[j:])
	return j + size - 1
}

// osc handles operating system commands: only hyperlinks, "8;params;URI" to
// start one and "8;;" to end it.
func (r *Renderer) osc(body string) {
	rest, ok := strings.CutPrefix(body, "8;")
	if !ok {
		return
	}
	_, uri, _ := strings.Cut(rest, ";")
	s := r.styleCopy()
	s.Link = uri
	r.style = r.intern(s)
}

func (r *Renderer) csi(body []byte, final byte) {
	if len(body) > 0 && body[0] >= '<' && body[0] <= '?' {
		return // private modes
	}
	nums := r.params(body)
	first := 0
	if len(nums) > 0 {
		first = nums[0]
	}
	n := max(1, first)
	switch final {
	case 'm':
		r.style = r.sgr(nums)
	case 'A':
		r.row = max(0, r.row-n)
	case 'B':
		r.down(n)
	case 'C':
		r.col = min(maxCol, r.col+n)
	case 'D':
		r.col = max(0, r.col-n)
	case 'G':
		r.col = min(maxCol, n-1)
	case 'E':
		r.down(n)
		r.col = 0
	case 'F':
		r.row = max(0, r.row-n)
		r.col = 0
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
	case 'J':
		if first == 0 {
			r.live[r.row].truncate(r.col)
			r.live = r.live[:r.row+1]
		}
	}
	// Anything else (absolute positioning, scroll regions...) is for
	// full-screen programs.
}

// params are a CSI sequence's numbers, separated by ; or :. Empty or not a
// number is 0.
func (r *Renderer) params(body []byte) []int {
	nums := r.nums[:0]
	if len(body) == 0 {
		return nums
	}
	n := 0
	for _, c := range body {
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

func (r *Renderer) down(n int) {
	for range min(n, maxCol) {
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
	rest.col, rest.style, rest.pending = r.col, r.style, r.pending
	for _, l := range r.live[:r.row] {
		r.final.add(l)
	}
	r.live = []cells{{}}
	r.row, r.col, r.pending = 0, 0, nil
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
	r.row, r.col, r.pending = 0, 0, nil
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
func (r *Renderer) sgr(params []int) *Style {
	s := r.styleCopy()
	if len(params) == 0 {
		params = []int{0}
	}
	at := func(i int) int {
		if i < len(params) {
			return params[i]
		}
		return 0
	}
	for i := 0; i < len(params); i++ {
		switch p := params[i]; {
		case p == 0:
			s = Style{Link: s.Link} // a link isn't a style
		case p == 1:
			s.Bold = true
		case p == 2:
			s.Dim = true
		case p == 3:
			s.Italic = true
		case p == 4:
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
		case p == 38 || p == 48:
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
			} else if color != "" {
				s.Bg = color
			}
		}
	}
	return r.intern(s)
}
