// Package shell runs bash headless: commands
// go in over a control channel, and their stdout and stderr come back separately
// and attributed to the command that produced them.
package shell

import (
	"os"
	"os/exec"
	"sync"
	"time"
)

// A Shell is one shell process and its pty.
type Shell struct {
	cmd     *exec.Cmd
	driver  driver
	ptmx    *os.File
	ptyFd   int      // ptmx's descriptor, read once so polling never races Close
	req     *os.File // requests to the shell
	respR   *os.File // its responses
	errR    *os.File // commands' stderr
	tmp     string   // the folder of its files
	events  chan Event
	stop    chan struct{} // closed once the shell has exited, after Closed
	readers sync.WaitGroup
	// mu guards what follows.
	mu     sync.Mutex
	closed bool
}

// Events delivers everything that happens in the shell, in order, ending
// with a Closed event.
func (s *Shell) Events() <-chan Event { return s.events }

// emit sends an event unless the shell has shut down.
func (s *Shell) emit(e Event) {
	select {
	case s.events <- e:
	case <-s.stop:
	}
}

// Close ends the shell, by the end of its input. It's killed if it hasn't
// exited shortly after.
func (s *Shell) Close() error {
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
		s.cmd.Process.Kill()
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
func (s *Shell) wait() {
	err := s.cmd.Wait()
	code := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	}
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	// Deliver remaining output, but jobs the shell left running may hold the pty
	// or stderr pipe open, so don't wait on them forever.
	done := make(chan struct{})
	go func() { s.readers.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
	}
	// The shell's files go before Close returns, which a server's exit
	// may follow at once.
	os.RemoveAll(s.tmp)
	s.events <- Closed{Code: code}
	close(s.stop)
	s.closeFiles()
}

// closeFiles closes our ends of the pty and pipes, those opened.
func (s *Shell) closeFiles() {
	for _, f := range []*os.File{s.ptmx, s.req, s.errR, s.respR} {
		f.Close()
	}
}
