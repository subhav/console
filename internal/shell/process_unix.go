//go:build unix

package shell

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// hangup sends SIGHUP to every process in the session the shell leads, as a
// terminal closing would. Not every shell passes a hangup on to its jobs, and
// none does if it's killed, so this doesn't leave it to them. Programs that mean
// to outlive the terminal still can: nohup ignores SIGHUP, and setsid leaves
// the session. Stopped jobs get SIGCONT too, to act on it.
func (s *Shell) hangup() {
	for _, pid := range sessionPIDs(s.process.Pid) {
		syscall.Kill(pid, syscall.SIGHUP)
		syscall.Kill(pid, syscall.SIGCONT)
	}
}

// dupFile is another descriptor for f, that programs started here don't get.
func dupFile(f *os.File) (*os.File, error) {
	fd, err := unix.FcntlInt(f.Fd(), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), f.Name()), nil
}
