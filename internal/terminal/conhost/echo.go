package conhost

import "strings"

// echo leaves out of a console's output what was typed, which it shows as a program
// reads it.
type echo struct {
	want []byte
	seen int // how much of it has come, perhaps
}

// Expect has a typed text left out: lines, each ended by a carriage return.
func (e *echo) Expect(text string) {
	e.want = append(e.want, strings.NewReplacer("\r", "\r\n", "\x1a", "^Z").Replace(text)...)
}

// Forget is for what was typed to a program that has gone.
func (e *echo) Forget() { e.want, e.seen = nil, 0 }

// Show adds text to out, but for what's an echo.
func (e *echo) Show(out, text []byte) []byte {
	if len(e.want) == 0 {
		return append(out, text...)
	}
	for i, c := range text {
		if c != e.want[e.seen] { // it was no echo
			out = append(out, e.want[:e.seen]...)
			e.seen = 0
		}
		if c != e.want[e.seen] {
			out = append(out, c)
			continue
		}
		if e.seen++; e.want[e.seen-1] == '\n' { // a line, all of it
			e.want, e.seen = e.want[e.seen:], 0
			if len(e.want) == 0 {
				return append(out, text[i+1:]...)
			}
		}
	}
	return out
}
