//go:build unix

// Package pty is a terminal of Unix's: a pty, whose master we have.
package pty

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"github.com/raggedy/console/internal/process"
	"github.com/raggedy/console/internal/readline"
	"github.com/raggedy/console/internal/terminal"
	"github.com/raggedy/console/internal/termios"
)

// A Terminal is a pty, as package terminal has them.
type Terminal struct {
	*os.File        // its master
	fd       int    // the master's, read once so looking never races Close
	name     string // the terminal's path
	shell    int    // the process that leads its session
	// When there was last output, in Unix's nanoseconds: see reading.
	outputAt atomic.Int64

	mu    sync.Mutex
	saved *unix.Termios // by Save
}

// Open makes a terminal, and returns the end of it that's for its programs.
func Open(cols, rows uint16) (t *Terminal, tty *os.File, err error) {
	master, tty, err := pty.Open()
	if err != nil {
		return nil, nil, err
	}
	t = &Terminal{File: master, fd: int(master.Fd()), name: tty.Name()}
	if err := errors.Join(t.Resize(cols, rows), termios.External(t.fd)); err != nil {
		t.Close()
		tty.Close()
		return nil, nil, err
	}
	return t, tty, nil
}

// Read reads what programs write.
func (t *Terminal) Read(p []byte) (int, error) {
	n, err := t.File.Read(p)
	if n > 0 {
		t.outputAt.Store(time.Now().UnixNano())
	}
	return n, err
}

// Resize sets its size, which signals SIGWINCH to the foreground job.
func (t *Terminal) Resize(cols, rows uint16) error {
	return pty.Setsize(t.File, &pty.Winsize{Cols: cols, Rows: rows})
}

// Start starts the shell, in a new session with the terminal (fd 1, unless it
// says otherwise) as its controlling one, so that it does job control on it.
func (t *Terminal) Start(shell *exec.Cmd) (*os.Process, error) {
	if shell.SysProcAttr == nil {
		shell.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 1}
	}
	if err := shell.Start(); err != nil {
		return nil, err
	}
	t.shell = shell.Process.Pid
	return shell.Process, nil
}

// Look is what's seen of it now: its modes, and its foreground process group.
func (t *Terminal) Look() (terminal.State, error) {
	tio, err := termios.Get(t.fd)
	if err != nil {
		return terminal.State{}, err
	}
	front, err := t.foreground()
	if err != nil {
		return terminal.State{}, err
	}
	return terminal.State{
		Front:    front,
		Echo:     tio.Lflag&unix.ECHO != 0,
		Lines:    tio.Lflag&unix.ICANON != 0,
		Signals:  tio.Lflag&unix.ISIG != 0 && tio.Lflag&unix.EXTPROC != 0,
		Readline: readline.Modes(tio),
		Reading:  t.reading(),
	}, nil
}

// foreground is the foreground process group, or 0 if it's the shell's.
func (t *Terminal) foreground() (int, error) {
	pgid, err := unix.IoctlGetInt(t.fd, unix.TIOCGPGRP)
	switch {
	case err != nil:
		return 0, err
	case pgid <= 0:
		return 0, unix.ESRCH
	case pgid == t.shell:
		return 0, nil
	}
	return pgid, nil
}

// Runs reports whether process pid is in the foreground process group.
func (t *Terminal) Runs(pid int) bool {
	front, err := t.foreground()
	if err != nil || front == 0 {
		return false
	}
	pgid, err := syscall.Getpgid(pid)
	return err == nil && pgid == front
}

// Unread takes the input there is, and doesn't wait for more.
func (t *Terminal) Unread() string {
	fd, err := unix.Open(t.name, unix.O_RDONLY|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return ""
	}
	defer unix.Close(fd)
	var unread strings.Builder
	for buf := make([]byte, 4096); ; {
		n, err := unix.Read(fd, buf)
		if n <= 0 || err != nil {
			return unread.String()
		}
		unread.Write(buf[:n])
	}
}

var signals = map[terminal.Signal]syscall.Signal{
	terminal.Interrupt: syscall.SIGINT,
	terminal.Quit:      syscall.SIGQUIT,
	terminal.Suspend:   syscall.SIGTSTP,
	terminal.Terminate: syscall.SIGTERM,
	terminal.Kill:      syscall.SIGKILL,
}

// Signal sends sig to the foreground process group.
func (t *Terminal) Signal(sig terminal.Signal) error { return signalForeground(t.fd, signals[sig]) }

// Kill sends sig to process group front, or if that's 0, to all in the
// session but the shell, whose group they're in if it has no job control.
func (t *Terminal) Kill(front int, sig terminal.Signal) {
	if front != 0 {
		syscall.Kill(-front, signals[sig])
		return
	}
	for _, pid := range process.InSession(t.shell) {
		if pid != t.shell {
			syscall.Kill(pid, signals[sig])
		}
	}
}

// Hangup sends SIGHUP to every process in the session the shell leads, as a
// terminal closing would. Not every shell passes a hangup on to its jobs, and
// none does if it's killed, so this doesn't leave it to them. Programs that mean
// to outlive the terminal still can: nohup ignores SIGHUP, and setsid leaves
// the session. Stopped jobs get SIGCONT too, to act on it.
func (t *Terminal) Hangup() {
	for _, pid := range process.InSession(t.shell) {
		syscall.Kill(pid, syscall.SIGHUP)
		syscall.Kill(pid, syscall.SIGCONT)
	}
}

// Save has the modes there are be those that Reset puts back, but for EXTPROC,
// which stty sane clears (openSUSE's /etc/profile runs it).
func (t *Terminal) Save(editing bool) {
	termios.External(t.fd)
	tio, err := termios.Get(t.fd)
	if err != nil {
		return
	}
	if editing {
		forPrograms(tio)
	}
	t.mu.Lock()
	t.saved = tio
	t.mu.Unlock()
}

// forPrograms undoes what fish's line editor does to modes, as fish does for
// the commands it runs (term_fix_shell_modes and term_fix_external_modes).
func forPrograms(tio *unix.Termios) {
	tio.Lflag = (tio.Lflag | unix.ECHO | unix.ICANON | unix.IEXTEN) &^ unix.FLUSHO
	tio.Iflag = (tio.Iflag | unix.ICRNL) &^ unix.INLCR
	tio.Cc[unix.VSUSP] = 'Z' & 0x1f
	tio.Cc[unix.VQUIT] = '\\' & 0x1f
}

// Reset puts back the modes saved, undoing whatever a command changed (stty
// raw, or a program that crashed in raw mode).
func (t *Terminal) Reset() {
	t.mu.Lock()
	tio := t.saved
	t.mu.Unlock()
	if tio == nil {
		return
	}
	// By the terminal, not its master (see termios.Set).
	tty, err := os.OpenFile(t.name, os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return // no process has it anymore
	}
	defer tty.Close()
	termios.Set(int(tty.Fd()), tio)
}
