//go:build unix

package readline

import (
	"bytes"
	"os"
	"strconv"

	"golang.org/x/sys/unix"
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

// Modes reports whether a terminal's modes are those readline sets while it
// reads a line: no line editing or echo, signals on (^C is still SIGINT),
// output processed, and carriage returns not turned into newlines (it binds
// both to accept-line). Programs that read keys themselves turn off signals
// or output processing (raw mode, pyrepl, Node), or leave carriage returns
// to the terminal (cbreak mode, bash's read -n).
func Modes(tio *unix.Termios) bool {
	return tio.Lflag&(unix.ICANON|unix.ECHO) == 0 && tio.Lflag&unix.ISIG != 0 &&
		tio.Oflag&unix.OPOST != 0 && tio.Iflag&unix.ICRNL == 0
}
