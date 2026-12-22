package termios

import "golang.org/x/sys/unix"

const get, set = unix.TIOCGETA, unix.TIOCSETA

// External has what's typed to the terminal of pty master fd processed by
// whoever holds the master, not by the kernel (EXTPROC). On macOS, only this
// request changes that mode: Set leaves it as it is, for programs too.
func External(fd int) error { return unix.IoctlSetPointerInt(fd, unix.TIOCEXT, 1) }
