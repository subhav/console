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
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/raggedy/console/internal/vt"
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
	want   int     // lines still wanted
	search *search // a search reading on until a line matches
	closed bool
}

type search struct {
	match func(line string) bool
	limit int // lines to look through, at most
	after int // lines to read after the match, so it's seen in context
	read  int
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

// Search reads on, as less's "/" does, until a line matches query (see
// Matcher) or it has looked through limit lines, then reads after lines
// more. It replaces a search in progress.
func (s *Stream) Search(query string, limit, after int) {
	s.mu.Lock()
	s.search = &search{match: Matcher(query), limit: limit, after: after}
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

// idle reports whether there's nothing to read for. s.mu is held.
func (s *Stream) idle() bool {
	return s.want <= 0 && s.search == nil && !s.closed
}

// endSearch clears sr if it's still the search in progress. If found, the
// lines it reads after the match are what's wanted next.
func (s *Stream) endSearch(sr *search, found bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.search != sr {
		return
	}
	s.search = nil
	if found {
		s.want = sr.after
	}
}

// maxLine is how many bytes without a newline count as a line, so output
// with no newlines can't be read without limit. A search looks at lines up
// to maxSearchLine bytes long.
const (
	maxLine       = 1024
	maxSearchLine = 1 << 20
)

// Handler receives what a Stream reads.
type Handler struct {
	Out func(data []byte)
	// Paused: it has read all the lines wanted, and waits for More or
	// Search.
	Paused func(lines int)
	// Found: a search ended, with a match at line line (counting from 1), or
	// none within its limit or before the end.
	Found func(line int, found bool)
}

// Run reads until the end of the output or Close, passing what it reads to
// h. It returns whether it reached the end, and how many lines it read.
func (s *Stream) Run(h Handler) (eof bool, lines int) {
	defer s.Close()
	buf := make([]byte, 32<<10)
	var rest []byte // read but not yet passed on
	out := func(b []byte) {
		if len(b) > 0 {
			h.Out(b)
			_, n := cut(b, len(b))
			lines += n
		}
	}
	for {
		s.mu.Lock()
		if s.idle() {
			s.mu.Unlock()
			h.Paused(lines)
			s.mu.Lock()
			for s.idle() {
				s.cond.Wait()
			}
		}
		closed, want, sr := s.closed, s.want, s.search
		s.mu.Unlock()
		if closed {
			return false, lines
		}

		// A search looks at whole lines, so it reads on until it has one.
		if len(rest) == 0 || (sr != nil && bytes.IndexByte(rest, '\n') < 0 && len(rest) < maxSearchLine) {
			n, _ := s.f.Read(buf)
			if n > 0 {
				rest = append(rest, buf[:n]...)
				continue
			}
			s.mu.Lock()
			closed = s.closed
			s.mu.Unlock()
			if closed {
				return false, lines
			}
			// The end (or a read error): what's left is the last line.
			if sr != nil {
				found := len(rest) > 0 && sr.match(plain(rest))
				out(rest)
				s.endSearch(sr, found)
				if found {
					h.Found(lines, true)
				} else {
					h.Found(0, false)
				}
			} else {
				out(rest)
			}
			return true, lines
		}

		if sr != nil {
			i, found := 0, false
			for !found && sr.read < sr.limit {
				k := bytes.IndexByte(rest[i:], '\n')
				if k < 0 {
					if len(rest)-i < maxSearchLine {
						break
					}
					k = len(rest) - i - 1
				}
				found = sr.match(plain(rest[i : i+k]))
				i += k + 1
				sr.read++
			}
			out(rest[:i])
			rest = rest[i:]
			switch {
			case found:
				s.endSearch(sr, true)
				h.Found(lines, true)
			case sr.read >= sr.limit:
				s.endSearch(sr, false)
				h.Found(0, false)
			}
			continue
		}

		piece, n := cut(rest, want)
		rest = rest[len(piece):]
		h.Out(piece)
		lines += n
		s.mu.Lock()
		s.want -= n
		s.mu.Unlock()
	}
}

// Matcher returns whether a line contains query, ignoring case unless query
// has a capital letter. (The client matches the same way.)
func Matcher(query string) func(line string) bool {
	if strings.ToLower(query) != query {
		return func(line string) bool { return strings.Contains(line, query) }
	}
	return func(line string) bool { return strings.Contains(strings.ToLower(line), query) }
}

// plain is a line's text as shown: without escape sequences, and with
// backspace overstrikes (man's bold and underline) applied.
func plain(b []byte) string {
	var sc vt.Scanner
	out := make([]byte, 0, len(b))
	for _, c := range b {
		if sc.Step(c) {
			continue
		}
		if _, pending := sc.Pending(); pending {
			continue
		}
		switch {
		case c == '\b':
			if len(out) > 0 {
				_, size := utf8.DecodeLastRune(out)
				out = out[:len(out)-size]
			}
		case c == '\t':
			out = append(out, c)
		case c < 0x20 || c == 0x7f:
		default:
			out = append(out, c)
		}
	}
	return string(out)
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
