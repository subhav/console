package shell

import (
	"bytes"
	"fmt"
	"strconv"
	"unicode/utf8"

	"github.com/raggedy/console/internal/vt"
)

// markerID is the OSC number of the sequences written around each command's
// output (see marker). The pager writes ESC ] 6973 ; page ; <pid> BEL, and the
// same with page-end, around paged output (see pager.Marker).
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
	// full screen, after the output up to and including the switch.
	// Optional.
	//
	// Nearly all such programs use the alternate screen. top doesn't: it
	// takes the main one, erasing it with the cursor hidden and the arrow
	// keys set for itself, till it sets them back. Prompts, which erase it at
	// Ctrl-L, show the cursor; and clear sets nothing.
	screen func(id int, on bool)
	// page is called when paged output starts or ends, with the pid the
	// marker gave (0 if none). Optional.
	page func(id, pid int, end bool)
	// open is called when the browser asks to open url, with openKey (see
	// browse.Marker). Optional.
	open    func(id int, url string)
	openKey []byte
	// query is called with each other sequence, which may be a query to
	// answer, except while the program uses the full screen, whose
	// terminal answers (the client's). Optional.
	query  func(id int, seq *vt.Sequence)
	full   bool // on the full screen
	main   bool // which is the main one, taken
	hidden bool // the cursor
	// keys is called when the running program changes how it wants keys
	// sent, after the output up to and including the change. Each command
	// starts with neither mode. Optional.
	keys    func(k Keys)
	keyMode Keys // the last
	// report is called with what programs say they're doing (vt.Report), on
	// the full screen or not. The output keeps it, to be ignored. Optional.
	report func(id int, r vt.Report)
}

func newSplitter(nonce string, output func(id int, data []byte), done func(id int)) *splitter {
	return &splitter{nonce: []byte(nonce), output: output, done: done}
}

func (s *splitter) Write(p []byte) {
	for len(p) > 0 {
		n, found := s.sc.Next(p)
		s.buf = append(s.buf, p[:n]...)
		if found == vt.Seq && s.report != nil {
			if r, ok := s.sc.Seq.Report(); ok {
				s.report(s.cur, r)
			}
		}
		// One that started in what was passed on already is too long for ours.
		if found == vt.Seq && s.sc.Seq.Start >= s.base {
			s.sequence(&s.sc.Seq)
		}
		p = p[n:]
	}

	// Emit everything except an unfinished escape sequence that could still
	// be a marker, and an incomplete UTF-8 sequence.
	end := s.base + int64(len(s.buf))
	if start, ok := s.sc.Pending(); ok && start >= s.base && (end-start <= maxMarkerLen ||
		// The browser's, with a URL, may be longer.
		s.open != nil && end-start <= maxOpenLen && bytes.HasPrefix(s.buf[start-s.base:], openPrefix)) {
		end = start
	}
	end -= int64(incompleteUTF8(s.buf[:end-s.base]))
	s.emitTo(end)
}

// sequence follows an escape sequence that has just ended, and takes it out of
// the output if it's a marker.
func (s *splitter) sequence(seq *vt.Sequence) {
	if url, ok := s.openMarker(seq); ok {
		s.emitTo(seq.Start)
		s.discardTo(seq.End)
		s.open(s.cur, url)
		return
	}
	if kind, id, ok := s.marker(seq); ok {
		s.emitTo(seq.Start)
		s.discardTo(seq.End)
		switch kind {
		case "start":
			s.cur = id
			s.keyMode, s.hidden = Keys{ID: id}, false
			if s.start != nil {
				s.start(id)
			}
		case "done":
			s.cur = 0
			s.full, s.main = false, false // a program that ends on it leaves it
			s.keyMode, s.hidden = Keys{}, false
			s.done(id)
		case "page", "page-end":
			s.page(s.cur, id, kind == "page-end")
		}
		return
	}
	if on, ok := seq.AltScreen(); ok {
		s.main = false
		s.setScreen(seq, on)
		return
	}
	if on, ok := seq.SetsMode("25"); ok {
		s.hidden = !on
	}
	s.setKeys(seq)
	switch {
	case !s.full && s.cur != 0 && s.hidden && s.keyMode.AppCursor && seq.ErasesScreen():
		s.main = true
		s.setScreen(seq, true)
	case s.main && !s.keyMode.AppCursor:
		s.main = false
		s.setScreen(seq, false)
	case s.query != nil && (!s.full || seq.ReportQuery()): // which the client's doesn't know
		s.query(s.cur, seq)
	}
}

// setKeys follows seq's changes to the key modes, if it makes any.
func (s *splitter) setKeys(seq *vt.Sequence) {
	k := s.keyMode
	if on, ok := seq.SetsMode("1"); ok {
		k.AppCursor = on
	}
	if on, ok := seq.SetsMode("2004"); ok {
		k.BracketedPaste = on
	}
	if k == s.keyMode {
		return
	}
	s.keyMode = k
	if s.keys != nil && s.cur != 0 {
		s.emitTo(seq.End)
		s.keys(k)
	}
}

// setScreen has the program on the full screen, or off it, from the end of seq.
func (s *splitter) setScreen(seq *vt.Sequence, on bool) {
	s.full = on
	if s.screen != nil {
		s.emitTo(seq.End)
		s.screen(s.cur, on)
	}
}

// maxOpenLen bounds how long an unfinished browser's marker is held back:
// as long as the scanner keeps of one.
const maxOpenLen = 8192

var openPrefix = []byte("\x1b]" + markerID + ";open;")

// openMarker parses the browser's marker, "6973;open;<key>;<url>", if it
// has the key.
func (s *splitter) openMarker(seq *vt.Sequence) (url string, ok bool) {
	if s.open == nil || seq.Kind != vt.OSC || seq.Truncated {
		return "", false
	}
	parts := bytes.SplitN(seq.Data, []byte(";"), 4)
	if len(parts) != 4 || string(parts[0]) != markerID || string(parts[1]) != "open" || !bytes.Equal(parts[2], s.openKey) {
		return "", false
	}
	return string(parts[3]), true
}

// marker is the sequence that starts ("start") or ends ("done") the output of
// command id, written to its terminal and stderr.
func marker(kind, nonce, id string) string {
	return fmt.Sprintf("\x1b]%s;%s;%s;%s\a", markerID, kind, nonce, id)
}

// marker parses one of our OSC markers.
func (s *splitter) marker(seq *vt.Sequence) (kind string, id int, ok bool) {
	if seq.Kind != vt.OSC {
		return "", 0, false
	}
	parts := bytes.Split(seq.Data, []byte(";"))
	if len(parts) < 2 || string(parts[0]) != markerID {
		return "", 0, false
	}
	switch kind = string(parts[1]); {
	case (kind == "start" || kind == "done") && len(parts) == 4 && bytes.Equal(parts[2], s.nonce):
		id, err := strconv.Atoi(string(parts[3]))
		return kind, id, err == nil
	case (kind == "page" || kind == "page-end") && len(parts) <= 3 && s.page != nil:
		// The pid is optional.
		pid := 0
		if len(parts) == 3 && len(parts[2]) > 0 {
			var err error
			if pid, err = strconv.Atoi(string(parts[2])); err != nil || pid < 0 {
				return "", 0, false
			}
		}
		return kind, pid, true
	}
	return "", 0, false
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
