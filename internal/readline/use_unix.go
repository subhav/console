//go:build unix

package readline

import "golang.org/x/sys/unix"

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
