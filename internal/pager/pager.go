// Package pager stands in for a terminal pager such as less.
//
// Programs like git and man pipe long output through $PAGER. Here $PAGER is
// this package's Main, which hands the read end of that pipe to the console
// server over a Unix socket and exits. The server then reads the pipe only as
// far as the client has scrolled (Stream), so the program blocks in its
// writes until more is wanted, as it would with less, and closing the pipe
// ends it the way quitting less does.
package pager

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// EnvSocket names the environment variable holding the server's socket path.
const EnvSocket = "RAGGEDY_PAGER"

// Main is the pager program. It hands its stdin to the server, or, outside a
// console or if the server declines, copies it to stdout like cat.
func Main() int {
	if path := os.Getenv(EnvSocket); path != "" && handOff(path, 0) {
		return 0
	}
	if _, err := io.Copy(os.Stdout, os.Stdin); err != nil {
		return 1
	}
	return 0
}

// handOff sends descriptor fd (stdin) to the server and reports whether it
// took it.
func handOff(path string, fd int) bool {
	c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return false
	}
	defer c.Close()
	if _, _, err := c.WriteMsgUnix([]byte{0}, syscall.UnixRights(fd), nil); err != nil {
		return false
	}
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	reply := make([]byte, 1)
	n, _ := c.Read(reply)
	return n == 1 && reply[0] == 'y'
}

// Listener receives pipes from pagers.
type Listener struct {
	dir string
	ln  *net.UnixListener
}

// Listen opens a socket in a new directory only this user can enter.
func Listen() (*Listener, error) {
	dir, err := os.MkdirTemp("", "console-pager-")
	if err != nil {
		return nil, err
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dir, "socket"), Net: "unix"})
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	return &Listener{dir: dir, ln: ln}, nil
}

// Path is the socket's path, for EnvSocket.
func (l *Listener) Path() string { return l.ln.Addr().String() }

// Close stops listening and removes the socket.
func (l *Listener) Close() error {
	err := l.ln.Close()
	os.RemoveAll(l.dir)
	return err
}

// Handoff is a pager's pipe, waiting for Accept or Decline.
type Handoff struct {
	conn *net.UnixConn
	file *os.File
}

// Accept waits for the next pager. It returns net.ErrClosed once the
// listener is closed; other errors concern one pager only.
func (l *Listener) Accept() (*Handoff, error) {
	conn, err := l.ln.AcceptUnix()
	if err != nil {
		return nil, err
	}
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 1)
	oob := make([]byte, syscall.CmsgSpace(4))
	_, oobn, _, _, err := conn.ReadMsgUnix(buf, oob)
	if err != nil {
		conn.Close()
		return nil, err
	}
	msgs, err := syscall.ParseSocketControlMessage(oob[:oobn])
	if err != nil || len(msgs) != 1 {
		conn.Close()
		return nil, errors.New("pager sent no descriptor")
	}
	fds, err := syscall.ParseUnixRights(&msgs[0])
	if err != nil || len(fds) != 1 {
		for _, fd := range fds {
			syscall.Close(fd)
		}
		conn.Close()
		return nil, errors.New("pager sent no descriptor")
	}
	// Non-blocking, so the file is pollable and Close interrupts a Read.
	syscall.SetNonblock(fds[0], true)
	return &Handoff{conn: conn, file: os.NewFile(uintptr(fds[0]), "pager")}, nil
}

// Accept takes the pipe: the pager exits, and the returned Stream has read
// nothing yet and wants lines lines.
func (h *Handoff) Accept(lines int) *Stream {
	h.conn.Write([]byte{'y'})
	h.conn.Close()
	return newStream(h.file, lines)
}

// Decline leaves the pipe to the pager, which copies it to its stdout.
func (h *Handoff) Decline() {
	h.file.Close()
	h.conn.Write([]byte{'n'})
	h.conn.Close()
}

// Stream reads a pager's pipe as far as wanted.
type Stream struct {
	f      *os.File
	mu     sync.Mutex
	cond   *sync.Cond
	want   int // lines still wanted
	closed bool
}

func newStream(f *os.File, lines int) *Stream {
	s := &Stream{f: f, want: lines}
	s.cond = sync.NewCond(&s.mu)
	return s
}

// More asks for lines more lines.
func (s *Stream) More(lines int) {
	s.mu.Lock()
	s.want += lines
	s.mu.Unlock()
	s.cond.Broadcast()
}

// Close stops reading and closes the pipe, so the writer's next write fails
// with EPIPE, as when quitting less.
func (s *Stream) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.mu.Unlock()
	s.cond.Broadcast()
	s.f.Close()
}

// maxLine is how many bytes without a newline count as a line, so output
// with no newlines can't be read without limit.
const maxLine = 1024

// Run reads until the end of the output or Close, passing what it reads to
// out. Whenever it has read all the lines wanted it calls paused and waits
// for More. It returns whether it reached the end, and how many lines it
// read.
func (s *Stream) Run(out func([]byte), paused func(lines int)) (eof bool, lines int) {
	defer s.Close()
	buf := make([]byte, 32<<10)
	var rest []byte // read but not yet wanted
	for {
		s.mu.Lock()
		if s.want <= 0 && !s.closed {
			s.mu.Unlock()
			paused(lines)
			s.mu.Lock()
			for s.want <= 0 && !s.closed {
				s.cond.Wait()
			}
		}
		closed, want := s.closed, s.want
		s.mu.Unlock()
		if closed {
			return false, lines
		}
		if len(rest) == 0 {
			n, err := s.f.Read(buf)
			if n == 0 {
				s.mu.Lock()
				closed = s.closed
				s.mu.Unlock()
				return err != nil && !closed, lines
			}
			rest = append([]byte(nil), buf[:n]...)
		}
		piece, n := cut(rest, want)
		rest = rest[len(piece):]
		out(piece)
		lines += n
		s.mu.Lock()
		s.want -= n
		s.mu.Unlock()
	}
}

// cut returns the start of b holding at most want lines, and how many lines
// it holds. A trailing partial line is included but not counted.
func cut(b []byte, want int) ([]byte, int) {
	n, i := 0, 0
	for n < want && i < len(b) {
		end := min(len(b), i+maxLine)
		if k := bytes.IndexByte(b[i:end], '\n'); k >= 0 {
			i += k + 1
			n++
		} else if end-i == maxLine {
			i = end
			n++
		} else {
			i = end
		}
	}
	return b[:i], n
}
