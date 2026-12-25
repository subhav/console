// Package shell runs bash, zsh, fish, osh, ysh or a plain sh as a headless session:
// commands go in over a control channel, and their stdout and stderr come back
// separately and attributed to the command that produced them.
package shell

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/raggedy/console/internal/pager"
	"github.com/raggedy/console/internal/readline"
)

// ErrBusy is for what the shell does only between commands.
var ErrBusy = errors.New("a command is already running")

// Why a command can't be given input or signals.
var (
	ErrNotStarted = errors.New("the command hasn't started")
	ErrNotRunning = errors.New("the command isn't running")
)

var (
	errClosed = errors.New("session is closed")
	errNUL    = errors.New("command contains a NUL byte")
)

// Session is one shell process and its pty.
type Session struct {
	shell         *exec.Cmd
	driver        driver
	ptmx          *os.File
	ptyFd         int        // ptmx's descriptor, read once so polling never races Close
	ttyName       string     // the terminal's path
	req           *os.File   // requests to the shell
	respR         *os.File   // its responses
	kept          []*os.File // the shell's ends of them, if kept here (see givePipes)
	errR          *os.File   // commands' stderr
	tmp           string     // the folder of the session's files (see environment)
	pagerOn       bool       // whether Options.Pager was given
	vars          []string   // Options.Vars
	back, forward bool       // as last reported (see reportVars)
	values        []string   // their values, as last reported; readControl's
	openKey       string     // the browser's key, in its markers

	events  chan Event
	answers chan string   // to programs' queries: see answerQueries
	wake    chan struct{} // a command was sent to run: see poll
	stirred chan struct{} // there was output or input: see poll
	stop    chan struct{} // closed once the shell has exited, after Closed
	readers sync.WaitGroup
	watcher watcher // of the running command's terminal

	// ptyMu is held while writing to the pty, and through a capture. It's
	// locked before mu, never after.
	ptyMu sync.Mutex

	// mu guards what follows.
	mu      sync.Mutex
	ready   bool   // the shell has said it's ready
	early   []byte // the end of its terminal output until then
	closed  bool
	running int              // ID of the running command, 0 if idle
	started int              // ID of the command the shell has actually started
	halting int              // ID of the command Stop is ending, 0 if none
	typed   string           // what's been typed to the running command, and shown
	pending map[int]*pending // commands waiting for all three "done" signals
	// History was asked for while a command ran, to answer once it's done.
	historyLater bool

	// The terminal's modes once the shell's startup files have run, which
	// each command starts with, whatever the last one left behind.
	modes  *unix.Termios
	rows   int
	colors Colors // the client's
	editor lineEditor

	// While completing in a program (completeInProgram), command
	// captureID's terminal output goes to capture instead of to Events.
	capture   *readline.Completion
	captureID int

	pagers map[int]*pager.Stream // open pager streams, by command ID
	paging *paging               // the pager whose output is coming in
}

// A command has finished once the control channel, the pty and the stderr
// pipe have each reported it done. Waiting for all three guarantees every
// byte of its output was delivered before its Exit event.
type pending struct {
	signals int
	code    int
	dir     string
	unread  string // see takeUnread
}

// Events delivers everything that happens in the session, in order, ending
// with a Closed event.
func (s *Session) Events() <-chan Event { return s.events }

// emit sends an event unless the session has shut down.
func (s *Session) emit(e Event) {
	select {
	case s.events <- e:
	case <-s.stop:
	}
}

// Run starts a command. Only one runs at a time.
func (s *Session) Run(id int, command string) error {
	if id <= 0 {
		return fmt.Errorf("invalid command id %d", id)
	}
	if strings.ContainsRune(command, 0) {
		return errNUL
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkIdle(); err != nil {
		return err
	}
	// What earlier commands left unread in their pagers goes, as when the
	// next command quits less.
	s.closePagers()
	if err := s.driver.run(id, command); err != nil {
		return err
	}
	s.running, s.typed = id, ""
	s.pending[id] = &pending{}
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return nil
}

// checkIdle is why the shell can't be asked for anything, or nil between
// commands. s.mu is held.
func (s *Session) checkIdle() error {
	if s.closed {
		return errClosed
	}
	if s.running != 0 {
		return ErrBusy
	}
	return nil
}

// checkStarted is why command id can't be given input or signals, or nil once
// the shell has started it: what reaches the terminal while the shell is
// still reading the request could interrupt that read (^C), or end up as
// input to the wrong command.
func (s *Session) checkStarted(id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case id == 0 || id != s.running:
		return ErrNotRunning
	case id != s.started:
		return ErrNotStarted
	}
	return nil
}

// EOF ends the shell's input, as Ctrl-D does at a prompt: the shell exits,
// with the last command's status, and Closed follows. Not while a command
// runs.
func (s *Session) EOF() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	if s.running != 0 {
		return ErrBusy
	}
	return s.req.Close()
}

// Close ends the session as closing a terminal would: every process in it
// gets SIGHUP (see hangup), the shell and its jobs alike, even after the
// shell has exited by itself. The shell is killed if it hasn't exited
// shortly after.
func (s *Session) Close() error {
	hangup(s.shell.Process.Pid)
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()
	s.req.Close()
	select {
	case <-s.stop:
	case <-time.After(2 * time.Second):
		s.shell.Process.Kill()
		// Its files go once it has: before a server's exit, too.
		select {
		case <-s.stop:
		case <-time.After(2 * time.Second):
		}
	}
	return nil
}

// wait waits for the shell to exit, then for what it wrote, and sends
// Closed.
func (s *Session) wait() {
	err := s.shell.Wait()
	for _, f := range s.kept {
		f.Close() // the last writer, so the reader sees the end
	}
	code := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	}
	s.mu.Lock()
	s.closed = true
	s.closePagers()
	s.mu.Unlock()
	// Deliver remaining output, but jobs the shell left running may hold the pty
	// or stderr pipe open, so don't wait on them forever.
	done := make(chan struct{})
	go func() { s.readers.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
	}
	s.mu.Lock()
	if c, ok := s.driver.exitCode(); ok {
		code = c
	}
	s.mu.Unlock()
	// The session's files go before Close returns, which a server's exit
	// may follow at once.
	os.RemoveAll(s.tmp)
	s.events <- Closed{Code: code}
	close(s.stop)
	s.closeFiles()
}

// closeFiles closes the session's ends of the pty and pipes, those opened.
func (s *Session) closeFiles() {
	for _, f := range append([]*os.File{s.ptmx, s.req, s.errR, s.respR}, s.kept...) {
		f.Close()
	}
}
