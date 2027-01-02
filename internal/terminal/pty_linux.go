package terminal

import "golang.org/x/sys/unix"

// signalForeground sends sig to the foreground job of the terminal
// whose pty master is fd.
func signalForeground(fd int, sig unix.Signal) error {
	return unix.IoctlSetInt(fd, unix.TIOCSIG, int(sig))
}

// reading reports whether a program is waiting to read the terminal, in
// canonical mode. A reader waits holding the terminal's read lock, and a read
// that won't wait, as this one, is refused with EAGAIN if it can't have that;
// otherwise, for no bytes, it gets none, and takes nothing from anyone.
//
// Unlike looking the program up in /proc, it works for anyone's program
// (sudo's, su's). It misses those that wait in poll or select before they
// read (read -t, expect), as far as anyone can tell without looking into them.
func (t *ptyTerminal) reading() bool {
	fd, err := unix.Open(t.name, unix.O_RDONLY|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return false
	}
	defer unix.Close(fd)
	_, err = unix.Read(fd, nil)
	return err == unix.EAGAIN
}
