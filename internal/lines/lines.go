// Package lines renders terminal output into styled lines, incrementally,
// from its pieces as package vt parses them: text, control characters and
// escape sequences.
//
// As on a terminal, whose cursor can't leave its screen, only the last lines can
// change, as many as it has rows. Those before them are final.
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

import "strings"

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

// maxCol is how many columns a line can have. A longer one goes on in the next
// line, as at the edge of a terminal. Else a program that writes megabytes with
// no newline would have all of them rendered, and sent, at each change; and a
// sequence could make a line of a billion spaces.
const maxCol = 1 << 12

// liveLine is a line that can still change: a character per column.
type liveLine []char

type char struct {
	ch    rune
	style *Style // nil for plain
}

// endsSpan is whether the character after i, if any, is in another style.
func (l liveLine) endsSpan(i int) bool {
	return i+1 == len(l) || !sameStyle(l[i].style, l[i+1].style)
}

func sameStyle(a, b *Style) bool {
	return a == b || a != nil && b != nil && *a == *b
}

func (l liveLine) spans() Line {
	line := Line{} // not nil: an empty line is [] in JSON
	var text strings.Builder
	for i, c := range l {
		text.WriteRune(c.ch)
		if l.endsSpan(i) {
			line = append(line, Span{text.String(), c.style})
			text.Reset()
		}
	}
	return line
}
