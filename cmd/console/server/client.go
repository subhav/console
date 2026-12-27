package server

import (
	"bufio"
	"bytes"
	"io"
	"sync"

	"github.com/raggedy/console/cmd/console/host"
	"github.com/raggedy/console/cmd/console/session/protocol"
)

// A client is one on a connection, which is for something on the host, such as
// a session: what it says goes there, and what that says, to it, a line each.
// But what it asks of the host itself is answered here, whatever the
// connection is for (see package host).
type client struct {
	mu  sync.Mutex // held to send
	out io.Writer
}

// newClient is a client that out goes to. It's told of the host first.
func newClient(out io.Writer) *client {
	c := &client{out: out}
	c.say(host.About())
	return c
}

// say sends it an update of the host's.
func (c *client) say(u protocol.Update) {
	c.mu.Lock()
	defer c.mu.Unlock()
	say(c.out, u)
}

// pass passes on what it says, until that ends, or to does.
func (c *client) pass(in io.Reader, to io.Writer) {
	lines := bufio.NewReader(in)
	for {
		line, err := lines.ReadBytes('\n')
		if len(line) > 0 && !c.asks(line) {
			if _, err := to.Write(line); err != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// asks answers a line that asks something of the host, and reports whether it
// does.
func (c *client) asks(line []byte) bool {
	if t := messageType(line); t != "open" && t != "read" {
		return false
	}
	req, err := protocol.DecodeRequest(line)
	if err != nil {
		c.say(protocol.Error{Message: err.Error()})
	}
	switch r := req.(type) {
	case *protocol.Open:
		go host.Open(*r, c.say)
	case *protocol.Read:
		go host.Read(*r, c.say)
	}
	return true
}

// lines is a writer of what the connection is for says, which goes to the
// client in whole lines, as others may go between them.
func (c *client) lines() io.Writer { return &lineWriter{c: c} }

type lineWriter struct {
	c    *client
	rest []byte // of a line that hasn't ended
}

func (w *lineWriter) Write(p []byte) (int, error) {
	end := bytes.LastIndexByte(p, '\n') + 1
	if end == 0 {
		w.rest = append(w.rest, p...)
		return len(p), nil
	}
	w.c.mu.Lock()
	defer w.c.mu.Unlock()
	if len(w.rest) > 0 {
		if _, err := w.c.out.Write(w.rest); err != nil {
			return 0, err
		}
	}
	w.rest = append(w.rest[:0], p[end:]...)
	return w.c.out.Write(p[:end])
}
