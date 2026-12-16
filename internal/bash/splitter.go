package bash

import (
	"bytes"
	"strconv"
	"unicode/utf8"

	"github.com/raggedy/console/internal/vt"
)

// markerID is the OSC number of the sequences that server.bash writes around
// each command's output: ESC ] 6973 ; <kind> ; <nonce> ; <id> BEL. The pager
// writes the same around paged output, with its own token and its pid (see
// pager.Marker).
const markerID = "6973"

// maxMarkerLen bounds how long an unfinished escape sequence is held back in
// case it's a marker. Anything longer is passed through as it arrives.
const maxMarkerLen = 64

// splitter turns one output stream (the pty, or the stderr pipe) into chunks
// attributed to command IDs, using the start/done markers, and removes the
// markers. Output outside any command, like startup messages or job
// notifications, gets ID 0.
//
// It never ends a chunk in the middle of a UTF-8 sequence or of a short
// escape sequence, so the client never has to reassemble them.
type splitter struct {
	nonce []byte
	sc    vt.Scanner
	buf   []byte // bytes not yet emitted
	base  int64  // stream offset of buf[0]
	cur   int

	output func(id int, data []byte)
	start  func(id int) // optional
	done   func(id int)
	// screen is called when the running program switches to or from the
	// alternate screen, after the output up to and including the switch.
	// Optional.
	screen func(id int, alternate bool)
	// page is called when the pager with process ID pid starts or ends paged
	// output, which page markers with pagerToken bracket. Optional.
	page       func(id, pid int, end bool)
	pagerToken []byte
}

func newSplitter(nonce string, output func(id int, data []byte), done func(id int)) *splitter {
	return &splitter{nonce: []byte(nonce), output: output, done: done}
}

func (s *splitter) Write(p []byte) {
	for _, c := range p {
		s.buf = append(s.buf, c)
		if !s.sc.Step(c) {
			continue
		}
		seq := &s.sc.Seq
		if seq.Start < s.base {
			continue // started before bytes we already passed through
		}
		if kind, id, ok := s.marker(seq); ok {
			s.emitTo(seq.Start)
			s.discardTo(seq.End)
			switch kind {
			case "start":
				s.cur = id
				if s.start != nil {
					s.start(id)
				}
			case "done":
				s.cur = 0
				s.done(id)
			case "page", "page-end":
				s.page(s.cur, id, kind == "page-end")
			}
		} else if on, ok := seq.AltScreen(); ok && s.screen != nil {
			s.emitTo(seq.End)
			s.screen(s.cur, on)
		}
	}

	// Emit everything except an unfinished escape sequence that could still
	// be a marker, and an incomplete UTF-8 sequence.
	end := s.base + int64(len(s.buf))
	if start, ok := s.sc.Pending(); ok && start >= s.base && end-start <= maxMarkerLen {
		end = start
	}
	end -= int64(incompleteUTF8(s.buf[:end-s.base]))
	s.emitTo(end)
}

// marker parses one of our OSC markers: "6973;<kind>;<nonce>;<id>".
func (s *splitter) marker(seq *vt.Sequence) (kind string, id int, ok bool) {
	if seq.Kind != vt.OSC {
		return "", 0, false
	}
	parts := bytes.Split(seq.Data, []byte(";"))
	if len(parts) != 4 || string(parts[0]) != markerID {
		return "", 0, false
	}
	id, err := strconv.Atoi(string(parts[3]))
	if err != nil {
		return "", 0, false
	}
	switch kind = string(parts[1]); kind {
	case "start", "done":
		ok = bytes.Equal(parts[2], s.nonce)
	case "page", "page-end":
		ok = s.page != nil && len(s.pagerToken) > 0 && bytes.Equal(parts[2], s.pagerToken) && id > 0
	}
	return kind, id, ok
}

// emitTo emits buffered bytes up to stream offset off.
func (s *splitter) emitTo(off int64) {
	n := int(off - s.base)
	if n > 0 {
		s.output(s.cur, bytes.Clone(s.buf[:n]))
	}
	s.discardTo(off)
}

func (s *splitter) discardTo(off int64) {
	n := int(off - s.base)
	if n <= 0 {
		return
	}
	s.buf = append(s.buf[:0], s.buf[n:]...)
	s.base = off
}

// incompleteUTF8 returns the length of an incomplete UTF-8 sequence at the end
// of b, or 0.
func incompleteUTF8(b []byte) int {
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
