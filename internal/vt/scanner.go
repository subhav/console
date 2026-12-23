// Package vt parses terminal output: text, control characters and escape
// sequences.
//
// It is a parser, not a terminal emulator: it says what each piece of output
// is and where it starts and ends, and leaves acting on it to its callers,
// such as the renderer (package lines) and the code that finds our markers.
//
// The states follow the DEC ANSI parser at https://vt100.net/emu/dec_ansi_parser,
// which defines a transition for every byte in every state, so the scanner
// never gets stuck. 8-bit C1 controls aren't supported: in UTF-8 output, bytes
// 0x80 and above are always text.
package vt

import (
	"slices"
	"strconv"
)

// Kind is the kind of a dispatched sequence.
type Kind uint8

const (
	ESC Kind = iota + 1 // ESC <intermediates> <final>, e.g. ESC 7
	CSI                 // ESC [ <private> <params> <intermediates> <final>
	OSC                 // ESC ] <data> (BEL | ESC \)
	DCS                 // ESC P ... ST, and SOS, PM and APC strings; contents ignored
)

// Sequence describes the sequence most recently dispatched. Its slices are
// only valid until the next call to Step.
type Sequence struct {
	Kind Kind
	// Stream offsets of the sequence's first byte (the ESC) and one past its
	// last byte.
	Start, End int64

	Private       byte   // CSI: '<', '=', '>' or '?' before the parameters, or 0
	Params        []byte // CSI: raw parameter bytes, e.g. "1;31"
	Intermediates []byte // ESC and CSI: bytes 0x20-0x2f before the final byte
	Final         byte   // ESC and CSI
	Data          []byte // OSC: everything between "ESC ]" and the terminator
	// Truncated is set if Params, Intermediates or Data overflowed and were
	// cut short.
	Truncated bool
}

type state uint8

const (
	ground state = iota
	escape
	escapeIntermediate
	csi
	csiIgnore // malformed CSI: consume until the final byte
	oscString
	ignoreString // DCS, SOS, PM, APC
	stringEsc    // ESC inside a string: ST if followed by '\'
)

const (
	maxParams = 64
	maxData   = 8192 // for a long URL, in an OSC 8 link or a browse marker
)

// Scanner is fed one byte at a time. The zero value is ready to use.
type Scanner struct {
	Seq Sequence

	pos        int64 // offset of the next byte
	state      state
	stringKind Kind // OSC or DCS, while in a string state

	params        [maxParams]byte
	intermediates [4]byte
	data          [maxData]byte
}

// Found is what Next found.
type Found uint8

const (
	More    Found = iota // part of a sequence not finished yet, or malformed
	Text                 // printable text: no control characters
	Control              // a control character (C0 or DEL), its last byte
	Seq                  // a sequence, described by s.Seq
)

// Next consumes the start of p, at least one byte, and says what it was:
// Text is p[:n]; a Control is p[n-1], which may come in the middle of a
// sequence, as a terminal executes it there; a Seq ends at p[n-1]. Text may
// end in the middle of a UTF-8 character, which the next Text continues.
func (s *Scanner) Next(p []byte) (n int, found Found) {
	if s.state == ground {
		for n < len(p) && p[n] >= 0x20 && p[n] != 0x7f {
			n++
		}
		if n > 0 {
			s.pos += int64(n)
			return n, Text
		}
	}
	for i, c := range p {
		// Inside a sequence, but for a string, C0 controls are executed;
		// CAN and SUB, anywhere, also end it.
		inString := s.state == oscString || s.state == ignoreString
		control := c < 0x20 && c != 0x1b && (!inString || c == 0x18 || c == 0x1a) ||
			c == 0x7f && s.state == ground
		if s.Step(c) {
			return i + 1, Seq
		}
		if control {
			return i + 1, Control
		}
		if s.state == ground {
			return i + 1, More // a malformed sequence ended
		}
	}
	return len(p), More
}

// Step advances by one byte. It reports whether that byte completed a
// sequence, which is then described by s.Seq.
func (s *Scanner) Step(c byte) bool {
	pos := s.pos
	s.pos++

	// CAN and SUB abort any sequence; ESC starts a new one, except inside
	// a string, where it may begin the terminator.
	switch {
	case c == 0x18 || c == 0x1a:
		s.state = ground
		return false
	case c == 0x1b && s.state != oscString && s.state != ignoreString:
		s.begin(pos)
		return false
	}

	switch s.state {
	case ground:
		return false

	case escape:
		switch {
		case c < 0x20, c == 0x7f:
			return false // controls are executed and don't affect the sequence
		case c <= 0x2f:
			s.collectIntermediate(c)
			s.state = escapeIntermediate
		case c == '[':
			s.state = csi
		case c == ']':
			s.state, s.stringKind = oscString, OSC
		case c == 'P', c == 'X', c == '^', c == '_':
			s.state, s.stringKind = ignoreString, DCS
		default:
			return s.dispatch(ESC, c)
		}

	case escapeIntermediate:
		switch {
		case c < 0x20, c == 0x7f:
		case c <= 0x2f:
			s.collectIntermediate(c)
		default:
			return s.dispatch(ESC, c)
		}

	case csi:
		switch {
		case c < 0x20, c == 0x7f:
		case c >= 0x3c && c <= 0x3f: // private marker: only valid first
			if len(s.Seq.Params) == 0 && s.Seq.Private == 0 && len(s.Seq.Intermediates) == 0 {
				s.Seq.Private = c
			} else {
				s.state = csiIgnore
			}
		case c >= 0x30 && c <= 0x3b: // digits, ':' and ';'
			if len(s.Seq.Intermediates) > 0 {
				s.state = csiIgnore
			} else if len(s.Seq.Params) < maxParams {
				s.Seq.Params = append(s.Seq.Params, c)
			} else {
				s.Seq.Truncated = true
			}
		case c <= 0x2f:
			s.collectIntermediate(c)
		default:
			return s.dispatch(CSI, c)
		}

	case csiIgnore:
		if c >= 0x40 && c <= 0x7e {
			s.state = ground
		}

	case oscString, ignoreString:
		switch c {
		case 0x07: // BEL, which xterm accepts in place of ST
			return s.dispatch(s.stringKind, 0)
		case 0x1b:
			s.state = stringEsc
		default:
			if s.stringKind == OSC && c >= 0x20 {
				if len(s.Seq.Data) < maxData {
					s.Seq.Data = append(s.Seq.Data, c)
				} else {
					s.Seq.Truncated = true
				}
			}
		}

	case stringEsc:
		if c == '\\' {
			return s.dispatch(s.stringKind, 0)
		}
		// Not ST: the string is abandoned, and the ESC starts a new
		// sequence with this byte as its second.
		s.begin(pos - 1)
		s.pos--
		return s.Step(c)
	}
	return false
}

// Pending reports the offset where an unfinished sequence starts.
func (s *Scanner) Pending() (start int64, ok bool) {
	if s.state == ground {
		return 0, false
	}
	return s.Seq.Start, true
}

func (s *Scanner) begin(pos int64) {
	s.state = escape
	s.Seq = Sequence{
		Start:         pos,
		Params:        s.params[:0],
		Intermediates: s.intermediates[:0],
		Data:          s.data[:0],
	}
}

func (s *Scanner) collectIntermediate(c byte) {
	if len(s.Seq.Intermediates) < len(s.intermediates) {
		s.Seq.Intermediates = append(s.Seq.Intermediates, c)
	} else {
		s.Seq.Truncated = true
	}
}

func (s *Scanner) dispatch(k Kind, final byte) bool {
	s.state = ground
	s.Seq.Kind = k
	s.Seq.Final = final
	s.Seq.End = s.pos
	return true
}

// AltScreen reports whether seq switches to (on) or from (off) the alternate
// screen buffer, which full-screen programs use: CSI ? 1049 h, or the older
// modes 47 and 1047.
func (seq *Sequence) AltScreen() (on, ok bool) {
	return seq.SetsMode("1049", "47", "1047")
}

// ErasesScreen reports whether seq erases the whole screen: CSI 2 J.
func (seq *Sequence) ErasesScreen() bool {
	return seq.IsCSI('J') && string(seq.Params) == "2"
}

// SavesCursor reports whether seq saves where the cursor is: ESC 7, or CSI s.
func (seq *Sequence) SavesCursor() bool {
	return seq.Kind == ESC && len(seq.Intermediates) == 0 && seq.Final == '7' ||
		seq.IsCSI('s') && len(seq.Params) == 0
}

// RestoresCursor reports whether seq moves the cursor to where it was saved:
// ESC 8, or CSI u.
func (seq *Sequence) RestoresCursor() bool {
	return seq.Kind == ESC && len(seq.Intermediates) == 0 && seq.Final == '8' ||
		seq.IsCSI('u') && len(seq.Params) == 0
}

// IsCSI reports whether seq is CSI <params> <final>, not a private one or one
// with intermediates.
func (seq *Sequence) IsCSI(final byte) bool {
	return seq.Kind == CSI && seq.Private == 0 && len(seq.Intermediates) == 0 && seq.Final == final
}

// Param is CSI parameter i, from 0, or def if it's missing, 0 or not a number.
func (seq *Sequence) Param(i, def int) int {
	params := splitParams(seq.Params)
	if i >= len(params) {
		return def
	}
	n, err := strconv.Atoi(params[i])
	if err != nil || n == 0 {
		return def
	}
	return n
}

// SetsMode reports whether seq sets (on) or resets (off) any of the DEC
// private modes.
func (seq *Sequence) SetsMode(modes ...string) (on, ok bool) {
	set, on := seq.Modes()
	for _, m := range set {
		if slices.Contains(modes, m) {
			return on, true
		}
	}
	return false, false
}

// Modes are the DEC private modes seq sets (on) or resets, if any:
// CSI ? <mode> ; ... h, or l.
func (seq *Sequence) Modes() (modes []string, on bool) {
	if seq.Kind != CSI || seq.Private != '?' || len(seq.Intermediates) != 0 ||
		(seq.Final != 'h' && seq.Final != 'l') {
		return nil, false
	}
	return splitParams(seq.Params), seq.Final == 'h'
}

func splitParams(b []byte) []string {
	var out []string
	start := 0
	for i := 0; i <= len(b); i++ {
		if i == len(b) || b[i] == ';' {
			out = append(out, string(b[start:i]))
			start = i + 1
		}
	}
	return out
}
