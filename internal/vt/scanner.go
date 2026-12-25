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

// Control characters that the parser itself acts on.
const (
	bel = 0x07
	can = 0x18
	sub = 0x1a
	esc = 0x1b
	del = 0x7f
)

type state uint8

const (
	ground state = iota
	escape
	escapeIntermediate
	csi
	csiIgnore // malformed CSI: consume until the final byte
	str       // OSC and DCS, which Seq.Kind says
	strEscape // ESC inside a string: ST if followed by '\'
)

const (
	maxParams        = 64
	maxIntermediates = 4
	maxData          = 8192 // for a long URL, in an OSC 8 link or a browse marker
)

// Scanner finds what's in output, given to it in parts that may end anywhere.
// The zero value is ready to use.
type Scanner struct {
	Seq Sequence // the last sequence found

	pos   int64 // offset of the next byte
	state state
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
		for n < len(p) && p[n] >= 0x20 && p[n] != del {
			n++
		}
		if n > 0 {
			s.pos += int64(n)
			return n, Text
		}
	}
	for i, c := range p {
		// A string's C0 controls are part of it, but for CAN and SUB.
		control := c < 0x20 && c != esc && (s.state != str || c == can || c == sub) ||
			c == del && s.state == ground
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

	inString := s.state == str || s.state == strEscape
	switch {
	case c == can || c == sub: // end any sequence
		s.state = ground
		return false
	case c == esc && !inString: // starts a new one, whatever came before
		s.begin(pos)
		return false
	case (c < 0x20 || c == del) && !inString:
		return false // executed by a terminal, even within a sequence, which goes on
	}

	switch s.state {
	case escape, escapeIntermediate:
		switch {
		case c <= 0x2f:
			s.keep(&s.Seq.Intermediates, c, maxIntermediates)
			s.state = escapeIntermediate
		case s.state == escapeIntermediate:
			return s.found(ESC, c)
		case c == '[':
			s.state = csi
		case c == ']':
			s.state, s.Seq.Kind = str, OSC
		case c == 'P', c == 'X', c == '^', c == '_':
			s.state, s.Seq.Kind = str, DCS
		default:
			return s.found(ESC, c)
		}

	case csi:
		switch {
		case c <= 0x2f:
			s.keep(&s.Seq.Intermediates, c, maxIntermediates)
		case c <= 0x3b: // digits, ':' and ';'
			if len(s.Seq.Intermediates) > 0 {
				s.state = csiIgnore
			} else {
				s.keep(&s.Seq.Params, c, maxParams)
			}
		case c <= 0x3f: // private marker: only valid first
			if len(s.Seq.Params) == 0 && s.Seq.Private == 0 && len(s.Seq.Intermediates) == 0 {
				s.Seq.Private = c
			} else {
				s.state = csiIgnore
			}
		default:
			return s.found(CSI, c)
		}

	case csiIgnore:
		if c >= 0x40 && c <= 0x7e {
			s.state = ground
		}

	case str:
		switch {
		case c == bel: // which xterm accepts in place of ST
			return s.found(s.Seq.Kind, 0)
		case c == esc:
			s.state = strEscape
		case c >= 0x20 && s.Seq.Kind == OSC:
			s.keep(&s.Seq.Data, c, maxData)
		}

	case strEscape:
		if c == '\\' {
			return s.found(s.Seq.Kind, 0)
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

// begin starts a sequence at an ESC, reusing the last one's memory.
func (s *Scanner) begin(pos int64) {
	s.state = escape
	s.Seq = Sequence{
		Start:         pos,
		Params:        s.Seq.Params[:0],
		Intermediates: s.Seq.Intermediates[:0],
		Data:          s.Seq.Data[:0],
	}
}

// keep appends a byte of the sequence to part, up to max of them.
func (s *Scanner) keep(part *[]byte, c byte, max int) {
	if len(*part) < max {
		*part = append(*part, c)
	} else {
		s.Seq.Truncated = true
	}
}

// found ends the sequence.
func (s *Scanner) found(k Kind, final byte) bool {
	s.state = ground
	s.Seq.Kind = k
	s.Seq.Final = final
	s.Seq.End = s.pos
	return true
}
