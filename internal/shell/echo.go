package shell

import (
	"bytes"
	"time"

	"golang.org/x/sys/unix"
)

// What's typed to a command comes back as its output: the terminal echoes
// it, in line mode, where it reads a line at a time. That echo is input, not
// something the program wrote, so it's split out of the output as stream
// "stdin", where it is among the output. A program that reads keys (with
// echo or line mode off) echoes as it likes itself: its echo stays output.

// echoWait is how long an echo is waited for once anything else came out
// first: output the program queued just before the input was written.
const echoWait = 100 * time.Millisecond

// echo is the echo expected of input written to command id.
type echo struct {
	id      int
	want    []byte    // still to come
	begun   bool      // some of it has come: the rest comes next
	written time.Time // when the input was written
}

// expectEcho is what the terminal, with modes tio, echoes of data typed to
// it, or nil if it echoes nothing or not just that. Only plain text and
// newlines are expected: control characters echo as ^X, or edit the line,
// or end it, and aren't worth following.
func expectEcho(data string, tio *unix.Termios) []byte {
	if tio.Lflag&unix.ECHO == 0 || tio.Lflag&unix.ICANON == 0 {
		return nil
	}
	var b []byte
	for i := 0; i < len(data); i++ {
		c := data[i]
		switch {
		case c == '\r' && tio.Iflag&unix.ICRNL != 0, c == '\n':
			if tio.Oflag&unix.OPOST != 0 && tio.Oflag&unix.ONLCR != 0 {
				b = append(b, '\r')
			}
			b = append(b, '\n')
		case c == '\t' || c >= 0x20 && c != 0x7f:
			b = append(b, c)
		default:
			return b // up to the first control character
		}
	}
	return b
}

// split takes the echo out of data, output of command id: what came before
// it, the echo (or as much of it as came), and what came after.
func (e *echo) split(id int, data []byte) (before, echoed, after []byte) {
	if e.id != id || len(e.want) == 0 {
		return data, nil, nil
	}
	if e.begun {
		// The rest comes first, or not at all.
		n := commonPrefix(data, e.want)
		if n == 0 {
			e.want = nil
			return data, nil, nil
		}
		e.want = e.want[n:]
		return nil, data[:n], data[n:]
	}
	if i := bytes.Index(data, e.want); i >= 0 {
		end := i + len(e.want)
		e.want = nil
		return data[:i], data[i:end], data[end:]
	}
	// The start of it, at the end of data: the rest is in the next read.
	for n := min(len(data), len(e.want)-1); n > 0; n-- {
		if bytes.Equal(data[len(data)-n:], e.want[:n]) {
			e.want = e.want[n:]
			e.begun = true
			return data[:len(data)-n], data[len(data)-n:], nil
		}
	}
	// Not here: output queued before the input came first. Wait a little
	// for the echo, but not for long: the program may have changed modes.
	if time.Since(e.written) > echoWait {
		e.want = nil
	}
	return data, nil, nil
}

func commonPrefix(a, b []byte) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}
