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
	"slices"
	"strings"
)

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
