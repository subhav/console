package conpty

import (
	"strings"

	"github.com/raggedy/console/internal/terminal"
)

// inputOf is what typing text comes to, in a console as it was seen: for a program that
// reads lines, those end as Enter has them there.
func inputOf(text string, seen sight) terminal.Input {
	if !seen.Lines {
		return terminal.Input{Text: text}
	}
	// ^D, at the start of a line, is the end of input, which is ^Z here.
	end := "\x1a\r"
	if seen.Posix {
		end = "\x04"
	}
	in := terminal.Input{Text: strings.NewReplacer("\r\n", "\r", "\n", "\r", "\x04", end).Replace(text)}
	if !seen.Echo {
		return in
	}
	in.Echoed = true
	typed := strings.NewReplacer("\r\n", "\n", "\r", "\n", "\x04", "").Replace(text)
	in.Shown = strings.ReplaceAll(typed, "\n", "\r\n")
	if last := strings.LastIndexByte(typed, '\n'); last >= 0 {
		in.Lines = strings.Split(typed[:last], "\n")
	}
	return in
}
