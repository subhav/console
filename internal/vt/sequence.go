package vt

import (
	"slices"
	"strconv"
	"strings"
)

// Kind is the kind of a sequence.
type Kind uint8

const (
	ESC Kind = iota + 1 // ESC <intermediates> <final>, e.g. ESC 7
	CSI                 // ESC [ <private> <params> <intermediates> <final>
	OSC                 // ESC ] <data> (BEL | ESC \)
	DCS                 // ESC P ... ST, and SOS, PM and APC strings; contents ignored
)

// Sequence describes an escape sequence. Its slices are only valid until the
// scanner that found it is given more.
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
	// Truncated is set if Params, Intermediates or Data were too long to keep
	// whole.
	Truncated bool
}

func (seq *Sequence) isESC(final byte) bool {
	return seq.Kind == ESC && len(seq.Intermediates) == 0 && seq.Final == final
}

// IsCSI reports whether seq is CSI <params> <final>, not a private one or one
// with intermediates.
func (seq *Sequence) IsCSI(final byte) bool {
	return seq.Kind == CSI && seq.Private == 0 && len(seq.Intermediates) == 0 && seq.Final == final
}

// maxParam is more than any parameter means, and can be added to.
const maxParam = 1 << 30

// Param is CSI parameter i, from 0, or def if it's missing or 0.
func (seq *Sequence) Param(i, def int) int {
	params := splitParams(seq.Params)
	if i >= len(params) {
		return def
	}
	n, _ := strconv.Atoi(params[i]) // the largest int, if it's larger
	if n == 0 {
		return def
	}
	return min(n, maxParam)
}

func splitParams(params []byte) []string { return strings.Split(string(params), ";") }

// ErasesScreen reports whether seq erases the whole screen: CSI 2 J.
func (seq *Sequence) ErasesScreen() bool {
	return seq.IsCSI('J') && string(seq.Params) == "2"
}

// SavesCursor reports whether seq saves where the cursor is: ESC 7, or CSI s.
func (seq *Sequence) SavesCursor() bool {
	return seq.isESC('7') || seq.IsCSI('s') && len(seq.Params) == 0
}

// RestoresCursor reports whether seq moves the cursor to where it was saved:
// ESC 8, or CSI u.
func (seq *Sequence) RestoresCursor() bool {
	return seq.isESC('8') || seq.IsCSI('u') && len(seq.Params) == 0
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

// AltScreen reports whether seq switches to (on) or from (off) the alternate
// screen buffer, which full-screen programs use: CSI ? 1049 h, or the older
// modes 47 and 1047.
func (seq *Sequence) AltScreen() (on, ok bool) {
	return seq.SetsMode("1049", "47", "1047")
}
