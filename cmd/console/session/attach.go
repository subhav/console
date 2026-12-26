package session

import (
	"time"

	"github.com/raggedy/console/cmd/console/session/protocol"
)

// A session outlives its clients: one joins, and is sent all it needs to
// show the session as it is, then updates as they come, until it leaves.
// There may be any number, or none.

// A Client is a connection to one.
type Client interface{ Write(protocol.Update) }

const (
	// maxCommands bounds the commands kept, with the shell's own output
	// between them.
	maxCommands = 1000
	// tailLines is how many of each cell's last lines a client that
	// joins is sent at first. It asks for others it shows.
	tailLines = 100
)

func now() int64 { return time.Now().UnixMilli() }

// started adds a command that client c runs. If
// another client's has its id, c has yet to hear of that: it's sent the
// session as it is, and the command isn't to run.
func (s *Session) started(c Client, id int, line string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.command(id) != nil {
		s.replay(c)
		return false
	}
	s.add(newCommand(id, line, s.dir()))
	return true
}

// Join adds a client, sent updates from now on, starting with all it needs
// to show the session as it is, if its shell has started (else hello comes
// once it has): hello, the shell's state, and the commands remembered, with
// the last lines of their output.
func (s *Session) Join(c Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.replay(c)
	s.clients[c] = true
}

// replay sends a client the session as it is. Callers hold mu.
func (s *Session) replay(to Client) {
	s.flush() // so that all of it was sent, and what follows is what changes
	if s.hello != nil {
		hello := *s.hello
		hello.Attached = true
		to.Write(hello)
	}
	for _, c := range s.commands {
		for _, u := range c.snapshot() {
			to.Write(u)
		}
	}
}

// Info is what's said of a session in a list of them.
type Info struct {
	ID      string `json:"id"`
	Shell   string `json:"shell"`
	Dir     string `json:"dir,omitempty"`     // the shell's folder, once it has started
	Command string `json:"command,omitempty"` // the command running, if any
}

// Info says what the session is doing.
func (s *Session) Info() Info {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := Info{ID: s.id, Shell: s.name, Dir: s.dir()}
	for _, c := range s.commands {
		if c.id != 0 && c.code == nil {
			i.Command = c.line
		}
	}
	return i
}

// Leave removes a client: it's sent no more.
func (s *Session) Leave(c Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.clients, c)
}
