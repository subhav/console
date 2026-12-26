package vt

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
