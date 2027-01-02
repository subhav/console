//go:build unix

package shell

import (
	"syscall"

	"golang.org/x/sys/unix"
)

// fishLoad is the command that loads server.fish.
func fishLoad(string) string { return fishScript }

// interruptFish interrupts fish itself. It leads its process group, which holds what it
// runs for itself, but not the commands it runs, each of which has its own.
func (f *fishDriver) interruptFish() { syscall.Kill(-f.s.process.Pid, syscall.SIGINT) }

// externalModes has those saved be as commands are to have them.
func (f *fishDriver) externalModes() {
	f.s.terminal.modes = externalModes(f.s.terminal.modes)
}

// externalModes undoes what fish's line editor does to the terminal's
// modes, as fish does for the commands it runs (term_fix_shell_modes and
// term_fix_external_modes): for those commands start with when server.fish
// loads late, with the line editor's modes in place.
func externalModes(tio *unix.Termios) *unix.Termios {
	if tio == nil {
		return nil
	}
	t := *tio
	t.Lflag = (t.Lflag | unix.ECHO | unix.ICANON | unix.IEXTEN) &^ unix.FLUSHO
	t.Iflag = (t.Iflag | unix.ICRNL) &^ unix.INLCR
	t.Cc[unix.VSUSP] = 'Z' & 0x1f
	t.Cc[unix.VQUIT] = '\\' & 0x1f
	return &t
}
