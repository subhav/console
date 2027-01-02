package readline

import (
	"bytes"
	"os"
	"strconv"
)

// InUse reports whether process pid reads lines with GNU readline.
// Combined with the terminal in raw mode, it means the program is waiting
// in readline(). It needs /proc (Linux), and misses programs that link
// readline statically: bash does, but draws on stderr, so what it answers
// couldn't be told from errors anyway.
//
// Python 3.13's REPL loads readline but edits lines itself (pyrepl), with
// the help of its curses module: a program with that loaded isn't taken
// for one that reads lines with readline.
func InUse(pid int) bool {
	maps, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/maps")
	return err == nil && bytes.Contains(maps, []byte("/libreadline.so")) && !bytes.Contains(maps, []byte("/_curses."))
}
