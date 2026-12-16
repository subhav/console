package bash

import (
	"bytes"
	"strconv"
	"unicode/utf8"
)

// markerPrefix starts the OSC sequences that server.bash writes around each
// command's output: ESC ] 6973 ; <kind> ; <nonce> ; <id> BEL
const markerPrefix = "\x1b]6973;"

// maxMarkerLen bounds how long we wait for a marker's BEL before deciding the
// bytes were ordinary output that happened to look like a marker's start.
const maxMarkerLen = 128

// splitter turns one output stream (the pty, or the stderr pipe) into chunks
// attributed to command IDs, using the start/done markers. Output outside any
// command, like startup messages or job notifications, gets ID 0.
//
// It also holds back incomplete UTF-8 sequences and partial markers at the end
// of a read, so a chunk never ends in the middle of either.
type splitter struct {
	nonce  []byte
	buf    []byte
	cur    int
	output func(id int, data []byte)
	start  func(id int) // optional
	done   func(id int)
}

func newSplitter(nonce string, output func(id int, data []byte), done func(id int)) *splitter {
	return &splitter{nonce: []byte(nonce), output: output, done: done}
}

func (s *splitter) Write(p []byte) {
	s.buf = append(s.buf, p...)
	for {
		i := bytes.Index(s.buf, []byte(markerPrefix))
		if i < 0 {
			s.flush(len(s.buf) - holdBack(s.buf))
			return
		}
		s.flush(i)

		end := bytes.IndexByte(s.buf, '\a')
		if end < 0 {
			if len(s.buf) < maxMarkerLen {
				return // wait for the rest of the marker
			}
			end = 0 // not a marker after all
		}
		if end > 0 && s.marker(s.buf[len(markerPrefix):end]) {
			s.buf = s.buf[end+1:]
			continue
		}
		// Not one of ours: pass the ESC through as output and keep scanning.
		s.emit(s.buf[:1])
		s.buf = s.buf[1:]
	}
}

// marker handles "<kind>;<nonce>;<id>" and reports whether it was valid.
func (s *splitter) marker(body []byte) bool {
	parts := bytes.Split(body, []byte(";"))
	if len(parts) != 3 || !bytes.Equal(parts[1], s.nonce) {
		return false
	}
	id, err := strconv.Atoi(string(parts[2]))
	if err != nil {
		return false
	}
	switch string(parts[0]) {
	case "start":
		s.cur = id
		if s.start != nil {
			s.start(id)
		}
	case "done":
		s.cur = 0
		s.done(id)
	default:
		return false
	}
	return true
}

// flush emits the first n bytes of the buffer.
func (s *splitter) flush(n int) {
	if n > 0 {
		s.emit(s.buf[:n])
		s.buf = s.buf[n:]
	}
}

func (s *splitter) emit(p []byte) {
	if len(p) > 0 {
		s.output(s.cur, bytes.Clone(p))
	}
}

// holdBack returns how many bytes at the end of b to keep for the next write:
// a possible start of a marker, or an incomplete UTF-8 sequence.
func holdBack(b []byte) int {
	for n := min(len(markerPrefix)-1, len(b)); n > 0; n-- {
		if bytes.HasPrefix([]byte(markerPrefix), b[len(b)-n:]) {
			return n
		}
	}
	// Look back at most 3 bytes for the start of a multi-byte rune.
	for n := 1; n <= 3 && n <= len(b); n++ {
		c := b[len(b)-n]
		if c < utf8.RuneSelf {
			return 0
		}
		if utf8.RuneStart(c) {
			if utf8.FullRune(b[len(b)-n:]) {
				return 0
			}
			return n
		}
	}
	return 0
}
