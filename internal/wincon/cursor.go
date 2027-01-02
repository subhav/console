// Package wincon has what each kind of terminal on Windows needs of its console:
// ConPTY's (package conpty) and ours (package conhost).
package wincon

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/raggedy/console/internal/vt"
)

// Cursor is where a console's cursor is, on a screen that begins at the top as its output
// does, and of which nothing else is kept.
type Cursor struct {
	Cols, Rows int
	Row, Col   int    // from 1; Col is one more than Cols after a full line
	Full       bool   // on the alternate screen
	Saved      [2]int // where it was saved

	char []byte // the start of a character
}

// NewCursor is one at the top.
func NewCursor(cols, rows uint16) Cursor {
	return Cursor{Cols: int(cols), Rows: int(rows), Row: 1, Col: 1}
}

// Resize is for the screen's size.
func (c *Cursor) Resize(cols, rows uint16) {
	c.Cols, c.Rows = int(cols), int(rows)
	c.Row, c.Col = min(c.Row, c.Rows), min(c.Col, c.Cols)
}

// Text moves it past text.
func (c *Cursor) Text(p []byte) {
	if len(c.char) > 0 {
		p = append(c.char, p...)
		c.char = nil
	}
	for len(p) > 0 {
		if !utf8.FullRune(p) {
			c.char = bytes.Clone(p)
			return
		}
		ch, size := utf8.DecodeRune(p)
		p = p[size:]
		w := width(ch)
		if c.Col+w > c.Cols+1 {
			c.Col = 1
			c.down(1)
		}
		c.Col += w
	}
}

// width is how many columns a character takes, roughly as the console has it.
func width(ch rune) int {
	switch {
	case ch < 0x300:
		return 1
	case unicode.In(ch, unicode.Mn, unicode.Me, unicode.Cf):
		return 0
	case ch >= 0x1100 && ch <= 0x115f, ch >= 0x2e80 && ch <= 0xa4cf, ch >= 0xac00 && ch <= 0xd7a3, // East Asia's
		ch >= 0xf900 && ch <= 0xfaff, ch >= 0xfe30 && ch <= 0xfe6f, ch >= 0xff00 && ch <= 0xff60, ch >= 0xffe0 && ch <= 0xffe6,
		ch >= 0x1f300 && ch <= 0x1faff, ch >= 0x20000 && ch <= 0x3fffd:
		return 2
	}
	return 1
}

func (c *Cursor) down(n int) { c.Row = min(c.Rows, c.Row+n) }

// Shown is its column, where it's said to be: after a full line, that's the last.
func (c *Cursor) Shown() int { return min(c.Col, c.Cols) }

// Control moves it as a control character does.
func (c *Cursor) Control(b byte) {
	switch b {
	case '\r':
		c.Col = 1
	case '\n':
		c.down(1)
		c.Col = 1
	case '\b':
		c.Col = max(1, c.Shown()-1)
	case '\t':
		c.Col = min(c.Cols, (c.Col-1)/8*8+9)
	}
}

// Sequence moves it as a sequence does. It reports whether that was to a place on the
// screen, which output that's a list of lines has none of, or to save one.
func (c *Cursor) Sequence(seq *vt.Sequence) (place bool) {
	if on, is := seq.AltScreen(); is {
		if c.Full = on; on {
			c.Saved = [2]int{c.Row, c.Col}
		} else {
			c.Row, c.Col = c.Saved[0], c.Saved[1]
		}
		return false
	}
	n, col := seq.Param(0, 1), c.Shown()
	switch {
	case seq.IsCSI('H'), seq.IsCSI('f'):
		c.Place(n, seq.Param(1, 1))
		return true
	case seq.IsCSI('d'):
		c.Place(n, col)
		return true
	case seq.SavesCursor():
		c.Saved = [2]int{c.Row, c.Col}
		return true
	case seq.RestoresCursor():
		c.Place(c.Saved[0], c.Saved[1])
		return true
	case seq.IsCSI('A'):
		c.Row, c.Col = max(1, c.Row-n), col
	case seq.IsCSI('B'):
		c.down(n)
		c.Col = col
	case seq.IsCSI('C'):
		c.Col = min(c.Cols, c.Col+n)
	case seq.IsCSI('D'):
		c.Col = max(1, col-n)
	case seq.IsCSI('E'):
		c.down(n)
		c.Col = 1
	case seq.IsCSI('F'):
		c.Row, c.Col = max(1, c.Row-n), 1
	case seq.IsCSI('G'):
		c.Col = min(c.Cols, n)
	}
	return false
}

// Place moves it to a place on the screen. After a full line, to go to the last column
// is to stay.
func (c *Cursor) Place(row, col int) {
	row = max(1, min(c.Rows, row))
	if !(row == c.Row && col == c.Cols && c.Col > c.Cols) {
		c.Col = max(1, col)
	}
	c.Row = row
}

// To is how to get from where it is to where another is, by lines and columns.
func (c *Cursor) To(there *Cursor) string {
	var b strings.Builder
	switch {
	case there.Row < c.Row:
		fmt.Fprintf(&b, "\x1b[%dA", c.Row-there.Row)
	case there.Row > c.Row:
		fmt.Fprintf(&b, "\x1b[%dB", there.Row-c.Row)
	}
	if there.Col != c.Col {
		fmt.Fprintf(&b, "\x1b[%dG", there.Col)
	}
	return b.String()
}
