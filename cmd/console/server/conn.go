package server

import (
	"bufio"
	"net"
	"sync"
	"time"

	"github.com/raggedy/console/cmd/console/session/protocol"
)

// A lineConn is a connection to a session's socket: its messages, a line
// each, as JSON.
type lineConn struct {
	conn net.Conn
	in   *bufio.Reader
	mu   sync.Mutex // held to send
}

func newLineConn(conn net.Conn) *lineConn {
	return &lineConn{conn: conn, in: bufio.NewReader(conn)}
}

// Read reads the client's next message, which an error ends.
func (l *lineConn) Read() ([]byte, error) {
	line, err := l.in.ReadBytes('\n')
	if len(line) > 0 {
		err = nil // a last one, without a newline
	}
	return line, err
}

// sendTimeout is how long an update may take to go. The session waits for it,
// and so may the program whose output it is, so a client that reads nothing
// (its computer asleep, say) can't have it wait for good. It's sent all it
// missed if it attaches again.
var sendTimeout = 10 * time.Second

// send sends the client a message, a whole line. If it can't, the connection
// ends.
func (l *lineConn) send(line []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.conn.SetWriteDeadline(time.Now().Add(sendTimeout))
	if _, err := l.conn.Write(line); err != nil {
		l.conn.Close()
	}
}

// Write sends the client an update.
func (l *lineConn) Write(u protocol.Update) {
	data, _ := protocol.Encode(u)
	l.send(append(data, '\n'))
}
