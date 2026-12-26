package termios

import "golang.org/x/sys/unix"

const get, set = unix.TCGETS, unix.TCSETS

// External has what's typed to the terminal of pty master fd processed by
// whoever holds the master, not by the kernel (EXTPROC).
func External(fd int) error {
	tio, err := Get(fd)
	if err != nil {
		return err
	}
	tio.Lflag |= unix.EXTPROC
	return Set(fd, tio)
}
