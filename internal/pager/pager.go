// Package pager stands in for a terminal pager such as less.
//
// Programs like git pipe long output through $PAGER. Here $PAGER runs this
// package's Main, which writes a marker to the terminal saying that paged
// output follows, copies its input to the terminal like cat, and writes
// another marker at the end. The server, reading the terminal, passes what
// comes between the markers to a Stream, which hands it on only as far as the
// client has scrolled. Unread, it fills the Stream's buffer, then the
// terminal's, and the program blocks in its writes until more is wanted, as
// it would with less. Quitting signals Main, which exits, so the program's
// next write fails the way it does when less quits.
package pager

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unicode/utf8"

	"golang.org/x/sys/unix"

	"github.com/raggedy/console/internal/vt"
)

// Name is the name the pager is run by: that of a link to the program
// that runs Main (see shell.Options.Pager).
const Name = "console-pager"

// Invoked reports whether this program was run as the pager, by Name.
func Invoked() bool {
	return len(os.Args) > 0 && filepath.Base(os.Args[0]) == Name
}

// Marker is the sequence that starts (kind "page") or ends ("page-end") paged
// output: an OSC, like the markers around commands. Any program can write
// one. pid, if not 0, is the process to send SIGTERM to when the user is done
// reading, as when quitting less; the console only signals it while it's in
// the terminal's foreground process group.
func Marker(kind string, pid int) string {
	return fmt.Sprintf("\x1b]6973;%s;%d\a", kind, pid)
}

// Main is the pager program. Writing to a terminal, it marks its input as
// paged output and copies it until the input ends or SIGTERM asks it to
// quit. (A terminal other than the console ignores the markers.) Into a file,
// it just copies, like cat.
func Main() int {
	if _, err := unix.IoctlGetTermios(1, unix.TCGETS); err != nil {
		if _, err := io.Copy(os.Stdout, os.Stdin); err != nil {
			return 1
		}
		return 0
	}
	pid := os.Getpid()
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM)
	os.Stdout.WriteString(Marker("page", pid))

	// Writes are whole and in order: one under way finishes (the server
	// discards what it no longer wants), then nothing more after quitting.
	var mu sync.Mutex
	quitting := false
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		buf := make([]byte, 32<<10)
		for {
			n, err := os.Stdin.Read(buf)
			if n > 0 {
				mu.Lock()
				if !quitting {
					os.Stdout.Write(buf[:n])
				}
				mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()
	select {
	case <-ended:
		mu.Lock()
	case <-quit:
		mu.Lock()
		quitting = true
	}
	os.Stdout.WriteString(Marker("page-end", pid))
	// Exiting closes the input, so the program's next write fails.
	return 0
}

// bufferSize is how much paged output a Stream holds beyond what it has
// handed on. Output that fits doesn't hold up its program, which can finish.
const bufferSize = 1 << 20

// buffer is a pipe in memory: Write blocks while it's full.
type buffer struct {
	mu     sync.Mutex
	cond   *sync.Cond
	data   []byte
	eof    bool // no more writes
	closed bool // no more reads: writes are discarded
}

func newBuffer() *buffer {
	b := &buffer{}
	b.cond = sync.NewCond(&b.mu)
	return b
}

func (b *buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for len(b.data) >= bufferSize && !b.closed {
		b.cond.Wait()
	}
	if !b.closed && !b.eof {
		b.data = append(b.data, p...)
		b.cond.Broadcast()
	}
	return len(p), nil
}

func (b *buffer) Read(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for len(b.data) == 0 && !b.eof && !b.closed {
		b.cond.Wait()
	}
	if b.closed {
		return 0, io.ErrClosedPipe
	}
	if len(b.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p, b.data)
	b.data = b.data[n:]
	b.cond.Broadcast()
	return n, nil
}

// closeWrite ends the input: reads return EOF once it's all read.
func (b *buffer) closeWrite() {
	b.mu.Lock()
	b.eof = true
	b.mu.Unlock()
	b.cond.Broadcast()
}

func (b *buffer) Close() error {
	b.mu.Lock()
	b.closed = true
	b.data = nil
	b.mu.Unlock()
	b.cond.Broadcast()
	return nil
}

// Stream passes on paged output as far as wanted: Write puts output in, and
// Run hands it on.
type Stream struct {
	f      io.ReadCloser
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

// NewStream makes a Stream that wants lines lines at first.
func NewStream(lines int) *Stream {
	return newStream(newBuffer(), lines)
}

func newStream(f io.ReadCloser, lines int) *Stream {
	s := &Stream{f: f, want: lines}
	s.cond = sync.NewCond(&s.mu)
	return s
}

// Write adds paged output. It blocks while the Stream holds as much as it
// will, and discards output once the Stream is closed.
func (s *Stream) Write(p []byte) (int, error) {
	if b, ok := s.f.(*buffer); ok {
		return b.Write(p)
	}
	return len(p), nil
}

// EndInput says the paged output has ended: Run reads to its end.
func (s *Stream) EndInput() {
	if b, ok := s.f.(*buffer); ok {
		b.closeWrite()
	}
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

// Close stops passing output on, and discards what's written after.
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
