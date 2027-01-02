//go:build unix

package shell

import (
	"errors"
	"os"
	"os/exec"

	"golang.org/x/sys/unix"

	"github.com/raggedy/console/internal/terminal"
)

// openChannel opens the terminal and pipes, and returns the shell's
// ends. For why stderr is a pipe, see notes/stderr.md.
func (s *Shell) openChannel(opts Options) (channel, error) {
	t, tty, err := terminal.Open(opts.Cols, opts.Rows)
	if err != nil {
		return channel{}, err
	}
	s.terminal = t
	ch := channel{tty: tty}
	var errs [3]error
	ch.requests, s.requests, errs[0] = os.Pipe()
	s.responses, ch.responses, errs[1] = os.Pipe()
	s.stderr, ch.stderr, errs[2] = os.Pipe()
	err = errors.Join(errs[:]...)
	if err != nil {
		ch.close()
	}
	return ch, err
}

// command is what starts cmd, a shell on ch: itself.
func command(cmd *exec.Cmd, _ channel) *exec.Cmd { return cmd }

// runs reports whether a program may be run.
func runs(path string) bool { return unix.Access(path, unix.X_OK) == nil }

// dupFile is another descriptor for f, that programs started here don't get.
func dupFile(f *os.File) (*os.File, error) {
	fd, err := unix.FcntlInt(f.Fd(), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), f.Name()), nil
}
