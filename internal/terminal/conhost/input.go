package conhost

import (
	"encoding/binary"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/raggedy/console/internal/vt"
)

// An event is what a console has for its programs to read: an INPUT_RECORD.
type event [20]byte

const (
	keyEvent    = 1
	resizeEvent = 4
)

// Keys held with another.
const (
	alt      = 0x2
	ctrl     = 0x8
	shift    = 0x10
	enhanced = 0x100 // one of those apart from the number pad
)

// key is a key going down, or up. char is 0 if it makes none.
func key(down bool, virtual, char uint16, held uint32) event {
	var e event
	le := binary.LittleEndian
	le.PutUint16(e[0:], keyEvent)
	if down {
		le.PutUint32(e[4:], 1)
	}
	le.PutUint16(e[8:], 1) // time
	le.PutUint16(e[10:], virtual)
	le.PutUint16(e[14:], char)
	le.PutUint32(e[16:], held)
	return e
}

// char is what a key types, as it goes down, or 0.
func (e *event) char() uint16 {
	if binary.LittleEndian.Uint16(e[0:]) != keyEvent || e[4] == 0 {
		return 0
	}
	return binary.LittleEndian.Uint16(e[14:])
}

func resized(cols, rows uint16) event {
	var e event
	le := binary.LittleEndian
	le.PutUint16(e[0:], resizeEvent)
	le.PutUint16(e[4:], cols)
	le.PutUint16(e[6:], rows)
	return e
}

// keyNames are the keys that terminals have sequences for, by their end, or number.
var keyNames = map[string]uint16{
	"A": 0x26, "B": 0x28, "C": 0x27, "D": 0x25, "H": 0x24, "F": 0x23, "P": 0x70, "Q": 0x71, "R": 0x72, "S": 0x73,
	"1": 0x24, "2": 0x2d, "3": 0x2e, "4": 0x23, "5": 0x21, "6": 0x22,
	"15": 0x74, "17": 0x75, "18": 0x76, "19": 0x77, "20": 0x78, "21": 0x79, "23": 0x7a, "24": 0x7b,
}

// A layout is which key types a character, and above the low byte, what's held with it:
// VkKeyScan.
type layout func(c uint16) uint16

// keys are what a terminal sends, as keys. With sequences, a program reads those as they
// are.
func (l layout) keys(text string, sequences bool) []event {
	var events []event
	press := func(virtual, char uint16, held uint32) {
		events = append(events, key(true, virtual, char, held), key(false, virtual, char, held))
	}
	chars := func(text string, with uint32) {
		for _, r := range text {
			if first, second := utf16.EncodeRune(r); first != utf8.RuneError {
				// Cygwin's runtime has the second follow the first at once.
				for _, down := range []bool{true, false} {
					events = append(events, key(down, 0, uint16(first), with), key(down, 0, uint16(second), with))
				}
				continue
			}
			c := uint16(r)
			if c == 0x7f && !sequences { // Backspace
				press(8, 8, with)
				continue
			}
			k, held := l(c), with
			if k>>8 > 7 { // none
				press(0, c, held)
				continue
			}
			for bit, h := range []uint32{shift, ctrl, alt} {
				if k>>8&(1<<bit) != 0 {
					held |= h
				}
			}
			press(k&0xff, c, held)
		}
	}
	if sequences {
		chars(text, 0)
		return events
	}
	var sc vt.Scanner
	held := ""
	for rest := []byte(text); len(rest) > 0; {
		n, found := sc.Next(rest)
		part := string(rest[:n])
		rest = rest[n:]
		if found == vt.More {
			held += part
			continue
		}
		part = held + part
		held = ""
		if found != vt.Seq {
			chars(part, 0)
			continue
		}
		name := string(sc.Seq.Final)
		if name == "~" {
			name, _, _ = strings.Cut(string(sc.Seq.Params), ";")
		}
		virtual, known := keyNames[name]
		switch {
		case sc.Seq.Kind == vt.CSI && known:
			with := sc.Seq.Param(1, 1) - 1 // Shift, Alt and Ctrl, by bits
			h := uint32(enhanced)
			for bit, held := range []uint32{shift, alt, ctrl} {
				if with&(1<<bit) != 0 {
					h |= held
				}
			}
			press(virtual, 0, h)
		case sc.Seq.Kind == vt.ESC:
			chars(strings.TrimPrefix(part, "\x1b"), alt)
		default:
			chars(part, 0)
		}
	}
	chars(held, 0) // Escape itself
	return events
}

// input is what's been typed, and isn't read.
type input struct {
	events []event
	rest   []byte // of a line that's been read in part
	wide   bool   // rest is UTF-16
}

// take takes up to n bytes for a program that reads text: of a line, with lines, or else
// of all there is. encode makes them what it reads. It reports whether there was any.
func (in *input) take(n int, lines, wide bool, encode func([]uint16) []byte) ([]byte, bool) {
	if len(in.rest) == 0 {
		var text []uint16
		used := len(in.events)
		for i := range in.events {
			c := in.events[i].char()
			if c == 0 {
				continue
			}
			if text = append(text, c); lines && c == '\r' {
				text = append(text, '\n')
				used = i + 1
				break
			}
		}
		if len(text) == 0 || lines && text[len(text)-1] != '\n' {
			return nil, false
		}
		in.events = slices.Delete(in.events, 0, used)
		in.rest, in.wide = encode(text), wide
	}
	n = min(n, len(in.rest))
	out := in.rest[:n]
	in.rest = in.rest[n:]
	return out, true
}

// clear is for us to drop it all, as the programs that could read it don't know of, and
// returns what its text was. It leaves a key's going up, if there was anything: one who has
// seen that there's input and is about to read it, as Cygwin's runtime does, would
// wait for more, with its other programs waiting for that.
func (in *input) clear() string {
	some := len(in.events) > 0
	text := in.drop()
	if some {
		in.events = []event{key(false, 0, 0, 0)}
	}
	return text
}

// drop drops it all, as a program asks, and returns what its text was.
func (in *input) drop() string {
	var text []uint16
	if in.wide {
		for i := 0; i+1 < len(in.rest); i += 2 {
			text = append(text, binary.LittleEndian.Uint16(in.rest[i:]))
		}
	} else {
		text = utf16.Encode([]rune(string(in.rest)))
	}
	for i := range in.events {
		if c := in.events[i].char(); c != 0 {
			text = append(text, c)
		}
	}
	*in = input{}
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(utf16.Decode(text)))
}
