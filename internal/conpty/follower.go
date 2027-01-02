// Package conpty runs programs in a console of Windows', as a terminal does:
// ConPTY, by its newer version, which an app has to bring along (see
// notes/windows-shells.md).
package conpty

//go:generate go run ./fetch

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/raggedy/console/internal/vt"
)

// follower follows the cursor through what a console writes, on the screen of its
// own that it keeps, which begins at the top as its output does.
//
// The console asks where the cursor is before much of what it writes, waits for
// the answer, and goes there, which the follower sees to. It also has the cursor go
// to places on that screen, by row, which there's none of in output that's a
// list of lines. So these are made into movements from where the cursor is, of
// which most are none. A program on the alternate screen has a screen, and its
// places.
//
// What a program does to that screen by the console's old calls, as PowerShell 5.1's
// progress bar and color, the console shows by drawing the rows again, earlier
// commands' too, and going back to where it was. That's left out.
type follower struct {
	cols, rows int
	row, col   int // from 1; col is one more than cols after a full line
	saved      [2]int
	full       bool // on the alternate screen
	goes       bool // the last was to save the cursor: what goes to a place now draws aside
	aside      bool // drawing rows again, until the cursor is back

	sc   vt.Scanner
	held []byte // of a sequence that's not finished
	char []byte // or of a character

	// What was typed, which the console shows as a program reads it, and is to
	// be left out; and how much of it has come, perhaps.
	echo []byte
	seen int
}

// maxHeld bounds how much of a sequence is held until it ends: more than any
// that's ours.
const maxHeld = 16384

// expect has text, as typed to a program that reads a line, left out.
func (f *follower) expect(text string) { f.echo = append(f.echo, text...) }

// forget is for what was typed to a program that has gone.
func (f *follower) forget() { f.echo, f.seen = nil, 0 }

// follow is what the output p is without what's for the terminal alone, and
// what to answer.
func (f *follower) follow(p []byte) (out []byte, answer string) {
	for len(p) > 0 {
		n, found := f.sc.Next(p)
		part := p[:n]
		p = p[n:]
		switch found {
		case vt.Text:
			f.goes = false
			if f.text(part); !f.aside {
				out = f.show(out, part)
			}
		case vt.Control:
			f.held = append(f.held, part[:n-1]...) // if in a sequence, of it
			f.goes = false
			if part[n-1] == '\n' { // the console's own have none
				out = append(out, f.stay()...)
			}
			if f.control(part[n-1]); !f.aside {
				out = f.show(out, part[n-1:])
			}
		case vt.More:
			if f.held = append(f.held, part...); len(f.held) > maxHeld {
				out, f.held = append(out, f.held...), nil
			}
		case vt.Seq:
			f.held = append(f.held, part...)
			instead, a, ok := f.sequence(&f.sc.Seq)
			switch {
			case f.aside:
			case ok:
				out = append(out, instead...)
			default:
				out = append(out, f.held...)
			}
			answer += a
			f.held = f.held[:0]
		}
	}
	return out, answer
}

// stay is to go where what's drawn aside has the cursor, if it's not for going back.
func (f *follower) stay() string {
	if !f.aside {
		return ""
	}
	f.aside = false
	row, col := f.row, f.col
	f.row, f.col = f.saved[0], f.saved[1]
	return f.goTo(row, col)
}

// show adds text to out, but for what's an echo.
func (f *follower) show(out, text []byte) []byte {
	if len(f.echo) == 0 {
		return append(out, text...)
	}
	for i, c := range text {
		if c != f.echo[f.seen] { // it was no echo
			out = append(out, f.echo[:f.seen]...)
			f.seen = 0
		}
		if c != f.echo[f.seen] {
			out = append(out, c)
			continue
		}
		if f.seen++; f.echo[f.seen-1] == '\n' { // a line, all of it
			f.echo, f.seen = f.echo[f.seen:], 0
			if len(f.echo) == 0 {
				return append(out, text[i+1:]...)
			}
		}
	}
	return out
}

func (f *follower) text(p []byte) {
	if len(f.char) > 0 {
		p = append(f.char, p...)
		f.char = nil
	}
	for len(p) > 0 {
		if !utf8.FullRune(p) {
			f.char = bytes.Clone(p)
			return
		}
		ch, size := utf8.DecodeRune(p)
		p = p[size:]
		w := width(ch)
		if f.col+w > f.cols+1 {
			f.col = 1
			f.down(1)
		}
		f.col += w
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

func (f *follower) down(n int) { f.row = min(f.rows, f.row+n) }

func (f *follower) control(c byte) {
	switch c {
	case '\r':
		f.col = 1
	case '\n':
		f.down(1)
		f.col = 1
	case '\b':
		f.col = max(1, min(f.col, f.cols)-1)
	case '\t':
		f.col = min(f.cols, (f.col-1)/8*8+9)
	}
}

// sequence follows a sequence. With ok, what it is for lines of output is instead.
func (f *follower) sequence(seq *vt.Sequence) (instead, answer string, ok bool) {
	n := seq.Param(0, 1)
	if on, is := seq.AltScreen(); is {
		f.aside = false
		if f.full = on; on {
			f.saved = [2]int{f.row, f.col}
		} else {
			f.row, f.col = f.saved[0], f.saved[1]
		}
		return "", "", false
	}
	col := min(f.col, f.cols)
	goes := f.goes && !f.full
	f.goes = seq.SavesCursor()
	switch {
	case seq.IsCSI('n') && string(seq.Params) == "6":
		return "", fmt.Sprintf("\x1b[%d;%dR", f.row, col), true
	case seq.IsCSI('H'), seq.IsCSI('f'):
		f.aside = f.aside || goes
		instead = f.goTo(min(f.rows, n), min(f.cols, seq.Param(1, 1)))
		return instead, "", !f.full
	case seq.IsCSI('d'):
		instead = f.goTo(min(f.rows, n), col)
		return instead, "", !f.full
	case seq.SavesCursor():
		f.saved = [2]int{f.row, f.col}
		return "", "", !f.full
	case seq.RestoresCursor():
		if f.aside {
			f.aside, f.row, f.col = false, f.saved[0], f.saved[1]
			return "", "", true
		}
		instead = f.goTo(max(1, f.saved[0]), max(1, f.saved[1]))
		return instead, "", !f.full
	case seq.IsCSI('A'), seq.IsCSI('F'):
		f.row, f.col = max(1, f.row-n), col
	case seq.IsCSI('B'), seq.IsCSI('E'):
		f.down(n)
		f.col = col
	case seq.IsCSI('C'):
		f.col = min(f.cols, f.col+n)
	case seq.IsCSI('D'):
		f.col = max(1, col-n)
	case seq.IsCSI('G'):
		f.col = min(f.cols, n)
	}
	if seq.IsCSI('E') || seq.IsCSI('F') {
		f.col = 1
	}
	return "", "", false
}

// goTo moves the cursor to a place, and is how to get there from where it was.
func (f *follower) goTo(row, col int) string {
	var b strings.Builder
	switch {
	case row < f.row:
		fmt.Fprintf(&b, "\x1b[%dA", f.row-row)
	case row > f.row:
		fmt.Fprintf(&b, "\x1b[%dB", row-f.row)
	}
	// After a full line, the last column is where the cursor is said to be.
	if col != f.col && !(col == f.cols && f.col > f.cols && row == f.row) {
		fmt.Fprintf(&b, "\x1b[%dG", col)
		f.col = col
	}
	f.row = row
	return b.String()
}

// echoOf is how a console shows a line typed to a program that reads one.
func echoOf(line []byte) []byte {
	return bytes.ReplaceAll(bytes.ReplaceAll(line, []byte("\r"), []byte("\r\n")), []byte("\x1a"), []byte("^Z"))
}
