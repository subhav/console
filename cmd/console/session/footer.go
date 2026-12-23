package session

import (
	"github.com/raggedy/console/internal/lines"
	"github.com/raggedy/console/internal/vt"
)

// A footer is the rows a program keeps at the bottom of the screen, as apt
// does for its progress bar: it has the terminal scroll only the rows above
// them (a scroll region), and moves there to draw. Here it's lines of its own,
// after all the command's cells, so what's drawn in it and what's written
// above it don't move each other's cursor.
//
// Once the program gives the rows back, their lines are the last cell's; if it
// ends without, they go.
type footer struct {
	r       *lines.Renderer // nil without one
	top     int             // the screen's row its first is, from 1
	rows    int
	in      bool // the cursor is in it
	saved   bool // the cursor was in it when saved
	changed bool // since sent
}

// lines are the footer's now.
func (f *footer) lines() []lines.Line {
	if f.r == nil {
		return nil
	}
	return f.r.Live()
}

// render renders output that's for the footer: written, or moving, there. It
// reports whether it was.
func (f *footer) render(found vt.Found, p []byte, seq *vt.Sequence) bool {
	if f.r == nil {
		return false
	}
	if found == vt.Seq {
		switch {
		case seq.IsCSI('H') || seq.IsCSI('f'):
			row := seq.Param(0, 1) - f.top
			if f.in = row >= 0; f.in {
				f.r.MoveTo(min(row, f.rows-1), seq.Param(1, 1)-1)
			}
			return f.in
		case seq.SavesCursor():
			f.saved = f.in
			return true
		case seq.RestoresCursor():
			f.in = f.saved
			return true
		}
	}
	if !f.in {
		return false
	}
	// Its last row is the screen's, which doesn't scroll.
	if row, _ := f.r.Cursor(); found == vt.Control && p[len(p)-1] == '\n' && row == f.rows-1 {
		return true
	}
	f.r.Render(found, p, seq)
	f.changed = true
	return true
}

// setRegion has the screen's rows from top to bottom scroll: a footer is the
// rows under them, if there are any, and none above.
func (s *Session) setRegion(id int, o *output, top, bottom int) {
	f := &o.footer
	rows := int(s.rows) - bottom
	if top == 1 && rows > 0 {
		if f.r == nil || f.top != bottom+1 || f.rows != rows {
			*f = footer{r: lines.New(rows), top: bottom + 1, rows: rows, changed: true}
		}
		f.in = false
		return
	}
	if f.r != nil {
		s.cellFor(id, o, "stdout").r.Append(f.r)
		*f = footer{changed: true}
	}
}
