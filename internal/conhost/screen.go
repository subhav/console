// Package conhost runs programs in a console of Windows', which it serves itself: it has
// the part that conhost.exe has for a window, and for ConPTY. What they ask of the
// console's driver comes here, so who writes, and who waits to read, is known. See
// notes/windows-shells.md.
//
// It has less than a conhost: where the cursor is, but not what's on the screen.
package conhost

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/raggedy/console/internal/vt"
	"github.com/raggedy/console/internal/wincon"
)

// screen makes what programs do to a screen into output as a terminal has it. The
// console's calls have a place on that by row and column, from 0.
type screen struct {
	wincon.Cursor
	wincon.Echo
	out []byte // that's not been read

	sc         vt.Scanner
	returned   bool // the last was a carriage return
	attributes uint16
	shown      uint16 // the attributes that out has
}

// plain are the attributes of text, at first.
const plain = 7

func newScreen(cols, rows uint16) screen {
	return screen{Cursor: wincon.NewCursor(cols, rows), attributes: plain, shown: plain}
}

// write writes text. With lines, a line feed begins a line, as it does unless a program
// has it otherwise.
func (s *screen) write(text []byte, lines bool) {
	if s.attributes != s.shown {
		s.shown = s.attributes
		s.out = append(s.out, style(s.shown)...)
	}
	for len(text) > 0 {
		n, found := s.sc.Next(text)
		part := text[:n]
		text = text[n:]
		switch found {
		case vt.Text:
			s.Text(part)
			s.out = s.Show(s.out, part)
		case vt.Control:
			last := part[n-1:]
			s.out = append(s.out, part[:n-1]...) // if in a sequence, of it
			col := s.Col
			s.Control(last[0])
			if last[0] == '\n' && !lines {
				s.Col = col
			} else if last[0] == '\n' && !s.returned {
				last = []byte("\r\n")
			}
			s.out = s.Show(s.out, last)
		case vt.Seq:
			s.Sequence(&s.sc.Seq)
			s.out = append(s.out, part...)
		default:
			s.out = append(s.out, part...)
		}
		s.returned = part[n-1] == '\r'
	}
}

// style is a console's attributes as a sequence: four bits each for the color of text
// and what's behind it, which are blue, green, red, and bright.
func style(attributes uint16) string {
	var codes []string
	for _, c := range []struct{ color, usual, code int }{
		{int(attributes) & 15, plain, 30}, {int(attributes) >> 4 & 15, 0, 40},
	} {
		if c.color == c.usual {
			continue
		}
		code := c.code + c.color>>2&1 + c.color&2 + c.color&1<<2
		if c.color&8 != 0 {
			code += 60
		}
		codes = append(codes, strconv.Itoa(code))
	}
	return "\x1b[" + strings.Join(append([]string{"0"}, codes...), ";") + "m"
}

// place moves the cursor.
func (s *screen) place(x, y int) {
	before := s.Cursor
	s.Place(min(y, s.Rows-1)+1, min(x, s.Cols-1)+1)
	if s.Full { // it has places
		s.out = fmt.Appendf(s.out, "\x1b[%d;%dH", s.Row, s.Col)
		return
	}
	s.out = append(s.out, before.To(&s.Cursor)...)
}

// draw puts text somewhere, and the cursor back. Only within a row: a program that draws
// more than that has output that's no list of lines.
func (s *screen) draw(x, y int, text string) {
	back := s.Cursor
	if y < 0 || y >= s.Rows || x < 0 || x+len([]rune(text)) > s.Cols {
		return
	}
	s.place(x, y)
	s.write([]byte(text), true)
	s.place(back.Shown()-1, back.Row-1)
}

// fill has n places from one on be a character.
func (s *screen) fill(x, y, n int, c rune) {
	switch {
	case c == ' ' && x == 0 && y == 0 && n >= s.Cols*s.Rows:
		s.clear()
	case c == ' ' && x+n >= s.Cols: // what's left of a line, or of them all
		back := s.Cursor
		erase := "\x1b[K"
		if x+n > s.Cols {
			erase = "\x1b[J"
		}
		s.place(x, y)
		s.out = append(s.out, erase...)
		s.place(back.Shown()-1, back.Row-1)
	default:
		s.draw(x, y, strings.Repeat(string(c), min(n, s.Cols)))
	}
}

// clear is as a Unix's clear does it.
func (s *screen) clear() {
	s.out = append(s.out, "\x1b[H\x1b[2J\x1b[3J"...)
	s.Row, s.Col = 1, 1
}

// title is the window's.
func (s *screen) title(text string) {
	s.out = append(s.out, "\x1b]0;"+strings.Map(func(c rune) rune {
		if c < ' ' {
			return -1
		}
		return c
	}, text)+"\a"...)
}

// another has the screen be one without lines before it, or again the first.
func (s *screen) another(on bool) {
	if on != s.Full {
		s.write([]byte(map[bool]string{true: "\x1b[?1049h", false: "\x1b[?1049l"}[on]), true)
	}
}
