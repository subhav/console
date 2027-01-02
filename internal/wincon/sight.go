package wincon

import (
	"strings"

	"github.com/raggedy/console/internal/terminal"
)

// Sight is what's seen of a console.
type Sight struct {
	terminal.State
	Programs []int // running in it, but for the shell's own, first to last
	Posix    bool  // whether the modes are those of a program on a posix
}

// inputOf is what typing text comes to, in a console as it was seen: for a program that
// reads lines, those end as Enter has them there. With echoes, the console shows them.
func inputOf(text string, seen Sight, echoes bool) terminal.Input {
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
	in.Echoed = echoes
	typed := strings.NewReplacer("\r\n", "\n", "\r", "\n", "\x04", "").Replace(text)
	in.Shown = strings.ReplaceAll(typed, "\n", "\r\n")
	if last := strings.LastIndexByte(typed, '\n'); last >= 0 {
		in.Lines = strings.Split(typed[:last], "\n")
	}
	return in
}
