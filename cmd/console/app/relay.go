// The relay: each page's WebSocket, relayed to a session of its own.

package app

import (
	"bufio"
	"bytes"
	"io"
	"log"
	"strings"

	"github.com/hashicorp/yamux"
)

// A session is one on the host, on a stream of its connection, which relays
// it to one page.
type session struct {
	stream *yamux.Stream
	out    *bufio.Reader // the stream's
	first  []byte        // its first message, read by open
	ended  chan struct{} // closed once the host is done with it
}

// bye tells the session the page went on purpose, and ends the relay.
func (s *session) bye() {
	io.WriteString(s.stream, `{"type":"bye"}`+"\n")
	s.stream.Close()
}

// end ends the relay, and waits for the host to have done so. Whoever reads
// the session's messages calls it, once.
func (s *session) end() {
	s.stream.Close()
	io.Copy(io.Discard, s.out)
	close(s.ended)
}

// readMessage reads the next message. Other lines are logged and skipped:
// over ssh, a host's startup files may say things before the console starts.
func readMessage(from *bufio.Reader) ([]byte, error) {
	for {
		line, err := from.ReadBytes('\n')
		if line = bytes.TrimSpace(line); len(line) > 0 {
			if line[0] == '{' {
				return line, nil
			}
			log.Printf("not a message: %s", line)
		}
		if err != nil {
			return nil, err
		}
	}
}

// tail keeps the last few lines written to it.
type tail struct{ buf []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > 4096 {
		t.buf = t.buf[len(t.buf)-4096:]
	}
	return len(p), nil
}

// String is the lines kept, after a colon, or "".
func (t *tail) String() string {
	s := strings.TrimSpace(string(t.buf))
	if s == "" {
		return ""
	}
	return ":\n\n" + s
}
