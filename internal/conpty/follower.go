// Package conpty runs programs in a console of Windows', as a terminal does:
// ConPTY, by its newer version, which an app has to bring along (see
// notes/windows-shells.md).
package conpty

//go:generate go run ./fetch

import (
	"fmt"

	"github.com/raggedy/console/internal/vt"
	"github.com/raggedy/console/internal/wincon"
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
	wincon.Cursor
	wincon.Echo
	goes  bool // the last was to save the cursor: what goes to a place now draws aside
	aside bool // drawing rows again, until the cursor is back

	sc   vt.Scanner
	held []byte // of a sequence that's not finished
	char []byte // or of a character
}

// maxHeld bounds how much of a sequence is held until it ends: more than any
// that's ours.
const maxHeld = 16384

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
			if f.Text(part); !f.aside {
				out = f.Show(out, part)
			}
		case vt.Control:
			f.held = append(f.held, part[:n-1]...) // if in a sequence, of it
			f.goes = false
			if part[n-1] == '\n' { // the console's own have none
				out = append(out, f.stay()...)
			}
			if f.Control(part[n-1]); !f.aside {
				out = f.Show(out, part[n-1:])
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
	back := f.Cursor
	back.Row, back.Col = f.Saved[0], f.Saved[1]
	return back.To(&f.Cursor)
}

// sequence follows a sequence. With ok, what it is for lines of output is instead.
func (f *follower) sequence(seq *vt.Sequence) (instead, answer string, ok bool) {
	if seq.IsCSI('n') && string(seq.Params) == "6" {
		f.goes = false
		return "", fmt.Sprintf("\x1b[%d;%dR", f.Row, f.Shown()), true
	}
	goes := f.goes && !f.Full
	f.goes = seq.SavesCursor()
	before := f.Cursor
	place := f.Sequence(seq)
	_, screen := seq.AltScreen()
	switch {
	case screen:
		f.aside = false
	case f.aside && seq.RestoresCursor():
		f.aside = false
		return "", "", true
	case seq.IsCSI('H'), seq.IsCSI('f'):
		f.aside = f.aside || goes
	}
	return before.To(&f.Cursor), "", place && !f.Full
}
