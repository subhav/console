//go:build unix

package shell

import (
	"os"

	"golang.org/x/sys/unix"
)

// dupFile is another descriptor for f, that programs started here don't get.
func dupFile(f *os.File) (*os.File, error) {
	fd, err := unix.FcntlInt(f.Fd(), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), f.Name()), nil
}
