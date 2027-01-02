package shell

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"github.com/raggedy/console/internal/conhost"
	"github.com/raggedy/console/internal/conpty"
	"github.com/raggedy/console/internal/posix"
)

// openChannel opens the console and the pipe for stderr. Those for requests and
// responses are as the shell can have them: one pipe, if it's on a posix, whose files
// here only stand for others (see command), or by name (pipePaths). Without one, it has
// no tty: its stdin and stdout are the console if they aren't files.
func (s *Shell) openChannel(opts Options) (channel, error) {
	on := posix.Of(opts.Shell)
	if err := s.openConsole(opts, on); err != nil {
		return channel{}, err
	}
	// As the console's end isn't ours, nothing else ends its output.
	s.kept = append(s.kept, closer(s.terminal.Hangup))
	s.folder = filepath.ToSlash // as the client has them
	var ch channel
	var errs [4]error
	s.stderr, ch.stderr, errs[0] = os.Pipe()
	if on != nil {
		s.folder, s.path = on.Windows, on.Path
		ch.requests, errs[1] = s.onePipe()
		ch.responses, errs[2] = os.Open(os.DevNull)
		ch.tty, errs[3] = os.Open(os.DevNull)
	}
	return ch, errors.Join(errs[:]...)
}

// openConsole opens ConPTY's, or to try it, ours.
func (s *Shell) openConsole(opts Options, on *posix.Posix) error {
	if os.Getenv("RAGGEDY_CONHOST") != "" {
		t, err := conhost.Open(opts.Cols, opts.Rows, on)
		if err == nil {
			s.terminal = t
		}
		return err
	}
	t, err := conpty.Open(opts.Cols, opts.Rows, on)
	if err == nil {
		s.terminal = t
	}
	return err
}

// closer is what's done as something closes.
type closer func()

func (c closer) Close() error { c(); return nil }

// pipePaths are the names of the shell's pipes, or on a posix, its fds.
func (s *Shell) pipePaths(cmd *exec.Cmd, l launch) (requests, responses string, err error) {
	if l.tty != nil {
		cmd.ExtraFiles = []*os.File{l.responses, l.requests}
		return "/dev/fd/4", "/dev/fd/3", nil
	}
	var err1, err2 error
	requests, s.requests, err1 = newRequests()
	responses, s.responses, err2 = newResponses()
	s.kept = append(s.kept, closer(func() { connectTo(responses) }))
	return requests, responses, errors.Join(err1, err2)
}

// command is what starts cmd, a shell on ch: itself, unless it's on a posix.
func command(cmd *exec.Cmd, ch channel) *exec.Cmd {
	if ch.tty == nil || cmd.Err != nil {
		return cmd
	}
	return posix.Of(cmd.Path).Command(cmd, posix.Files{In: ch.requests, Out: ch.responses, Stderr: ch.stderr, TTY: ch.tty})
}

// runs reports whether a program may be run, which goes by its name.
func runs(string) bool { return true }

// onePipe is a pipe for both requests and responses, and returns the shell's end.
func (s *Shell) onePipe() (*os.File, error) {
	path, ours, err := newPipe(windows.PIPE_ACCESS_DUPLEX | windows.FILE_FLAG_OVERLAPPED) // to read and write at once
	if err != nil {
		return nil, err
	}
	s.requests, s.responses = ours, ours
	return os.OpenFile(path, os.O_RDWR, 0)
}

// The shell's own pipes have names, for it to open them by, and not what it runs:
// that would have copies of any given it by handle.

// newPipe makes one, which we read from, or write to.
func newPipe(access uint32) (string, *os.File, error) {
	path := `\\.\pipe\raggedy-console-` + rand.Text()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", nil, err
	}
	h, err := windows.CreateNamedPipe(name, access|windows.FILE_FLAG_FIRST_PIPE_INSTANCE, windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 65536, 65536, 0, nil)
	if err != nil {
		return "", nil, os.NewSyscallError("CreateNamedPipe", err)
	}
	return path, os.NewFile(uintptr(h), path), nil
}

// connected waits for the other end of a pipe to be opened.
func connected(pipe *os.File) error {
	err := windows.ConnectNamedPipe(windows.Handle(pipe.Fd()), nil)
	if err == windows.ERROR_PIPE_CONNECTED {
		return nil
	}
	return err
}

// connectTo opens a pipe's other end, if it hasn't been, and closes it: for one that
// waits for it.
func connectTo(path string) {
	if f, err := os.OpenFile(path, os.O_WRONLY, 0); err == nil {
		f.Close()
	}
}

// responsePipe is responses, from when the shell opens its end.
type responsePipe struct {
	*os.File
	connect func() error // once
}

func newResponses() (string, io.ReadCloser, error) {
	path, f, err := newPipe(windows.PIPE_ACCESS_INBOUND)
	if err != nil {
		return "", nil, err
	}
	return path, &responsePipe{f, sync.OnceValue(func() error { return connected(f) })}, nil
}

func (p *responsePipe) Read(b []byte) (int, error) {
	if err := p.connect(); err != nil {
		return 0, err
	}
	return p.File.Read(b)
}

// requestPipe is requests, which may be made before the shell opens its end.
type requestPipe struct {
	path   string
	mu     sync.Mutex
	closed bool
	queue  chan []byte
}

func newRequests() (string, io.WriteCloser, error) {
	path, f, err := newPipe(windows.PIPE_ACCESS_OUTBOUND)
	if err != nil {
		return "", nil, err
	}
	p := &requestPipe{path: path, queue: make(chan []byte, 64)}
	go func() {
		defer f.Close()
		err := connected(f)
		for b := range p.queue {
			if err == nil {
				_, err = f.Write(b)
			}
		}
	}()
	return path, p, nil
}

func (p *requestPipe) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return 0, os.ErrClosed
	}
	select {
	case p.queue <- append([]byte(nil), b...):
		return len(b), nil
	case <-time.After(5 * time.Second):
		return 0, os.ErrDeadlineExceeded
	}
}

// Close ends the requests, once the shell has read those there are.
func (p *requestPipe) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed {
		p.closed = true
		close(p.queue)
	}
	return nil
}
