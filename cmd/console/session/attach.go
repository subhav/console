package session

import (
	"github.com/raggedy/console/cmd/console/session/protocol"
)

// A Client is a connection to one.
type Client interface{ Write(protocol.Update) }

const (
	// maxCommands bounds the commands kept, with the shell's own output
	// between them.
	maxCommands = 1000
)

// started adds a command that a client runs.
func (s *Session) started(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.add(newCommand(id))
}

// Join adds a client, sent updates from now on.
func (s *Session) Join(c Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clients[c] = true
}

// Leave removes a client: it's sent no more.
func (s *Session) Leave(c Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.clients, c)
}
