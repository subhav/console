package session

import (
	"slices"
	"time"

	"github.com/raggedy/console/cmd/console/session/protocol"
	"github.com/raggedy/console/internal/shell"
)

// A session outlives its clients: one joins, and is sent all it needs to
// show the session as it is, then updates as they come, until it leaves.
// There may be any number, or none. All are sent the same, and any may use
// the shell. The active one is the last that did: the terminal has its size
// and colors, and it answers for it.

// A Client is a connection to one.
type Client interface{ Write(protocol.Update) }

// A view is what a client's window looks like.
type view struct {
	cols, rows uint16 // 0 until it says
	colors     *shell.Colors
}

const (
	// maxCommands bounds the commands kept, with the shell's own output
	// between them.
	maxCommands = 1000
	// tailLines is how many of each cell's last lines a client that
	// joins is sent at first. It asks for others it shows.
	tailLines = 100
)

func now() int64 { return time.Now().UnixMilli() }

// started adds a command that client c runs, and tells the others. If
// another client's has its id, c has yet to hear of that: it's sent the
// session as it is, and the command isn't to run.
func (s *Session) started(c Client, id int, line string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.command(id) != nil {
		s.replay(c)
		return false
	}
	run := newCommand(id, line, s.dir())
	s.add(run)
	s.reported(s.reports.seen())
	s.changed()
	u := run.update()
	u.New = true
	for other := range s.clients {
		if other != c {
			other.Write(u)
		}
	}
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
	s.clients[c] = &view{}
	if s.fullScreen() {
		// The size changes, briefly, for the program to draw it again.
		s.shell.Resize(s.cols, s.rows+1)
		s.shell.Resize(s.cols, s.rows)
	}
}

// Leave removes a client: it's sent no more.
func (s *Session) Leave(c Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.clients, c)
	if s.active != c {
		return
	}
	s.active = nil
	for other := range s.clients { // any of them
		s.activate(other)
		break
	}
}

// activate makes a client the active one, or gives the terminal its look as
// that changed. Callers hold mu.
func (s *Session) activate(c Client) {
	s.active = c
	v := s.clients[c]
	if v.colors != nil {
		s.shell.SetColors(*v.colors)
	}
	if v.cols > 0 && v.rows > 0 {
		s.cols, s.rows = v.cols, v.rows
		s.shell.Resize(s.cols, s.rows)
	}
	s.emitTerminal()
}

// look changes a client's look. The first to say its own is active, till
// another uses the shell.
func (s *Session) look(c Client, change func(*view)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(s.clients[c])
	if s.active == nil || s.active == c {
		s.activate(c)
	}
}

// emitTerminal says the terminal's size, and whose it is. Callers hold mu.
func (s *Session) emitTerminal() {
	for c := range s.clients {
		c.Write(s.terminal(c))
	}
}

func (s *Session) terminal(c Client) protocol.Terminal {
	return protocol.Terminal{Cols: s.cols, Rows: s.rows, Active: c == s.active}
}

// replay sends a client the session as it is. Callers hold mu.
func (s *Session) replay(to Client) {
	s.flush() // so that all of it was sent, and what follows is what changes
	if s.hello != nil {
		hello := *s.hello
		hello.Attached = true
		to.Write(hello)
		to.Write(s.terminal(to))
		if s.statusSent != nil {
			to.Write(*s.statusSent)
		}
		if a := s.reports.activity(); a.State != "" {
			to.Write(a)
		}
	}
	for _, c := range s.commands {
		for _, u := range c.snapshot() {
			to.Write(u)
		}
	}
}

// fullScreen reports whether a command is running on the full screen,
// whose program must draw it again for a client that joins. Callers hold mu.
func (s *Session) fullScreen() bool {
	return slices.ContainsFunc(s.commands, func(c *command) bool { return c.alt && c.code == nil })
}

// Info is what's said of a session in a list of them.
type Info struct {
	ID      string            `json:"id"`
	Shell   string            `json:"shell"`
	Dir     string            `json:"dir,omitempty"`     // the shell's folder, once it has started
	Command string            `json:"command,omitempty"` // the command running, if any
	Last    *protocol.Command `json:"last,omitempty"`    // the last command, running or not
	// Activity is what it's doing: as a program says, or else as its last
	// command looks.
	Activity protocol.Activity `json:"activity"`
}

// Info says what the session is doing.
func (s *Session) Info() Info {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := Info{ID: s.id, Shell: s.name, Dir: s.dir(), Activity: s.reports.activity()}
	reported := i.Activity.State != ""
	if !reported {
		i.Activity.State = "idle"
	}
	for _, c := range slices.Backward(s.commands) {
		if c.id == 0 {
			continue
		}
		last := c.update()
		i.Last = &last
		if c.code == nil {
			i.Command = c.line
		}
		if !reported {
			i.Activity = c.activity()
		}
		break
	}
	return i
}
