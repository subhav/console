//go:build unix

package shell

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"github.com/raggedy/console/internal/pager"
	"github.com/raggedy/console/internal/readline"
	"github.com/raggedy/console/internal/termios"
)

// terminal is the one a shell and its commands run in: a pty.
type terminal struct {
	*os.File        // its master
	fd       int    // the master's, read once so polling never races Close
	name     string // its path
	// Its modes once the shell's startup files have run, which each command
	// starts with, whatever the last one left behind. Shell.mu guards them.
	modes *unix.Termios
}

// open opens the terminal, and returns the shell's end of it.
func (t *terminal) open(cols, rows uint16) (tty *os.File, err error) {
	if t.File, tty, err = pty.Open(); err != nil {
		return nil, err
	}
	t.fd, t.name = int(t.Fd()), tty.Name()
	return tty, errors.Join(t.setSize(cols, rows), termios.External(t.fd))
}

// setSize sets its size, which signals SIGWINCH to the foreground job.
func (t *terminal) setSize(cols, rows uint16) error {
	return pty.Setsize(t.File, &pty.Winsize{Cols: cols, Rows: rows})
}

// interrupt sends ^C to the foreground job.
func (t *terminal) interrupt() error { return signalForeground(t.fd, unix.SIGINT) }

// suspend sends it ^Z.
func (t *terminal) suspend() error { return signalForeground(t.fd, unix.SIGTSTP) }

// openChannel opens the terminal and pipes, and returns the shell's
// ends. For why stderr is a pipe, see notes/stderr.md.
func (s *Shell) openChannel(opts Options) (channel, error) {
	var ch channel
	var errs [4]error
	ch.tty, errs[0] = s.terminal.open(opts.Cols, opts.Rows)
	ch.requests, s.requests, errs[1] = os.Pipe()
	s.responses, ch.responses, errs[2] = os.Pipe()
	s.stderr, ch.stderr, errs[3] = os.Pipe()
	err := errors.Join(errs[:]...)
	if err != nil {
		ch.close()
	}
	return ch, err
}

// start starts the shell, in a new session with the terminal (fd 1, unless it
// says otherwise) as its controlling one, so that it does job control on it.
func (s *Shell) start(cmd *exec.Cmd) (*os.Process, error) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 1}
	}
	err := cmd.Start()
	return cmd.Process, err
}

// runs reports whether a program may be run.
func runs(path string) bool { return unix.Access(path, unix.X_OK) == nil }

// folder and path are for where a shell has names of its own for them.
func (s *Shell) folder(dir string) string { return dir }
func (s *Shell) path(name string) string  { return name }

// saveModes records the terminal's modes for resetModes: those startup files
// left it with, but for EXTPROC, which stty sane clears (openSUSE's
// /etc/profile runs it).
func (s *Shell) saveModes() {
	termios.External(s.terminal.fd)
	if tio, err := termios.Get(s.terminal.fd); err == nil {
		s.mu.Lock()
		s.terminal.modes = tio
		s.mu.Unlock()
	}
}

// resetModes puts back the modes saveModes recorded, undoing whatever a
// command changed (stty raw, or a program that crashed in raw mode).
func (s *Shell) resetModes() {
	s.mu.Lock()
	tio := s.terminal.modes
	s.mu.Unlock()
	if tio == nil {
		return
	}
	// By the terminal, not its master (see termios.Set).
	tty, err := os.OpenFile(s.terminal.name, os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return // no process has it anymore
	}
	defer tty.Close()
	termios.Set(int(tty.Fd()), tio)
}

// takeUnread takes lines typed to a command that it ended without reading,
// so that the next doesn't get them. They're returned if they were shown as
// they were typed: not a password.
func (s *Shell) takeUnread() string {
	fd, err := unix.Open(s.terminal.name, unix.O_RDONLY|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return ""
	}
	defer unix.Close(fd)
	var unread []byte
	for buf := make([]byte, 4096); ; {
		n, err := unix.Read(fd, buf)
		if n <= 0 || err != nil {
			break
		}
		unread = append(unread, buf[:n]...)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !strings.HasSuffix(s.typed, string(unread)) {
		return ""
	}
	return string(unread)
}

// typeKeys types data to command id's terminal, as its modes have it. Called with
// ptyMu held.
func (s *Shell) typeKeys(id int, data string) error {
	if tio, err := termios.Get(s.terminal.fd); err == nil && tio.Lflag&unix.EXTPROC != 0 {
		if sig := signalOf(data, tio); sig != 0 {
			return s.signalKey(sig)
		}
		// The terminal doesn't echo: we do, as stdin, where it's typed.
		if e := echoOf(data, tio); e != "" {
			s.emit(Output{ID: id, Stream: "stdin", Data: e})
			s.mu.Lock()
			s.typed += data
			s.mu.Unlock()
		}
		// Lines read by a program, as its history; not what's typed
		// unseen, like passwords.
		if end := strings.LastIndexByte(data, '\n'); end >= 0 && tio.Lflag&unix.ICANON != 0 && tio.Lflag&unix.ECHO != 0 {
			if pgid, _ := s.foreground(); pgid != 0 {
				for _, line := range strings.Split(data[:end], "\n") {
					remember(pgid, line)
				}
			}
		}
		data = mapInput(data, tio)
	}
	_, err := io.WriteString(&s.terminal, data)
	return err
}

// signalKey sends the running command's program the signal of a key typed to
// it, as the terminal would. Called with ptyMu held.
func (s *Shell) signalKey(sig unix.Signal) error {
	if sig == unix.SIGINT {
		return s.driver.interrupt()
	}
	if pgid, _ := s.foreground(); pgid == 0 {
		return nil // the shell's own, which would stop or end it
	}
	return signalForeground(s.terminal.fd, sig)
}

// typeInterrupt is ^C typed at the terminal: to its foreground job, SIGINT, or
// with signals off, the key. Called with ptyMu held.
func (s *Shell) typeInterrupt() error {
	tio, err := termios.Get(s.terminal.fd)
	if err == nil && tio.Lflag&unix.ISIG != 0 && tio.Lflag&unix.EXTPROC != 0 {
		return s.driver.interrupt()
	}
	_, err = io.WriteString(&s.terminal, "\x03")
	return err
}

// haltLadder are the signals that end a command, one after another.
var haltLadder = []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGKILL}

// haltGroup sends process group pgid of command id, 0 if it's the shell's, the
// signal at rung of haltLadder, if there is one.
func (s *Shell) haltGroup(id, pgid, rung int) {
	switch {
	case pgid == 0 && (rung == 0 || s.driver.jobControl()):
		s.interrupt(id)
	case rung >= len(haltLadder):
	case pgid == 0:
		// The command shares the shell's group.
		for _, pid := range sessionPIDs(s.process.Pid) {
			if pid != s.process.Pid {
				syscall.Kill(pid, haltLadder[rung])
			}
		}
	default:
		syscall.Kill(-pgid, haltLadder[rung])
	}
}

// foreground returns the pty's foreground process group, or 0 if it's the shell's.
func (s *Shell) foreground() (int, bool) {
	pgid, err := unix.IoctlGetInt(s.terminal.fd, unix.TIOCGPGRP)
	if err != nil || pgid <= 0 {
		return 0, false
	}
	if pgid == s.process.Pid {
		return 0, true
	}
	return pgid, true
}

// modeNow is how the program leading process group pgid, 0 for the shell, reads
// its input.
func (w *watcher) modeNow(pgid int) (Mode, bool) {
	tio, err := termios.Get(w.s.terminal.fd)
	if err != nil {
		return Mode{}, false
	}
	e := Mode{
		Echo:       tio.Lflag&unix.ECHO != 0,
		Canonical:  tio.Lflag&unix.ICANON != 0,
		LineEditor: readline.Modes(tio) && pgid != 0 && w.usesReadline(pgid),
	}
	// Readline has its modes set only while it reads a line.
	e.Waiting = e.LineEditor || e.Canonical && w.s.beingRead()
	return e, true
}

// usesReadline reports whether the program leading process group pgid, whose
// terminal has readline's modes, has it loaded too. Mistaking a program that
// reads keys for one in readline would break it, where the other way round
// it only gets keys as typed, so both must hold. It looks again at most
// every second, as that takes reading /proc: but it does, as Python's own
// line editor loads its curses, which tells it apart, late.
func (w *watcher) usesReadline(pgid int) bool {
	if pgid != w.pgid || time.Since(w.lookedAt) > time.Second {
		w.pgid, w.lookedAt, w.readline = pgid, time.Now(), readline.InUse(pgid)
	}
	return w.readline
}

// inReadline reports whether the program in the foreground reads a line in
// readline.
func (s *Shell) inReadline() bool {
	pgid, _ := s.foreground()
	tio, err := termios.Get(s.terminal.fd)
	return pgid != 0 && err == nil && readline.Modes(tio) && readline.InUse(pgid)
}

// quitPager asks the pager pid to quit. Anything can write a marker, so only a
// process that's part of what's running is signaled: in the terminal's foreground
// process group.
func (s *Shell) quitPager(pid int) {
	if pgid, err := syscall.Getpgid(pid); err == nil {
		if fg, ok := s.foreground(); ok && fg != 0 && fg == pgid {
			pager.Quit(pid)
		}
	}
}
